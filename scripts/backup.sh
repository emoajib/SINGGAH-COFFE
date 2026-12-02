#!/bin/bash
# =============================================================================
# Backup Script — Singgah Coffee POS
# Strategi 3-2-1: 3 salinan, 2 media berbeda, 1 terlokal/terpisah
# =============================================================================

set -euo pipefail

# Konfigurasi
BACKUP_DIR="${BACKUP_DIR:-/backup/singgah}"
DB_HOST="${DB_HOST:-localhost}"
DB_USER="${DB_USER:-root}"
DB_PASS="${DB_PASS:-}"
DB_NAME="${DB_NAME:-singgah_pos}"
UPLOAD_DIR="${UPLOAD_DIR:-./public/uploads}"
RETENTION_DAYS="${RETENTION_DAYS:-7}"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="singgah_${TIMESTAMP}.sql.gz"

# Buat direktori backup
mkdir -p "${BACKUP_DIR}"

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*"
}

# 1. Backup database
log "Memulai backup database: ${DB_NAME}"
if [ -n "${DB_PASS}" ]; then
    export MYSQL_PWD="${DB_PASS}"
fi
mysqldump -h "${DB_HOST}" -u "${DB_USER}" "${DB_NAME}" \
    --single-transaction \
    --routines \
    --triggers \
    | gzip > "${BACKUP_DIR}/${BACKUP_FILE}"

if [ $? -eq 0 ]; then
    log "Backup database berhasil: ${BACKUP_DIR}/${BACKUP_FILE}"
else
    log "ERROR: Backup database GAGAL"
    exit 1
fi

# 2. Backup direktori upload
UPLOAD_BACKUP="singgah_uploads_${TIMESTAMP}.tar.gz"
log "Memulai backup upload: ${UPLOAD_DIR}"
tar -czf "${BACKUP_DIR}/${UPLOAD_BACKUP}}" -C "$(dirname "${UPLOAD_DIR}")" "$(basename "${UPLOAD_DIR}")" 2>/dev/null || true

if [ -f "${BACKUP_DIR}/${UPLOAD_BACKUP}" ]; then
    log "Backup upload berhasil: ${BACKUP_DIR}/${UPLOAD_BACKUP}"
else
    log "WARNING: Tidak ada direktori upload atau backup upload gagal"
fi

# 3. Hapus backup lama (retensi)
log "Membersihkan backup lebih dari ${RETENTION_DAYS} hari"
find "${BACKUP_DIR}" -name "singgah_*.sql.gz" -mtime +"${RETENTION_DAYS}" -delete 2>/dev/null || true
find "${BACKUP_DIR}" -name "singgah_uploads_*.tar.gz" -mtime +"${RETENTION_DAYS}" -delete 2>/dev/null || true

# 4. Verifikasi backup
BACKUP_SIZE=$(stat -c%s "${BACKUP_DIR}/${BACKUP_FILE}" 2>/dev/null || echo 0)
if [ "${BACKUP_SIZE}" -gt 100 ]; then
    log "Verifikasi: Backup file valid (${BACKUP_SIZE} bytes)"
else
    log "ERROR: Backup file terlalu kecil, mungkin corrupt"
    exit 1
fi

log "Backup selesai: ${BACKUP_DIR}/${BACKUP_FILE}"

# =============================================================================
# Cara menjalankan:
#   chmod +x scripts/backup.sh
#   ./scripts/backup.sh
#
# Untuk cron (per jam):
#   0 * * * * /path/to/scripts/backup.sh >> /var/log/singgah/backup.log 2>&1
# =============================================================================
