package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mcphailtom/icloud-mcp/internal/mail"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockMailService struct {
	err error

	status    *mail.Status
	mailboxes []mail.Mailbox
	message   *mail.Message

	lastMailbox  string
	lastLimit    int
	lastOffset   int
	lastCriteria mail.SearchCriteria
	lastUID      uint32
}

func (m *mockMailService) Status(context.Context) (*mail.Status, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.status != nil {
		return m.status, nil
	}
	return &mail.Status{Account: "mock@example.com", Connected: true, Mailbox: mail.DefaultMailbox}, nil
}

func (m *mockMailService) ListMailboxes(context.Context) ([]mail.Mailbox, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.mailboxes, nil
}

func (m *mockMailService) CountMessages(_ context.Context, mailbox string, criteria mail.SearchCriteria) (*mail.CountResult, error) {
	m.lastMailbox = mailbox
	m.lastCriteria = criteria
	if m.err != nil {
		return nil, m.err
	}
	return &mail.CountResult{Mailbox: mailbox, Count: 42}, nil
}

func (m *mockMailService) ListMessages(_ context.Context, mailbox string, limit, offset int) (*mail.MessageList, error) {
	m.lastMailbox = mailbox
	m.lastLimit = limit
	m.lastOffset = offset
	if m.err != nil {
		return nil, m.err
	}
	return &mail.MessageList{Mailbox: mailbox, Limit: limit, Offset: offset, Total: 1, Messages: []mail.Envelope{{UID: 7, Subject: "hello"}}}, nil
}

func (m *mockMailService) SearchMessages(_ context.Context, mailbox string, criteria mail.SearchCriteria, limit, offset int) (*mail.SearchResult, error) {
	m.lastMailbox = mailbox
	m.lastCriteria = criteria
	m.lastLimit = limit
	m.lastOffset = offset
	if m.err != nil {
		return nil, m.err
	}
	return &mail.SearchResult{Mailbox: mailbox, Limit: limit, Offset: offset, Total: 1, Messages: []mail.Envelope{{UID: 9, Subject: "match"}}}, nil
}

func (m *mockMailService) ReadMessage(_ context.Context, mailbox string, uid uint32) (*mail.Message, error) {
	m.lastMailbox = mailbox
	m.lastUID = uid
	if m.err != nil {
		return nil, m.err
	}
	if m.message != nil {
		return m.message, nil
	}
	return &mail.Message{UID: uid, Mailbox: mailbox, Subject: "read", Body: "body", BodyContentType: "text/plain"}, nil
}

func (m *mockMailService) ListAttachments(_ context.Context, mailbox string, uid uint32) (*mail.AttachmentList, error) {
	m.lastMailbox = mailbox
	m.lastUID = uid
	if m.err != nil {
		return nil, m.err
	}
	return &mail.AttachmentList{Mailbox: mailbox, UID: uid, Attachments: []mail.Attachment{
		{Filename: "report.pdf", MediaType: "application/pdf", EncodedSizeBytes: 12},
		{MediaType: "multipart/mixed"},
	}}, nil
}

