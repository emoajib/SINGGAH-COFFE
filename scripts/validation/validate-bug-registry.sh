#!/bin/bash
# =============================================================================
# validate-bug-registry.sh — Singgah Coffee POS
# Memvalidasi bahwa setiap fix(BUG-xxx) di commit message
# memiliki entri yang sesuai di docs/BUG_REGISTRY.md
#
# Digunakan oleh:
#   - .husky/pre-commit (saat commit)
#   - .github/workflows/main.yml (saat CI)
#   - Jalankan manual: ./scripts/validation/validate-bug-registry.sh
# =============================================================================
set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

BUG_REGISTRY="docs/BUG_REGISTRY.md"
ERRORS=0

echo "🔍 Validasi BUG_REGISTRY.md..."

# Cek file registry ada
if [ ! -f "$BUG_REGISTRY" ]; then
    echo "${RED}❌ $BUG_REGISTRY tidak ditemukan!${NC}"
    exit 1
fi

# Ambil range commit yang akan diverifikasi
if [ "${1:-}" = "--ci" ] || [ "${GITHUB_ACTIONS:-}" = "true" ]; then
    # CI mode: bandingkan range commit dari PR atau push
    if [ "${GITHUB_EVENT_NAME:-}" = "pull_request" ]; then
        COMMIT_RANGE="${{ github.event.pull_request.base.sha }}..${{ github.event.pull_request.head.sha }}"
    else
        COMMIT_RANGE="HEAD~1..HEAD"
    fi
    echo "  Mode: CI (range: $COMMIT_RANGE)"
    COMMIT_MSGS=$(git log --format=%s "$COMMIT_RANGE" 2>/dev/null || echo "")
else
    # Local mode: cek commit terakhir saja (HEAD~1..HEAD)
    COMMIT_RANGE="HEAD~1..HEAD"
    echo "  Mode: Local (range: $COMMIT_RANGE)"
    COMMIT_MSGS=$(git log --format=%s "$COMMIT_RANGE" 2>/dev/null || echo "")
fi

# Untuk setiap commit yang mengandung fix(BUG-xxx), verifikasi ada di registry
while IFS= read -r msg; do
    [ -z "$msg" ] && continue

    # Extract BUG-ID dari commit message (format: fix(BUG-025): ...)
    BUG_ID=$(echo "$msg" | grep -oE 'BUG-[0-9]+' | head -1 || true)

    if [ -z "$BUG_ID" ]; then
        continue
    fi

    echo "  Memeriksa $BUG_ID dari commit: $msg"

    # Cek apakah BUG_ID ada di registry
    if ! grep -q "^| $BUG_ID |" "$BUG_REGISTRY"; then
        echo "${RED}    ❌ $BUG_ID TIDAK ditemukan di $BUG_REGISTRY${NC}"
        ERRORS=$((ERRORS + 1))
    else
        # Cek apakah statusnya "Fixed"
        if grep -q "^| $BUG_ID |.*\| Fixed |" "$BUG_REGISTRY"; then
            echo "${GREEN}    ✅ $BUG_ID ada di registry (status: Fixed)${NC}"
        else
            echo "${YELLOW}    ⚠️  $BUG_ID ada di registry tapi status bukan 'Fixed'${NC}"
        fi
    fi
done <<< "$COMMIT_MSGS"

# Cek apakah ada entri di registry yang tidak punya commit message terkait
# (opsional: hanya peringatan, tidak blokir)
echo ""
echo "📋 Entri di registry yang belum pasti memiliki commit:"
while IFS= read -r line; do
    BUG_ID=$(echo "$line" | grep -oE 'BUG-[0-9]+' | head -1 || true)
    if [ -n "$BUG_ID" ]; then
        if ! echo "$COMMIT_MSGS" | grep -q "$BUG_ID"; then
            echo "${YELLOW}    ⚠️  $BUG_ID ada di registry tapi belum ada commit terkait (bisa jadi dokumentasi baru)${NC}"
        fi
    fi
done < <(grep "^| BUG-0" "$BUG_REGISTRY" || true)

echo ""
if [ "$ERRORS" -gt 0 ]; then
    echo "${RED}❌ Validasi GAGAL: $ERRORS bug ID tidak ditemukan di registry${NC}"
    echo ""
    echo "  Tambahkan entri baru di $BUG_REGISTRY untuk setiap fix(BUG-xxx)"
    echo "  Format: | BUG-025 | Severity | Gejala | Root cause | Fix commit | Test regresi | Guardrail | Fixed |"
    exit 1
fi

echo "${GREEN}✅ Validasi BUG_REGISTRY lolos${NC}"
exit 0
