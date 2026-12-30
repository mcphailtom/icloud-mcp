package mail

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Page describes normalized pagination for list and search tools.
type Page struct {
	Limit  int
	Offset int
}

// NormalizeMailbox returns the default mailbox or a validated mailbox name.
func NormalizeMailbox(value string) (string, error) {
	mailbox := strings.TrimSpace(value)
	if mailbox == "" {
		return DefaultMailbox, nil
	}
	for _, r := range mailbox {
		if r == 0 || unicode.IsControl(r) {
			return "", fmt.Errorf("mailbox contains invalid characters")
		}
	}
	return mailbox, nil
}

// NormalizePage applies defaults and caps while rejecting invalid pagination.
func NormalizePage(limit, offset, defaultLimit, maxLimit int) (Page, error) {
	if limit < 0 {
		return Page{}, fmt.Errorf("limit must be >= 0")
	}
	if offset < 0 {
		return Page{}, fmt.Errorf("offset must be >= 0")
	}
	if limit == 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return Page{Limit: limit, Offset: offset}, nil
}

// bounds returns a zero-based, half-open range in oldest-first order.
func (p Page) bounds(total uint32) (start, end uint32) {
	if uint64(p.Offset) >= uint64(total) {
		return 0, 0
	}
	end = total - uint32(p.Offset)
	return end - min(end, uint32(p.Limit)), end
}

// NormalizeCountCriteria applies mail-owned defaults for count queries.
func NormalizeCountCriteria(criteria SearchCriteria, lastDays int) (SearchCriteria, error) {
	return normalizeCriteria(criteria, lastDays, false)
}

// NormalizeSearchCriteria applies mail-owned defaults for search queries.
func NormalizeSearchCriteria(criteria SearchCriteria, lastDays int) (SearchCriteria, error) {
	return normalizeCriteria(criteria, lastDays, true)
}

func normalizeCriteria(criteria SearchCriteria, lastDays int, defaultRecent bool) (SearchCriteria, error) {
	if lastDays < 0 {
		return SearchCriteria{}, fmt.Errorf("last_days must be >= 0")
	}

	criteria.From = strings.TrimSpace(criteria.From)
	criteria.Subject = strings.TrimSpace(criteria.Subject)
	criteria.Body = strings.TrimSpace(criteria.Body)
	criteria.Text = strings.TrimSpace(criteria.Text)

	if lastDays == 0 && (defaultRecent || criteria.Body != "" || criteria.Text != "") {
		lastDays = DefaultSearchLastDays
	}
	if criteria.Since == nil && lastDays > 0 {
		t := time.Now().AddDate(0, 0, -lastDays)
		criteria.Since = &t
	}
	if criteria.Since != nil && criteria.Before != nil && !criteria.Since.Before(*criteria.Before) {
		return SearchCriteria{}, fmt.Errorf("since must be before before")
	}
	return criteria, nil
}
