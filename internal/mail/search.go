package mail

import (
	"context"
	"fmt"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// CountMessages counts messages matching server-side filters without fetching bodies.
func (c *Client) CountMessages(ctx context.Context, mailbox string, criteria SearchCriteria) (*CountResult, error) {
	if mailbox == "" {
		mailbox = DefaultMailbox
	}

	result := &CountResult{Mailbox: mailbox}
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := client.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
			return fmt.Errorf("imap select %q: %w", mailbox, err)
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
	if mailbox == "" {
		mailbox = DefaultMailbox
	}
	limit = normalizeLimit(limit, DefaultSearchLimit, MaxSearchLimit)
	offset = normalizeOffset(offset)

	result := &SearchResult{Mailbox: mailbox, Limit: limit, Offset: offset}
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := client.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
			return fmt.Errorf("imap select %q: %w", mailbox, err)
		}

		search := buildSearchCriteria(criteria)
		countData, err := client.UIDSearch(search, countSearchOptions()).Wait()
		if err != nil {
			return fmt.Errorf("imap search count: %w", err)
		}

		result.Total = int(countData.Count)
		if countData.Count == 0 || offset >= int(countData.Count) {
			result.Messages = []Envelope{}
			return nil
		}
		if countData.Count > MaxSearchMatches {
			return fmt.Errorf("imap search matched %d messages; narrow the query to %d or fewer", countData.Count, MaxSearchMatches)
		}

		searchData, err := client.UIDSearch(search, allSearchOptions()).Wait()
		if err != nil {
			return fmt.Errorf("imap search: %w", err)
		}

		uids := searchData.AllUIDs()
		if len(uids) == 0 || offset >= len(uids) {
			result.Messages = []Envelope{}
			return nil
		}

		end := len(uids) - offset
		start := end - limit
		if start < 0 {
			start = 0
		}
		pageUIDs := uids[start:end]

		uidSet := imap.UIDSet{}
		uidSet.AddNum(pageUIDs...)
		messages, err := fetchEnvelopes(client, uidSet)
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
