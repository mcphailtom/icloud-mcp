package mail

import (
	"context"
	"fmt"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// Status describes basic connectivity and INBOX metadata.
type Status struct {
	Account     string   `json:"account"`
	Connected   bool     `json:"connected"`
	Mailbox     string   `json:"mailbox"`
	Messages    uint32   `json:"messages"`
	Unseen      uint32   `json:"unseen"`
	UIDNext     imap.UID `json:"uid_next"`
	UIDValidity uint32   `json:"uid_validity"`
}

// Status verifies the IMAP connection and returns basic INBOX metadata.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	status := &Status{Account: c.email, Mailbox: "INBOX"}
	err := c.withClient(ctx, func(client *imapclient.Client) error {
		data, err := client.Status("INBOX", &imap.StatusOptions{
			NumMessages: true,
			NumUnseen:   true,
			UIDNext:     true,
			UIDValidity: true,
		}).Wait()
		if err != nil {
			return fmt.Errorf("imap status inbox: %w", err)
		}

		status.Connected = true
		if data.NumMessages != nil {
			status.Messages = *data.NumMessages
		}
		if data.NumUnseen != nil {
			status.Unseen = *data.NumUnseen
		}
		status.UIDNext = data.UIDNext
		status.UIDValidity = data.UIDValidity
		return nil
	})
	if err != nil {
		return nil, err
	}
	return status, nil
}
