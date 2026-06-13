# icloud-mcp

A personal MCP server for iCloud Mail and Calendar — read/send email via IMAP/SMTP, manage calendar events via CalDAV. Go, stdio transport, your own code against your own data.

## Why

Existing iCloud MCP servers are Python one-day projects or TypeScript npm packages. This is a from-scratch Go implementation you own and can audit.

## Architecture

```
┌─────────────┐     stdio/JSON-RPC      ┌──────────────┐
│  MCP Client │ ◄──────────────────────► │  icloud-mcp  │
│  (pi, etc.) │                         │              │
└─────────────┘                         └──────┬───────┘
                                               │
                              ┌─────────────────┼─────────────────┐
                              │                 │                 │
                              ▼                 ▼                 ▼
                     imap.mail.me.com    smtp.mail.me.com   caldav.icloud.com
                        (IMAP, read)       (SMTP, send)      (CalDAV, R/W)
```

## Authentication

Use an iCloud app-specific password. Set via env vars:

```
ICLOUD_EMAIL=you@icloud.com
ICLOUD_APP_PASSWORD=xxxx-xxxx-xxxx-xxxx
```

## Tools

### Implemented now — Mail read and triage

| Tool | Description |
|------|-------------|
| `mail_status` | Verify IMAP connectivity and return basic INBOX metadata |
| `mail_mailboxes` | List all mailbox folders with counts where available |
| `mail_count` | Count messages matching filters without fetching bodies |
| `mail_list` | List compact message envelopes, paginated and newest first |
| `mail_search` | Search messages with bounded defaults and compact envelope results |
| `mail_read` | Fetch one message by UID with allowlisted headers and bounded/truncated text body |

### Planned later — Mail write, cleanup, and Calendar

| Tool | Description |
|------|-------------|
| `mail_draft`, `mail_reply_draft`, `mail_forward_draft` | Draft-first write support; no immediate send |
| `mail_send` | Optional explicit send tool, gated by config and user approval |
| `mail_mark`, `mail_move`, `mail_delete` | Safe single-message organization |
| `mail_bulk_*_plan`, `mail_bulk_*_apply` | Bulk operations split into plan/apply workflows |
| `mail_top_senders`, `mail_storage_report`, `mail_rules_*` | Reporting and cleanup helpers |
| `cal_*` | Calendar tools after Mail read/triage and draft support are reliable |

## Key Design Decisions

- **Pure Go** — no Python, no Node, no CGo
- **MCP SDK** — `github.com/modelcontextprotocol/go-sdk/mcp`
- **IMAP** — `github.com/emersion/go-imap/v2` (well-maintained, modern Go IMAP client)
- **SMTP (planned)** — `github.com/emersion/go-sasl` + `github.com/emersion/go-smtp` or stdlib `net/smtp`
- **CalDAV (planned)** — `github.com/emersion/go-webdav` (includes CalDAV client, handles XML/WebDAV)
- **Stdio transport** — standard MCP stdio, configure in `mcp.json`
- **No network beyond Apple** — connects only to `imap.mail.me.com`, `smtp.mail.me.com`, `caldav.icloud.com`
- **Credential handling** — env vars only, never written to disk by the server

## iCloud connection details

| Service | Host | Port | Auth |
|---------|------|------|------|
| IMAP | `imap.mail.me.com` | 993 (TLS) | app-specific password |
| SMTP | `smtp.mail.me.com` | 587 (STARTTLS) | app-specific password |
| CalDAV | `caldav.icloud.com` | 443 (HTTPS) | app-specific password |

## Implementation Plan

### Phase 1 — Mail read and triage

1. Project scaffold (go.mod, main.go, cmd/, Makefile)
2. Lazy serialized IMAP client — connect, auth, operation timeout, cancellation handling
3. `mail_status` — verify IMAP connectivity
4. `mail_mailboxes` — list folders with counts where available
5. `mail_count` — count matching messages without fetching bodies
6. `mail_list` — list bounded envelopes (from, subject, date, flags, UID)
7. `mail_search` — bounded search with compact envelope results
8. `mail_read` — fetch one message body (text/plain preferred, fallback cleaned text/html), with header allowlist and output truncation

### Phase 2 — Draft-first mail write support

9. `mail_draft` — save a new draft; no immediate send
10. `mail_reply_draft` — create a threaded reply draft
11. `mail_forward_draft` — create a forward draft
12. `mail_send` — later optional explicit send tool, gated by config and user approval

### Phase 3 — Safe single-message organization

13. `mail_mark` — STORE flags (seen, flagged)
14. `mail_move` — copy/verify/delete move between mailboxes
15. `mail_delete` — move to trash, not permanent delete by default

### Phase 4 — Bulk planning and apply

16. Bulk move/delete/mark plan tools — compute candidates and write manifests
17. Bulk move/delete/mark apply tools — apply a reviewed plan only after explicit approval

### Phase 5 — Reporting and cleanup helpers

18. `mail_top_senders`, `mail_storage_report`, and saved cleanup rules

### Phase 6 — Calendar later

19. CalDAV read/write tools after Mail read/triage and draft support are reliable

## MCP config (once built)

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

## Dependencies

- Go 1.25+
- `github.com/modelcontextprotocol/go-sdk/mcp` — MCP server SDK
- `github.com/emersion/go-imap/v2` — IMAP client
- `github.com/emersion/go-sasl` — SASL auth
- `github.com/emersion/go-smtp` — SMTP client (or stdlib)
- `github.com/emersion/go-webdav` — CalDAV client
- `github.com/spf13/cobra` — CLI framework

## Reference

- MCP Go SDK: `github.com/modelcontextprotocol/go-sdk/mcp`
- go-imap docs: https://pkg.go.dev/github.com/emersion/go-imap/v2
- go-webdav docs: https://pkg.go.dev/github.com/emersion/go-webdav
- CalDAV spec (RFC 4791): https://datatracker.ietf.org/doc/html/rfc4791
- iCloud CalDAV endpoints: https://developer.apple.com/library/archive/documentation/DataManagement/Conceptual/CloudKitWebServicesReference/
