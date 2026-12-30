package mail

import (
	"context"
	"fmt"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// CountMessages counts messages matching server-side filters without fetching bodies.
func (c *Client) CountMessages(ctx context.Context, mailbox string, criteria SearchCriteria) (*CountResult, error) {
	mailbox, err := NormalizeMailbox(mailbox)
	if err != nil {
		return nil, err
	}
	criteria, err = NormalizeCountCriteria(criteria, 0)
	if err != nil {
		return nil, err
	}

	result := &CountResult{Mailbox: mailbox}
	err = c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := selectReadOnly(client, mailbox); err != nil {
			return err
		}

		searchData, err := client.UIDSearch(buildSearchCriteria(criteria), countSearchOptions()).Wait()
		if err != nil {
			return fmt.Errorf("imap count search: %w", err)
		}

		result.Count = int(searchData.Count)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SearchMessages returns a bounded page of envelopes matching server-side filters.
func (c *Client) SearchMessages(ctx context.Context, mailbox string, criteria SearchCriteria, limit, offset int) (*SearchResult, error) {
	mailbox, err := NormalizeMailbox(mailbox)
	if err != nil {
		return nil, err
	}
	page, err := NormalizePage(limit, offset, DefaultSearchLimit, MaxSearchLimit)
	if err != nil {
		return nil, err
	}
	criteria, err = NormalizeSearchCriteria(criteria, 0)
	if err != nil {
		return nil, err
	}

	result := &SearchResult{Mailbox: mailbox, Limit: page.Limit, Offset: page.Offset}
	err = c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := selectReadOnly(client, mailbox); err != nil {
			return err
		}

		search := buildSearchCriteria(criteria)
		countData, err := client.UIDSearch(search, countSearchOptions()).Wait()
		if err != nil {
			return fmt.Errorf("imap search count: %w", err)
		}

		if err := checkSearchLimit(uint64(countData.Count)); err != nil {
			return err
		}
		result.Total = int(countData.Count)
		if page.Offset >= result.Total {
			result.Messages = []Envelope{}
			return nil
		}

		searchData, err := client.UIDSearch(search, allSearchOptions()).Wait()
		if err != nil {
			return fmt.Errorf("imap search: %w", err)
		}

		pageUIDs, err := searchPageUIDs(searchData, page)
		if err != nil {
			return err
		}
		if len(pageUIDs) == 0 {
			result.Messages = []Envelope{}
			return nil
		}

		messages, err := fetchEnvelopes(client, imap.UIDSetNum(pageUIDs...))
		if err != nil {
			return err
		}

		byUID := make(map[uint32]Envelope, len(messages))
		for _, message := range messages {
			byUID[message.UID] = message
		}

		result.Messages = make([]Envelope, 0, len(pageUIDs))
		for i := len(pageUIDs) - 1; i >= 0; i-- {
			if message, ok := byUID[uint32(pageUIDs[i])]; ok {
				result.Messages = append(result.Messages, message)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func checkSearchLimit(count uint64) error {
	if count > MaxSearchMatches {
		return fmt.Errorf("imap search matched %d messages; narrow the query to %d or fewer", count, MaxSearchMatches)
	}
	return nil
}

func searchPageUIDs(data *imap.SearchData, page Page) ([]imap.UID, error) {
	// The mailbox can grow between COUNT and ALL. Check the ranges before expanding them.
	ranges, _ := data.All.(imap.UIDSet)
	var count uint64
	for _, r := range ranges {
		count += uint64(r.Stop-r.Start) + 1
	}
	if err := checkSearchLimit(count); err != nil {
		return nil, err
	}

	start, end := page.bounds(uint32(count))
	uids := make([]imap.UID, 0, count)
	for _, r := range ranges {
		for i := range r.Stop - r.Start + 1 {
			uids = append(uids, r.Start+i)
		}
	}
	return uids[start:end], nil
}

func countSearchOptions() *imap.SearchOptions {
	// RETURN COUNT lets the server count matches without returning every UID.
	return &imap.SearchOptions{ReturnCount: true}
}

func allSearchOptions() *imap.SearchOptions {
	return &imap.SearchOptions{ReturnAll: true}
}

func buildSearchCriteria(criteria SearchCriteria) *imap.SearchCriteria {
	search := &imap.SearchCriteria{}
	if criteria.From != "" {
		search.Header = append(search.Header, imap.SearchCriteriaHeaderField{Key: "FROM", Value: criteria.From})
	}
	if criteria.Subject != "" {
		search.Header = append(search.Header, imap.SearchCriteriaHeaderField{Key: "SUBJECT", Value: criteria.Subject})
	}
	if criteria.Body != "" {
		search.Body = append(search.Body, criteria.Body)
	}
	if criteria.Text != "" {
		search.Text = append(search.Text, criteria.Text)
	}
	if criteria.Since != nil {
		search.Since = *criteria.Since
	}
	if criteria.Before != nil {
		search.Before = *criteria.Before
	}
	if criteria.UnreadOnly {
		search.NotFlag = append(search.NotFlag, imap.FlagSeen)
	}
	return search
}
