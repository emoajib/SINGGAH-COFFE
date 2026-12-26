#!/bin/bash
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# --- Robust .env loader -------------------------------------------------
# Do NOT `source "$SCRIPT_DIR/.env"`: the MySQL DSN contains shell
# metacharacters (@ $ ( ) & ? =) that make `source` abort with a syntax
# error, leaving DATABASE_URL/JWT_SECRET unset and crashing start-up.
# Parse KEY=value lines line-by-line so special characters are safe.
# Check both root and backend/ subfolder for .env
load_env_file() {
  if [ -f "$SCRIPT_DIR/.env" ]; then
    ENV_PATH="$SCRIPT_DIR/.env"
  elif [ -f "$SCRIPT_DIR/backend/.env" ]; then
    ENV_PATH="$SCRIPT_DIR/backend/.env"
  else
    return 0
  fi
  set -a
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in ''|\#*) continue ;; esac
    case "$line" in *=*) : ;; *) continue ;; esac
    name="${line%%=*}"
    value="${line#*=}"
    case "$value" in
      \"*\") value="${value#\"}"; value="${value%\"}" ;;
      \'*\') value="${value#\'}"; value="${value%\'}" ;;
    esac
    [ -n "$name" ] && export "$name=${value}" 2>/dev/null || true
  done < "$ENV_PATH"
  set +a
}
load_env_file

export PORT="${PORT:-8080}"
: "${DATABASE_URL:?DATABASE_URL harus di-set di backend/.env}"
: "${JWT_SECRET:?JWT_SECRET harus di-set di backend/.env}"
export NODE_ENV="${NODE_ENV:-production}"
export GIN_MODE="${GIN_MODE:-release}"

# Shared-hosting hardening: cap OS threads & memory to avoid the
# "fatal error: newosproc" crash under low ulimit -u (shared hosting).
export GOMAXPROCS=1
export GOMEMLIMIT=200MiB

# Vetted by AI - Manual Review Required by Senior Engineer/Manager
cd "$SCRIPT_DIR"

BIN_PATH=""
if [ -x "$SCRIPT_DIR/singgah-backend" ]; then
  BIN_PATH="$SCRIPT_DIR/singgah-backend"
elif [ -x "$SCRIPT_DIR/backend/singgah-backend" ]; then
  BIN_PATH="$SCRIPT_DIR/backend/singgah-backend"
else
  echo "ERROR: singgah-backend binary not found in $SCRIPT_DIR or $SCRIPT_DIR/backend" >&2
  exit 1
fi

# --- flock: mencegah double instance (hindari EADDRINUSE fatal) ---
LOCK_FILE="$SCRIPT_DIR/backend.lock"
exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] ERROR: backend sudah berjalan (flock terkunci di $LOCK_FILE)" >&2
  exit 1
fi
# Kill any lingering process on port 8080 (pidfile dari start sebelumnya).
# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055: loop purge HARUS berjalan SEBELUM start.sh.pid ditulis (di bawah).
# Pada rilis 29ccee0 PID wrapper ditulis lebih dulu, lalu loop ini membaca
# file yang sama, melakukan kill -9 ke PID sendiri, dan menghapusnya sebelum
# child sempat start (self-kill). Guard OLD_PID == $$ adalah defense-in-depth.
for f in "$SCRIPT_DIR/backend/backend.pid" "$SCRIPT_DIR/backend.pid" "$SCRIPT_DIR/start.sh.pid"; do
  if [ -f "$f" ]; then
    OLD_PID=$(cat "$f" 2>/dev/null)
    if [ -n "$OLD_PID" ] && [ "$OLD_PID" != "$$" ]; then
      kill -9 "$OLD_PID" 2>/dev/null || true
    fi
    rm -f "$f"
  fi
done

# Catat PID wrapper start.sh agar deploy/watchdog dapat menghentikan loop
# sebelum respawn, sehingga backend.lock (flock) tidak tertahan proses lama.
# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
echo "$$" > "$SCRIPT_DIR/start.sh.pid" 2>/dev/null || true
echo "$$" > "$SCRIPT_DIR/backend/start.sh.pid" 2>/dev/null || true

