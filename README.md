# icloud-mcp

[![CI](https://github.com/mcphailtom/icloud-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/mcphailtom/icloud-mcp/actions/workflows/ci.yml)

A read-only [Model Context Protocol](https://modelcontextprotocol.io/) server for one iCloud Mail account. It runs locally over stdio and uses IMAP to list, count, search and read mail. It cannot send, move, mark or delete messages.

This project is not affiliated with or endorsed by Apple.

## Contributing

**Start with an [issue](https://github.com/mcphailtom/icloud-mcp/issues), not a pull request.** Wait for the repository owner to assign it to you and add `approved-for-pr` before starting work. External PRs without a linked, pre-approved issue are automatically closed. See [CONTRIBUTING.md](CONTRIBUTING.md) for the required format and how to report a problem without sharing private mail.

## Status

Implemented now:

- lazy iCloud Mail IMAP connection using an app-specific password
- read-only tools for status, mailbox discovery, counting, listing, search, reading one message and inspecting its attachments
- limits on page size, search matches, attachment metadata, body fetches, returned text and values in the `headers` map
- environment-only credential loading
- no credential or message persistence by the server

The tests exercise all seven mail operations against a local IMAP server with synthetic messages. No iCloud credentials are needed. They verify that unread messages stay unread, a healthy connection is reused, and the next request opens a fresh connection after a failed login, an observed disconnect or cancellation of a pending command.

Not implemented:

- SMTP, drafts, replies, forwards, or direct send
- mark, move, trash, delete, or bulk operations
- attachment download
- Calendar / CalDAV or Contacts tools
- multi-account or network-server deployment

## Why

I wanted a small Go MCP server that I can audit end-to-end before letting an agent inspect personal mail. The design goal is boring, explicit code: one local process, Apple’s IMAP endpoint, credentials from environment variables, and narrow read tools before any write capability is considered.

## Safety model

- Credentials come from `ICLOUD_EMAIL` and `ICLOUD_APP_PASSWORD`.
- Use an iCloud **app-specific password**, never your primary Apple ID password.
- The server keeps credentials and mail data in process memory only; it writes neither to disk.
- Every selected mailbox is opened read-only, and no current tool issues a write command.
- List and search pages default to 25 messages and are capped at 100.
- Search defaults to the last 30 days, counts first, and refuses to materialize more than 1,000 matching message identifiers.
- Message bodies are fetched only through an explicit `mail_read` call for one UID. `mail_attachments` requests only the message structure, never file contents.
- `mail_read` requests at most 256 KiB of encoded body data and returns at most 128 KiB of decoded text. Each value in its `headers` map is capped at 4 KiB. That cap does not apply to separate envelope fields such as `subject` or `to`.
- List and search return compact envelopes rather than message bodies.
- Results are returned to the connected MCP client; any retention by that client is outside this server’s boundary.

## Requirements

- Go 1.26+
- iCloud account with Mail enabled
- iCloud app-specific password
- MCP client that can run stdio servers

## Build and test

```bash
go test ./...
go test -race ./...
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
| `mail_status` | Verify authenticated IMAP access and return basic INBOX metadata |
| `mail_mailboxes` | List visible mailboxes; per-mailbox counts are included when their individual status requests succeed |
| `mail_count` | Return a server-side count without fetching message identifiers or bodies; body/text queries default to the last 30 days |
| `mail_list` | Return compact envelopes in descending mailbox sequence order; default 25, maximum 100, with offset pagination |
| `mail_search` | Search a default 30-day window, reject more than 1,000 matches, and return a page of at most 100 compact envelopes |
| `mail_read` | Fetch one UID, prefer non-attachment plain text, fall back to cleaned HTML, and return bounded body/header data with truncation metadata |
| `mail_attachments` | List metadata for up to 25 explicit attachments on one message without downloading them |

### Inspecting attachments

Call `mail_attachments` with `{"uid": 42}` for `INBOX`, or include `"mailbox"` to use the mailbox where you found the UID. It works even if `mail_read` cannot find readable text.

- The result includes `mailbox`, `uid` and an `attachments` array in message order. Only parts marked `Content-Disposition: attachment` count. An attached multipart group counts once. Inline images and parts with only a filename do not count.
- An existing message with no attachments returns `[]`. A missing UID is an error. `truncated` is true only if more than 25 attachments matched.
- Each `filename` and `media_type` is capped at 255 UTF-8 bytes. `filename_truncated` and `media_type_truncated` flag shortened fields. Missing filenames are omitted. Treat names and types as untrusted sender data.
- `encoded_size_bytes` is the size reported by the mail server before decoding, not the file size on disk. It is omitted for multipart groups and when the IMAP client reports zero, which can also mean unknown.

## Current limitations

- The local IMAP tests do not exercise the production TLS connection or live iCloud interoperability.
- One account and one IMAP operation are supported at a time.
- The 60-second operation timeout includes time spent waiting for the connection. MCP cancellation notifications are best-effort. A request can fail if the server disconnects before the client detects it; failed commands are not replayed.
- Mailbox counts are requested sequentially and may be absent for individual mailboxes that reject a status request.
- Search count and identifier retrieval are separate remote operations, so a changing mailbox can make the total and returned page differ.
- The command packages have no automated tests.
- `github.com/emersion/go-imap/v2` is currently a beta dependency.

## Possible future work

These are ideas, not approved contributions. Discuss the scope in an issue first.

- credentialed read-only smoke testing
- unsubscribe discovery without contacting the sender
- draft creation before any optional direct-send capability
- single-message mark, move, and trash operations
- bulk operations split into preview/plan and explicitly approved apply steps
- bounded sender/storage reports and cleanup rules
- Calendar / CalDAV and Contacts support

## Architecture

```text
MCP client
  → command startup and credential loading
  → typed MCP handlers
  → mail-owned policy and serialized IMAP client
  → imap.mail.me.com:993 over TLS
  → bounded result back to the MCP client
```

The command packages own process startup and composition. `internal/mcp` owns tool schemas and protocol adaptation through the `MailService` seam. `internal/mail` owns mail defaults and limits, domain result types, the lazy serialized connection, read-only IMAP operations, and MIME/body processing. Dependencies point from command composition to the MCP adapter to mail behavior; the mail package does not depend on MCP. No Calendar package exists today.

## Dependencies

Runtime:

- `github.com/modelcontextprotocol/go-sdk/mcp` — typed MCP tools and stdio transport
- `github.com/emersion/go-imap/v2` — IMAP client
- `github.com/spf13/cobra` — CLI framework
- `golang.org/x/net` — HTML parsing and character-set conversion

Development:

- `github.com/stretchr/testify` — test assertions
- `golang.org/x/tools/cmd/goimports` — formatting and import management

## Development notes

Before committing Go changes:

```bash
make fmt
make lint
go test ./...
go test -race ./...
go build ./cmd/icloud-mcp
```

`make fmt` and `make lint` use the version of `goimports` pinned in `go.mod`; no separate installation is needed. `make lint` runs `go vet` and fails if the formatter reports changes or cannot run.

On every push and on pull requests targeting `main`, CI runs lint, tests, race tests, and the build on Go 1.26 and 1.27.

## License

This project is available under the [MIT License](LICENSE). Dependencies retain their own licenses.
