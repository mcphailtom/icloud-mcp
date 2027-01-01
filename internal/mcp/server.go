// Package mcp wires the icloud-mcp MCP server and tool handlers.
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mcphailtom/icloud-mcp/internal/mail"
)

const (
	serverName    = "icloud-mcp"
	serverVersion = "0.1.0"
)

// MailService describes the mail behavior exposed through MCP tools.
type MailService interface {
	Status(ctx context.Context) (*mail.Status, error)
	ListMailboxes(ctx context.Context) ([]mail.Mailbox, error)
	CountMessages(ctx context.Context, mailbox string, criteria mail.SearchCriteria) (*mail.CountResult, error)
	ListMessages(ctx context.Context, mailbox string, limit, offset int) (*mail.MessageList, error)
	SearchMessages(ctx context.Context, mailbox string, criteria mail.SearchCriteria, limit, offset int) (*mail.SearchResult, error)
	ReadMessage(ctx context.Context, mailbox string, uid uint32) (*mail.Message, error)
	ListAttachments(ctx context.Context, mailbox string, uid uint32) (*mail.AttachmentList, error)
}

// New constructs an MCP server with iCloud tools registered.
func New(mailClient MailService) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	registerMailTools(server, mailClient)
	return server
}
