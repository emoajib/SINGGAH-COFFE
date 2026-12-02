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

**Status**: Belum diperbaiki

---

### F-02: Endpoint bagi hasil belum memverifikasi role owner pada setiap request (Tinggi)

**Deskripsi**: Beberapa mutasi bagi hasil (Finalize, Recalculate, Delete, MarkAsPaid) harus hanya dapat diakses oleh owner, tetapi verifikasi role belum konsisten di semua endpoint. Manajer seharusnya hanya bisa preview (read-only) dan catat kasbon.

**Lokasi**: `backend/internal/usecase/profit_sharing_usecase.go`, route handler profit-sharing

**Mitigasi**: Tambahkan pengecekan `role == "owner"` di setiap endpoint mutasi bagi hasil. Manajer tetap bisa `PreviewReadOnly` dan `CreateCashbon`, tapi tidak bisa `Finalize`, `Recalculate`, `Delete`, atau `MarkAsPaid`.

**Status**: Sudah sebagian diterapkan di kode (manager preview read-only), perlu verifikasi endpoint-level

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

**Status**: Belum diperbaiki

---

### F-04: Log mungkin mencakup data pribadi (Tinggi)

**Deskripsi**: Beberapa `log.Printf` dalam kode mungkin mencakup data pribadi (nomor HP, nama pelanggan, detail transaksi). Ini melanggar prinsip minimalisasi data dan UU PDP.

**Lokasi**: Beberapa handler dan usecase yang mencetak data request/response

**Mitigasi**: Review semua `log.Printf` dan `fmt.Sprintf` dalam log, pastikan tidak mencakup data pribadi. Gunakan placeholder untuk data sensitif.

**Status**: Perlu review kode menyeluruh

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

**Status**: Belum diterapkan

---

### F-06: Tidak ada pemindaian rahasia dan dependensi di CI (Sedang)

**Deskripsi**: CI (GitHub Actions) tidak menjalankan pemindaian rahasia (secrets scanning) atau pemindaian kerentanan dependensi. Rahasia sengaja dapat ter-commit tanpa terdeteksi.

**Lokasi**: `.github/workflows/main.yml`

**Mitigasi**:
1. Tambahkan step `trufflehog` atau `gitleaks` untuk pemindaian rahasia
2. Tambahkan step `npm audit` dan `go vulncheck` untuk dependensi
3. Buat step gagal jika ditemukan rahasia atau kerentanan kritis

**Status**: Security scan sudah ada di CI (govulncheck + npm audit), perlu verifikasi apakah secrets scan juga ada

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
| 1 | Validasi upload berkas (tipe + ukuran + di luar webroot) | 1 hari |
| 2 | Rate limit endpoint login | 1 hari |
| 3 | Header keamanan (CSP, HSTS, dll.) | 0.5 hari |
| 4 | Verifikasi role owner pada setiap mutasi bagi hasil | 0.5 hari |
| 5 | Review log untuk data pribadi | 1 hari |
| 6 | Pemindaian rahasia di CI | 0.5 hari |

---

## 5. Verifikasi

| # | Pemeriksaan | Tingkat | Status |
|---|-------------|---------|--------|
| 1 | Tidak ada rahasia di repositori | P0 | Belum dipindai |
| 2 | Otorisasi level objek di semua endpoint | P0 | Perlu review |
| 3 | Upload berkas divalidasi tipe dan ukuran | P0 | Belum diperbaiki (F-03) |
| 4 | Rate limit pada endpoint sensitif | P1 | Belum diterapkan (F-01) |
| 5 | Header keamanan dipasang | P1 | Belum diterapkan (F-05) |
| 6 | Log tanpa data sensitif | P1 | Perlu review (F-04) |
| 7 | Pemindaian dependensi dan rahasia di CI | P1 | Sebagian ada, perlu secrets scan (F-06) |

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
