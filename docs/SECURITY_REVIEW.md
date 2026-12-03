# Security Review — Singgah Coffee POS

Hasil review keamanan terhadap sistem Singgah Coffee POS berdasarkan threat model (STRIDE) dan kontrol OWASP Top 10.

## 1. Tangkup Cakupan

- Backend Go (Gin + GORM + MySQL/MariaDB)
- Web-dashboard Next.js
- `api-proxy.php` (forwarding file upload ke backend)
- Shared hosting (rumahweb/sosiomen.com)
- Tidak mencakup: infrastruktur hosting (tanggung jawab penyedia)

## 2. Temuan Keamanan

### F-01: Tidak ada rate limit pada endpoint login (Tinggi)

**Deskripsi**: Endpoint login tidak dilindungi rate limit, rentan terhadap serangan brute force.

**Lokasi**: `backend/internal/delivery/handler/auth_handler.go`

**Mitigasi**: Tambahkan middleware rate limit (mis. token bucket) pada endpoint login, dengan batas 5 percobaan per menit per IP.

**Status**: ✅ **Sudah diperbaiki (diverifikasi ulang 2026-12-03)** — `middleware.LoginRateLimiter()` + `middleware.RequestBodySizeLimiter(8KB)` sudah terpasang di `backend/internal/routes/routes.go:64`; perilaku diuji di `internal/delivery/middleware/rate_limiter_test.go`.

---

### F-02: Endpoint bagi hasil belum memverifikasi role owner pada setiap request (Tinggi)

**Deskripsi**: Beberapa mutasi bagi hasil (Finalize, Recalculate, Delete, MarkAsPaid) harus hanya dapat diakses oleh owner, tetapi verifikasi role belum konsisten di semua endpoint. Manajer seharusnya hanya bisa preview (read-only) dan catat kasbon.

**Lokasi**: `backend/internal/usecase/profit_sharing_usecase.go`, route handler profit-sharing

**Mitigasi**: Tambahkan pengecekan `role == "owner"` di setiap endpoint mutasi bagi hasil. Manajer tetap bisa `PreviewReadOnly` dan `CreateCashbon`, tapi tidak bisa `Finalize`, `Recalculate`, `Delete`, atau `MarkAsPaid`.

**Status**: ✅ **Sudah diperbaiki (diverifikasi ulang 2026-12-03)** — semua mutasi (`draft`, `finalize`, `mark-paid`, `recalculate`, `delete`, `people` add/remove, `leave`, `attendance`, `sync-attendance`) memakai `RoleMiddleware("owner")`; manajer hanya `GET /profit-sharing`, `GET /profit-sharing/preview-readonly`, dan `GET /profit-sharing/:id/people` (read-only).

---

### F-03: Upload berkas belum divalidasi tipe dan ukuran secara ketat (Kritis)

**Deskripsi**: `api-proxy.php` meneruskan multipart/form-data ke backend, tetapi tidak ada validasi tipe MIME, ukuran berkas, atau pengecekan konten berbahaya. Berkas executable dapat diunggah dan dieksekusi.

**Lokasi**: `api-proxy.php`, handler upload di backend

**Mitigasi**:
1. Batasi ukuran berkas maksimal (mis. 5 MB)
2. Izinkan hanya tipe gambar (image/jpeg, image/png, image/webp)
3. Ganti nama berkas saat disimpan (hindari nama asli)
4. Simpan di luar webroot
5. Jangan izinkan eksekusi berkas di direktori upload
6. Pertimbangkan scan malware jika relevan

**Status**: ✅ **Sudah diperbaiki (2026-12-03, commit `3aa242b`)**:
- `validateImageUpload()` memeriksa ukuran + tipe konten (`http.DetectContentType`) dari isi berkas, bukan header klien.
- Batas: foto produk **5MB**, logo **2MB** (dulu 10MB/2MB).
- `safeImageExtension()` memaksa ekstensi aman; `.php/.phtml/.cgi/.sh/.asp` tidak pernah dipakai.
- Nama berkas selalu digenerate (`product_<ts>`, `logo_<ts>`).
- `uploads/.htaccess` menolak eksekusi skrip (`RemoveHandler` + `FilesMatch` deny) dan dibuat idempoten oleh `update-webhosting.sh`.
- `api-proxy.php` menolak body > 16MB dengan HTTP 413.
- Catatan: `public_html/uploads` adalah symlink ke `~/singgah-pos/uploads`; direktif `.htaccess` di dalamnya berlaku selama `AllowOverride` mengizinkan `FileInfo`/`AuthConfig` (default hosting ini).

