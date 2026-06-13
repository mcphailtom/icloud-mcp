package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/mcphailtom/icloud-mcp/internal/mail"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type mailStatusInput struct{}

type mailStatusOutput struct {
	Account     string `json:"account" jsonschema:"iCloud account email address"`
	Connected   bool   `json:"connected" jsonschema:"whether IMAP connectivity is healthy"`
	Mailbox     string `json:"mailbox" jsonschema:"mailbox used for the status probe"`
	Messages    uint32 `json:"messages" jsonschema:"number of messages in the probe mailbox"`
	Unseen      uint32 `json:"unseen" jsonschema:"number of unseen messages in the probe mailbox"`
	UIDNext     uint32 `json:"uid_next" jsonschema:"next UID advertised by the mailbox"`
	UIDValidity uint32 `json:"uid_validity" jsonschema:"UID validity value advertised by the mailbox"`
}

type mailMailboxesInput struct{}

type mailMailboxesOutput struct {
	Count     int            `json:"count" jsonschema:"number of mailboxes returned"`
	Mailboxes []mail.Mailbox `json:"mailboxes" jsonschema:"mailbox names and optional counts"`
}

type mailCountInput struct {
	Mailbox  string `json:"mailbox,omitempty" jsonschema:"mailbox to count in; defaults to INBOX"`
	From     string `json:"from,omitempty" jsonschema:"sender text to match"`
	Subject  string `json:"subject,omitempty" jsonschema:"subject text to match"`
	Body     string `json:"body,omitempty" jsonschema:"body text to match server-side"`
	Text     string `json:"text,omitempty" jsonschema:"any message text to match server-side"`
	Since    string `json:"since,omitempty" jsonschema:"inclusive start date as YYYY-MM-DD or RFC3339"`
	Before   string `json:"before,omitempty" jsonschema:"exclusive end date as YYYY-MM-DD or RFC3339"`
	Unread   bool   `json:"unread,omitempty" jsonschema:"only count unread messages"`
	LastDays int    `json:"last_days,omitempty" jsonschema:"optional recent window in days; defaults to 30 for body/text counts and is ignored when since is set"`
}

type mailListInput struct {
	Mailbox string `json:"mailbox,omitempty" jsonschema:"mailbox to list; defaults to INBOX"`
	Limit   int    `json:"limit,omitempty" jsonschema:"maximum messages to return; default 25, hard max 100"`
	Offset  int    `json:"offset,omitempty" jsonschema:"number of newest messages to skip"`
}

type mailSearchInput struct {
	Mailbox  string `json:"mailbox,omitempty" jsonschema:"mailbox to search; defaults to INBOX"`
	From     string `json:"from,omitempty" jsonschema:"sender text to match"`
	Subject  string `json:"subject,omitempty" jsonschema:"subject text to match"`
	Body     string `json:"body,omitempty" jsonschema:"body text to match server-side"`
	Text     string `json:"text,omitempty" jsonschema:"any message text to match server-side"`
	Since    string `json:"since,omitempty" jsonschema:"inclusive start date as YYYY-MM-DD or RFC3339"`
	Before   string `json:"before,omitempty" jsonschema:"exclusive end date as YYYY-MM-DD or RFC3339"`
	Unread   bool   `json:"unread,omitempty" jsonschema:"only return unread messages"`
	LastDays int    `json:"last_days,omitempty" jsonschema:"recent window in days; defaults to 30 and is ignored when since is set"`
	Limit    int    `json:"limit,omitempty" jsonschema:"maximum messages to return; default 25, hard max 100"`
	Offset   int    `json:"offset,omitempty" jsonschema:"number of newest matches to skip"`
}

type mailReadInput struct {
	Mailbox string `json:"mailbox,omitempty" jsonschema:"mailbox containing the message; defaults to INBOX"`
	UID     uint32 `json:"uid" jsonschema:"IMAP UID of the single message to read"`
}

