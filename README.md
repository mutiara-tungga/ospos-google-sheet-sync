# 🔄 OSPOS Google Sheet Sync

A Go service that syncs active products (`deleted = 0`) from an **OSPOS MariaDB** Docker container to a **Google Sheet** on startup and every `1h`, with optional **Telegram** alerts on failure.

For the full architecture and diagrams, see [tech-plan/technical-plan-sync.md](tech-plan/technical-plan-sync.md).

---

## 🏗️ Architecture

The service follows a hexagonal layout:

```text
cmd/sync/main.go (Scheduler: startup + 1h ticker)
  └── internal/service/sync/ (SyncService)
        ├── internal/adapters/secondary/mariadb/product/  (reads ospos_items + ospos_item_quantities)
        ├── internal/adapters/secondary/googlesheet/      (Smart Upsert to Google Sheets)
        └── internal/adapters/secondary/telegram/         (failure alerts via Bot API)
```

### Sync Strategy (Smart Upsert)
Instead of clearing and rewriting the entire sheet on every run:
- **New** `item_id` → appended to the sheet
- **Changed** row → updated in place via `BatchUpdate`
- **Soft-deleted** (`deleted = 1`) or removed `item_id` → row deleted from the sheet

### Synced Columns
| Column | Source |
|--------|--------|
| Item ID | `ospos_items.item_id` |
| Name | `ospos_items.name` |
| Category | `ospos_items.category` |
| Description | `ospos_items.description` |
| Cost Price | `ospos_items.cost_price` |
| Unit Price | `ospos_items.unit_price` |
| Stock Qty | `SUM(ospos_item_quantities.quantity)` |

---

## 📦 Prerequisites

- **Go 1.24+** (auto-managed via `go.mod` toolchain)
- **MariaDB** running in Docker with the `ospos` database
- **Google Cloud Service Account** JSON key with **Google Sheets API** enabled
- *(Optional)* **Telegram Bot** for failure notifications

---

## 🚀 Setup

### 1. Create Read-Only MariaDB User

Set `MARIADB_PASS` in `.env`, then run the helper script in `script/setup_sync_user/setup_sync_user.sh` to create `sync_user` with `SELECT` access only on `ospos.ospos_items` and `ospos.ospos_item_quantities`:

```sh
# If MariaDB is running in Docker (no local mysql CLI needed):
MARIADB_CONTAINER=<your-mariadb-container> bash script/setup_sync_user/setup_sync_user.sh

# Or if mysql CLI is installed locally:
bash script/setup_sync_user/setup_sync_user.sh
```

*(Optionally override `MARIADB_PASS=<password>`, `DB_ADMIN_USER=root`, or `DB_ADMIN_PASS=<root-pass>` inline.)*

### 2. Google Sheets Setup

1. In [Google Cloud Console](https://console.cloud.google.com), enable **Google Sheets API**.
2. Create a **Service Account**, generate a JSON key, and save it to `secrets/google-service-account.json`.
3. Open your target Google Sheet and **Share** it with the Service Account email (`client_email` in the JSON) as **Editor**.
4. Copy the **Spreadsheet ID** from the sheet URL:
   `https://docs.google.com/spreadsheets/d/<SPREADSHEET_ID>/edit`

### 3. Telegram Alert Setup (Optional)

1. Open Telegram and message **@BotFather** → send `/newbot` and follow the prompts to get your **Bot Token**.
2. Create a Telegram group (or use an existing one) and add your bot to the group.
3. In the group, send a command mentioning your bot so it receives the update (Group Privacy is enabled by default):
   ```text
   /start @your_bot_username
   ```
4. Open `https://api.telegram.org/bot<TOKEN>/getUpdates` in your browser and copy `"chat":{"id":...}` (negative number for groups, e.g. `-1001234567890`).

*(Leave `TELEGRAM_BOT_TOKEN` empty to disable Telegram alerts.)*

### 4. Configure Environment Variables

Copy `env.example` to `.env` and fill in your values:

```sh
cp env.example .env
```

```env
# MariaDB (OSPOS, read-only)
MARIADB_HOST=127.0.0.1
MARIADB_PORT=3306
MARIADB_USER=sync_user
MARIADB_PASS=<password>
MARIADB_DATABASE=ospos
MARIADB_MAX_OPEN_CONNS=5
MARIADB_MAX_IDLE_CONNS=2
MARIADB_CONN_MAX_LIFETIME=5m

# Log file (relative to the working directory)
LOG_FILE_PATH=logs/sync.log

# Google Sheets
GSHEET_CREDENTIALS_FILE=secrets/google-service-account.json
GSHEET_SPREADSHEET_ID=<your-spreadsheet-id>
GSHEET_SHEET_NAME=Products

# Sync
SYNC_INTERVAL=1h

# Telegram Alerts (optional)
TELEGRAM_BOT_TOKEN=<bot-token>
TELEGRAM_CHAT_ID=<chat-id>
```

---

## ▶️ Running

```sh
make run-sync
```

Or directly:

```sh
go run ./cmd/sync
```

The service will:
1. Run an initial sync immediately on startup.
2. Sync again every `SYNC_INTERVAL` (default `1h`).
3. Send a Telegram alert if a sync fails (when configured).
4. Shut down gracefully on `SIGINT` / `SIGTERM`.
