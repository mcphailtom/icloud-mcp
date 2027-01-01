package mail

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	fixtureEmail    = "reader@example.com"
	fixturePassword = "fixture-only"
)

const htmlWithAttachment = `Content-Type: multipart/mixed; boundary=outer

--outer
Content-Type: multipart/alternative; boundary=inner
Content-Disposition: attachment

--inner
Content-Type: text/plain; charset=utf-8

attached text
--inner--
--outer
Content-Type: text/html; charset=utf-8

<p>second body</p>
--outer--
`

type imapFixture struct {
	client   *Client
	backend  *imapmemserver.Server
	sessions atomic.Int32
	conn     atomic.Pointer[imapserver.Conn]

	fetchMu sync.Mutex
	fetches []fixtureFetch
}

type fixtureFetch struct {
	set     imap.NumSet
	options imap.FetchOptions
}

type fixtureSession struct {
	imapserver.SessionIMAP4rev2
	fixture *imapFixture
}

func (s *fixtureSession) Fetch(w *imapserver.FetchWriter, set imap.NumSet, options *imap.FetchOptions) error {
	f := s.fixture
	f.fetchMu.Lock()
	f.fetches = append(f.fetches, fixtureFetch{set, *options})
	f.fetchMu.Unlock()
	return s.SessionIMAP4rev2.Fetch(w, set, options)
}

func newIMAPFixture(t *testing.T) *imapFixture {
	t.Helper()
	f := &imapFixture{backend: imapmemserver.New()}
	server := imapserver.New(&imapserver.Options{
		NewSession: func(conn *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			f.sessions.Add(1)
			f.conn.Store(conn)
			session := f.backend.NewSession().(imapserver.SessionIMAP4rev2)
			return &fixtureSession{session, f}, nil, nil
		},
		InsecureAuth: true,
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
	})
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		assert.NoError(t, listener.Close())
		assert.NoError(t, <-served)
		assert.NoError(t, server.Close())
	})

	f.client = newClient(fixtureEmail, fixturePassword, func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", listener.Addr().String())
	})
	t.Cleanup(func() { assert.NoError(t, f.client.Close()) })
	return f
}

func (f *imapFixture) addUser(t *testing.T) *imapmemserver.User {
	t.Helper()
	user := imapmemserver.NewUser(fixtureEmail, fixturePassword)
	require.NoError(t, user.Create("INBOX", nil))
	require.NoError(t, user.Create("Archive", nil))
	sent := time.Date(2026, 8, 3, 10, 0, 0, 0, time.UTC)
	for _, msg := range []struct {
		subject, content string
		flags            []imap.Flag
	}{
		{subject: "First", content: "Content-Type: text/plain; charset=utf-8\n\nfirst body"},
		{subject: "Second", content: htmlWithAttachment, flags: []imap.Flag{imap.FlagSeen}},
	} {
		raw := fmt.Sprintf("From: sender@example.com\nTo: %s\nSubject: %s\n"+
			"Date: %s\nMessage-ID: <%s@example.com>\nMIME-Version: 1.0\n%s",
			fixtureEmail, msg.subject, sent.Format(time.RFC1123Z), msg.subject, msg.content)
		literal := strings.NewReader(strings.ReplaceAll(raw, "\n", "\r\n"))
		_, err := user.Append("INBOX", literal, &imap.AppendOptions{Time: sent, Flags: msg.flags})
		require.NoError(t, err)
		sent = sent.Add(time.Minute)
	}
	f.backend.AddUser(user)
	return user
}

func (f *imapFixture) assertReadOnly(t *testing.T) {
	t.Helper()
	selected := f.client.client.Mailbox()
	require.NotNil(t, selected)
	assert.True(t, selected.ReadOnly)
}

func TestClientReadOnlyWorkflow(t *testing.T) {
	f := newIMAPFixture(t)
	f.addUser(t)
	ctx, client := t.Context(), f.client
	require.Nil(t, client.client)
	assert.Zero(t, f.sessions.Load())

	before, err := client.Status(ctx)
	require.NoError(t, err)
	assert.True(t, before.Connected)
	assert.Equal(t, uint32(2), before.Messages)
	assert.Equal(t, uint32(1), before.Unseen)

	mailboxes, err := client.ListMailboxes(ctx)
	require.NoError(t, err)
	counts := make(map[string]uint32)
	for _, box := range mailboxes {
		require.NotNil(t, box.Messages)
		counts[box.Name] = *box.Messages
	}
	assert.Equal(t, map[string]uint32{"Archive": 0, "INBOX": 2}, counts)

	page, err := client.ListMessages(ctx, "INBOX", 1, 0)
	require.NoError(t, err)
	require.Len(t, page.Messages, 1)
	assert.Equal(t, "Second", page.Messages[0].Subject)
	assert.True(t, page.Messages[0].Seen)
	f.assertReadOnly(t)

	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	criteria := SearchCriteria{Subject: "First", Since: &since}
	count, err := client.CountMessages(ctx, "INBOX", criteria)
	require.NoError(t, err)
	assert.Equal(t, 1, count.Count)
	f.assertReadOnly(t)

	found, err := client.SearchMessages(ctx, "INBOX", criteria, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, count.Count, found.Total)
	require.Len(t, found.Messages, 1)
	assert.Equal(t, "First", found.Messages[0].Subject)
	assert.Equal(t, uint32(1), found.Messages[0].UID)
	assert.False(t, found.Messages[0].Seen)
	f.assertReadOnly(t)

	for _, tt := range []struct {
		envelope          Envelope
		contentType, body string
	}{
		{found.Messages[0], "text/plain", "first body"},
		{page.Messages[0], "text/html", "second body"},
	} {
		message, err := client.ReadMessage(ctx, "INBOX", tt.envelope.UID)
		require.NoError(t, err, "read %s", tt.envelope.Subject)
		assert.Equal(t, tt.envelope.Subject, message.Headers["Subject"])
		assert.Equal(t, tt.contentType, message.BodyContentType)
		assert.Equal(t, tt.body, message.Body)
		assert.Equal(t, tt.envelope.Seen, message.Seen)
		f.assertReadOnly(t)
	}

	after, err := client.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, before.Unseen, after.Unseen)
	assert.Equal(t, int32(1), f.sessions.Load())
}

