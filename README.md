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

### Mail

| Tool | Description |
|------|-------------|
| `mail_status` | Verify IMAP/SMTP connectivity |
| `mail_mailboxes` | List all mailbox folders |
| `mail_list` | List messages in a mailbox (paginated, newest first) |
| `mail_read` | Fetch full message by UID (headers + body) |
| `mail_search` | Search messages (IMAP SEARCH — subject, from, body, date range) |
| `mail_send` | Send a message via SMTP |
| `mail_mark` | Mark message as read/unread/flagged |
| `mail_move` | Move message to another mailbox (archive, trash, etc.) |

### Calendar

| Tool | Description |
|------|-------------|
| `cal_status` | Verify CalDAV connectivity |
| `cal_calendars` | List all calendars |
| `cal_events` | List events in a date range (from one or all calendars) |
| `cal_event` | Fetch a single event by UID (full details) |
| `cal_search` | Search events by text (summary/description) |
| `cal_create` | Create a new event (summary, start, end, location, description, recurrence) |
| `cal_update` | Update an existing event |
| `cal_delete` | Delete an event |

## Key Design Decisions

- **Pure Go** — no Python, no Node, no CGo
- **MCP SDK** — `github.com/modelcontextprotocol/go-sdk/mcp`
- **IMAP** — `github.com/emersion/go-imap/v2` (well-maintained, modern Go IMAP client)
- **SMTP** — `github.com/emersion/go-sasl` + `github.com/emersion/go-smtp` or stdlib `net/smtp`
- **CalDAV** — `github.com/emersion/go-webdav` (includes CalDAV client, handles XML/WebDAV)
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

### Phase 1 — Mail (read)

1. Project scaffold (go.mod, main.go, cmd/, Makefile)
2. IMAP client — connect, auth, keepalive
3. `mail_status` — verify connectivity
4. `mail_mailboxes` — list folders
5. `mail_list` — list messages (envelope: from, subject, date, flags)
6. `mail_read` — fetch full message body (text/plain preferred, fallback text/html)
7. `mail_search` — IMAP SEARCH with criteria (from, subject, body, date range)

### Phase 2 — Mail (write)

8. `mail_send` — SMTP send (to, cc, bcc, subject, body)
9. `mail_mark` — STORE flags (seen, flagged)
10. `mail_move` — COPY + delete (move to trash/archive)

### Phase 3 — Calendar (read)

11. CalDAV client — connect, auth, discover principal/home
12. `cal_status` — verify connectivity
13. `cal_calendars` — PROPFIND to list calendars
14. `cal_events` — REPORT calendar-query for date range
15. `cal_event` — GET single event ICS
16. `cal_search` — REPORT with text-match filter

### Phase 4 — Calendar (write)

17. `cal_create` — PUT new ICS to calendar
18. `cal_update` — PUT modified ICS (fetch, modify, put)
19. `cal_delete` — DELETE event URL

### Phase 5 — Polish

20. Connection pooling / reconnect on IMAP timeout
21. Recurring event expansion (RRULE handling)
22. Timezone handling (TZID parameter on events)
23. Error handling (auth failure, network timeout, mailbox not found)
24. Build & install instructions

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

- Go 1.24+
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
