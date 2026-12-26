#!/bin/bash
# update-webhosting.sh — Safe update untuk webhosting shared hosting
# Mencegah data loss saat update: backup .env, uploads, database
set +e

PROJ_DIR="$HOME/singgah-pos"
WEB_DIR="$HOME/public_html"
BACKUP_DIR="$HOME/backups/$(date +%Y%m%d_%H%M%S)"
BACKEND_BIN="singgah-backend"
GITHUB_REPO="emoajib/SINGGAH-COFFE"
_SELF_PENDING=""   # diisi Step 4 bila deploy.tar.gz membawa update-webhosting.sh baru

echo "=========================================="
echo "  Singgah POS — Safe Update Webhosting"
echo "  $(date '+%Y-%m-%d %H:%M:%S')"
echo "=========================================="

# 1. PRE-FLIGHT CHECKS
echo ""
echo "🔍 Step 1: Pre-flight checks..."
if [ ! -f "$PROJ_DIR/backend/.env" ]; then
    echo "❌ ERROR: backend/.env tidak ditemukan! Kredensial produksi hilang."
    echo "   Buat manual: cp backend/.env.example backend/.env"
    exit 1
fi
echo "   ✅ .env file exists"
if [ ! -f "$PROJ_DIR/deploy.tar.gz" ] && [ ! -f "$PROJ_DIR/backend/singgah-backend" ]; then
    echo "⚠️  deploy.tar.gz tidak ditemukan — akan download dari GitHub"
fi
echo "   ✅ Pre-flight checks passed"

# 2. BACKUP CURRENT STATE
echo ""
echo "📦 Step 2: Backup current state..."
mkdir -p "$BACKUP_DIR"

# Backup .env
cp "$PROJ_DIR/backend/.env" "$BACKUP_DIR/.env.backup" && echo "   ✅ .env backed up" || echo "   ❌ .env backup FAILED"

# Backup uploads (skip if empty)
if [ -d "$PROJ_DIR/uploads" ] && [ "$(ls -A "$PROJ_DIR/uploads" 2>/dev/null)" ]; then
    cp -r "$PROJ_DIR/uploads" "$BACKUP_DIR/uploads/" 2>/dev/null && echo "   ✅ Uploads backed up ($(du -sh "$BACKUP_DIR/uploads" 2>/dev/null | cut -f1))" || echo "   ⚠️ Uploads backup failed"
else
    echo "   ⚠️ Uploads directory empty or missing — skipping"
fi