func TestClientListAttachments(t *testing.T) {
	f := newIMAPFixture(t)
	user := f.addUser(t)
	ctx, client := t.Context(), f.client
	file := strings.NewReader("Content-Type: application/pdf; name=old.pdf\r\n" +
		"Content-Disposition: attachment; filename=report.pdf\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\nYWJjZA==")
	added, err := user.Append("INBOX", file, &imap.AppendOptions{})
	require.NoError(t, err)

	_, err = client.ListAttachments(ctx, "", 0)
	require.EqualError(t, err, "uid is required")
	_, err = client.ListAttachments(ctx, "bad\nmailbox", 1)
	require.EqualError(t, err, "mailbox contains invalid characters")
	assert.Zero(t, f.sessions.Load())

	before, err := client.Status(ctx)
	require.NoError(t, err)
	require.Equal(t, uint32(2), before.Unseen)
	for _, tt := range []struct {
		uid  uint32
		want []Attachment
	}{
		{1, []Attachment{}},
		{2, []Attachment{{MediaType: "multipart/alternative"}}},
		{uint32(added.UID), []Attachment{{Filename: "report.pdf", MediaType: "application/pdf", EncodedSizeBytes: 8}}},
	} {
		got, err := client.ListAttachments(ctx, "", tt.uid)
		require.NoError(t, err)
		assert.Equal(t, &AttachmentList{Mailbox: "INBOX", UID: tt.uid, Attachments: tt.want}, got)
		f.assertReadOnly(t)
	}

	missing, err := client.ListAttachments(ctx, " Archive ", 1)
	require.EqualError(t, err, "message uid 1 not found")
	assert.Nil(t, missing)
	f.assertReadOnly(t)
	after, err := client.Status(ctx)
	require.NoError(t, err)
	assert.Equal(t, before.Unseen, after.Unseen)
	assert.Equal(t, int32(1), f.sessions.Load())

	f.fetchMu.Lock()
	defer f.fetchMu.Unlock()
	wantUIDs := []imap.UID{1, 2, added.UID, 1}
	require.Len(t, f.fetches, len(wantUIDs))
	for i, uid := range wantUIDs {
		assert.Equal(t, imap.UIDSetNum(uid), f.fetches[i].set)
		assert.Equal(t, imap.FetchOptions{UID: true, BodyStructure: &imap.FetchItemBodyStructure{Extended: true}}, f.fetches[i].options)
	}
}

func TestClientRetriesAfterLoginFailure(t *testing.T) {
	f := newIMAPFixture(t)
	status, err := f.client.Status(t.Context())
	var loginErr *imap.Error
	require.ErrorAs(t, err, &loginErr)
	assert.Equal(t, imap.ResponseCodeAuthenticationFailed, loginErr.Code)
	assert.Nil(t, status)
	assert.Nil(t, f.client.client)

	f.addUser(t)
	status, err = f.client.Status(t.Context())
	require.NoError(t, err)
	assert.True(t, status.Connected)
	assert.Equal(t, int32(2), f.sessions.Load())
}

func TestClientReconnectsAfterInFlightCancellation(t *testing.T) {
	f := newIMAPFixture(t)
	f.addUser(t)
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	request, cancel := context.WithCancel(ctx)
	defer cancel()

	finished := make(chan struct{})
	err := f.client.withClient(request, func(conn *imapclient.Client) error {
		defer close(finished)
		// IDLE returns only after the server acknowledges a command that stays in flight.
		idle, err := conn.Idle()
		if err != nil {
			return err
		}
		defer idle.Close()
		cancel()
		return idle.Wait()
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, f.client.client)

	status, err := f.client.Status(ctx)
	require.NoError(t, err)
	assert.True(t, status.Connected)
	assert.Equal(t, int32(2), f.sessions.Load())
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("cancelled command did not finish")
	}
}

func TestClientReconnectsAfterClosedSession(t *testing.T) {
	f := newIMAPFixture(t)
	f.addUser(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := f.client.Status(ctx)
	require.NoError(t, err)
	closed := f.client.client.Closed()
	require.NoError(t, f.conn.Load().NetConn().Close())
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal("client did not observe the server disconnect")
	}

	status, err := f.client.Status(ctx)
	require.NoError(t, err)
	assert.True(t, status.Connected)
	assert.Equal(t, int32(2), f.sessions.Load())
}