---

### F-04: Log mungkin mencakup data pribadi (Tinggi)

**Deskripsi**: Beberapa `log.Printf` dalam kode mungkin mencakup data pribadi (nomor HP, nama pelanggan, detail transaksi). Ini melanggar prinsip minimalisasi data dan UU PDP.

**Lokasi**: Beberapa handler dan usecase yang mencetak data request/response

**Mitigasi**: Review semua `log.Printf` dan `fmt.Sprintf` dalam log, pastikan tidak mencakup data pribadi. Gunakan placeholder untuk data sensitif.

**Status**: ✅ **Sudah direview (2026-12-03, commit `3aa242b`)** — tidak ada `log.Printf` yang mencetak field request (nama/telepon/email/payload); log hanya berisi error value, method, dan path. Debug `fmt.Printf("[upload-logo] Content-Type/Content-Length")` dihapus dan diganti `log.Printf` minimal. Guardrail: jangan log body request atau field pelanggan.

---

### F-05: Tidak ada header keamanan (Sedang)

**Deskripsi**: Tidak ada header CSP, HSTS, X-Content-Type-Options, frame-ancestors, atau Referrer-Policy. Rentan terhadap clickjacking, MIME sniffing, dan terkait.

**Lokasi**: Server (`.htaccess`, web server config), `web-dashboard/next.config.js`

**Mitigasi**:
1. Tambahkan header keamanan di `.htaccess` atau web server config
2. Atur `Content-Security-Policy` yang memungkinkan hanya sumber tepercaya
3. Aktifkan `Strict-Transport-Security` (HSTS)
4. Atur `X-Content-Type-Options: nosniff`
5. Atur `X-Frame-Options: DENY` atau `SAMEORIGIN`

**Status**: ✅ **Sudah diperbaiki (2026-12-03, commit `3aa242b`)** — `.htaccess` kini mengirim `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy` (geolocation/microphone/camera dimatikan), dan `Strict-Transport-Security` hanya pada HTTPS. **CSP belum diaktifkan** karena dashboard Next.js memakai inline script — perlu uji terpisah sebelum dipasang.

---

### F-06: Tidak ada pemindaian rahasia dan dependensi di CI (Sedang)

**Deskripsi**: CI (GitHub Actions) tidak menjalankan pemindaian rahasia (secrets scanning) atau pemindaian kerentanan dependensi. Rahasia sengaja dapat ter-commit tanpa terdeteksi.

**Lokasi**: `.github/workflows/main.yml`

**Mitigasi**:
1. Tambahkan step `trufflehog` atau `gitleaks` untuk pemindaian rahasia
2. Tambahkan step `npm audit` dan `go vulncheck` untuk dependensi
3. Buat step gagal jika ditemukan rahasia atau kerentanan kritis

**Status**: ⚠️ **Sebagian diperbaiki (2026-12-03, commit `3aa242b`)** — job `Secret Scan (gitleaks)` ditambahkan dan **memblokir** `publish-deploy-package`. Pemindaian sengaja memakai `--no-git` (isi repo di HEAD) karena commit historis pernah memuat kredensial yang sudah dirotasi di `47e970f`. `govulncheck` dan `npm audit` tetap **informasional** (`continue-on-error`) karena ada 12 high + 1 critical dari dependensi `xlsx` — lihat hutang teknis di bawah.

---

## 3. Kontrol yang Sudah Tersedia

| Kontrol | Lokasi | Status |
|---------|--------|--------|
| Autentikasi server-side | Middleware | Tersedia |
| Otorisasi berbasis role | Middleware + usecase | Tersedia (perlu verifikasi konsistensi) |
| Kueri berparameter (anti SQL injection) | GORM repository | Tersedia |
| Validasi input allow-list | Request struct dengan binding | Tersedia (perlu verifikasi semua endpoint) |
| Audit log | `backend/internal/usecase/audit.go` | Tersedia |
| Outbox PSAK idempoten | `backend/internal/repository/postgres/outbox_repo.go` | Tersedia |
| DB connection pool terbatas | `backend/internal/database/database.go` | Tersedia (SetMaxOpenConns(10), SetMaxIdleConns(2)) |
| GOMAXPROCS=1, GOMEMLIMIT=200MiB | `start.sh` | Tersedia |
| Security scan di CI | `.github/workflows/main.yml` | Tersedia (govulncheck + npm audit) |