# Backup database
echo "   Backing up database..."
DB_URL=$(grep DATABASE_URL "$PROJ_DIR/backend/.env" 2>/dev/null | head -1 | cut -d'=' -f2- || echo "")
# Kupas tanda kutip pembungkus (backend/.env umumnya menulis DATABASE_URL="...").
DB_URL=$(echo "$DB_URL" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'$//")
if [ -n "$DB_URL" ] && command -v mysqldump &>/dev/null; then
    ATIDX=$(echo "$DB_URL" | awk '{print index($0,"@tcp(")}')
    if [ "$ATIDX" -gt 0 ]; then
        CREDS="${DB_URL:0:$((ATIDX-1))}"
        HOSTPART=$(echo "$DB_URL" | sed "s/.*@tcp(//" | sed 's/).*//')
        DB_USER=$(echo "$CREDS" | cut -d':' -f1)
        DB_PASS=$(echo "$CREDS" | cut -d':' -f2-)
        DB_HOST=$(echo "$HOSTPART" | cut -d':' -f1)
        DB_PORT=$(echo "$HOSTPART" | cut -d':' -f2)
        DB_PORT="${DB_PORT:-3306}"
        DB_NAME=$(echo "$DB_URL" | sed 's|.*/||' | sed 's|?.*||')
        if [ -n "$DB_NAME" ] && [ -n "$DB_USER" ]; then
            # Vetted by AI - Manual Review Required by Senior Engineer/Manager
            # Validasi ISI dump (harus ada CREATE TABLE): file tak-kosong saja
            # tidak cukup karena mysqldump menulis pesan error ke stdout bila
            # stderr digabung (kasus nyata: flag --column-statistics=0 ditolak
            # klien MariaDB, menghasilkan file 162 byte tanpa isi).
            dump_valid() { [ -f "$BACKUP_DIR/database.sql" ] && grep -q "CREATE TABLE" "$BACKUP_DIR/database.sql"; }
            DUMP_ERR=$(mysqldump --column-statistics=0 -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" > "$BACKUP_DIR/database.sql" 2>&1 || true)
            if ! dump_valid; then
                # Fallback without --column-statistics=0 (for older mysql/mariadb clients)
                DUMP_ERR=$(mysqldump -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" > "$BACKUP_DIR/database.sql" 2>&1 || true)
            fi
            if dump_valid; then
                echo "   ✅ Database backed up ($(du -sh "$BACKUP_DIR/database.sql" 2>/dev/null | cut -f1))"
            else
                echo "   ❌ Database backup INVALID — isi bukan dump SQL (Info: $(head -1 "$BACKUP_DIR/database.sql" 2>/dev/null))"
                rm -f "$BACKUP_DIR/database.sql"
            fi
        else
            echo "   ⚠️ Could not parse database credentials — skipping"
        fi
    else
        echo "   ⚠️ DATABASE_URL format unexpected — skipping backup"
    fi
else
    echo "   ⚠️ DATABASE_URL not set or mysqldump not found — skipping"
fi
echo "   ✅ State backed up to $BACKUP_DIR"

# VERIFY BACKUP BEFORE PROCEEDING
echo ""
echo "🔒 Step 2b: Verifying backup..."
BACKUP_OK=true
[ ! -f "$BACKUP_DIR/.env.backup" ] && echo "❌ ERROR: .env backup missing! Aborting." && BACKUP_OK=false
[ -d "$PROJ_DIR/uploads" ] && [ ! -d "$BACKUP_DIR/uploads" ] && echo "❌ ERROR: Uploads backup missing! Aborting." && BACKUP_OK=false
DB_URL_CHECK=$(grep DATABASE_URL "$PROJ_DIR/backend/.env" 2>/dev/null | head -1 | cut -d'=' -f2- || echo "")
if [ -n "$DB_URL_CHECK" ]; then
    if [ ! -f "$BACKUP_DIR/database.sql" ] || ! grep -q "CREATE TABLE" "$BACKUP_DIR/database.sql"; then
        echo "❌ ERROR: Database backup invalid! Aborting deploy — perbaiki kredensial mysqldump dulu."
        BACKUP_OK=false
    fi
fi
if [ "$BACKUP_OK" = false ]; then
    exit 1
fi
echo "   ✅ Backup verified"

# 3. DOWNLOAD & STAGE RELEASE (SEBELUM STOP BACKEND!)
# Pastikan download + ekstraksi sukses dulu di .deploy_staging sebelum menghentikan
# backend produksi. Bila download putus (mis. curl 56 Connection reset by peer),
# backend lama tetap hidup (zero downtime).
# Vetted by AI - Manual Review Required by Senior Engineer/Manager
download_release() {
    local url="$1"
    local dest="$2"
    local attempt=1
    local rc=0
    local curl_http_flag="--http1.1"

    rm -f "$dest"
    while [ "$attempt" -le 3 ]; do
        if [ "$attempt" -gt 1 ]; then
            echo "   ↻ Percobaan download ke-$attempt..."
            sleep 3
        fi
        rm -f "$dest"
        if [ -n "$curl_http_flag" ]; then
            curl -fSL "$curl_http_flag" --connect-timeout 20 --max-time 300 -o "$dest" "$url"
            rc=$?
            if [ "$rc" -eq 2 ]; then
                # curl versi sangat lama tidak mengenal --http1.1; fallback tanpa flag
                curl_http_flag=""
                curl -fSL --connect-timeout 20 --max-time 300 -o "$dest" "$url"
                rc=$?
            fi
        else
            curl -fSL --connect-timeout 20 --max-time 300 -o "$dest" "$url"
            rc=$?
        fi
        if [ "$rc" -eq 0 ] && [ -s "$dest" ]; then
            return 0
        fi
        attempt=$((attempt + 1))
    done

    rm -f "$dest"
    if command -v wget &>/dev/null; then
        echo "   ⚠️  curl gagal (exit $rc) — mencoba fallback via wget..."
        if wget --tries=3 --timeout=30 -O "$dest" "$url" && [ -s "$dest" ]; then
            return 0
        fi
        rm -f "$dest"
    fi
    return 1
}

echo ""
echo "📤 Step 3: Downloading & staging new release..."
cd "$PROJ_DIR"
# SELALU unduh ulang dari releases/latest (non-prerelease). Jangan memakai
# deploy.tar.gz lama: artefak basi pernah membuat server menjalankan build lama
# tanpa error. Bila unduhan gagal, file lokal dipakai sebagai fallback terakhir.
echo "   Downloading deploy.tar.gz from GitHub (latest release)..."
if download_release "https://github.com/$GITHUB_REPO/releases/latest/download/deploy.tar.gz" "deploy.tar.gz.new"; then
    mv deploy.tar.gz.new deploy.tar.gz
    echo "   ✅ Downloaded latest release ($(du -h deploy.tar.gz | cut -f1))"
else
    rm -f deploy.tar.gz.new
    echo "   ⚠️  Download gagal — memakai deploy.tar.gz lokal bila ada"
fi
if [ ! -f deploy.tar.gz ] || [ ! -s deploy.tar.gz ]; then
    echo "   ❌ deploy.tar.gz not found or empty — aborting (backend lama tetap jalan)"
    exit 1
fi

# Ekstrak ke staging, JANGAN langsung menimpa direktori proyek. Bash membaca
# file skrip secara bertahap; bila update-webhosting.sh tertimpa di tengah
# eksekusi, isi baru pada offset lama bisa ikut dieksekusi dan memunculkan
# error membingungkan (mis. "/dev/fd/63: No such file or directory").
STAGE_DIR="$PROJ_DIR/.deploy_staging"
rm -rf "$STAGE_DIR"
mkdir -p "$STAGE_DIR"
if ! tar -xzf deploy.tar.gz -C "$STAGE_DIR"; then
    echo "   ❌ Ekstraksi deploy.tar.gz GAGAL — deploy dihentikan (backend lama tetap jalan)."
    rm -rf "$STAGE_DIR"
    exit 1
fi

# 4. STOP BACKEND GRACEFULLY (hanya setelah staging sukses!)
echo ""
echo "🔄 Step 4: Stopping backend gracefully..."
# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055: tandai jendela deploy agar watchdog (cron) tidak berpacu me-launch
# start.sh di tengah instalasi. Isi = epoch mulai; dihapus setelah Step 10.
date +%s > "$PROJ_DIR/.deploy-in-progress" 2>/dev/null || true
# Hentikan wrapper start.sh terlebih dahulu agar tidak langsung respawn / mengunci flock,
# baru hentikan child backend bila masih hidup.
for f in "$PROJ_DIR/start.sh.pid" "$PROJ_DIR/backend/start.sh.pid" "$PROJ_DIR/backend/backend.pid" "$PROJ_DIR/backend.pid"; do
    if [ -f "$f" ]; then
        OLD_PID=$(cat "$f" 2>/dev/null)
        [ -n "$OLD_PID" ] && kill "$OLD_PID" 2>/dev/null && sleep 2 && kill -9 "$OLD_PID" 2>/dev/null || true
        rm -f "$f"
    fi
done
sleep 1
# Kill any orphaned process on port 8080
if command -v ss &>/dev/null; then
    ss -tlnp 'sport = :8080' 2>/dev/null | grep -oP 'pid=\K[0-9]+' 2>/dev/null | while read -r opid; do
        [ -n "$opid" ] && kill -9 "$opid" 2>/dev/null || true
    done
fi
echo "   ✅ Backend stopped"

# 4a. APPLY STAGED FILES
echo ""
echo "📦 Step 4a: Installing staged files..."
# CRITICAL: rm old binary & stale frontend web/ before copy (per AGENTS.md / BUG-051)
rm -f "$PROJ_DIR/backend/$BACKEND_BIN"
rm -f "$PROJ_DIR/backend/main"
if [ -d "$STAGE_DIR/web" ]; then
    rm -rf "$PROJ_DIR/web"
fi
# Skrip deploy dipasang paling akhir (lihat Step 12) agar proses yang sedang
# berjalan tidak pernah mengeksekusi isi file yang berubah di tengah jalan.
_SELF_PENDING=""
if [ -f "$STAGE_DIR/update-webhosting.sh" ]; then
    mv "$STAGE_DIR/update-webhosting.sh" "$PROJ_DIR/update-webhosting.sh.new"
    _SELF_PENDING="$PROJ_DIR/update-webhosting.sh.new"
fi
cp -a "$STAGE_DIR"/. "$PROJ_DIR"/ 2>/dev/null || cp -R "$STAGE_DIR"/. "$PROJ_DIR"/
rm -f deploy.tar.gz
rm -rf "$STAGE_DIR"
echo "   ✅ deploy.tar.gz extracted"

# 4b. JALANKAN SQL MIGRATIONS (file baru di deploy/sql/ yang belum dijalankan)
echo ""
echo "🗄️  Step 4b: Running pending SQL migrations..."
# Tracking file: catat nama SQL yang sudah dijalankan agar idempoten
MIGRATION_TRACKER="$PROJ_DIR/.applied_migrations"
touch "$MIGRATION_TRACKER" 2>/dev/null || true

# Parse DB credentials dari backup .env (lebih aman, sudah ada di BACKUP_DIR)
_DB_URL=$(grep DATABASE_URL "$BACKUP_DIR/.env.backup" 2>/dev/null | head -1 | cut -d'=' -f2-)
_DB_URL=$(echo "$_DB_URL" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'$//")

_run_migrations=false
if [ -n "$_DB_URL" ] && command -v mysql &>/dev/null; then
    _ATIDX=$(echo "$_DB_URL" | awk '{print index($0,"@tcp(")}')
    if [ "$_ATIDX" -gt 0 ]; then
        _CREDS="${_DB_URL:0:$((_ATIDX-1))}"
        _HOSTPART=$(echo "$_DB_URL" | sed "s/.*@tcp(//" | sed 's/).*//')
        _MIG_USER=$(echo "$_CREDS" | cut -d':' -f1)
        _MIG_PASS=$(echo "$_CREDS" | cut -d':' -f2-)
        _MIG_HOST=$(echo "$_HOSTPART" | cut -d':' -f1)
        _MIG_PORT=$(echo "$_HOSTPART" | cut -d':' -f2)
        _MIG_PORT="${_MIG_PORT:-3306}"
        _MIG_DB=$(echo "$_DB_URL" | sed 's|.*/||' | sed 's|?.*||')
        _run_migrations=true
    fi
fi

if [ "$_run_migrations" = true ] && [ -d "$PROJ_DIR/scripts/migrations" ]; then
    _any=false
    # Jalankan semua .sql di scripts/migrations/ secara berurutan (sort alphabetical = kronologis).
    # Daftar file ditulis ke file sementara, BUKAN process substitution.
    # Di sebagian shared hosting /dev/fd tidak tersedia sehingga process substitution
    # gagal ("/dev/fd/63: No such file or directory") dan loop tidak pernah berjalan —
    # migrasi baru ikut terlewat padahal skrip melaporkan "No new migrations to apply".
    MIG_LIST=$(mktemp 2>/dev/null || echo "/tmp/singgah_miglist.$$") # stderr-ok: fallback bila mktemp tidak tersedia
    MIG_LIST_ERR="${MIG_LIST}.err"
    if ! find "$PROJ_DIR/scripts/migrations" -maxdepth 1 -type f -name '*.sql' -print > "$MIG_LIST" 2>"$MIG_LIST_ERR"; then
        echo "   ❌ Gagal membaca daftar migrasi — deploy DIHENTIKAN agar migrasi tidak terlewat:"
        head -5 "$MIG_LIST_ERR" | sed 's/^/      /'
        rm -f "$MIG_LIST" "$MIG_LIST_ERR"
        exit 1
    fi
    sort -o "$MIG_LIST" "$MIG_LIST"
    if [ ! -s "$MIG_LIST" ]; then
        echo "   ℹ️  Tidak ada file .sql di scripts/migrations/"
    fi
    while IFS= read -r sql_file; do
        [ -z "$sql_file" ] && continue
        sql_name=$(basename "$sql_file")
        if grep -qxF "$sql_name" "$MIGRATION_TRACKER" 2>/dev/null; then
            echo "   ⏭️  $sql_name (already applied — skip)"
        else
            echo "   ⏳ Applying $sql_name ..."
            # BUG-045: stderr JANGAN dibuang. Tanpa ini kegagalan migrasi hanya
            # terlihat sebagai "FAILED" tanpa sebab dan sulit didiagnosis.
            _mig_err=$(mysql -h "$_MIG_HOST" -P "$_MIG_PORT" -u "$_MIG_USER" -p"$_MIG_PASS" "$_MIG_DB" < "$sql_file" 2>&1)
            if [ $? -eq 0 ]; then
                echo "$sql_name" >> "$MIGRATION_TRACKER"
                echo "   ✅ $sql_name applied"
                _any=true
            else
                echo "   ⚠️  $sql_name FAILED — deploy dilanjutkan, perbaiki manual:"
                echo "$_mig_err" | head -5 | sed 's/^/      /'
                _any=true
            fi
        fi
    done < "$MIG_LIST"
    rm -f "$MIG_LIST" "$MIG_LIST_ERR"
    if [ "$_any" = false ]; then
        echo "   ✅ No new migrations to apply"
    fi
else
    if [ ! -d "$PROJ_DIR/scripts/migrations" ]; then
        echo "   ℹ️  scripts/migrations/ not found — skipping migrations"
    else
        echo "   ⚠️  Cannot connect to DB for migrations — jalankan manual:"
        echo "      mysql -u <user> -p <database> < scripts/migrations/<file>.sql"
    fi
fi

# 5. RESTORE .ENV (jangan timpa!)
echo ""
echo "🔒 Step 5: Restoring .env (preserving production credentials)..."
cp "$BACKUP_DIR/.env.backup" "$PROJ_DIR/backend/.env" && echo "   ✅ .env restored from backup" || echo "   ❌ .env restore FAILED"

# 6. RESTORE UPLOADS
echo ""
echo "📂 Step 6: Restoring uploads directory..."
mkdir -p "$PROJ_DIR/uploads/logo" "$PROJ_DIR/uploads/products" "$PROJ_DIR/logs"
if [ -d "$BACKUP_DIR/uploads" ]; then
    cp -rn "$BACKUP_DIR/uploads/"* "$PROJ_DIR/uploads/" 2>/dev/null || true && echo "   ✅ Uploads restored" || echo "   ⚠️ No uploads backup to restore"
else
    echo "   ⚠️ No uploads backup to restore"
fi

# F-03: direktori upload tidak boleh mengeksekusi skrip (idempoten).
if [ ! -f "$PROJ_DIR/uploads/.htaccess" ]; then
    cat > "$PROJ_DIR/uploads/.htaccess" <<'UPLOADHTACCESS'
RemoveHandler .php .phtml .php3 .php4 .php5 .php7 .php8 .phps .pl .py .cgi .sh .asp .aspx .jsp
RemoveType .php .phtml .php3 .php4 .php5 .php7 .php8 .phps .pl .py .cgi
<IfModule mod_authz_core.c>
    <FilesMatch "(?i)\.(php|phtml|php[0-9]|phps|pl|py|cgi|sh|asp|aspx|jsp)$">
        Require all denied
    </FilesMatch>
</IfModule>
<IfModule !mod_authz_core.c>
    <FilesMatch "(?i)\.(php|phtml|php[0-9]|phps|pl|py|cgi|sh|asp|aspx|jsp)$">
        Order allow,deny
        Deny from all
    </FilesMatch>
</IfModule>
UPLOADHTACCESS
    echo "   ✅ uploads/.htaccess (tolak eksekusi skrip) dibuat"
fi

# 7. DEPLOY FRONTEND, .htaccess & api-proxy.php ke web root
# BUG-051: CI (.github/workflows/main.yml) selalu menaruh build frontend ke deploy/web/,
# bukan web-dashboard/dist/. Prioritaskan web/ dan bersihkan sisa web-dashboard/dist
# serta aset hash lama agar web root tidak pernah menyajikan frontend basi.
# Vetted by AI - Manual Review Required by Senior Engineer/Manager
echo ""
echo "🌐 Step 7: Deploying frontend, .htaccess & api-proxy.php to web root..."
if [ -d "$PROJ_DIR/web" ] && [ -f "$PROJ_DIR/web/index.html" ]; then
    rm -rf "$PROJ_DIR/web-dashboard/dist"
    rm -rf "$WEB_DIR/assets"
    cp -r "$PROJ_DIR/web/"* "$WEB_DIR/" && echo "   ✅ Frontend deployed from web/"
elif [ -d "$PROJ_DIR/web-dashboard/dist" ]; then
    rm -rf "$WEB_DIR/assets"
    cp -r "$PROJ_DIR/web-dashboard/dist/"* "$WEB_DIR/" && echo "   ✅ Frontend deployed from web-dashboard/dist/"
fi

# Ensure public_html/uploads points to or syncs with $PROJ_DIR/uploads
if [ ! -e "$WEB_DIR/uploads" ]; then
    ln -s "$PROJ_DIR/uploads" "$WEB_DIR/uploads" 2>/dev/null || cp -rn "$PROJ_DIR/uploads" "$WEB_DIR/" 2>/dev/null || true
fi

if [ -f "$PROJ_DIR/.htaccess" ]; then
    cp "$PROJ_DIR/.htaccess" "$WEB_DIR/.htaccess" && echo "   ✅ .htaccess deployed" || echo "   ❌ .htaccess deploy FAILED"
else
    echo "   ⚠️ .htaccess not found — skipping"
fi
if [ -f "$PROJ_DIR/api-proxy.php" ]; then
    cp "$PROJ_DIR/api-proxy.php" "$WEB_DIR/api-proxy.php" && echo "   ✅ api-proxy.php deployed" || echo "   ❌ api-proxy.php deploy FAILED"
else
    echo "   ⚠️ api-proxy.php not found — skipping"
fi

# Vetted by AI - Manual Review Required by Senior Engineer/Manager
# 8. FIX PERMISSIONS
echo ""
echo "🔐 Step 8: Fixing permissions..."
chmod +x "$PROJ_DIR/start.sh" 2>/dev/null || true
chmod +x "$PROJ_DIR/backend/$BACKEND_BIN" 2>/dev/null || true
chmod +x "$PROJ_DIR/backend/main" 2>/dev/null || true
chmod +x "$PROJ_DIR/api-proxy.php" 2>/dev/null || true
chmod -R 755 "$PROJ_DIR/uploads" 2>/dev/null || true
echo "   ✅ Permissions fixed"

# 9. RESTART BACKEND
echo ""
echo "🚀 Step 9: Restarting backend..."
cd "$PROJ_DIR"
mkdir -p "$PROJ_DIR/logs"
setsid nohup ./start.sh >> "$PROJ_DIR/logs/backend.log" 2>&1 &
disown 2>/dev/null || true
echo "   ✅ Backend started (PID: $!)"
# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055: verifikasi PID WRAPPER (start.sh.pid), bukan hanya backend.pid.
# Sebelumnya hanya backend.pid yang dicek — pada deploy 29ccee0 file itu berisi
# child respawn wrapper lama sehingga kegagalan flock wrapper baru tertutupi
# dan terlihat sebagai sukses. PID file yang hilang/mati sekarang dilaporkan
# eksplisit (umumnya berarti flock tertahan wrapper lama yang belum mati).
sleep 1
if [ -f "$PROJ_DIR/backend/backend.pid" ]; then
    echo "   PID file created: $(cat "$PROJ_DIR/backend/backend.pid" 2>/dev/null)"
fi
WRAPPER_PID=$(cat "$PROJ_DIR/start.sh.pid" 2>/dev/null || cat "$PROJ_DIR/backend/start.sh.pid" 2>/dev/null || echo "")
if [ -n "$WRAPPER_PID" ] && kill -0 "$WRAPPER_PID" 2>/dev/null; then
    echo "   ✅ start.sh.pid OK: wrapper PID $WRAPPER_PID hidup"
else
    echo "   ⚠️  PERINGATAN: start.sh.pid tidak ada/PID tidak hidup — wrapper baru kemungkinan gagal flock (cek logs/backend.log). Backend mungkin dilayani wrapper lama."
fi

# 10. WAIT & HEALTH CHECK
echo ""
echo "🏥 Step 10: Health check..."
# Shared hosting bisa menolak fork sesaat, jadi curl bisa gagal walau backend
# sehat. Retry beberapa kali dan jangan menggabungkan "000" dua kali
# (dulu menghasilkan pesan menyesatkan "HTTP 000000").
health_code() {
    local url="$1"
    local code=""
    for _ in 1 2 3 4 5; do
        code=$(curl -s -o /dev/null -w "%{http_code}" --max-time 10 "$url" 2>/dev/null) || code="000"
        if [ "$code" = "200" ]; then
            printf '%s' "$code"
            return 0
        fi
        sleep 2
    done
    printf '%s' "${code:-000}"
}

HEALTH=$(health_code http://localhost:8080/health)
if [ "$HEALTH" = "200" ]; then
    echo "   ✅ Health check PASSED (HTTP 200)"
else
    echo "   ⚠️ Health check returned HTTP $HEALTH"
    echo "   Checking logs..."
    tail -20 "$PROJ_DIR/logs/backend.log" 2>/dev/null || true
    echo ""
    echo "   If backend failed to start, restore from backup:"
    echo "   cp $BACKUP_DIR/.env.backup $PROJ_DIR/backend/.env"
    echo "   cd $PROJ_DIR && ./start.sh"
fi
# Also check web proxy via public domain
# Vetted by AI - Manual Review Required by Senior Engineer/Manager
WEB_HEALTH=$(health_code https://sosiomen.com/health)
echo "   Web proxy health: HTTP $WEB_HEALTH (https://sosiomen.com/health)"

# ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
# BUG-055: deploy selesai — hapus marker agar watchdog aktif kembali.
rm -f "$PROJ_DIR/.deploy-in-progress" 2>/dev/null || true

# 11. CLEANUP OLD BACKUPS (keep last 5)
echo ""
echo "🧹 Step 11: Cleaning up old backups..."
ls -dt "$HOME/backups"/*/ 2>/dev/null | tail -n +6 | xargs rm -rf 2>/dev/null || true
echo "   ✅ Old backups cleaned"

# 12. SELF-UPDATE SKRIP DEPLOY (dipasang PALING AKHIR)
# Skrip ini ikut dikirim di deploy.tar.gz. Karena bash sudah memuat versi lama ke
# memori, pemasangan dilakukan setelah semua langkah selesai; perbaikan skrip
# berlaku pada eksekusi berikutnya.
if [ -n "${_SELF_PENDING:-}" ] && [ -f "$_SELF_PENDING" ]; then
    if cmp -s "$_SELF_PENDING" "$PROJ_DIR/update-webhosting.sh" 2>/dev/null; then
        rm -f "$_SELF_PENDING"
    else
        cp "$PROJ_DIR/update-webhosting.sh" "$PROJ_DIR/update-webhosting.sh.bak.$(date +%Y%m%d_%H%M%S)" 2>/dev/null || true
        if mv "$_SELF_PENDING" "$PROJ_DIR/update-webhosting.sh"; then
            chmod +x "$PROJ_DIR/update-webhosting.sh" 2>/dev/null || true
            echo ""
            echo "🔁 update-webhosting.sh diperbarui dari rilis ini."
            echo "   Perbaikan SKRIP berlaku pada eksekusi berikutnya — jalankan sekali lagi:"
            echo "      bash update-webhosting.sh"
        else
            echo "   ⚠️  Gagal memasang skrip baru. File tersedia di: $_SELF_PENDING"
            echo "      Pasang manual: mv \"$_SELF_PENDING\" \"$PROJ_DIR/update-webhosting.sh\""
        fi
    fi
fi

echo ""
echo "=========================================="
echo "  ✅ Update selesai!"
echo "  Backup: $BACKUP_DIR"
echo "  Health: HTTP $HEALTH (localhost)"
echo "=========================================="
