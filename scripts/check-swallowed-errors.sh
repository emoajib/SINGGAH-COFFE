#!/usr/bin/env bash
# =============================================================================
# check-swallowed-errors.sh — Guard anti-regresi BUG-041 / BUG-044 / BUG-045
#
# Masalah: kegagalan operasi kritis (migrasi SQL, dump/restore DB, ekstraksi
# deploy) pernah ditelan `2>/dev/null` sehingga deploy "sukses" padahal tabel
# atau kolom tidak pernah dibuat. Diagnosis jadi berjam-jam.
#
# Aturan:
#   Baris yang menjalankan operasi DB/migrasi/deploy KRITIS tidak boleh
#   membuang stderr. Bila terpaksa (probe opsional), beri komentar:
#       # stderr-ok: <alasan>
#
# Cakupan: update-webhosting.sh, backend/start.sh, scripts/*.sh
#
# Exit non-zero = ada pembuangan stderr pada operasi kritis → CI gagal.
# =============================================================================
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

TARGETS=()
[ -f "$ROOT/update-webhosting.sh" ] && TARGETS+=("$ROOT/update-webhosting.sh")
[ -f "$ROOT/backend/start.sh" ] && TARGETS+=("$ROOT/backend/start.sh")
while IFS= read -r f; do TARGETS+=("$f"); done < <(ls "$ROOT/scripts/"*.sh 2>/dev/null)

# Operasi yang kegagalannya TIDAK boleh disembunyikan:
#   tulis/baca DB, dump/restore, migrasi, ekstraksi deploy, build & test.
# Listing file (ls/du/head/find) TIDAK termasuk — kegagalannya tidak merusak state.
CRITICAL_RE='(mysql|mariadb|mysqldump|psql|pg_dump|migrat|CREATE[[:space:]]+TABLE|ALTER[[:space:]]+TABLE|tar[[:space:]]+-?[xz]|gitleaks|npm[[:space:]]+ci|go[[:space:]]+(test|build))'

violations=0
checked=0

echo "== Swallowed-error guard (operasi kritis) =="

for f in "${TARGETS[@]}"; do
  [ -f "$f" ] || continue
  rel="${f#"$ROOT"/}"
  # Lewati script guard ini sendiri (berisi pola sebagai data, bukan eksekusi)
  case "$rel" in
    scripts/check-swallowed-errors.sh|scripts/check-constraints.sh|scripts/check-rbac-hardcode.sh|scripts/check-model-migration.sh) continue ;;
  esac

  while IFS= read -r hit; do
    lineno="${hit%%:*}"
    content="${hit#*:}"
    checked=$((checked + 1))

    # Sudah dijustifikasi
    if echo "$content" | grep -q "stderr-ok:"; then
      continue
    fi
    prev=$((lineno - 1))
    if [ "$prev" -ge 1 ] && sed -n "${prev}p" "$f" | grep -q "stderr-ok:"; then
      continue
    fi

    echo "   [VIOLATION] $rel:$lineno"
    echo "      $(echo "$content" | xargs)"
    violations=$((violations + 1))
  done < <(grep -nE '2>[[:space:]]*/dev/null' "$f" 2>/dev/null | grep -E "$CRITICAL_RE" || true)
done

echo ""
# ---------------------------------------------------------------------------
# Guard portabilitas: process substitution `< <(...)` TIDAK boleh dipakai di
# skrip yang berjalan di server shared hosting. Di rumahweb `/dev/fd` tidak
# tersedia sehingga loop tidak pernah berjalan:
#   update-webhosting.sh: line 218: /dev/fd/63: No such file or directory
#   ✅ No new migrations to apply   ← padahal migrasi baru ada
# Ganti dengan file sementara (`mktemp`) atau pipe biasa.
# ---------------------------------------------------------------------------
SERVER_TARGETS=("$ROOT/update-webhosting.sh" "$ROOT/backend/start.sh")
ps_violations=0
for f in "${SERVER_TARGETS[@]}"; do
  [ -f "$f" ] || continue
  rel="${f#"$ROOT"/}"
  while IFS= read -r hit; do
    [ -z "$hit" ] && continue
    lineno="${hit%%:*}"
    content="${hit#*:}"
    echo "$content" | grep -q "posix-ok:" && continue
    prev=$((lineno - 1))
    if [ "$prev" -ge 1 ] && sed -n "${prev}p" "$f" | grep -q "posix-ok:"; then
      continue
    fi
    echo "   [VIOLATION] $rel:$lineno (process substitution — /dev/fd tidak ada di server)"
    echo "      $(echo "$content" | xargs)"
    ps_violations=$((ps_violations + 1))
  done < <(grep -nE '<[[:space:]]*\(' "$f" 2>/dev/null || true)
done

echo ""
if [ "$violations" -gt 0 ] || [ "$ps_violations" -gt 0 ]; then
  if [ "$ps_violations" -gt 0 ]; then
    echo "RESULT: GAGAL — $ps_violations baris memakai process substitution di skrip server (dari ${#SERVER_TARGETS[@]} file)."
    echo "Perbaiki: tulis daftar ke file sementara lalu baca dengan 'done < \"\$file\"'."
  fi
  if [ "$violations" -gt 0 ]; then
    echo "RESULT: GAGAL — $violations baris menelan stderr pada operasi kritis (dari $checked kandidat)."
    echo ""
    echo "Perbaiki: tangkap stderr ke variabel dan tampilkan saat gagal, contoh:"
    echo "   out=\$(mysql ... < \"\$sql\" 2>&1) || { echo \"FAILED: \$out\"; exit 1; }"
    echo "Jika probe memang opsional, tambahkan komentar: # stderr-ok: <alasan>"
  fi
  exit 1
fi

echo "RESULT: OK — tidak ada stderr operasi kritis yang ditelan (kandidat: $checked) dan tidak ada process substitution di skrip server."