---

## 4. Rekomendasi Prioritas

| Prioritas | Aksi | Estimasi |
|-----------|------|----------|
| 1 | ~~Validasi upload berkas (tipe + ukuran + di luar webroot)~~ ✅ selesai `3aa242b` | — |
| 2 | ~~Rate limit endpoint login~~ ✅ sudah ada | — |
| 3 | ~~Header keamanan (HSTS, dll.)~~ ✅ selesai `3aa242b`; CSP tersisa | 0.5 hari |
| 4 | ~~Verifikasi role owner pada setiap mutasi bagi hasil~~ ✅ terverifikasi | — |
| 5 | ~~Review log untuk data pribadi~~ ✅ selesai | — |
| 6 | ~~Pemindaian rahasia di CI~~ ✅ gitleaks memblokir | — |
| 7 | Ganti `xlsx` → `exceljs`, lalu jadikan `npm audit` blocking | 1–2 hari |

---

## 5. Verifikasi

| # | Pemeriksaan | Tingkat | Status |
|---|-------------|---------|--------|
| 1 | Tidak ada rahasia di repositori | P0 | ✅ Terverifikasi (gitleaks working tree; kredensial historis dirotasi di `47e970f`) |
| 2 | Otorisasi level objek di semua endpoint | P0 | ✅ Sudah diaudit (BUG-023, BUG-020; role gate bagi hasil lengkap) |
| 3 | Upload berkas divalidasi tipe dan ukuran | P0 | ✅ Diperbaiki (`3aa242b`, F-03) |
| 4 | Rate limit pada endpoint sensitif | P1 | ✅ Sudah ada (F-01) |
| 5 | Header keamanan dipasang | P1 | ✅ Diperbaiki kecuali CSP (`3aa242b`, F-05) |
| 6 | Log tanpa data sensitif | P1 | ✅ Direview (`3aa242b`, F-04) |
| 7 | Pemindaian dependensi dan rahasia di CI | P1 | ⚠️ Secrets scan aktif & memblokir; dependency scan informasional (hutang `xlsx`) |

---

## 6. Hutang Teknis Keamanan

| Item | Dampak | Rencana |
|------|--------|---------|
| `npm audit`: 12 high + 1 critical dari `xlsx` | Kerentanan prototype pollution/ReDoS pada library spreadsheet | Ganti `xlsx` dengan library terpelihara (mis. `exceljs`) atau isolasi parse di server, lalu naikkan `npm audit --audit-level=high` menjadi blocking |
| CSP belum dipasang | Clickjacking/XSS mitigation belum maksimal (X-Frame-Options sudah ada) | Susun CSP longgar (nonce/hash) lalu uji dashboard + PWA sebelum diaktifkan |
| Sejarah git memuat kredensial lama | Risiko bila repo dibocorkan (kredensial sudah dirotasi) | Opsional: `git filter-repo` + force-push terjadwal, atau biarkan dengan catatan rotasi |

---

## 6. Risiko Tersisa

Meskipun semua mitigasi diterapkan, risiko berikut tetap ada dan harus diterima oleh pemilik produk:

1. **Risiko shared hosting**: Terbatasnya `ulimit -u` dan `GOMEMLIMIT=200MiB` dapat menyebabkan crash pada beban tinggi. Mitigasi: patuhi constraint AGENTS.md, monitoring memory.
2. **Risiko data historis**: Data sebelum outbox PSAK tidak memiliki jurnal lengkap. Mitigasi: jalankan script backfill (Area 1).
3. **Risiko tim satu orang**: Satu orang memegang semua pengetahuan operasional. Mitigasi: dokumentasi runbook (Area 2).

---

## 7. Persetujuan

Disetujui oleh: ____________________  Tanggal: __________

Pemilik produk menerima risiko tersisa yang tercantum di bagian 6.
