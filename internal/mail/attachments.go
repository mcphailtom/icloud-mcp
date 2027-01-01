package mail

import (
	"context"
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// ListAttachments reads one message's structure without fetching headers or body sections.
func (c *Client) ListAttachments(ctx context.Context, mailbox string, uid uint32) (*AttachmentList, error) {
	mailbox, err := NormalizeMailbox(mailbox)
	if err != nil {
		return nil, err
	}
	if uid == 0 {
		return nil, fmt.Errorf("uid is required")
	}

	result := &AttachmentList{Mailbox: mailbox, UID: uid}
	err = c.withClient(ctx, func(client *imapclient.Client) error {
		if _, err := selectReadOnly(client, mailbox); err != nil {
			return err
		}

		messages, err := client.Fetch(imap.UIDSetNum(imap.UID(uid)), &imap.FetchOptions{
			BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
		}).Collect()
		if err != nil {
			return fmt.Errorf("imap fetch body structure: %w", err)
		}
		if len(messages) == 0 {
			return fmt.Errorf("message uid %d not found", uid)
		}
		if messages[0].BodyStructure == nil {
			return fmt.Errorf("message uid %d has no body structure", uid)
		}

		result.Attachments, result.Truncated = attachmentsFromStructure(messages[0].BodyStructure)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func attachmentsFromStructure(structure imap.BodyStructure) ([]Attachment, bool) {
	items := []Attachment{}
	truncated := false
	structure.Walk(func(_ []int, part imap.BodyStructure) bool {
		if truncated {
			return false
		}
		if !isAttachment(part) {
			return true
		}
		if len(items) == MaxAttachments {
			truncated = true
			return false
		}

		var item Attachment
		var filename string
		switch p := part.(type) {
		case *imap.BodyStructureSinglePart:
			filename = p.Filename()
			item.EncodedSizeBytes = p.Size
		case *imap.BodyStructureMultiPart:
			filename = p.Disposition().Params["filename"]
			if filename == "" {
				filename = p.Extended.Params["name"]
			}
		}
		item.Filename, item.FilenameTruncated = attachmentField(filename)
		item.MediaType, item.MediaTypeTruncated = attachmentField(part.MediaType())
		items = append(items, item)
		// An attached group is one attachment, regardless of its children.
		return false
	})
	return items, truncated
}

func attachmentField(value string) (string, bool) {
	return truncateStringBytes(strings.ToValidUTF8(value, "\uFFFD"), MaxAttachmentFieldBytes)
}
