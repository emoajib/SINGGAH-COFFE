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
LOG_FILE="$PROJ_DIR/logs/reconcile.log"

mkdir -p "$PROJ_DIR/logs"

ENV_FILE=""
if [ -f "$PROJ_DIR/backend/.env" ]; then
    ENV_FILE="$PROJ_DIR/backend/.env"
elif [ -f "$PROJ_DIR/.env" ]; then
    ENV_FILE="$PROJ_DIR/.env"
fi

if [ -z "$ENV_FILE" ]; then
    MSG="[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] .env tidak ditemukan di $PROJ_DIR/backend/.env maupun $PROJ_DIR/.env"
    echo "$MSG" >> "$LOG_FILE"
    echo "$MSG" >&2
    exit 1
fi

# Gunakan DATABASE_URL (format sama dengan update-webhosting.sh).
DB_URL=$(grep -E '^DATABASE_URL=' "$ENV_FILE" 2>/dev/null | head -n 1 | cut -d'=' -f2- || echo "")
DB_URL=$(echo "$DB_URL" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'$//")

if [ -z "$DB_URL" ]; then
    MSG="[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] DATABASE_URL tidak ditemukan di $ENV_FILE"
    echo "$MSG" >> "$LOG_FILE"
    echo "$MSG" >&2
    exit 1
fi

ATIDX=$(echo "$DB_URL" | awk '{print index($0,"@tcp(")}')
if [ "$ATIDX" -le 0 ]; then
    MSG="[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] Format DATABASE_URL tidak dikenali (diharapkan user:pass@tcp(host:port)/db)"
    echo "$MSG" >> "$LOG_FILE"
    echo "$MSG" >&2
    exit 1
fi

CREDS="${DB_URL:0:$((ATIDX-1))}"
HOSTPART=$(echo "$DB_URL" | sed "s/.*@tcp(//" | sed 's/).*//')
DB_USER=$(echo "$CREDS" | cut -d':' -f1)
DB_PASSWORD=$(echo "$CREDS" | cut -d':' -f2-)
DB_HOST=$(echo "$HOSTPART" | cut -d':' -f1)
DB_PORT=$(echo "$HOSTPART" | cut -d':' -f2)
DB_PORT="${DB_PORT:-3306}"
DB_NAME=$(echo "$DB_URL" | sed 's|.*/||' | sed 's|?.*||')

if [ -z "$DB_HOST" ] || [ -z "$DB_USER" ] || [ -z "$DB_NAME" ]; then
    MSG="[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] Komponen DATABASE_URL tidak lengkap"
    echo "$MSG" >> "$LOG_FILE"
    echo "$MSG" >&2
    exit 1
fi

# Satu koneksi read-only agar ringan di shared hosting.
ERR_FILE="$(mktemp)"
RESULT="$(MYSQL_PWD="$DB_PASSWORD" mysql \
    --host="$DB_HOST" \
    --port="$DB_PORT" \
    --user="$DB_USER" \
    --database="$DB_NAME" \
    --batch --skip-column-names 2>"$ERR_FILE" <<'SQL'
SELECT 'inv1_order_cashbook_diff',
       ROUND(COALESCE((SELECT SUM(total_amount) FROM orders WHERE deleted_at IS NULL AND status = 'Completed' AND payment_status = 'Paid'), 0)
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
    ERR_MSG="$(cat "$ERR_FILE" 2>/dev/null)"
    rm -f "$ERR_FILE"
    MSG="[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] Query rekonsiliasi gagal (exit $RC): $ERR_MSG"
    echo "$MSG" >> "$LOG_FILE"
    echo "$MSG" >&2
    exit "$RC"
fi
rm -f "$ERR_FILE"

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
