#!/usr/bin/env bash
# =============================================================================
# check-model-migration.sh — Guard anti-regresi BUG-041 / BUG-044
#
# Masalah: model GORM yang meng-embed `BaseModel` (soft delete) membuat GORM
# otomatis menambahkan `deleted_at IS NULL` ke setiap query. Bila tabel di
# produksi tidak punya kolom `deleted_at` (karena dibuat lewat migrasi SQL
# manual, sedangkan AutoMigrate OFF di produksi), semua query gagal 1054 dan
# fitur tampak "kosong" tanpa error yang jelas.
#
# Aturan:
#   1. Setiap CREATE TABLE di scripts/migrations/ yang bersesuaian dengan model
#      ber-BaseModel WAJIB memuat kolom `deleted_at`.
#   2. Setiap tabel ber-BaseModel yang tidak dibuat oleh migrasi SQL harus
#      terdaftar di scripts/model-migration-baseline.txt (tabel legacy yang
#      lahir saat AutoMigrate masih aktif). Model baru tanpa DDL = gagal.
#   3. Entri baseline yang sudah tidak dipakai dilaporkan sebagai peringatan.
#
# Exit non-zero = ada model tanpa kolom/tanpa DDL → CI gagal.
# =============================================================================
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MODELS_DIR="$ROOT/backend/internal/models"
MIG_DIR="$ROOT/scripts/migrations"
BASELINE="$ROOT/scripts/model-migration-baseline.txt"

if [ ! -d "$MODELS_DIR" ]; then
  echo "[FAIL] direktori models tidak ditemukan: $MODELS_DIR"
  exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# --- 1. Struct yang meng-embed BaseModel -------------------------------------
# Output: "StructName"
perl -0777 -ne '
  while (/type\s+(\w+)\s+struct\s*\{(.*?)\n\}/gs) {
    my ($name, $body) = ($1, $2);
    print "$name\n" if $body =~ /^\s*BaseModel\s*$/m;
  }
' "$MODELS_DIR"/*.go | sort -u > "$TMP/structs.txt"

# --- 2. Nama tabel (TableName() eksplisit, selain itu plural snake_case) -----
perl -0777 -ne '
  while (/func\s*\(\s*(?:\w+\s+)?(\w+)\s*\)\s*TableName\(\)\s*string\s*\{\s*return\s*"([^"]+)"/gs) {
    print "$1\t$2\n";
  }
' "$MODELS_DIR"/*.go | sort -u > "$TMP/table_explicit.txt"

snake_plural() {
  # CamelCase -> snake_case + plural (konvensi GORM default):
  #   * berakhiran s/x/z/ch/sh -> +es ; konsonan+y -> ies ; selain itu +s
  local base
  base="$(echo "$1" | sed -E 's/([a-z0-9])([A-Z])/\1_\2/g; s/([A-Z]+)([A-Z][a-z])/\1_\2/g' \
    | tr '[:upper:]' '[:lower:]')"
  case "$base" in
    *[sxz]|*ch|*sh) echo "${base}es" ;;
    *[bcdfghjklmnpqrstvwxyz]y) echo "${base%y}ies" ;;
    *) echo "${base}s" ;;
  esac
}

: > "$TMP/table_all.txt"
while IFS= read -r st; do
  [ -z "$st" ] && continue
  tbl="$(awk -F'\t' -v s="$st" '$1 == s { print $2 }' "$TMP/table_explicit.txt" | head -1)"
  [ -z "$tbl" ] && tbl="$(snake_plural "$st")"
  printf '%s\t%s\n' "$st" "$tbl" >> "$TMP/table_all.txt"
done < "$TMP/structs.txt"

# --- 3. CREATE TABLE di migrasi + ada/tidaknya deleted_at -------------------
: > "$TMP/mig_tables.txt"
if [ -d "$MIG_DIR" ]; then
  for sql in "$MIG_DIR"/*.sql; do
    [ -f "$sql" ] || continue
    perl -0777 -ne '
      while (/CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?`?(\w+)`?\s*\((.*?)\)\s*ENGINE/gs) {
        my ($t, $body) = ($1, $2);
        my $has = ($body =~ /\bdeleted_at\b/) ? "yes" : "no";
        print "$t\t$has\n";
      }
    ' "$sql" >> "$TMP/mig_tables.txt"
  done
fi
sort -u -o "$TMP/mig_tables.txt" "$TMP/mig_tables.txt" 2>/dev/null || true

FAIL=0
echo "== Model ↔ Migration guard =="
echo "   model ber-BaseModel: $(wc -l < "$TMP/table_all.txt" | tr -d ' ')"

# 3a. CREATE TABLE pada tabel ber-BaseModel tanpa deleted_at
while IFS=$'\t' read -r st tbl; do
  [ -z "$tbl" ] && continue
  has="$(awk -F'\t' -v t="$tbl" '$1 == t { print $2 }' "$TMP/mig_tables.txt" | head -1)"
  if [ "$has" = "no" ]; then
    echo "   [FAIL] tabel '$tbl' (model $st) dibuat migrasi TANPA kolom deleted_at"
    echo "          → GORM akan menambah 'deleted_at IS NULL' dan query gagal 1054."
    echo "          → Tambahkan: \`deleted_at\` DATETIME(3) NULL, INDEX (...)"
    FAIL=1
  fi
done < "$TMP/table_all.txt"

# 3b. Tabel ber-BaseModel tanpa CREATE TABLE di migrasi wajib ada di baseline
if [ -f "$BASELINE" ]; then
  grep -vE '^[[:space:]]*(#|$)' "$BASELINE" | awk '{print $1}' | sort -u > "$TMP/baseline.txt"
else
  : > "$TMP/baseline.txt"
fi

while IFS=$'\t' read -r st tbl; do
  [ -z "$tbl" ] && continue
  if awk -F'\t' -v t="$tbl" '$1 == t { found=1 } END { exit(found ? 0 : 1) }' "$TMP/mig_tables.txt"; then
    continue
  fi
  if ! grep -qxF "$tbl" "$TMP/baseline.txt"; then
    echo "   [FAIL] tabel '$tbl' (model $st) tidak punya CREATE TABLE di scripts/migrations/"
    echo "          → Buat migrasi idempoten (CREATE TABLE IF NOT EXISTS ... deleted_at ...),"
    echo "            atau daftarkan di scripts/model-migration-baseline.txt bila tabel legacy."
    FAIL=1
  fi
done < "$TMP/table_all.txt"

# 3c. Baseline usang (tabel sudah tidak ada / sudah punya DDL)
while IFS= read -r b; do
  [ -z "$b" ] && continue
  if ! awk -F'\t' -v t="$b" '$2 == t { found=1 } END { exit(found ? 0 : 1) }' "$TMP/table_all.txt"; then
    echo "   [WARN] baseline '$b' tidak lagi cocok dengan model ber-BaseModel — hapus dari baseline"
  fi
done < "$TMP/baseline.txt"

echo ""
if [ "$FAIL" -ne 0 ]; then
  echo "RESULT: GAGAL — model dan DDL tidak sinkron (risiko BUG-041 berulang)."
  exit 1
fi

echo "RESULT: OK — setiap model ber-BaseModel punya DDL dengan kolom deleted_at."
