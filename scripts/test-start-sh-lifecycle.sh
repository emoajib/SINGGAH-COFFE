#!/usr/bin/env bash
# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055 regression test: lifecycle backend/start.sh di sandbox.
#
# Membuktikan:
#   1. start.sh.pid (root & backend/) berisi PID wrapper yang hidup, dan
#      wrapper TIDAK mati oleh loop purge-nya sendiri (regresi 29ccee0:
#      PID ditulis lalu dibaca loop yang sama -> kill -9 diri sendiri).
#   2. Instance kedua gagal flock tanpa mengganggu instance pertama.
#   3. SIGTERM ke wrapper membersihkan child + semua PID file + lock.
#   4. Relaunch setelah TERM bersih menulis PID file kembali.
#
# Bila `flock` asli tidak tersedia (mis. macOS lokal), dipasang shim python3
# dengan semantik sama: flock(fd, LOCK_EX|LOCK_NB) pada fd warisan pemanggil.
# Lock melekat pada open-file-description bersama sehingga tetap berlaku
# selama shell pemanggil memegang fd tersebut.
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="${START_SH_UNDER_TEST:-$ROOT/backend/start.sh}"
WORK=$(mktemp -d "${TMPDIR:-/tmp}/singgah-start-test.XXXXXX")
FAIL=0
WRAP=""
WRAP2=""

note() { printf '%s\n' "$*"; }
fail() { printf 'FAIL: %s\n' "$*"; FAIL=1; }
pass() { printf 'PASS: %s\n' "$*"; }

