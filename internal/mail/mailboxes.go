package mail

import (
	"context"
	"fmt"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// ListMailboxes returns all visible IMAP mailboxes with counts when available.
func (c *Client) ListMailboxes(ctx context.Context) ([]Mailbox, error) {
	var mailboxes []Mailbox
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		listed, err := client.List("", "*", nil).Collect()
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			return fmt.Errorf("imap list mailboxes: %w", err)
		}

		mailboxes = make([]Mailbox, 0, len(listed))
		for _, item := range listed {
			if err := ctx.Err(); err != nil {
				return err
			}

			mailbox := Mailbox{
				Name:       item.Mailbox,
				Delimiter:  string(item.Delim),
				Attributes: mailboxAttributes(item.Attrs),
			}

			status, err := client.Status(item.Mailbox, &imap.StatusOptions{NumMessages: true, NumUnseen: true}).Wait()
			if err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return ctxErr
				}
			} else {
				mailbox.Messages = cloneUint32(status.NumMessages)
				mailbox.Unseen = cloneUint32(status.NumUnseen)
			}

			mailboxes = append(mailboxes, mailbox)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	return mailboxes, nil
}

func mailboxAttributes(attrs []imap.MailboxAttr) []string {
	if len(attrs) == 0 {
		return nil
	}

	out := make([]string, 0, len(attrs))
	for _, attr := range attrs {
		out = append(out, string(attr))
	}
	return out
}

func cloneUint32(v *uint32) *uint32 {
	if v == nil {
		return nil
	}
	cloned := *v
	return &cloned
}
