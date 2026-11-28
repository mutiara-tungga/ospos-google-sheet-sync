# 📋 Technical Plan: OSPOS Product Sync to Google Sheets

## 1. Overview

Build a Go scheduler service (`cmd/sync`) that reads products from an **OSPOS MariaDB** database (running in an existing Docker container) and writes them to a **Google Sheet**, on startup and every 1 hour. When sync fails, the service sends an alert to a **Telegram** chat.

---

## 2. Architecture Diagram

```mermaid
flowchart LR
    subgraph Docker["Docker Network"]
        MariaDB["MariaDB Container\n(ospos database)\nport 3306"]
    end

    subgraph SyncService["Go Sync Service\n(cmd/sync)"]
        Scheduler["Scheduler\n(time.Ticker 1h)"]
        MariaRepo["MariaDB Repository\n(ospos_items +\nospos_item_quantities)"]
        SheetWriter["Google Sheets Writer\n(Service Account)"]
        TGNotifier["Telegram Notifier\n(Bot API)"]
    end

    subgraph Google["Google Cloud"]
        SA["Service Account\n(JSON key)"]
        SheetsAPI["Google Sheets API v4"]
        Sheet["Target Google Sheet\n(Spreadsheet ID)"]
    end

    subgraph Telegram["Telegram"]
        TGBot["Bot API\n(sendMessage)"]
        TGChat["Alert Chat/Group"]
    end

    Scheduler -->|"triggers on start\n+ every 1 hour"| MariaRepo
    MariaRepo -->|"SELECT query\nvia TCP :3306"| MariaDB
    MariaRepo -->|"[]Product"| SheetWriter
    SheetWriter -->|"OAuth2 token\nfrom SA key"| SA
    SheetWriter -->|"Smart Upsert\n(read → update/insert/delete)"| SheetsAPI
    SheetsAPI -->|"write rows"| Sheet
    SheetWriter -.->|"on error"| TGNotifier
    MariaRepo -.->|"on error"| TGNotifier
    TGNotifier -->|"HTTP POST"| TGBot
    TGBot -->|"alert message"| TGChat
```

---

## 3. Data Flow (Sequence)

```mermaid
sequenceDiagram
    participant S as Scheduler
    participant DB as MariaDB (OSPOS)
    participant Svc as SyncService
    participant GS as Google Sheets API
    participant TG as Telegram Bot

    Note over S: App starts OR<br/>1-hour ticker fires
    S->>Svc: TriggerSync(ctx)
    Svc->>DB: SELECT items JOIN quantities<br/>WHERE deleted = 0
    DB-->>Svc: []Product

    Svc->>GS: Read existing sheet rows
    GS-->>Svc: existing rows by item_id

    Note over Svc: Compare DB vs Sheet:<br/>• New items → append<br/>• Changed items → update row<br/>• Deleted items → delete row

    alt Has updates
        Svc->>GS: BatchUpdate changed rows
    end
    alt Has new items
        Svc->>GS: Append new rows
    end
    alt Has deleted items
        Svc->>GS: DeleteDimension rows
    end

    GS-->>Svc: OK / Error

    alt Sync failed
        Svc->>TG: POST /sendMessage<br/>"Sync failed: {error}"
    end

    Svc->>S: Log result
```

---

## 4. Scheduler Flow

```mermaid
flowchart TD
    A["main()"] --> B["Load .env config"]
    B --> C["Init logger"]
    C --> D["Connect MariaDB"]
    D --> E["Init Google Sheets client"]
    E --> E2["Init Telegram notifier"]
    E2 --> F["Create SyncService"]
    F --> G["Run initial sync"]
    G --> H{"Sync OK?"}
    H -->|Yes| I["Log success"]
    H -->|No| J["Log error + send Telegram alert"]
    I --> K["Start 1h Ticker"]
    J --> K
    K --> L{"Event?"}
    L -->|"Tick"| M["Run sync"]
    M --> L
    L -->|"SIGINT/SIGTERM"| N["Graceful shutdown\nClose DB, stop ticker"]
```

---

## 5. Smart Upsert Strategy

The sync uses **smart upsert** instead of full replace to minimize API calls and avoid flickering:

