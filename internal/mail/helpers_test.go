package mail

import (
	"context"
	"math"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeMailbox(t *testing.T) {
	mailbox, err := NormalizeMailbox("  Archive  ")
	require.NoError(t, err)
	assert.Equal(t, "Archive", mailbox)

	mailbox, err = NormalizeMailbox("")
	require.NoError(t, err)
	assert.Equal(t, DefaultMailbox, mailbox)

	_, err = NormalizeMailbox("bad\nmailbox")
	require.EqualError(t, err, "mailbox contains invalid characters")
}

func TestNormalizePage(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		offset int
		want   Page
	}{
		{name: "default", limit: 0, want: Page{Limit: DefaultSearchLimit}},
		{name: "within cap", limit: 10, offset: 2, want: Page{Limit: 10, Offset: 2}},
		{name: "hard cap", limit: MaxSearchLimit + 1, want: Page{Limit: MaxSearchLimit}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := NormalizePage(tt.limit, tt.offset, DefaultSearchLimit, MaxSearchLimit)
			require.NoError(t, err)
			assert.Equal(t, tt.want, page)
		})
	}

	_, err := NormalizePage(-1, 0, DefaultSearchLimit, MaxSearchLimit)
	require.EqualError(t, err, "limit must be >= 0")
	_, err = NormalizePage(1, -1, DefaultSearchLimit, MaxSearchLimit)
	require.EqualError(t, err, "offset must be >= 0")
}

func TestPageBounds(t *testing.T) {
	for _, tt := range []struct {
		name       string
		offset     int64
		start, end uint32
	}{
		{name: "newest", start: 3, end: 5},
		{name: "last partial page", offset: 4, end: 1},
		{name: "past last", offset: 5},
		{name: "does not wrap to newest", offset: 1 << 32},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.offset > math.MaxInt {
				t.Skip("offset exceeds platform int")
			}
			page := Page{Limit: 2, Offset: int(tt.offset)}
			start, end := page.bounds(5)
			assert.Equal(t, tt.start, start)
			assert.Equal(t, tt.end, end)
		})
	}
}

func TestNormalizeCriteriaAppliesMailOwnedDefaults(t *testing.T) {
	criteria, err := NormalizeCountCriteria(SearchCriteria{Body: " invoice "}, 0)
	require.NoError(t, err)
	assert.Equal(t, "invoice", criteria.Body)
	require.NotNil(t, criteria.Since)

	criteria, err = NormalizeSearchCriteria(SearchCriteria{Subject: " receipt "}, 0)
	require.NoError(t, err)
	assert.Equal(t, "receipt", criteria.Subject)
	require.NotNil(t, criteria.Since)

	criteria, err = NormalizeCountCriteria(SearchCriteria{From: " apple ", Body: " \t", Text: "\n "}, 0)
	require.NoError(t, err)
	assert.Equal(t, SearchCriteria{From: "apple"}, criteria)
}

func TestBuildSearchCriteria(t *testing.T) {
	since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	before := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	criteria := buildSearchCriteria(SearchCriteria{
		From:       "apple",
		Subject:    "receipt",
		Body:       "total",
		Text:       "order",
		Since:      &since,
		Before:     &before,
		UnreadOnly: true,
	})

	require.Len(t, criteria.Header, 2)
	assert.Equal(t, imap.SearchCriteriaHeaderField{Key: "FROM", Value: "apple"}, criteria.Header[0])
	assert.Equal(t, imap.SearchCriteriaHeaderField{Key: "SUBJECT", Value: "receipt"}, criteria.Header[1])
	assert.Equal(t, []string{"total"}, criteria.Body)
	assert.Equal(t, []string{"order"}, criteria.Text)
	assert.Equal(t, since, criteria.Since)
	assert.Equal(t, before, criteria.Before)
	assert.Equal(t, []imap.Flag{imap.FlagSeen}, criteria.NotFlag)
}

func TestCountSearchOptionsUsesServerSideCount(t *testing.T) {
	options := countSearchOptions()
	require.NotNil(t, options)
	assert.True(t, options.ReturnCount)
}

func TestAllSearchOptionsRequestsUIDs(t *testing.T) {
	options := allSearchOptions()
	require.NotNil(t, options)
	assert.True(t, options.ReturnAll)
}

func TestSearchPageUIDs(t *testing.T) {
	for _, tt := range []struct {
		name   string
		ranges imap.UIDSet
		offset int
		want   []imap.UID
	}{
		{name: "at limit", ranges: imap.UIDSet{{Start: 1, Stop: MaxSearchMatches}}, want: []imap.UID{MaxSearchMatches - 1, MaxSearchMatches}},
		{name: "across ranges", ranges: imap.UIDSetNum(3, 4, 8, 9), offset: 1, want: []imap.UID{4, 8}},
		{name: "page disappeared", ranges: imap.UIDSetNum(3), offset: 1, want: []imap.UID{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := searchPageUIDs(&imap.SearchData{All: tt.ranges}, Page{Limit: 2, Offset: tt.offset})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSearchPageUIDsRejectsGrowthAfterCount(t *testing.T) {
	matches := imap.UIDSet{{Start: 1, Stop: MaxSearchMatches}}
	matches.AddNum(MaxSearchMatches + 2)
	uids, err := searchPageUIDs(&imap.SearchData{All: matches}, Page{Limit: 1})
	require.ErrorContains(t, err, "narrow the query")
	assert.Nil(t, uids)
}

func TestQueuedCancellationPreservesConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conn, peer := net.Pipe()
		defer peer.Close()
		client := New("", "")
		active := imapclient.New(conn, nil)
		client.client = active
		defer client.Close()

		client.slot <- struct{}{}
		defer func() { <-client.slot }()
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			synctest.Wait()
			cancel()
		}()

		_, err := client.Status(ctx)
		require.ErrorIs(t, err, context.Canceled)
		synctest.Wait()
		assert.Same(t, active, client.client)
		select {
		case <-active.Closed():
			t.Fatal("cancelled waiter closed the active connection")
		default:
		}
	})
}

func TestRunWithTimeoutReturnsOnContextCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := New("", "")
		client.slot <- struct{}{}
		defer func() { <-client.slot }()
		release := make(chan struct{})
		defer close(release)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := client.runWithTimeout(ctx, nil, func() error {
			<-release
			return nil
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func TestTruncateBody(t *testing.T) {
	body := strings.Repeat("a", MaxReadBodyBytes+10)
	truncated, bodyBytes, ok := truncateBody(body)

	assert.True(t, ok)
	assert.Equal(t, MaxReadBodyBytes+10, bodyBytes)
	assert.Len(t, truncated, MaxReadBodyBytes)
}

func TestTruncateBodyPreservesUTF8(t *testing.T) {
	body := strings.Repeat("a", MaxReadBodyBytes-1) + "é trailing"
	truncated, bodyBytes, ok := truncateBody(body)

	assert.True(t, ok)
	assert.Equal(t, len([]byte(body)), bodyBytes)
	assert.True(t, utf8.ValidString(truncated))
	assert.Len(t, truncated, MaxReadBodyBytes-1)
}

func TestTruncateBodyLeavesSmallBody(t *testing.T) {
	body := "small body"
	truncated, bodyBytes, ok := truncateBody(body)

	assert.False(t, ok)
	assert.Equal(t, len(body), bodyBytes)
	assert.Equal(t, body, truncated)
}

func TestBodySectionForPartUsesPartialFetch(t *testing.T) {
	part := readablePart{part: []int{2}, size: uint32(MaxReadBodyFetchBytes * 2)}
	section := bodySectionForPart(part)

	require.NotNil(t, section.Partial)
	assert.Equal(t, []int{2}, section.Part)
	assert.Equal(t, int64(MaxReadBodyFetchBytes), section.Partial.Size)
	assert.True(t, isBodyFetchTruncated(part, make([]byte, MaxReadBodyFetchBytes)))
}

func TestPreferredReadablePartPrefersPlainAndSkipsAttachments(t *testing.T) {
	structure := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		&imap.BodyStructureSinglePart{
			Type:    "TEXT",
			Subtype: "PLAIN",
			Params:  map[string]string{"charset": "utf-8"},
			Extended: &imap.BodyStructureSinglePartExt{Disposition: &imap.BodyStructureDisposition{
				Value: "attachment",
			}},
		},
		&imap.BodyStructureSinglePart{Type: "TEXT", Subtype: "HTML", Params: map[string]string{"charset": "utf-8"}},
		&imap.BodyStructureSinglePart{Type: "TEXT", Subtype: "PLAIN", Params: map[string]string{"charset": "utf-8"}, Size: 42},
	}}

	part, ok := preferredReadablePart(structure)
	require.True(t, ok)
	assert.Equal(t, "text/plain", part.contentType)
	assert.Equal(t, []int{3}, part.part)
	assert.Equal(t, uint32(42), part.size)
}

func TestPreferredReadablePartSkipsMultipartAttachments(t *testing.T) {
	attached := &imap.BodyStructureMultiPart{
		Subtype: "alternative",
		Extended: &imap.BodyStructureMultiPartExt{
			Disposition: &imap.BodyStructureDisposition{Value: "Attachment"},
		},
		Children: []imap.BodyStructure{&imap.BodyStructureSinglePart{Type: "text", Subtype: "plain"}},
	}
	message := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		attached,
		&imap.BodyStructureSinglePart{Type: "text", Subtype: "html"},
	}}

	part, ok := preferredReadablePart(message)
	require.True(t, ok)
	assert.Equal(t, "text/html", part.contentType)
	assert.Equal(t, []int{2}, part.part)

	_, ok = preferredReadablePart(attached)
	assert.False(t, ok)
}

func TestParseHeadersAllowlistAndCap(t *testing.T) {
	raw := "Subject: hello\r\n" +
		"Received: private routing\r\n" +
		"Dkim-Signature: private signature\r\n" +
		"List-Unsubscribe: <https://example.com/unsub>\r\n" +
		"References: " + strings.Repeat("r", MaxHeaderValueBytes+10) + "\r\n\r\n"

	headers, truncated := parseHeaders([]byte(raw))
	require.NotNil(t, headers)
	assert.True(t, truncated)
	assert.Equal(t, "hello", headers["Subject"])
	assert.Equal(t, "<https://example.com/unsub>", headers["List-Unsubscribe"])
	assert.Len(t, headers["References"], MaxHeaderValueBytes)
	assert.NotContains(t, headers, "Received")
	assert.NotContains(t, headers, "Dkim-Signature")
}

func TestStripHTML(t *testing.T) {
	input := `<html><head><style>.hidden{}</style><script>alert("x")</script></head><body><p>Hello&nbsp;<b>world</b></p><p>Again</p></body></html>`

	assert.Equal(t, "Hello world Again", stripHTML(input))
}

func TestStripHTMLHandlesCommentsAndNestedElements(t *testing.T) {
	input := `<div>Hello<!-- ignored --><span>nested <em>mail</em></span><style>body{display:none}</style><script>secret()</script></div>`

	assert.Equal(t, "Hello nested mail", stripHTML(input))
}