func registerMailTools(server *sdk.Server, mailClient MailService) {
	readOnly := &sdk.ToolAnnotations{ReadOnlyHint: true}

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_status",
		Title:       "Mail status",
		Description: "Verify iCloud IMAP connectivity and return basic INBOX metadata.",
		Annotations: readOnly,
	}, mailStatusHandler(mailClient))

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_mailboxes",
		Title:       "Mail mailboxes",
		Description: "List all iCloud Mail mailboxes with counts when available.",
		Annotations: readOnly,
	}, mailMailboxesHandler(mailClient))

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_count",
		Title:       "Mail count",
		Description: "Count messages matching filters without fetching message bodies.",
		Annotations: readOnly,
	}, mailCountHandler(mailClient))

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_list",
		Title:       "Mail list",
		Description: "List compact message envelopes newest first with bounded pagination.",
		Annotations: readOnly,
	}, mailListHandler(mailClient))

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_search",
		Title:       "Mail search",
		Description: "Search messages with bounded defaults and return compact envelopes only.",
		Annotations: readOnly,
	}, mailSearchHandler(mailClient))

	sdk.AddTool(server, &sdk.Tool{
		Name:        "mail_read",
		Title:       "Mail read",
		Description: "Read headers and the preferred text body for one message UID.",
		Annotations: readOnly,
	}, mailReadHandler(mailClient))
}

func mailStatusHandler(mailClient MailService) sdk.ToolHandlerFor[mailStatusInput, mailStatusOutput] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, _ mailStatusInput) (*sdk.CallToolResult, mailStatusOutput, error) {
		status, err := mailClient.Status(ctx)
		if err != nil {
			return nil, mailStatusOutput{}, err
		}

		return nil, mailStatusOutput{
			Account:     status.Account,
			Connected:   status.Connected,
			Mailbox:     status.Mailbox,
			Messages:    status.Messages,
			Unseen:      status.Unseen,
			UIDNext:     uint32(status.UIDNext),
			UIDValidity: status.UIDValidity,
		}, nil
	}
}

func mailMailboxesHandler(mailClient MailService) sdk.ToolHandlerFor[mailMailboxesInput, mailMailboxesOutput] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, _ mailMailboxesInput) (*sdk.CallToolResult, mailMailboxesOutput, error) {
		mailboxes, err := mailClient.ListMailboxes(ctx)
		if err != nil {
			return nil, mailMailboxesOutput{}, err
		}
		return nil, mailMailboxesOutput{Count: len(mailboxes), Mailboxes: mailboxes}, nil
	}
}

func mailCountHandler(mailClient MailService) sdk.ToolHandlerFor[mailCountInput, mail.CountResult] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, input mailCountInput) (*sdk.CallToolResult, mail.CountResult, error) {
		mailbox, err := normalizeMailbox(input.Mailbox)
		if err != nil {
			return nil, mail.CountResult{}, err
		}
		criteria, err := criteriaFromCountInput(input)
		if err != nil {
			return nil, mail.CountResult{}, err
		}

		count, err := mailClient.CountMessages(ctx, mailbox, criteria)
		if err != nil {
			return nil, mail.CountResult{}, err
		}
		return nil, *count, nil
	}
}

func mailListHandler(mailClient MailService) sdk.ToolHandlerFor[mailListInput, mail.MessageList] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, input mailListInput) (*sdk.CallToolResult, mail.MessageList, error) {
		mailbox, err := normalizeMailbox(input.Mailbox)
		if err != nil {
			return nil, mail.MessageList{}, err
		}
		limit, offset, err := normalizePage(input.Limit, input.Offset, mail.DefaultListLimit, mail.MaxListLimit)
		if err != nil {
			return nil, mail.MessageList{}, err
		}

		messages, err := mailClient.ListMessages(ctx, mailbox, limit, offset)
		if err != nil {
			return nil, mail.MessageList{}, err
		}
		return nil, *messages, nil
	}
}

