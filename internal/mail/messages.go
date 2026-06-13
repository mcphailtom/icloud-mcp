package mail

import (
	"context"
	"fmt"
	stdmail "net/mail"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// ListMessages returns a bounded page of envelopes newest first.
func (c *Client) ListMessages(ctx context.Context, mailbox string, limit, offset int) (*MessageList, error) {
	if mailbox == "" {
		mailbox = DefaultMailbox
	}
	limit = normalizeLimit(limit, DefaultListLimit, MaxListLimit)
	offset = normalizeOffset(offset)

	result := &MessageList{Mailbox: mailbox, Limit: limit, Offset: offset}
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		selected, err := client.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait()
		if err != nil {
			return fmt.Errorf("imap select %q: %w", mailbox, err)
		}

		result.Total = selected.NumMessages
		if selected.NumMessages == 0 || uint32(offset) >= selected.NumMessages {
			result.Messages = []Envelope{}
			return nil
		}

		end := selected.NumMessages - uint32(offset)
		start := uint32(1)
		if end > uint32(limit) {
			start = end - uint32(limit) + 1
		}

		seqSet := imap.SeqSet{}
		seqSet.AddRange(start, end)
		messages, err := fetchEnvelopes(client, seqSet)
		if err != nil {
			return err
		}

		reverseEnvelopes(messages)
		result.Messages = messages
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func fetchEnvelopes(client *imapclient.Client, numSet imap.NumSet) ([]Envelope, error) {
	buffers, err := client.Fetch(numSet, &imap.FetchOptions{
		UID:          true,
		Envelope:     true,
		Flags:        true,
		InternalDate: true,
		RFC822Size:   true,
	}).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap fetch envelopes: %w", err)
	}

	envelopes := make([]Envelope, 0, len(buffers))
	for _, buffer := range buffers {
		envelopes = append(envelopes, envelopeFromBuffer(buffer))
	}
	return envelopes, nil
}

func envelopeFromBuffer(buffer *imapclient.FetchMessageBuffer) Envelope {
	envelope := Envelope{
		UID:   uint32(buffer.UID),
		Flags: flagsToStrings(buffer.Flags),
		Seen:  hasFlag(buffer.Flags, imap.FlagSeen),
		Size:  buffer.RFC822Size,
	}
	if buffer.Envelope == nil {
		return envelope
	}

	envelope.Subject = buffer.Envelope.Subject
	envelope.From = firstAddress(buffer.Envelope.From)
	envelope.To = formatAddresses(buffer.Envelope.To)
	envelope.Date = buffer.Envelope.Date
	if envelope.Date.IsZero() {
		envelope.Date = buffer.InternalDate
	}
	return envelope
}

func normalizeLimit(limit, defaultLimit, maxLimit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

func normalizeOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}

func reverseEnvelopes(messages []Envelope) {
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
}

func formatAddresses(addresses []imap.Address) []string {
	out := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if formatted := formatAddress(address); formatted != "" {
			out = append(out, formatted)
		}
	}
	return out
}

func firstAddress(addresses []imap.Address) string {
	if len(addresses) == 0 {
		return ""
	}
	return formatAddress(addresses[0])
}

func formatAddress(address imap.Address) string {
	email := address.Addr()
	if email == "" {
		return ""
	}
	return (&stdmail.Address{Name: address.Name, Address: email}).String()
}

func flagsToStrings(flags []imap.Flag) []string {
	if len(flags) == 0 {
		return nil
	}

	out := make([]string, 0, len(flags))
	for _, flag := range flags {
		out = append(out, string(flag))
	}
	return out
}

func hasFlag(flags []imap.Flag, want imap.Flag) bool {
	for _, flag := range flags {
		if flag == want {
			return true
		}
	}
	return false
}
