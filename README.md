# icloud-mcp

[![CI](https://github.com/mcphailtom/icloud-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/mcphailtom/icloud-mcp/actions/workflows/ci.yml)

A personal MCP server for iCloud Mail and Calendar, written in Go and exposed over stdio.

The current implementation is intentionally narrow: **read-only iCloud Mail over IMAP**. SMTP, message organization, bulk cleanup, and Calendar support are planned but not wired yet.

This project is not affiliated with or endorsed by Apple.

## Status

Implemented now:

- iCloud Mail IMAP connection using an app-specific password
- read-only MCP tools for mailbox triage
- bounded list/search/read behavior
- env-var-only credential loading
- no message body or credential persistence

Not implemented yet:

- SMTP send or draft creation
- mark/move/delete operations
- bulk cleanup workflows
- Calendar / CalDAV tools
- attachment download

## Why

I wanted a small Go MCP server that I can audit end-to-end before letting an agent touch personal mail data. The design goal is boring, explicit code: Apple endpoints only, credentials from environment variables only, and narrow read tools before any write tools.

## Safety model

- Credentials are read from `ICLOUD_EMAIL` and `ICLOUD_APP_PASSWORD`.
- Use an iCloud **app-specific password**, never your primary Apple ID password.
- Credentials are not written to disk by the server.
- Message bodies are fetched only through explicit `mail_read` calls.
- `mail_read` returns allowlisted headers and bounded/truncated body text.
- List/search tools return compact envelopes, not full bodies.
- Write, delete, and bulk operations are not part of the current implementation.

## Requirements

- Go 1.25+
- iCloud account with Mail enabled
- iCloud app-specific password
- MCP client that can run stdio servers

## Build and test

```bash
go test ./...
go vet ./...
go build ./cmd/icloud-mcp
```

Install into your Go bin directory:

```bash
go install ./cmd/icloud-mcp
```

Run locally:

```bash
ICLOUD_EMAIL=you@icloud.com \
ICLOUD_APP_PASSWORD=xxxx-xxxx-xxxx-xxxx \
go run ./cmd/icloud-mcp serve
```

## Configuration

Set credentials in the environment used by your MCP client:

```bash
export ICLOUD_EMAIL=you@icloud.com
export ICLOUD_APP_PASSWORD=xxxx-xxxx-xxxx-xxxx
```

Example MCP config once installed:

```json
{
  "icloud": {
    "command": "/path/to/icloud-mcp",
    "args": ["serve"],
    "env": {
      "ICLOUD_EMAIL": "${ICLOUD_EMAIL}",
      "ICLOUD_APP_PASSWORD": "${ICLOUD_APP_PASSWORD}"
    }
  }
}
```

During development:

```json
{
  "icloud": {
    "command": "go",
    "args": ["run", "./cmd/icloud-mcp", "serve"],
    "cwd": "/path/to/icloud-mcp",
    "env": {
      "ICLOUD_EMAIL": "${ICLOUD_EMAIL}",
      "ICLOUD_APP_PASSWORD": "${ICLOUD_APP_PASSWORD}"
    }
  }
}
```

## Implemented tools

### Mail read and triage

| Tool | Description |
|------|-------------|
| `mail_status` | Verify IMAP connectivity and return basic INBOX metadata |
| `mail_mailboxes` | List all mailbox folders with counts where available |
| `mail_count` | Count messages matching filters without fetching bodies |
| `mail_list` | List compact message envelopes, paginated and newest first |
| `mail_search` | Search messages with bounded defaults and compact envelope results |
| `mail_read` | Fetch one message by UID with allowlisted headers and bounded/truncated text body |

## Planned roadmap

### Draft-first mail write support

- `mail_draft` — save a new draft; no immediate send
- `mail_reply_draft` — create a threaded reply draft
- `mail_forward_draft` — create a forward draft
- `mail_send` — optional explicit send tool, gated by config and user approval

### Safe organization

- `mail_mark` — mark one message read/unread/flagged
- `mail_move` — copy/verify/delete move between mailboxes
- `mail_delete` — move to trash, not permanent delete by default

### Bulk planning and apply

Bulk tools should be split into plan/apply workflows, with apply requiring explicit user approval.

- `mail_bulk_move_plan` / `mail_bulk_move_apply`
- `mail_bulk_delete_plan` / `mail_bulk_delete_apply`
- `mail_bulk_mark_plan` / `mail_bulk_mark_apply`

### Reporting and cleanup helpers

- `mail_top_senders`
- `mail_storage_report`
- saved cleanup rules
- unsubscribe metadata extraction

### Calendar later

Calendar / CalDAV tools remain planned future work after Mail read/triage and draft support are reliable.

## Architecture

```text
cmd/icloud-mcp/
  main.go                  — calls cmd.Execute()
cmd/icloud-mcp/cmd/
  root.go                  — root cobra command and signal context
  serve.go                 — reads env, wires mail client + MCP server, runs stdio transport
internal/mail/
  client.go                — lazy serialized IMAP client, timeouts, close/reconnect
  status.go                — account/status check
  types.go                 — mail domain types and limits
  mailboxes.go             — ListMailboxes
  messages.go              — ListMessages
  search.go                — CountMessages and Search
  read.go                  — ReadMessage, MIME selection, body cleanup/truncation
internal/mcp/
  server.go                — MCP server construction
  mail.go                  — typed tool handlers + input/output types
```

## iCloud endpoints

| Service | Host | Port | Status |
|---------|------|------|--------|
| IMAP | `imap.mail.me.com` | 993 (TLS) | implemented |
| SMTP | `smtp.mail.me.com` | 587 (STARTTLS) | planned |
| CalDAV | `caldav.icloud.com` | 443 (HTTPS) | planned |

## Dependencies

- `github.com/modelcontextprotocol/go-sdk/mcp` — MCP server SDK
- `github.com/emersion/go-imap/v2` — IMAP client
- `github.com/spf13/cobra` — CLI framework

Planned dependencies may include:

- `github.com/emersion/go-sasl`
- `github.com/emersion/go-smtp`
- `github.com/emersion/go-webdav`

## Development notes

Before committing Go changes:

```bash
goimports -w $(find cmd internal -name '*.go' -print)
go test ./...
go vet ./...
go build ./cmd/icloud-mcp
```

The CI workflow runs formatting checks, tests, vet, and build on pushes and pull requests.