```mermaid
flowchart TD
    A["Fetch products from MariaDB\n(deleted = 0 only)"] --> B["Read current sheet rows"]
    B --> C["Build map: item_id → row"]
    C --> D{"For each DB product"}
    D -->|"item_id exists in sheet"| E{"Data changed?"}
    E -->|Yes| F["Add to batch update"]
    E -->|No| G["Skip (no change)"]
    D -->|"item_id NOT in sheet"| H["Add to new rows list"]
    C --> I{"Remaining sheet rows\n(not in DB)"}
    I --> J["Add to delete list"]
    F --> K["Execute: BatchUpdate + Delete + Append"]
    H --> K
    J --> K
```

**API calls per sync cycle (worst case):**

| Call | Purpose | Count |
|------|---------|-------|
| `Spreadsheets.Values.Get` | Read existing rows | 1 |
| `Spreadsheets.Values.BatchUpdate` | Update changed rows | 1 |
| `Spreadsheets.BatchUpdate` | Delete removed rows | 1 |
| `Spreadsheets.Get` | Get sheet ID for delete | 1 |
| `Spreadsheets.Values.Append` | Insert new rows | 1 |
| **Total (worst case)** | | **5** |

**Google Sheets API free quota**: 300 requests/min per project, 60 requests/min per user.
At 1 sync/hour = ~5 calls/hour = ~120 calls/day — **well under the limit**.

---

## 6. Telegram Alert Flow

When a sync fails (MariaDB unreachable, Sheets API error, etc.), the service sends a Telegram message.

**Setup (one-time):**

