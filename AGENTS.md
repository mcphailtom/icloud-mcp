# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

## Project Overview

`icloud-mcp` is a personal MCP server for iCloud Mail (IMAP/SMTP) and Calendar (CalDAV). It connects to Apple's servers using an app-specific password, exposes tools over stdio, and never stores credentials or message data beyond the session.

## Build and Development Commands

Requires Go 1.25+.

```bash
go build ./cmd/icloud-mcp      # build the binary
go install ./cmd/icloud-mcp    # install to $GOPATH/bin
go test ./...                  # run all tests
go vet ./...                   # static analysis
goimports -w .                 # format + fix imports (run before every commit)
```

## Architecture

### Entry Points

- `cmd/icloud-mcp/main.go` — thin entry point, calls `cmd.Execute()`
- `cmd/icloud-mcp/cmd/` — CLI logic: root command, `serve` subcommand (starts MCP stdio server)

### Core Packages

- `internal/mail/` — current IMAP read/triage client (connect, list, count, search, read); SMTP/drafts and organization tools are planned
- `internal/calendar/` — planned CalDAV client (list calendars, query events, CRUD)
- `internal/mcp/` — MCP server setup, typed tool registration, request routing

### External Dependencies

- `github.com/modelcontextprotocol/go-sdk/mcp` — MCP server SDK (stdio transport)
- `github.com/emersion/go-imap/v2` — IMAP client
- `github.com/emersion/go-sasl` — SASL authentication
- `github.com/emersion/go-smtp` — SMTP client
- `github.com/emersion/go-webdav` — CalDAV client
- `github.com/spf13/cobra` — CLI framework

## CLI Structure Pattern

1. **`main.go`** is a thin entry point that calls `cmd.Execute()`.
2. **`cmd/` package** exports `Execute()` and constructs the root command with `serve` as the primary subcommand.
3. **`serve` subcommand** reads credentials from env vars, creates the MCP server, registers tools, and runs on stdio transport.
4. **Signal handling**: root command context carries `signal.NotifyContext` for clean shutdown.
5. **Credential loading**: `ICLOUD_EMAIL` and `ICLOUD_APP_PASSWORD` from environment. Fail immediately if missing.

## MCP Tool Pattern

Use the typed `mcp.AddTool` pattern so input/output schemas are inferred from Go structs:

```go
server := mcp.NewServer(&mcp.Implementation{
    Name:    "icloud-mcp",
    Version: "0.1.0",
}, nil)

mcp.AddTool(server, &mcp.Tool{
    Name:        "mail_list",
    Description: "List compact message envelopes newest first with bounded pagination.",
}, handleMailList)

return server.Run(ctx, &mcp.StdioTransport{})
```

## Golang Conventions

* Table-driven tests when more than one case exists.
* Prefer testify/suite, testify/assert, testify/require for test suites.
* Write concise contract comments on exported types, functions, and methods; comment on private declarations only to explain non-obvious ownership or invariants.
* Inline comments within function bodies default to none — idiomatic, self-documenting code.
* Remove dead code rather than commenting it out.
* Error messages: lowercase, no punctuation, wrap with context (`fmt.Errorf("imap connect: %w", err)`).
* Use `context.Context` for all network operations (IMAP, SMTP, CalDAV).
* Prefer returning errors over panicking.

## Key Design Decisions

- **Separate mail and calendar packages** — `internal/mail/` and planned `internal/calendar/` are independent. Either can be disabled if only one service is needed.
- **Connection lifecycle** — IMAP connection opened on first tool call, kept alive for the session, and accessed serially. CalDAV is planned as stateless HTTP. SMTP is planned to connect per send.
- **No credential storage** — env vars only. Never written to disk.
- **Draft-first writes** — draft tools should precede any direct SMTP send tool, and direct send should be gated by config and explicit user approval.
- **Calendar later** — ICS generation and recurring event handling are future work, not part of the current Phase 1 implementation.
- **Message body extraction** — prefer `text/plain` part. Fall back to cleaned `text/html`, cap fetched/output body bytes, and return only allowlisted headers.
