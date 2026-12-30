package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime/quotedprintable"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

var readableHeaderFields = []string{
	"From",
	"To",
	"Cc",
	"Bcc",
	"Reply-To",
	"Subject",
	"Date",
	"Message-ID",
	"In-Reply-To",
	"References",
	"List-Unsubscribe",
	"List-Unsubscribe-Post",
	"Content-Type",
}

type readablePart struct {
	part        []int
	contentType string
	encoding    string
	charset     string
	size        uint32
	root        bool
}

// ReadMessage fetches headers and one preferred text body for a single UID.
func (c *Client) ReadMessage(ctx context.Context, mailbox string, uid uint32) (*Message, error) {
	if mailbox == "" {
		mailbox = DefaultMailbox
	}
	if uid == 0 {
		return nil, fmt.Errorf("uid is required")
	}

	var message *Message
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := selectReadOnly(client, mailbox); err != nil {
			return err
		}

		uidSet := imap.UIDSetNum(imap.UID(uid))
		structureMessages, err := client.Fetch(uidSet, &imap.FetchOptions{
			UID:           true,
			Envelope:      true,
			Flags:         true,
			InternalDate:  true,
			BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
		}).Collect()
		if err != nil {
			return fmt.Errorf("imap fetch body structure: %w", err)
		}
		if len(structureMessages) == 0 {
			return fmt.Errorf("message uid %d not found", uid)
		}

		part, ok := preferredReadablePart(structureMessages[0].BodyStructure)
		if !ok {
			return fmt.Errorf("message uid %d has no readable text part", uid)
		}

		headerSection := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: readableHeaderFields, Peek: true}
		bodySection := bodySectionForPart(part)
		bodyMessages, err := client.Fetch(uidSet, &imap.FetchOptions{
			UID:          true,
			Envelope:     true,
			Flags:        true,
			InternalDate: true,
			RFC822Size:   true,
			BodySection:  []*imap.FetchItemBodySection{headerSection, bodySection},
		}).Collect()
		if err != nil {
			return fmt.Errorf("imap fetch message body: %w", err)
		}
		if len(bodyMessages) == 0 {
			return fmt.Errorf("message uid %d not found", uid)
		}

		buffer := bodyMessages[0]
		bodyBytes := buffer.FindBodySection(bodySection)
		bodyFetchTruncated := isBodyFetchTruncated(part, bodyBytes)
		body, err := decodeBodyPart(bodyBytes, part.encoding, part.charset, bodyFetchTruncated)
		if err != nil {
			return err
		}
		if part.contentType == "text/html" {
			body = stripHTML(body)
		}
		body, bodySize, truncated := truncateBody(body)

		headers, headersTruncated := parseHeaders(buffer.FindBodySection(headerSection))
		parsed := messageFromBuffer(mailbox, buffer)
		parsed.UID = uid
		parsed.Headers = headers
		parsed.HeadersTruncated = headersTruncated
		parsed.Body = body
		parsed.BodyContentType = part.contentType
		parsed.BodyTruncated = truncated
		parsed.BodyBytes = bodySize
		parsed.BodyLimitBytes = MaxReadBodyBytes
		parsed.BodyFetchTruncated = bodyFetchTruncated
		parsed.BodyFetchBytes = len(bodyBytes)
		parsed.BodyFetchLimitBytes = int(bodyFetchLimit(part))
		message = &parsed
		return nil
	})
	if err != nil {
		return nil, err
	}
	return message, nil
}

func preferredReadablePart(structure imap.BodyStructure) (readablePart, bool) {
	if structure == nil {
		return readablePart{}, false
	}
	if single, ok := structure.(*imap.BodyStructureSinglePart); ok {
		if part, ok := readablePartFromSingle(nil, single); ok {
			part.root = true
			return part, true
		}
	}

	var plain *readablePart
	var htmlPart *readablePart
	structure.Walk(func(path []int, part imap.BodyStructure) bool {
		single, ok := part.(*imap.BodyStructureSinglePart)
		if !ok {
			return !isAttachment(part)
		}

		candidate, ok := readablePartFromSingle(path, single)
		if !ok {
			return true
		}
		switch candidate.contentType {
		case "text/plain":
			if plain == nil {
				plain = &candidate
			}
		case "text/html":
			if htmlPart == nil {
				htmlPart = &candidate
			}
		}
		return true
	})

	if plain != nil {
		return *plain, true
	}
	if htmlPart != nil {
		return *htmlPart, true
	}
	return readablePart{}, false
}

func readablePartFromSingle(path []int, part *imap.BodyStructureSinglePart) (readablePart, bool) {
	if isAttachment(part) {
		return readablePart{}, false
	}

	contentType := part.MediaType()
	if contentType != "text/plain" && contentType != "text/html" {
		return readablePart{}, false
	}

	return readablePart{
		part:        append([]int(nil), path...),
		contentType: contentType,
		encoding:    part.Encoding,
		charset:     part.Params["charset"],
		size:        part.Size,
	}, true
}

func isAttachment(part imap.BodyStructure) bool {
	disposition := part.Disposition()
	return disposition != nil && strings.EqualFold(disposition.Value, "attachment")
}