func mailSearchHandler(mailClient MailService) sdk.ToolHandlerFor[mailSearchInput, mail.SearchResult] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, input mailSearchInput) (*sdk.CallToolResult, mail.SearchResult, error) {
		mailbox, err := normalizeMailbox(input.Mailbox)
		if err != nil {
			return nil, mail.SearchResult{}, err
		}
		limit, offset, err := normalizePage(input.Limit, input.Offset, mail.DefaultSearchLimit, mail.MaxSearchLimit)
		if err != nil {
			return nil, mail.SearchResult{}, err
		}
		criteria, err := criteriaFromSearchInput(input)
		if err != nil {
			return nil, mail.SearchResult{}, err
		}

		messages, err := mailClient.SearchMessages(ctx, mailbox, criteria, limit, offset)
		if err != nil {
			return nil, mail.SearchResult{}, err
		}
		return nil, *messages, nil
	}
}

func mailReadHandler(mailClient MailService) sdk.ToolHandlerFor[mailReadInput, mail.Message] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, input mailReadInput) (*sdk.CallToolResult, mail.Message, error) {
		mailbox, err := normalizeMailbox(input.Mailbox)
		if err != nil {
			return nil, mail.Message{}, err
		}
		if input.UID == 0 {
			return nil, mail.Message{}, fmt.Errorf("uid is required")
		}

		message, err := mailClient.ReadMessage(ctx, mailbox, input.UID)
		if err != nil {
			return nil, mail.Message{}, err
		}
		return nil, *message, nil
	}
}

func criteriaFromCountInput(input mailCountInput) (mail.SearchCriteria, error) {
	defaultRecent := strings.TrimSpace(input.Body) != "" || strings.TrimSpace(input.Text) != ""
	return buildCriteria(input.From, input.Subject, input.Body, input.Text, input.Since, input.Before, input.Unread, input.LastDays, defaultRecent)
}

func criteriaFromSearchInput(input mailSearchInput) (mail.SearchCriteria, error) {
	return buildCriteria(input.From, input.Subject, input.Body, input.Text, input.Since, input.Before, input.Unread, input.LastDays, true)
}

func buildCriteria(from, subject, body, text, sinceValue, beforeValue string, unread bool, lastDays int, defaultRecent bool) (mail.SearchCriteria, error) {
	if lastDays < 0 {
		return mail.SearchCriteria{}, fmt.Errorf("last_days must be >= 0")
	}

	criteria := mail.SearchCriteria{
		From:       strings.TrimSpace(from),
		Subject:    strings.TrimSpace(subject),
		Body:       strings.TrimSpace(body),
		Text:       strings.TrimSpace(text),
		UnreadOnly: unread,
	}

	since, err := parseDateInput("since", sinceValue)
	if err != nil {
		return mail.SearchCriteria{}, err
	}
	before, err := parseDateInput("before", beforeValue)
	if err != nil {
		return mail.SearchCriteria{}, err
	}
	if since == nil && lastDays > 0 {
		t := time.Now().AddDate(0, 0, -lastDays)
		since = &t
	}
	if since == nil && defaultRecent {
		t := time.Now().AddDate(0, 0, -mail.DefaultSearchLastDays)
		since = &t
	}
	if since != nil && before != nil && !since.Before(*before) {
		return mail.SearchCriteria{}, fmt.Errorf("since must be before before")
	}

	criteria.Since = since
	criteria.Before = before
	return criteria, nil
}

func parseDateInput(name, value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("%s must be YYYY-MM-DD or RFC3339", name)
}

func normalizeMailbox(value string) (string, error) {
	mailbox := strings.TrimSpace(value)
	if mailbox == "" {
		return mail.DefaultMailbox, nil
	}
	for _, r := range mailbox {
		if r == 0 || unicode.IsControl(r) {
			return "", fmt.Errorf("mailbox contains invalid characters")
		}
	}
	return mailbox, nil
}

func normalizePage(limit, offset, defaultLimit, maxLimit int) (int, int, error) {
	if limit < 0 {
		return 0, 0, fmt.Errorf("limit must be >= 0")
	}
	if offset < 0 {
		return 0, 0, fmt.Errorf("offset must be >= 0")
	}
	if limit == 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return limit, offset, nil
}