| # | Action | Where | Details |
|---|--------|-------|---------|
| T1 | Create a Telegram Bot | Talk to [@BotFather](https://t.me/BotFather) → `/newbot` | Note the **Bot Token** |
| T2 | Get the **Chat ID** | Add the bot to a group or send it a message, then call `https://api.telegram.org/bot<TOKEN>/getUpdates` | Note the `chat.id` from the response |
| T3 | Set env vars | `.env` | `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` |

**How it works:**
- Simple HTTP POST to `https://api.telegram.org/bot<TOKEN>/sendMessage`
- No external library needed — just `net/http`
- Alert includes: timestamp, error message, service name
- If `TELEGRAM_BOT_TOKEN` is empty, alerting is silently disabled (optional feature)

---

## 7. Project Structure (New & Modified Files)

Existing code remains untouched unless marked **EDIT**.

```text
ospos-google-sheet-sync/
├── cmd/
│   └── sync/
│       └── main.go                        ← NEW  entry point (scheduler)
├── config/
│   └── config.go                          ← EDIT add MariaDB + GSheets + Telegram env vars
├── internal/
│   ├── entities/
│   │   └── product.go                     ← NEW  Product entity
│   ├── infrastructure/
│   │   └── mariadb/
│   │       └── connection.go              ← NEW  MariaDB connection pool
│   ├── adapters/
│   │   └── secondary/
│   │       ├── mariadb/
│   │       │   └── product/
│   │       │       └── repository.go      ← NEW  fetch products
│   │       ├── googlesheet/
│   │       │   └── sheet_writer.go        ← NEW  smart upsert to Google Sheet
│   │       └── telegram/
│   │           └── notifier.go            ← NEW  send alerts on failure
│   └── service/
│       └── sync/
│           ├── sync_service.go            ← NEW  orchestrates read → write → alert
│           ├── sync_inbound.go            ← NEW  port: SyncUseCase
│           └── sync_outbound.go           ← NEW  ports: ProductRepository, SheetWriter, Notifier
├── docker/
│   └── docker-compose.yml                 ← EDIT add sync service (optional)
├── secrets/
│   └── google-service-account.json        ← EXISTS (keep, gitignored)
├── .env                                   ← EDIT add MARIADB_* + GSHEET_* + TELEGRAM_* vars
└── go.mod                                 ← EDIT add mysql + google deps
```

---

## 8. Implementation Phases

### Phase A — Google Cloud Setup (manual, one-time)

| # | Action | Where | Details |
|---|--------|-------|---------|
| A1 | Create a Google Cloud project (or use existing) | [Google Cloud Console](https://console.cloud.google.com) | Any project name |
| A2 | Enable **Google Sheets API** | Console → APIs & Services → Library → search "Google Sheets API" → Enable | — |
| A3 | Create a **Service Account** | Console → IAM & Admin → Service Accounts → Create | Name: `ospos-sync` |
| A4 | Generate a **JSON key** | Service Account → Keys → Add Key → JSON | Save as `secrets/google-service-account.json` |
| A5 | Create the target **Google Sheet** | Google Sheets | Note the **Spreadsheet ID** from the URL: `https://docs.google.com/spreadsheets/d/{SPREADSHEET_ID}/edit` |
| A6 | **Share** the Google Sheet with the Service Account email | Sheet → Share → paste `ospos-sync@<project>.iam.gserviceaccount.com` as **Editor** | Required for write access |

> If `secrets/google-service-account.json` already exists and the Sheets API is already enabled, skip A1–A4.

### Phase B — MariaDB Docker Setup

| # | Action | Where | Details |
|---|--------|-------|---------|
| B1 | Identify the MariaDB container's Docker **network** | `docker inspect <mariadb-container>` | Note the network name and IP, or the container name for DNS |
| B2 | Create a **read-only sync user** in MariaDB | Run `script/setup_sync_user/setup_sync_user.sh` | Grants `SELECT` on `ospos.ospos_items` and `ospos.ospos_item_quantities` only |
| B3 | Verify connectivity from host | `mysql -h 127.0.0.1 -P 3306 -u sync_user -p -e "SELECT 1"` | Ensure the port is exposed or the Go app joins the same Docker network |

> If the Go sync service runs **on the host** (not in Docker), MariaDB must expose port 3306. If it runs in Docker, attach it to the same network and use the container name as hostname.

### Phase C — Telegram Bot Setup (manual, one-time)

| # | Action | How | Details |
|---|--------|-----|---------|
| C1 | Open Telegram and search for **@BotFather** | Telegram app or [t.me/BotFather](https://t.me/BotFather) | — |
| C2 | Send `/newbot` to BotFather | Follow the prompts: give a name and username | BotFather replies with a **Bot Token** like `123456:ABC-DEF...` |
| C3 | Create a **group** for alerts (or use a private chat) | Telegram → New Group → add your bot | Name it e.g. "OSPOS Sync Alerts" |
| C4 | Send a command mentioning your bot in the group | e.g. `/start @your_bot_username` | Needed because bots have Group Privacy enabled by default and ignore plain messages |
| C5 | Get the **Chat ID** | Open in browser: `https://api.telegram.org/bot<TOKEN>/getUpdates` | Find `"chat":{"id":-123456789}` in the JSON response. Group IDs are negative numbers |
| C6 | Set env vars in `.env` | `TELEGRAM_BOT_TOKEN=123456:ABC-DEF...` and `TELEGRAM_CHAT_ID=-123456789` | If left empty, Telegram alerting is silently disabled |

### Phase D — Configuration

Add these environment variables to `.env`:

| Variable | Description |
|----------|-------------|
| `MARIADB_HOST` | MariaDB host (e.g. `127.0.0.1` or container name) |
| `MARIADB_PORT` | MariaDB port (default `3306`) |
| `MARIADB_USER` | Read-only sync user (e.g. `sync_user`) |
| `MARIADB_PASS` | Password for sync user |
| `MARIADB_DATABASE` | Database name (`ospos`) |
| `GSHEET_CREDENTIALS_FILE` | Path to service account JSON (`secrets/google-service-account.json`) |
| `GSHEET_SPREADSHEET_ID` | Spreadsheet ID from the Google Sheet URL |
| `GSHEET_SHEET_NAME` | Sheet tab name (e.g. `Products`) |
| `SYNC_INTERVAL` | Sync frequency (e.g. `1h`) |
| `TELEGRAM_BOT_TOKEN` | Telegram Bot API token (optional — empty disables alerts) |
| `TELEGRAM_CHAT_ID` | Telegram chat/group ID for alerts |

### Phase E — Go Implementation

| # | What | Description |
|---|------|-------------|
| E1 | Add dependencies | `go-sql-driver/mysql`, `google.golang.org/api/sheets/v4`, `google.golang.org/api/option` |
| E2 | Product entity | Struct representing a joined row from `ospos_items` + `ospos_item_quantities` |
| E3 | MariaDB connection | Open `*sql.DB` using `go-sql-driver/mysql` with config from `.env` |
| E4 | MariaDB product repository | Query `ospos_items LEFT JOIN ospos_item_quantities`, grouped by `item_id`, filtered by `deleted = 0` |
| E5 | Google Sheets writer | Smart upsert: read existing → compare by `item_id` → batch update changed, append new, delete removed |
| E6 | Telegram notifier | HTTP POST to Bot API on sync failure; silently disabled when token is empty |
| E7 | Sync service | Orchestrate: fetch → upsert → alert on error. Implements `SyncUseCase` port |
| E8 | Entry point `cmd/sync/main.go` | Load config → init logger → connect MariaDB → init Sheets + Telegram → wire service → initial sync → ticker → graceful shutdown |

### Phase F — Testing & Validation

| # | Action | How |
|---|--------|-----|
| F1 | Unit test MariaDB repo | Use `sqlmock` or a test MariaDB container |
| F2 | Unit test Sheet writer | Mock the Sheets API client |
| F3 | Unit test Telegram notifier | Mock HTTP client |
| F4 | Integration test | Run the sync service with real `.env`, verify Google Sheet is populated |
| F5 | Verify 1-hour cycle | Set `SYNC_INTERVAL=10s` for quick test, observe two syncs in logs |
| F6 | Verify Telegram alert | Temporarily break MariaDB connection, check Telegram message arrives |

### Phase G — Docker Deployment (optional)

Add a `Dockerfile.sync` and a sync service entry to `docker/docker-compose.yml`, attached to the same Docker network as the MariaDB container.

---

## 9. Google Sheet Column Mapping

| Column | Source | Type |
|--------|--------|------|
| Item ID | `ospos_items.item_id` | int |
| Name | `ospos_items.name` | string |
| Category | `ospos_items.category` | string |
| Description | `ospos_items.description` | string |
| Cost Price | `ospos_items.cost_price` | decimal |
| Unit Price | `ospos_items.unit_price` | decimal |
| Stock Qty | `SUM(ospos_item_quantities.quantity)` | decimal |

---

## 10. Key Design Decisions

| Decision | Choice | Reason |
|----------|--------|--------|
| Sync strategy | **Smart Upsert** (read sheet → update changed, insert new, delete soft-deleted by `item_id`) | Minimal API calls; no flicker; preserves manual formatting |
| Auth method | **Service Account** (not OAuth2) | Server-to-server, no browser login needed |
| Scheduler | **`time.Ticker` in Go** | No external cron needed; runs in-process; graceful shutdown |
| DB driver | `go-sql-driver/mysql` | Standard Go driver for MySQL/MariaDB; widely maintained |
| Sheets SDK | `google.golang.org/api/sheets/v4` | Official Google SDK; works with service account |
| Alerting | **Telegram Bot API** (optional) | Free, instant, no library needed — just HTTP POST |
| Separate `cmd/sync` | Yes | Keeps sync decoupled from the existing REST API (`cmd/api`) |

---

## 11. Risk & Mitigation

| Risk | Impact | Mitigation |
|------|--------|------------|
| MariaDB container not reachable | Sync fails | Log error; send Telegram alert; ticker retries next cycle |
| Google Sheets API error | Write fails | Log error; send Telegram alert; retry next cycle |
| Google Sheets API quota | Write throttled | Smart upsert uses ~5 calls/sync, ~120 calls/day — well under 300 req/min free quota |
| Service Account key leaked | Unauthorized sheet access | `.gitignore` the `secrets/` dir; rotate key periodically |
| Sheet shared link too broad | Public data exposure | Share only with the SA email; don't use "Anyone with the link" |
| Telegram bot token leaked | Spam via bot | `.gitignore` `.env`; keep token in env vars only |
| Large product catalog in future | Slow sync, Sheets row limit | ~450 items × 14 cols = 6,300 cells — no concern at current scale |
