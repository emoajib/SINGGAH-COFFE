#!/usr/bin/env bash
# Vetted by AI - Manual Review Required by Senior Engineer/Manager
# ==============================================================================
# Singgah POS — Rekonsiliasi Invariant Harian (Read-Only, Shared-Hosting Safe)
# Dipanggil manual atau via cron harian (mis. 03:30 WIB):
# 30 3 * * * /bin/bash /home/sosb4282/singgah-pos/scripts/reconcile-invariants.sh >/dev/null 2>&1
# ==============================================================================
set -u

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJ_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$PROJ_DIR/.env"
LOG_FILE="$PROJ_DIR/logs/reconcile.log"

mkdir -p "$PROJ_DIR/logs"

if [ ! -f "$ENV_FILE" ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] .env tidak ditemukan di $ENV_FILE" >> "$LOG_FILE"
    exit 1
fi

get_env() {
    grep -E "^$1=" "$ENV_FILE" | head -n 1 | cut -d '=' -f2- | tr -d '"' | tr -d "'"
}

DB_HOST="$(get_env DB_HOST)"
DB_PORT="$(get_env DB_PORT)"
DB_USER="$(get_env DB_USER)"
DB_PASSWORD="$(get_env DB_PASSWORD)"
DB_NAME="$(get_env DB_NAME)"
[ -z "$DB_PORT" ] && DB_PORT="3306"

if [ -z "$DB_HOST" ] || [ -z "$DB_USER" ] || [ -z "$DB_NAME" ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] Konfigurasi DB belum lengkap di .env" >> "$LOG_FILE"
    exit 1
fi

# Gunakan satu koneksi read-only agar ringan di shared hosting.
RESULT="$(MYSQL_PWD="$DB_PASSWORD" mysql \
    --host="$DB_HOST" \
    --port="$DB_PORT" \
    --user="$DB_USER" \
    --database="$DB_NAME" \
    --batch --skip-column-names <<'SQL'
SELECT 'inv1_order_cashbook_diff',
       ROUND(COALESCE((SELECT SUM(total_amount) FROM orders WHERE deleted_at IS NULL AND payment_status = 'Paid'), 0)
           - COALESCE((SELECT SUM(amount) FROM cash_books WHERE deleted_at IS NULL AND reference LIKE 'order:%' AND type = 'income'), 0));

SELECT 'inv2_expense_cashbook_diff',
       ROUND(COALESCE((SELECT SUM(amount) FROM expenses WHERE deleted_at IS NULL), 0)
           - COALESCE((SELECT SUM(amount) FROM cash_books WHERE deleted_at IS NULL AND reference LIKE 'expense:%' AND type = 'expense'), 0));

SELECT 'inv5_cashbook_internal_exchange_net',
       ROUND(COALESCE((SELECT SUM(CASE WHEN type = 'income' THEN amount ELSE -amount END)
                       FROM cash_books WHERE deleted_at IS NULL AND reference LIKE 'exchange:%'), 0));

SELECT 'inv6_outbox_pending_stale_1h',
       COUNT(*)
FROM psak_event_outboxes
WHERE status = 'pending'
  AND created_at < (NOW() - INTERVAL 1 HOUR);

SELECT 'inv_negative_stock',
       COUNT(*)
FROM ingredients
WHERE deleted_at IS NULL
  AND (current_stock < 0 OR kedai_stock < 0 OR warehouse_stock < 0);
SQL
)"
RC=$?
if [ "$RC" -ne 0 ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] Query rekonsiliasi gagal (exit $RC)" >> "$LOG_FILE"
    exit "$RC"
fi

TS="$(date '+%Y-%m-%d %H:%M:%S')"
HAS_DIFF=0
while IFS=$'\t' read -r key val; do
    [ -z "$key" ] && continue
    if [ "${val:-0}" != "0" ]; then
        echo "[$TS] [WARN] $key = $val" >> "$LOG_FILE"
        HAS_DIFF=1
    fi
done <<< "$RESULT"

if [ "$HAS_DIFF" -eq 0 ]; then
    echo "[$TS] [OK] Semua invariant = 0" >> "$LOG_FILE"
fi
echo "$RESULT"
exit 0