func bodySectionForPart(part readablePart) *imap.FetchItemBodySection {
	partial := &imap.SectionPartial{Offset: 0, Size: bodyFetchLimit(part)}
	if part.root {
		return &imap.FetchItemBodySection{Specifier: imap.PartSpecifierText, Partial: partial, Peek: true}
	}
	return &imap.FetchItemBodySection{Part: part.part, Partial: partial, Peek: true}
}

func bodyFetchLimit(part readablePart) int64 {
	limit := int64(MaxReadBodyFetchBytes)
	if part.size > 0 && int64(part.size) < limit {
		return int64(part.size)
	}
	return limit
}

func isBodyFetchTruncated(part readablePart, bodyBytes []byte) bool {
	limit := bodyFetchLimit(part)
	if part.size > 0 {
		return int64(part.size) > limit
	}
	return int64(len(bodyBytes)) >= limit
}

func messageFromBuffer(mailbox string, buffer *imapclient.FetchMessageBuffer) Message {
	message := Message{
		UID:     uint32(buffer.UID),
		Mailbox: mailbox,
		Flags:   flagsToStrings(buffer.Flags),
		Seen:    hasFlag(buffer.Flags, imap.FlagSeen),
	}
	if buffer.Envelope == nil {
		return message
	}

	message.From = firstAddress(buffer.Envelope.From)
	message.To = formatAddresses(buffer.Envelope.To)
	message.Cc = formatAddresses(buffer.Envelope.Cc)
	message.Bcc = formatAddresses(buffer.Envelope.Bcc)
	message.Subject = buffer.Envelope.Subject
	message.Date = buffer.Envelope.Date
	if message.Date.IsZero() {
		message.Date = buffer.InternalDate
	}
	message.MessageID = buffer.Envelope.MessageID
	message.InReplyTo = append([]string(nil), buffer.Envelope.InReplyTo...)
	return message
}

func decodeBodyPart(data []byte, encoding, charsetName string, partial bool) (string, error) {
	decoded, err := decodeTransfer(data, encoding)
	if err != nil {
		if !partial || len(decoded) == 0 {
			return "", err
		}
	}

	charsetName = strings.Trim(strings.ToLower(charsetName), `"`)
	if charsetName == "" || charsetName == "utf-8" || charsetName == "us-ascii" {
		return string(decoded), nil
	}

	reader, err := charset.NewReaderLabel(charsetName, bytes.NewReader(decoded))
	if err != nil {
		return string(decoded), nil
	}
	converted, err := io.ReadAll(reader)
	if err != nil {
		if partial && len(converted) > 0 {
			return string(converted), nil
		}
		return "", fmt.Errorf("decode charset %q: %w", charsetName, err)
	}
	return string(converted), nil
}

func decodeTransfer(data []byte, encoding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "7bit", "8bit", "binary":
		return data, nil
	case "base64":
		decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(data)))
		if err != nil {
			return decoded, fmt.Errorf("decode base64 body: %w", err)
		}
		return decoded, nil
	case "quoted-printable":
		decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(data)))
		if err != nil {
			return decoded, fmt.Errorf("decode quoted-printable body: %w", err)
		}
		return decoded, nil
	default:
		return data, nil
	}
}

func parseHeaders(headerBytes []byte) (map[string]string, bool) {
	if len(headerBytes) == 0 {
		return nil, false
	}

	data := append([]byte(nil), headerBytes...)
	if !bytes.Contains(data, []byte("\r\n\r\n")) && !bytes.Contains(data, []byte("\n\n")) {
		data = append(data, []byte("\r\n\r\n")...)
	}

	msg, err := netmail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}

	headers := make(map[string]string, len(readableHeaderFields))
	truncated := false
	for _, key := range readableHeaderFields {
		canonical := textproto.CanonicalMIMEHeaderKey(key)
		values := msg.Header[canonical]
		if len(values) == 0 {
			continue
		}
		value, valueTruncated := truncateStringBytes(strings.Join(values, ", "), MaxHeaderValueBytes)
		truncated = truncated || valueTruncated
		headers[canonical] = value
	}
	if len(headers) == 0 {
		return nil, truncated
	}
	return headers, truncated
}

func truncateBody(body string) (string, int, bool) {
	bodyBytes := len([]byte(body))
	truncated, ok := truncateStringBytes(body, MaxReadBodyBytes)
	return truncated, bodyBytes, ok
}

func truncateStringBytes(value string, maxBytes int) (string, bool) {
	if len([]byte(value)) <= maxBytes {
		return value, false
	}

	limit := maxBytes
	for limit > 0 && !utf8.ValidString(value[:limit]) {
		limit--
	}
	return value[:limit], true
}

func stripHTML(input string) string {
	root, err := html.Parse(strings.NewReader(input))
	if err != nil {
		return strings.TrimSpace(collapseWhitespace(input))
	}

	var text strings.Builder
	writeHTMLText(&text, root, false)
	return strings.TrimSpace(collapseWhitespace(text.String()))
}

func writeHTMLText(out *strings.Builder, node *html.Node, skip bool) {
	if node.Type == html.ElementNode {
		skip = skip || node.Data == "script" || node.Data == "style"
	}
	if !skip && node.Type == html.TextNode {
		out.WriteString(node.Data)
		out.WriteByte(' ')
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeHTMLText(out, child, skip)
	}
}

func collapseWhitespace(input string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(input, "\u00a0", " ")), " ")
}
