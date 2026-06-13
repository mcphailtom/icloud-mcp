package cmd

import (
	"fmt"
	"os"

	"github.com/mcphailtom/icloud-mcp/internal/mail"
	mcpserver "github.com/mcphailtom/icloud-mcp/internal/mcp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	envICloudEmail       = "ICLOUD_EMAIL"
	envICloudAppPassword = "ICLOUD_APP_PASSWORD"
)

// newServeCommand constructs the stdio MCP server command.
func newServeCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the MCP server over stdio",
		RunE: func(cmd *cobra.Command, _ []string) error {
			email, password, err := loadCredentials()
			if err != nil {
				return err
			}

			mailClient := mail.New(email, password)
			defer mailClient.Close()

			server := mcpserver.New(mailClient)
			return server.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}

// loadCredentials reads iCloud credentials from the environment.
func loadCredentials() (string, string, error) {
	email := os.Getenv(envICloudEmail)
	if email == "" {
		return "", "", fmt.Errorf("%s required", envICloudEmail)
	}

	password := os.Getenv(envICloudAppPassword)
	if password == "" {
		return "", "", fmt.Errorf("%s required", envICloudAppPassword)
	}

	return email, password, nil
}
