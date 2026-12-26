#!/usr/bin/env bash
# Vetted by AI - Manual Review Required by Senior Engineer/Manager
# ==============================================================================
# Singgah POS Watchdog - Automated Process Monitor & Auto-Recovery
# Dipanggil via cPanel Cron Job setiap 5 atau 10 menit:
# */5 * * * * /bin/bash /home/sosb4282/singgah-pos/scripts/watchdog.sh >/dev/null 2>&1
# ==============================================================================
set -u

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJ_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
LOG_FILE="$PROJ_DIR/logs/watchdog.log"
PORT="8080"

mkdir -p "$PROJ_DIR/logs"

# 1. Cek endpoint lokal health dengan timeout + retry 3x agar lag DB singkat
# di shared hosting tidak memicu kill -9 palsu (BUG-054).
check_health() {
    curl -s -o /dev/null -w "%{http_code}" --connect-timeout 3 --max-time 5 "http://localhost:${PORT}/health" 2>/dev/null || echo "000"
}

HEALTH="000"
for attempt in 1 2 3; do
    HEALTH=$(check_health)
    if [ "$HEALTH" = "200" ]; then
        exit 0
    fi
    [ "$attempt" -lt 3 ] && sleep 2
done

# 2. Jika health tetap gagal 3x berturut-turut, catat insiden dan lakukan recovery
echo "[$(date '+%Y-%m-%d %H:%M:%S')] [WARN] Backend unhealth/down (HTTP $HEALTH setelah 3x cek). Memulai auto-recovery..." >> "$LOG_FILE"

# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055: jangan berpacu dengan update-webhosting.sh yang sedang berjalan.
# Deploy menulis epoch mulai-deploy ke .deploy-in-progress sebelum menghentikan
# backend; selama marker berumur < 10 menit, watchdog keluar tanpa recovery
# (deploy yang gagal meninggalkan marker basi akan diabaikan setelah 10 menit).
DEPLOY_MARKER="$PROJ_DIR/.deploy-in-progress"
if [ -f "$DEPLOY_MARKER" ]; then
  MARKER_TS=$(cat "$DEPLOY_MARKER" 2>/dev/null || echo "")
  case "$MARKER_TS" in
    ''|*[!0-9]*) ;;
    *)
      MARKER_AGE=$(( $(date +%s) - MARKER_TS ))
      if [ "$MARKER_AGE" -ge 0 ] && [ "$MARKER_AGE" -lt 600 ]; then
        echo "[$(date '+%Y-%m-%d %H:%M:%S')] [INFO] Deploy sedang berjalan (marker umur ${MARKER_AGE}s) — auto-recovery dilewati." >> "$LOG_FILE"
        exit 0
      fi
      ;;
  esac
fi

cd "$PROJ_DIR"

# Matikan wrapper start.sh lebih dulu (supaya melepas flock backend.lock dan
# tidak me-respawn saat restart), baru bersihkan child singgah-backend.
stop_pidfile() {
    local pf="$1"
    if [ -f "$pf" ]; then
        OLD_PID=$(cat "$pf" 2>/dev/null || true)
        if [ -n "$OLD_PID" ]; then
            kill -TERM "$OLD_PID" 2>/dev/null || true
            sleep 2
            kill -9 "$OLD_PID" 2>/dev/null || true
        fi
        rm -f "$pf"
    fi
}

for f in "$PROJ_DIR/start.sh.pid" "$PROJ_DIR/backend/start.sh.pid" "$PROJ_DIR/backend/backend.pid" "$PROJ_DIR/backend.pid"; do
    stop_pidfile "$f"
done

# Jalankan backend via start.sh
if [ -f "$PROJ_DIR/start.sh" ]; then
    chmod +x "$PROJ_DIR/start.sh" 2>/dev/null || true
    setsid nohup ./start.sh >> "$PROJ_DIR/logs/backend.log" 2>&1 &
    disown 2>/dev/null || true
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [INFO] Backend restarted via start.sh (PID: $!)" >> "$LOG_FILE"
elif [ -f "$PROJ_DIR/backend/start.sh" ]; then
    chmod +x "$PROJ_DIR/backend/start.sh" 2>/dev/null || true
    setsid nohup ./backend/start.sh >> "$PROJ_DIR/logs/backend.log" 2>&1 &
    disown 2>/dev/null || true
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [INFO] Backend restarted via backend/start.sh (PID: $!)" >> "$LOG_FILE"
else
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [ERROR] start.sh tidak ditemukan!" >> "$LOG_FILE"
    exit 1
fi

NEW_HEALTH="000"
for _ in 1 2 3 4; do
    sleep 2
    NEW_HEALTH=$(check_health)
    [ "$NEW_HEALTH" = "200" ] && break
done
echo "[$(date '+%Y-%m-%d %H:%M:%S')] [INFO] Auto-recovery selesai, status baru: HTTP $NEW_HEALTH" >> "$LOG_FILE"
