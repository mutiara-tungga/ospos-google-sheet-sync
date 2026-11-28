#!/usr/bin/env bash
set -euo pipefail

# Load .env if present
if [ -f .env ]; then
  set -a
  source .env
  set +a
fi

SYNC_USER="${MARIADB_USER:-sync_user}"
SYNC_PASS="${MARIADB_PASS:-${SYNC_DB_PASSWORD:-}}"
DB_NAME="${MARIADB_DATABASE:-ospos}"
DB_HOST="${MARIADB_HOST:-127.0.0.1}"
DB_PORT="${MARIADB_PORT:-3306}"
DB_ADMIN_USER="${DB_ADMIN_USER:-root}"
DB_CONTAINER="${MARIADB_CONTAINER:-}"

if [ -z "$SYNC_PASS" ]; then
  echo "Error: MARIADB_PASS is not set in .env (or pass via env: MARIADB_PASS=... bash $0)" >&2
  exit 1
fi

if [ -z "$DB_CONTAINER" ] && ! command -v mysql >/dev/null 2>&1; then
  echo "Error: 'mysql' command not found locally." >&2
  echo "Since you use Docker, run with your MariaDB container name:" >&2
  echo "  MARIADB_CONTAINER=<container_name> bash $0" >&2
  exit 1
fi

DB_ADMIN_PASS="${DB_ADMIN_PASS:-}"
if [ -z "$DB_ADMIN_PASS" ]; then
  read -rsp "Enter MariaDB admin (${DB_ADMIN_USER}) password: " DB_ADMIN_PASS
  echo
fi

SQL_COMMANDS=$(cat <<EOF
CREATE USER IF NOT EXISTS '${SYNC_USER}'@'%'
IDENTIFIED BY '${SYNC_PASS}';

GRANT SELECT ON ${DB_NAME}.ospos_items
TO '${SYNC_USER}'@'%';

GRANT SELECT ON ${DB_NAME}.ospos_item_quantities
TO '${SYNC_USER}'@'%';

FLUSH PRIVILEGES;
EOF
)

if [ -n "$DB_CONTAINER" ]; then
  echo "Creating user '${SYNC_USER}' in Docker container '${DB_CONTAINER}' (database: ${DB_NAME})..."
  printf '%s\n' "$SQL_COMMANDS" | docker exec -i -e MYSQL_PWD="$DB_ADMIN_PASS" "$DB_CONTAINER" \
    sh -c 'if command -v mariadb >/dev/null 2>&1; then exec mariadb -u "$1"; else exec mysql -u "$1"; fi' _ "$DB_ADMIN_USER"
else
  echo "Creating user '${SYNC_USER}' on ${DB_HOST}:${DB_PORT} (database: ${DB_NAME})..."
  printf '%s\n' "$SQL_COMMANDS" | MYSQL_PWD="$DB_ADMIN_PASS" mysql -h "$DB_HOST" -P "$DB_PORT" -u "$DB_ADMIN_USER"
fi

echo "Done! User '${SYNC_USER}' has been created with SELECT privileges."