func TestNewRegistersMailTools(t *testing.T) {
	ctx := t.Context()
	ct, st := sdk.NewInMemoryTransports()
	server, err := New(&mockMailService{}).Connect(ctx, st, nil)
	require.NoError(t, err)
	defer server.Close()
	client, err := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	defer client.Close()

	listed, err := client.ListTools(ctx, nil)
	require.NoError(t, err)
	tools := make(map[string]*sdk.Tool)
	for _, tool := range listed.Tools {
		require.NotNil(t, tool.Annotations, tool.Name)
		assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		tools[tool.Name] = tool
	}
	for _, name := range []string{"mail_status", "mail_mailboxes", "mail_count", "mail_list", "mail_search", "mail_read", "mail_attachments"} {
		require.Contains(t, tools, name)
	}
	assert.Equal(t, tools["mail_read"].InputSchema, tools["mail_attachments"].InputSchema)

	result, err := client.CallTool(ctx, &sdk.CallToolParams{Name: "mail_attachments", Arguments: map[string]any{"uid": 7}})
	require.NoError(t, err)
	require.False(t, result.IsError, "%v", result.Content)
	data, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"mailbox":"INBOX", "uid":7, "truncated":false,
		"attachments":[
			{"filename":"report.pdf", "filename_truncated":false, "media_type":"application/pdf", "media_type_truncated":false, "encoded_size_bytes":12},
			{"filename_truncated":false, "media_type":"multipart/mixed", "media_type_truncated":false}
		]
	}`, string(data))
}

func TestMailStatusHandler(t *testing.T) {
	handler := mailStatusHandler(&mockMailService{status: &mail.Status{
		Account:     "person@icloud.com",
		Connected:   true,
		Mailbox:     "INBOX",
		Messages:    10,
		Unseen:      2,
		UIDNext:     99,
		UIDValidity: 12,
	}})

	_, output, err := handler(context.Background(), nil, mailStatusInput{})
	require.NoError(t, err)
	assert.Equal(t, "person@icloud.com", output.Account)
	assert.True(t, output.Connected)
	assert.Equal(t, uint32(99), output.UIDNext)
}

func TestMailStatusHandlerReturnsBackendError(t *testing.T) {
	wantErr := errors.New("connection failed")
	handler := mailStatusHandler(&mockMailService{err: wantErr})

	_, _, err := handler(context.Background(), nil, mailStatusInput{})
	require.ErrorIs(t, err, wantErr)
}

func TestMailMailboxesHandler(t *testing.T) {
	messages := uint32(3)
	handler := mailMailboxesHandler(&mockMailService{mailboxes: []mail.Mailbox{{Name: "INBOX", Messages: &messages}, {Name: "Sent"}}})

	_, output, err := handler(context.Background(), nil, mailMailboxesInput{})
	require.NoError(t, err)
	assert.Equal(t, 2, output.Count)
	assert.Equal(t, "INBOX", output.Mailboxes[0].Name)
	assert.Equal(t, uint32(3), *output.Mailboxes[0].Messages)
}

func TestMailListHandlerDefaultsAndCapsLimit(t *testing.T) {
	mock := &mockMailService{}
	handler := mailListHandler(mock)

	_, output, err := handler(context.Background(), nil, mailListInput{Limit: 999})
	require.NoError(t, err)
	assert.Equal(t, mail.DefaultMailbox, mock.lastMailbox)
	assert.Equal(t, mail.MaxListLimit, mock.lastLimit)
	assert.Equal(t, 0, mock.lastOffset)
	assert.Equal(t, mail.MaxListLimit, output.Limit)
}

func TestMailListHandlerRejectsInvalidPagination(t *testing.T) {
	handler := mailListHandler(&mockMailService{})

	_, _, err := handler(context.Background(), nil, mailListInput{Offset: -1})
	require.EqualError(t, err, "offset must be >= 0")

	_, _, err = handler(context.Background(), nil, mailListInput{Limit: -1})
	require.EqualError(t, err, "limit must be >= 0")
}

func TestMailCountHandlerPassesFilters(t *testing.T) {
	mock := &mockMailService{}
	handler := mailCountHandler(mock)

	_, output, err := handler(context.Background(), nil, mailCountInput{
		Mailbox: "Archive",
		mailFilterInput: mailFilterInput{
			From:     "apple",
			Subject:  "receipt",
			Body:     "total",
			Text:     "order",
			Since:    "2026-01-02",
			Before:   "2026-02-03",
			Unread:   true,
			LastDays: 7,
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "Archive", mock.lastMailbox)
	assert.Equal(t, 42, output.Count)
	assert.Equal(t, "apple", mock.lastCriteria.From)
	assert.Equal(t, "receipt", mock.lastCriteria.Subject)
	assert.Equal(t, "total", mock.lastCriteria.Body)
	assert.Equal(t, "order", mock.lastCriteria.Text)
	assert.True(t, mock.lastCriteria.UnreadOnly)
	require.NotNil(t, mock.lastCriteria.Since)
	require.NotNil(t, mock.lastCriteria.Before)
	assert.Equal(t, "2026-01-02", mock.lastCriteria.Since.Format("2006-01-02"))
	assert.Equal(t, "2026-02-03", mock.lastCriteria.Before.Format("2006-01-02"))
}

func TestMailCountHandlerDoesNotDefaultRecentWindowWithoutBodyText(t *testing.T) {
	mock := &mockMailService{}
	handler := mailCountHandler(mock)

	_, _, err := handler(context.Background(), nil, mailCountInput{})
	require.NoError(t, err)
	assert.Nil(t, mock.lastCriteria.Since)
}

func TestMailCountHandlerDefaultsRecentWindowForBodyText(t *testing.T) {
	mock := &mockMailService{}
	handler := mailCountHandler(mock)
	beforeCall := time.Now().AddDate(0, 0, -mail.DefaultSearchLastDays).Add(-time.Minute)

	_, _, err := handler(context.Background(), nil, mailCountInput{mailFilterInput: mailFilterInput{Body: "invoice"}})
	require.NoError(t, err)
	afterCall := time.Now().AddDate(0, 0, -mail.DefaultSearchLastDays).Add(time.Minute)

	require.NotNil(t, mock.lastCriteria.Since)
	assert.True(t, mock.lastCriteria.Since.After(beforeCall), "since should use default recent window")
	assert.True(t, mock.lastCriteria.Since.Before(afterCall), "since should use default recent window")
}

func TestMailSearchHandlerDefaultsRecentWindowAndPagination(t *testing.T) {
	mock := &mockMailService{}
	handler := mailSearchHandler(mock)
	beforeCall := time.Now().AddDate(0, 0, -mail.DefaultSearchLastDays).Add(-time.Minute)

	_, output, err := handler(context.Background(), nil, mailSearchInput{Limit: 999, Offset: 2})
	require.NoError(t, err)
	afterCall := time.Now().AddDate(0, 0, -mail.DefaultSearchLastDays).Add(time.Minute)

	assert.Equal(t, mail.DefaultMailbox, mock.lastMailbox)
	assert.Equal(t, mail.MaxSearchLimit, mock.lastLimit)
	assert.Equal(t, 2, mock.lastOffset)
	assert.Equal(t, mail.MaxSearchLimit, output.Limit)
	require.NotNil(t, mock.lastCriteria.Since)
	assert.True(t, mock.lastCriteria.Since.After(beforeCall), "since should use default recent window")
	assert.True(t, mock.lastCriteria.Since.Before(afterCall), "since should use default recent window")
}

func TestMailSearchHandlerRejectsInvalidDates(t *testing.T) {
	handler := mailSearchHandler(&mockMailService{})

	_, _, err := handler(context.Background(), nil, mailSearchInput{mailFilterInput: mailFilterInput{Since: "not-a-date"}})
	require.EqualError(t, err, "since must be YYYY-MM-DD or RFC3339")

	_, _, err = handler(context.Background(), nil, mailSearchInput{mailFilterInput: mailFilterInput{Since: "2026-02-01", Before: "2026-01-01"}})
	require.EqualError(t, err, "since must be before before")
}

func TestMailReadHandlerValidatesUIDAndDefaultsMailbox(t *testing.T) {
	mock := &mockMailService{}
	handler := mailReadHandler(mock)

	_, _, err := handler(context.Background(), nil, mailReadInput{})
	require.EqualError(t, err, "uid is required")

	_, output, err := handler(context.Background(), nil, mailReadInput{UID: 123})
	require.NoError(t, err)
	assert.Equal(t, mail.DefaultMailbox, mock.lastMailbox)
	assert.Equal(t, uint32(123), mock.lastUID)
	assert.Equal(t, "body", output.Body)
}

func TestMailAttachmentsHandler(t *testing.T) {
	backendErr := errors.New("fetch failed")
	mock := &mockMailService{err: backendErr}
	handler := mailAttachmentsHandler(mock)

	_, _, err := handler(t.Context(), nil, mailReadInput{})
	require.EqualError(t, err, "uid is required")
	_, _, err = handler(t.Context(), nil, mailReadInput{Mailbox: "bad\nmailbox", UID: 7})
	require.EqualError(t, err, "mailbox contains invalid characters")
	assert.Empty(t, mock.lastMailbox)
	assert.Zero(t, mock.lastUID)

	_, _, err = handler(t.Context(), nil, mailReadInput{Mailbox: "  Archive  ", UID: 8})
	require.ErrorIs(t, err, backendErr)
	assert.Equal(t, "Archive", mock.lastMailbox)
	assert.Equal(t, uint32(8), mock.lastUID)
}

func TestHandlersRejectInvalidMailbox(t *testing.T) {
	handler := mailListHandler(&mockMailService{})

	_, _, err := handler(context.Background(), nil, mailListInput{Mailbox: "bad\nmailbox"})
	require.EqualError(t, err, "mailbox contains invalid characters")
}
