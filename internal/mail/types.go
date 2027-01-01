package mail

import "time"

const (
	// DefaultMailbox is the mailbox used when callers omit one.
	DefaultMailbox = "INBOX"
	// DefaultListLimit is the default page size for mailbox listing.
	DefaultListLimit = 25
	// MaxListLimit is the hard maximum page size for mailbox listing.
	MaxListLimit = 100
	// DefaultSearchLimit is the default page size for searches.
	DefaultSearchLimit = 25
	// MaxSearchLimit is the hard maximum page size for searches.
	MaxSearchLimit = 100
	// DefaultSearchLastDays is the default recent window for searches.
	DefaultSearchLastDays = 30
	// MaxSearchMatches is the maximum UID set size materialized for one search.
	MaxSearchMatches = 1000
	// MaxReadBodyBytes is the maximum body text returned by mail_read.
	MaxReadBodyBytes = 128 * 1024
	// MaxReadBodyFetchBytes is the maximum encoded body bytes fetched by mail_read.
	MaxReadBodyFetchBytes = 256 * 1024
	// MaxHeaderValueBytes is the maximum value size returned for one header.
	MaxHeaderValueBytes = 4 * 1024
	// MaxAttachments limits the number of attachments listed for one message.
	MaxAttachments = 25
	// MaxAttachmentFieldBytes bounds each filename and media type independently.
	MaxAttachmentFieldBytes = 255
)

// Mailbox describes an IMAP mailbox and optional message counts.
type Mailbox struct {
	Name       string   `json:"name"`
	Delimiter  string   `json:"delimiter,omitempty"`
	Attributes []string `json:"attributes,omitempty"`
	Messages   *uint32  `json:"messages,omitempty"`
	Unseen     *uint32  `json:"unseen,omitempty"`
}

// Envelope is compact metadata for one message.
type Envelope struct {
	UID     uint32    `json:"uid"`
	From    string    `json:"from,omitempty"`
	To      []string  `json:"to,omitempty"`
	Subject string    `json:"subject,omitempty"`
	Date    time.Time `json:"date,omitempty"`
	Flags   []string  `json:"flags,omitempty"`
	Seen    bool      `json:"seen"`
	Size    int64     `json:"size,omitempty"`
}

// MessageList is a bounded page of message envelopes.
type MessageList struct {
	Mailbox  string     `json:"mailbox"`
	Total    uint32     `json:"total"`
	Limit    int        `json:"limit"`
	Offset   int        `json:"offset"`
	Messages []Envelope `json:"messages"`
}

// SearchCriteria describes server-side IMAP search filters.
type SearchCriteria struct {
	From       string
	Subject    string
	Body       string
	Text       string
	Since      *time.Time
	Before     *time.Time
	UnreadOnly bool
}

// SearchResult is a bounded page of search result envelopes.
type SearchResult struct {
	Mailbox  string     `json:"mailbox"`
	Total    int        `json:"total"`
	Limit    int        `json:"limit"`
	Offset   int        `json:"offset"`
	Messages []Envelope `json:"messages"`
}

// CountResult is the number of messages matching a query.
type CountResult struct {
	Mailbox string `json:"mailbox"`
	Count   int    `json:"count"`
}

// Attachment describes an explicit attachment. Its size, when present, is encoded, not decoded.
type Attachment struct {
	Filename           string `json:"filename,omitempty"`
	FilenameTruncated  bool   `json:"filename_truncated"`
	MediaType          string `json:"media_type"`
	MediaTypeTruncated bool   `json:"media_type_truncated"`
	EncodedSizeBytes   uint32 `json:"encoded_size_bytes,omitempty"`
}

// AttachmentList reports attachments in message order. Truncated means more were omitted.
type AttachmentList struct {
	Mailbox     string       `json:"mailbox"`
	UID         uint32       `json:"uid"`
	Attachments []Attachment `json:"attachments"`
	Truncated   bool         `json:"truncated"`
}

// Message contains headers and the preferred readable body for one message.
type Message struct {
	UID                 uint32            `json:"uid"`
	Mailbox             string            `json:"mailbox"`
	From                string            `json:"from,omitempty"`
	To                  []string          `json:"to,omitempty"`
	Cc                  []string          `json:"cc,omitempty"`
	Bcc                 []string          `json:"bcc,omitempty"`
	Subject             string            `json:"subject,omitempty"`
	Date                time.Time         `json:"date,omitempty"`
	MessageID           string            `json:"message_id,omitempty"`
	InReplyTo           []string          `json:"in_reply_to,omitempty"`
	Flags               []string          `json:"flags,omitempty"`
	Seen                bool              `json:"seen"`
	Headers             map[string]string `json:"headers,omitempty"`
	HeadersTruncated    bool              `json:"headers_truncated"`
	Body                string            `json:"body"`
	BodyContentType     string            `json:"body_content_type"`
	BodyTruncated       bool              `json:"body_truncated"`
	BodyBytes           int               `json:"body_bytes"`
	BodyLimitBytes      int               `json:"body_limit_bytes"`
	BodyFetchTruncated  bool              `json:"body_fetch_truncated"`
	BodyFetchBytes      int               `json:"body_fetch_bytes"`
	BodyFetchLimitBytes int               `json:"body_fetch_limit_bytes"`
}
