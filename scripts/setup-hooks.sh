#!/bin/bash
# =============================================================================
# setup-hooks.sh — Konfigurasi Git Hooks untuk Singgah Coffee POS
#
# Jalankan sekali setelah klon repo:
#   chmod +x scripts/setup-hooks.sh
#   ./scripts/setup-hooks.sh
#
# Ini mengatur core.hooksPath ke .husky agar pre-commit hook aktif.
# =============================================================================
set -euo pipefail

echo "🔧 Mengatur Git hooks path ke .husky..."
git config core.hooksPath .husky

echo ""
echo "✅ Selesai! Pre-commit hook aktif."
echo ""
echo "📋 Hook yang terpasang:"
echo "   - .husky/pre-commit: Memvalidasi BUG_REGISTRY.md sebelum commit"
echo ""
echo "📝 Setiap commit yang mengandung fix(BUG-xxx) WAJIB"
echo "   memiliki entri yang sesuai di docs/BUG_REGISTRY.md"
echo ""
echo "🚀 Jalankan validasi manual kapan saja:"
echo "   ./scripts/validation/validate-bug-registry.sh"