# Vetted by AI - Manual Review Required by Senior Engineer/Manager
# Menunggu port benar-benar bebas (max 10 detik) hanya pada start awal,
# tidak diulang setiap restart karena binary sendiri pakai SO_REUSEADDR.
echo "[$(date '+%Y-%m-%d %H:%M:%S')] Menunggu port ${PORT} bebas..."
for i in $(seq 1 10); do
  if ! lsof -i :"${PORT}" -t >/dev/null 2>&1; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Port ${PORT} bebas. Melanjutkan startup..."
    break
  fi
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] Port ${PORT} masih terpakai, tunggu ${i}s..."
  sleep 1
done

# --- Restart loop dengan backoff exponential + restart budget ---
# Shared hosting: crash tidak boleh menyebabkan mati permanen. Loop ini
# menangani crash; watchdog (cron) menangani hang. Tidak ada go func
# per request di dalam binary — semua worker bounded (psak worker, rate limiter).
CHILD_PID=""
RESTART_COUNT=0
RESTART_WINDOW_START=$(date +%s)
MAX_RESTARTS=10        # maks restart per window
WINDOW_SECONDS=600     # 10 menit
BASE_BACKOFF=3         # detik
MAX_BACKOFF=30         # detik

calculate_backoff() {
  local count="$1"
  local exp=$((count - 1))
  local backoff=$BASE_BACKOFF
  while [ "$exp" -gt 0 ]; do
    backoff=$((backoff * 2))
    exp=$((exp - 1))
    [ "$backoff" -gt "$MAX_BACKOFF" ] && backoff=$MAX_BACKOFF
  done
  echo "$backoff"
}

cleanup() {
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] Terminating Singgah Backend (child PID: $CHILD_PID)..."
  if [ -n "$CHILD_PID" ]; then
    kill -TERM "$CHILD_PID" 2>/dev/null || true
    for _ in 1 2; do
      kill -0 "$CHILD_PID" 2>/dev/null || break
      sleep 1
    done
    kill -9 "$CHILD_PID" 2>/dev/null || true
  fi
  rm -f "$SCRIPT_DIR/backend.pid" "$SCRIPT_DIR/backend/backend.pid" \
        "$SCRIPT_DIR/start.sh.pid" "$SCRIPT_DIR/backend/start.sh.pid" 2>/dev/null || true
  exit 0
}
trap cleanup SIGTERM SIGINT SIGHUP

while true; do
  # Restart budget: reset window tiap WINDOW_SECONDS
  NOW=$(date +%s)
  if [ $((NOW - RESTART_WINDOW_START)) -gt "$WINDOW_SECONDS" ]; then
    RESTART_COUNT=0
    RESTART_WINDOW_START=$NOW
  fi

  if [ "$RESTART_COUNT" -ge "$MAX_RESTARTS" ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Terlalu banyak restart ($RESTART_COUNT per $WINDOW_SECONDS detik). Jeda 60 detik untuk mencegah fork-storm..." >&2
    sleep 60
    RESTART_COUNT=0
    RESTART_WINDOW_START=$(date +%s)
  fi

  echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting Singgah Backend ($BIN_PATH) (restart #$RESTART_COUNT)..."

  "$BIN_PATH" "$@" &
  CHILD_PID=$!
  echo "$CHILD_PID" > "$SCRIPT_DIR/backend.pid" 2>/dev/null || true
  echo "$CHILD_PID" > "$SCRIPT_DIR/backend/backend.pid" 2>/dev/null || true

  wait "$CHILD_PID"
  EXIT_CODE=$?
  RESTART_COUNT=$((RESTART_COUNT + 1))

  BACKOFF=$(calculate_backoff "$RESTART_COUNT")
  echo "[$(date '+%Y-%m-%d %H:%M:%S')] Backend stopped with exit code $EXIT_CODE. Restarting in ${BACKOFF} seconds..." >&2
  sleep "$BACKOFF"
done