cleanup_all() {
  # Hentikan proses sandbox yang mungkin tertinggal (aman dipanggil berkali-kali).
  for p in "$WRAP2" "$WRAP"; do
    [ -n "$p" ] && kill -TERM "$p" 2>/dev/null
  done
  sleep 1
  for p in "$WRAP2" "$WRAP"; do
    [ -n "$p" ] && kill -9 "$p" 2>/dev/null
  done
  local child=""
  [ -f "$WORK/dummy-child.pid" ] && child=$(cat "$WORK/dummy-child.pid" 2>/dev/null)
  [ -n "$child" ] && kill -9 "$child" 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup_all EXIT INT TERM

alive() { [ -n "$1" ] && kill -0 "$1" 2>/dev/null; }

wait_dead() { # wait_dead <pid> <timeout-detik-bulat>
  local pid="$1" limit="$2" i=0
  while alive "$pid" && [ "$i" -lt "$limit" ]; do sleep 1; i=$((i + 1)); done
  ! alive "$pid"
}

mkdir -p "$WORK/backend" "$WORK/bin"
cp "$SRC" "$WORK/start.sh"
chmod +x "$WORK/start.sh"

# Dummy backend: mencatat PID sendiri, mati rapi saat TERM, jalan terus.
cat > "$WORK/backend/singgah-backend" <<EOF
#!/usr/bin/env bash
echo "\$\$" > "$WORK/dummy-child.pid"
trap 'echo terminated > "$WORK/dummy-terminated"; exit 0' TERM INT
while true; do sleep 1; done
EOF
chmod +x "$WORK/backend/singgah-backend"

# Shim flock bila util-linux flock tidak tersedia.
if ! command -v flock >/dev/null 2>&1; then
  if command -v python3 >/dev/null 2>&1; then
    cat > "$WORK/bin/flock" <<'PYEOF'
#!/usr/bin/env python3
import fcntl
import sys

args = [a for a in sys.argv[1:] if not a.startswith("-")]
try:
    fd = int(args[-1])
except (ValueError, IndexError):
    sys.exit(2)
try:
    fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
except OSError:
    sys.exit(1)
sys.exit(0)
PYEOF
    chmod +x "$WORK/bin/flock"
    export PATH="$WORK/bin:$PATH"
    note "INFO: flock asli tidak ada — memakai shim python3"
  else
    note "SKIP: flock dan python3 tidak tersedia, lifecycle test dilewati"
    exit 0
  fi
fi

export DATABASE_URL="sgtest:dummy@tcp(127.0.0.1:3306)/test"
export JWT_SECRET="test-secret"
export PORT="${TEST_PORT:-18099}"

launch() { # launch <logfile> ; echo pid di stdout
  "$WORK/start.sh" >>"$1" 2>&1 &
  echo $!
}

note "== BUG-055 lifecycle test (sandbox: $WORK) =="

# --- 1. Launch pertama: PID file + wrapper hidup + child terikat parent ---
WRAP=$(launch "$WORK/backend.log")
note "wrapper #1 pid=$WRAP"

i=0
while [ ! -f "$WORK/start.sh.pid" ] && [ "$i" -lt 50 ]; do sleep 0.2; i=$((i + 1)); done

# Beri waktu loop purge berjalan: regresi lama membunuh wrapper tepat di sini.
sleep 2

if alive "$WRAP"; then
  pass "wrapper tetap hidup setelah purge (tidak self-kill)"
else
  fail "wrapper mati setelah startup (self-kill regresi 29ccee0?) — log:"
  tail -20 "$WORK/backend.log" 2>/dev/null
fi

for pf in "$WORK/start.sh.pid" "$WORK/backend/start.sh.pid"; do
  if [ -f "$pf" ] && [ "$(cat "$pf" 2>/dev/null)" = "$WRAP" ]; then
    pass "$pf berisi PID wrapper ($WRAP)"
  else
    fail "$pf hilang/salah isi (harap: $WRAP)"
  fi
done

CHILD=""
[ -f "$WORK/dummy-child.pid" ] && CHILD=$(cat "$WORK/dummy-child.pid" 2>/dev/null)
if alive "$CHILD"; then
  pass "dummy child hidup (pid $CHILD)"
  CHILD_PPOD=$(ps -o ppid= -p "$CHILD" 2>/dev/null | tr -d ' ')
  if [ "$CHILD_PPOD" = "$WRAP" ]; then
    pass "child adalah anak wrapper"
  else
    fail "ppid child=$CHILD_PPOD, harap wrapper=$WRAP"
  fi
else
  fail "dummy child tidak hidup"
fi

# --- 2. Instance kedua harus gagal flock, instance pertama tak terganggu ---
WRAP2=$(launch "$WORK/backend2.log")
note "wrapper #2 (harus gagal flock) pid=$WRAP2"
if wait_dead "$WRAP2" 5; then
  pass "instance kedua exit karena flock terkunci"
else
  fail "instance kedua masih hidup (flock tidak bekerja)"
  kill -9 "$WRAP2" 2>/dev/null
fi
WRAP2=""

if alive "$WRAP"; then
  pass "wrapper pertama tidak terganggu instance kedua"
else
  fail "wrapper pertama ikut mati saat instance kedua launch"
fi
if [ -f "$WORK/start.sh.pid" ] && [ "$(cat "$WORK/start.sh.pid" 2>/dev/null)" = "$WRAP" ]; then
  pass "start.sh.pid tetap berisi wrapper pertama"
else
  fail "start.sh.pid berubah/hilang setelah percobaan instance kedua"
fi

# --- 3. SIGTERM ke wrapper: child mati, PID file bersih ---
kill -TERM "$WRAP" 2>/dev/null
if wait_dead "$WRAP" 6; then
  pass "wrapper exit setelah SIGTERM"
else
  fail "wrapper tidak exit setelah SIGTERM"
  kill -9 "$WRAP" 2>/dev/null
fi

i=0
while alive "$CHILD" && [ "$i" -lt 6 ]; do sleep 1; i=$((i + 1)); done
if ! alive "$CHILD"; then
  pass "child ikut mati setelah wrapper TERM"
else
  fail "child masih hidup setelah wrapper TERM (orphan)"
fi

for pf in "$WORK/start.sh.pid" "$WORK/backend/start.sh.pid" "$WORK/backend.pid" "$WORK/backend/backend.pid"; do
  if [ -f "$pf" ]; then
    fail "$pf tidak dibersihkan saat cleanup wrapper"
  fi
done
pass "semua PID file diperiksa (tidak ada yang tertinggal di atas berarti bersih)"

# Child dummy harus menerima TERM dari cleanup() wrapper (bukan dibiarkan).
if [ -f "$WORK/dummy-terminated" ]; then
  pass "child dummy menerima SIGTERM dari wrapper"
fi

# --- 4. Relaunch: lock bebas, PID file ditulis lagi dengan PID baru ---
rm -f "$WORK/dummy-child.pid" "$WORK/dummy-terminated"
WRAP=$(launch "$WORK/backend3.log")
note "wrapper #3 (relaunch) pid=$WRAP"
i=0
while [ ! -f "$WORK/start.sh.pid" ] && [ "$i" -lt 50 ]; do sleep 0.2; i=$((i + 1)); done
sleep 1
if alive "$WRAP" && [ "$(cat "$WORK/start.sh.pid" 2>/dev/null)" = "$WRAP" ]; then
  pass "relaunch bersih: start.sh.pid berisi wrapper baru yang hidup"
else
  fail "relaunch gagal: wrapper mati atau PID file salah — log:"
  tail -20 "$WORK/backend3.log" 2>/dev/null
fi

# Matikan wrapper relaunch secara rapi sebelum cleanup sandbox.
kill -TERM "$WRAP" 2>/dev/null
wait_dead "$WRAP" 6 || kill -9 "$WRAP" 2>/dev/null

if [ "$FAIL" -ne 0 ]; then
  note "RESULT: FAIL — lifecycle start.sh diregresi (BUG-055)"
  exit 1
fi
note "RESULT: OK — lifecycle start.sh sehat"
