#!/usr/bin/env bash
# =============================================================================
# check-rbac-hardcode.sh — Guard anti-regresi BUG-042
#
# Masalah: hak akses di UI pernah ditentukan dengan membandingkan role secara
# hardcode (`userRole === "manager"`). Akibatnya matriks RBAC yang diatur Owner
# di halaman Hak Akses tidak berpengaruh — manajer tetap bisa/ tidak bisa
# membuka fitur terlepas dari pengaturan.
#
# Aturan:
#   - Gating akses HARUS memakai `usePermissions()` / `perms.modules[<module>]`.
#   - Perbandingan role hanya boleh untuk:
#       (a) aturan bisnis yang memang per-role dan tidak bisa diatur
#           (mis. kasir wajib buka kas, label tampilan, kategori panduan), atau
#       (b) scoping data (mis. owner tanpa outlet_id memilih outlet).
#     Setiap pengecualian WAJIB diberi komentar di baris yang sama:
#         // role-guard: <alasan singkat>
#     atau didaftarkan di scripts/rbac-allowlist.txt (nama file).
#
# Exit non-zero = ada perbandingan role tanpa justifikasi → CI gagal.
# =============================================================================
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/web-dashboard/src"
ALLOW_FILE="$ROOT/scripts/rbac-allowlist.txt"

if [ ! -d "$SRC" ]; then
  echo "[FAIL] direktori web-dashboard/src tidak ditemukan: $SRC"
  exit 1
fi

# Pola perbandingan ROLE PENGGUNA (bukan role data seperti person.role):
#   - user?.role / user.role / currentUser?.role / getStoredUser()?.role
#   - userRole
#   - variabel `role` yang berdiri sendiri (bukan x.role)
# Dieksekusi lewat perl karena butuh lookbehind (tidak didukung regex POSIX).
read -r -d '' SCAN_PERL <<'PERL'
my $role  = qr/(owner|manager|cashier)/;
my $user  = qr/(?:userRole|[A-Za-z_]*[Uu]ser\s*(?:\(\s*\))?\??\.role)/;
my $bare  = qr/(?<![\w.])role/;
my $cmp   = qr/\s*[!=]==?\s*/;
my $re = qr{
    (?: (?:$user|$bare) $cmp ["']$role["'] )
  | (?: ["']$role["'] $cmp (?:$user|$bare) )
}x;
while (<>) {
  if (/$re/) {
    chomp;
    print "$ARGV:$.:$_\n";
  }
  close ARGV if eof;
}
PERL

violations=0
total=0

is_allowlisted_file() {
  local rel="$1" entry
  [ -f "$ALLOW_FILE" ] || return 1
  # Dibaca via redirect (bukan pipe) agar `return` bekerja di shell saat ini.
  while IFS= read -r entry; do
    entry="$(echo "$entry" | xargs)"
    [ -z "$entry" ] && continue
    case "$entry" in \#*) continue ;; esac
    # shellcheck disable=SC2254 # glob disengaja (mis. pages/*.tsx)
    case "$rel" in $entry) return 0 ;; esac
  done < "$ALLOW_FILE"
  return 1
}

echo "== RBAC hardcode guard =="
echo "   sumber: web-dashboard/src"

FILES=()
while IFS= read -r f; do FILES+=("$f"); done < <(find "$SRC" -type f \( -name '*.ts' -o -name '*.tsx' \) ! -name '*.test.ts' ! -name '*.test.tsx' ! -name '*.spec.ts' ! -name '*.spec.tsx')

while IFS= read -r line; do
  file="${line%%:*}"
  rest="${line#*:}"
  lineno="${rest%%:*}"
  content="${rest#*:}"
  rel="${file#"$SRC"/}"

  total=$((total + 1))

  # Pengecualian eksplisit di baris yang sama
  if echo "$content" | grep -q "role-guard:"; then
    continue
  fi

  # File yang seluruhnya dikecualikan (mis. konten panduan per-role)
  if is_allowlisted_file "$rel"; then
    continue
  fi

  echo "   [VIOLATION] $rel:$lineno"
  echo "      $(echo "$content" | xargs)"
  violations=$((violations + 1))
done < <(perl -e "$SCAN_PERL" "${FILES[@]}" 2>/dev/null || true)

echo ""
if [ "$violations" -gt 0 ]; then
  echo "RESULT: GAGAL — $violations dari $total perbandingan role tanpa justifikasi."
  echo ""
  echo "Perbaiki dengan salah satu:"
  echo "  1. Pakai RBAC: const { data: perms } = usePermissions()"
  echo "     const canManage = (perms?.modules?.['<module>'] ?? 0) >= 2"
  echo "  2. Jika memang aturan bisnis per-role / scoping data, tambahkan komentar:"
  echo "     // role-guard: <alasan>"
  echo "  3. Bila satu file memang seluruhnya katalog per-role (mis. panduan),"
  echo "     daftarkan di scripts/rbac-allowlist.txt"
  exit 1
fi

echo "RESULT: OK — semua perbandingan role punya justifikasi (total $total)."
