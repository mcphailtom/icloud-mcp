# AGENTS.md

This file provides guidance to AI coding agents when working with code in this repository.

## Project Overview

`icloud-mcp` is currently a read-only MCP server for one iCloud Mail account over IMAP. It exposes seven bounded tools over stdio, authenticates with an app-specific password, and keeps credentials and message data in process memory only. SMTP, message writes/organization, Calendar, Contacts, and attachment download are not implemented.

## Build and Development Commands

Requires Go 1.26+.

```bash
go build ./cmd/icloud-mcp      # build the binary
go install ./cmd/icloud-mcp    # install to $GOPATH/bin
go test ./...                  # run all tests
go test -race ./...            # run tests with the race detector
go vet ./...                   # static analysis
make fmt                       # format + fix imports with the pinned goimports before committing
make lint                      # vet + fail on goimports errors or drift
```

## Architecture

### Runtime Flow

```text
MCP client
  → command startup and credential loading
  → internal/mcp protocol adapter
  → internal/mail policy and serialized IMAP client
  → iCloud Mail
  → bounded result back to the MCP client
```

### Entry Points

- `cmd/icloud-mcp/main.go` — thin executable entry point that calls `cmd.Execute()`
- `cmd/icloud-mcp/cmd/` — signal-aware Cobra command tree, credential loading, dependency composition, and stdio server run

### Core Packages

- `internal/mcp/` — typed tool schemas, protocol input/output adaptation, registration, and the `MailService` replacement seam used by handler tests
- `internal/mail/` — canonical owner of mail defaults and limits, domain result types, the lazy serialized IMAP connection, read-only operations, and MIME/body processing

No Calendar, SMTP, organization, or persistence package exists. Do not introduce a future package, dependency, state model, or connection policy until its behavior and code shape are approved.

### Dependency Direction

Command code composes the process and concrete client. `internal/mcp` may depend on `internal/mail`; `internal/mail` must not depend on MCP or command code. Mail-specific policy belongs in `internal/mail`, not in tool handlers.

### Current Dependencies

Runtime:

- `github.com/modelcontextprotocol/go-sdk/mcp` — typed MCP tools and stdio transport
- `github.com/emersion/go-imap/v2` — IMAP client
- `github.com/spf13/cobra` — CLI framework
- `golang.org/x/net` — HTML parsing and character-set conversion

Development:

- `github.com/stretchr/testify` — test assertions
- `golang.org/x/tools/cmd/goimports` — declared as a tool in `go.mod`; use `go tool goimports` rather than a global installation

## CLI Structure Pattern

1. **`main.go`** is a thin entry point that calls `cmd.Execute()`.
2. **`cmd/` package** exports `Execute()` and constructs the root command with `serve` as the primary subcommand.
3. **`serve` subcommand** reads credentials, creates the lazy mail client, registers the MCP tools, and runs the stdio transport.
4. **Credential loading**: require `ICLOUD_EMAIL` and `ICLOUD_APP_PASSWORD`; fail before server availability when either is missing.
5. **Connection timing**: constructing `mail.Client` performs no network work; the first mail tool call opens and authenticates the IMAP connection.
6. **Signal handling**: the root context uses `signal.NotifyContext`; SDK shutdown rejects new calls and waits for in-flight handlers before the deferred mail-client close runs.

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
    Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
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
* Use `context.Context` for all network operations.
* Prefer returning errors over panicking.

## Key Design Decisions

- **Read-only current surface** — every registered tool is annotated read-only, every selected mailbox uses IMAP read-only mode, and no current operation writes remote state.
- **Canonical mail policy** — mailbox defaults, page caps, recent-window behavior, the 1,000-match search ceiling, and limits on attachment metadata, bodies and headers belong to `internal/mail`.
- **Connection lifecycle** — open the IMAP connection on the first tool call, retain one healthy client, and serialize connection establishment, commands, and shutdown with a single-slot channel.
- **Cancellation boundary** — MCP request cancellation is best-effort; the 60-second local timeout includes waiting for the slot. Cancelled waiters leave the connection alone. During a command, the context branch detaches and asynchronously closes the active client, but callback completion can race that cleanup.
- **No persistence** — credentials, connection state, and mail data live in process memory only. No database, cache, queue, manifest, or configuration file exists.
- **Bounded reads** — list/search pages default to 25 and cap at 100; search refuses more than 1,000 matches; message reads cap fetched body bytes, returned text, and values in the `headers` map, not separate envelope fields.
- **Message body extraction** — prefer a non-attachment `text/plain` part, fall back to cleaned `text/html`, and return explicit truncation metadata.
- **Attachment metadata** — `mail_attachments` fetches only the UID and extended `BODYSTRUCTURE`, independent of readable text. List at most 25 explicit attachments, skipping the children of attached groups. Cap filenames and media types at 255 UTF-8 bytes each, flag field and list truncation separately, and report only positive encoded sizes.
- **Test boundary** — MCP handler and in-memory protocol tests replace `MailService`. Mail integration tests use the private `newClient` constructor to connect the real IMAP client to an in-memory server on loopback and inspect the server's decoded fetch requests. Production `mail.New` always uses `dialTLS`. The command packages, production TLS and live iCloud remain outside automated coverage.
- **Future capabilities are undecided** — writes, SMTP, organization, bulk workflows, Calendar, and Contacts are candidates rather than current architecture. Agree behavior, ownership, state, failure semantics, dependencies, and validation before implementation.
