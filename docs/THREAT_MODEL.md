# Threat Model — Singgah Coffee POS (STRIDE)

Dokumen ini mencatat ancaman potensial, dampak, probabilitas, dan mitigasi untuk aset utama sistem. Menggunakan metode STRIDE (Spoofing, Tampering, Repudiation, Information disclosure, Denial of service, Elevation of privilege).

## 1. Aset dan Batas Kepercayaan

| Aset | Deskripsi | Batas Kepercayaan | Pengguna |
|------|-----------|-------------------|----------|
| Data transaksi (order, kasir) | Data penjualan, pembayaran, order items | Browser → api-proxy.php → Backend → MySQL | Kasir, pelanggan (self-order) |
| Data bagi hasil & kasbon | Data pembagian laba, kasbon barista | Backend internal → MySQL | Owner (read-write), Manajer (read-only bagi hasil) |
| Data pelanggan (loyalty, HP) | Nomor HP, nama, stempel, reward | QR page → Backend → MySQL | Pelanggan, kasir |
| Unggah berkas (logo, stempel) | Berkas gambar/logo untuk branding | Browser → api-proxy.php → Direktori upload | Owner, Manajer |
| Konfigurasi sistem | Settings, akun, api keys | Backend → MySQL / Environment | Owner |

## 2. Tabel Ancaman (STRIDE)

| ID | Ancaman | STRIDE | Aset Terlibat | Dampak | Probabilitas | Tingkat | Mitigasi | Status |
|----|---------|--------|---------------|--------|--------------|---------|----------|--------|
| T-01 | Spoofing identitas kasir (sesi dicuri/dipalsukan) | Spoofing | Data transaksi | Akses tidak sah ke POS, transaksi palsu | Sedang | Tinggi | Autentikasi server-side, session cookie `HttpOnly`, `Secure`, `SameSite=Strict`, regenerasi ID sesi saat login | Belum diuji |
| T-02 | Manipulasi data transaksi (ubah jumlah/order) | Tampering | Data transaksi | Saldo kasir & bagi hasil salah, kerugian finansial | Tinggi | Kritis | Otorisasi level objek di server setiap request, kueri berparameter (GORM), validasi input di batas sistem | Belum diuji |
| T-03 | Penyampaian data pelanggan (nomor HP bocor) | Information disclosure | Data pelanggan | Pelanggaran privasi, pelanggaran PDP (UU 27/2022) | Sedang | Tinggi | TLS 1.2+ untuk semua lalu lintas, log tanpa data pribadi, output escape, maskir nomor HP di UI | Belum diuji |
| T-04 | Upload berkas berbahaya (shell script, executable) | Elevation of privilege | Unggah berkas | Eksekusi kode di server, takeover sistem | Tinggi | Kritis | Batas tipe/ukuran berkas, ganti nama berkas, simpan di luar webroot, tidak dieksekusi, scan malware jika relevan | Belum diuji |
| T-05 | Serangan brute force login | Denial of service | Semua aset | Akun terkunci, layanan tidak tersedia | Sedang | Tinggi | Rate limit, penundaan progresif, pesan error login generic (tidak membocorkan keberadaan akun) | Belum diuji |
| T-06 | Injeksi SQL via input pengguna | Tampering / Information disclosure | Semua aset | Data DB rusak, dicuri, atau dihapus | Tinggi | Kritis | Semua kueri pakai parameter binding (GORM), tidak ada raw SQL dengan input pengguna, allow-list validasi input | Belum diuji |
| T-07 | Repudiasi transaksi (kasir menolak telah memproses order) | Repudiation | Data transaksi | Sengket keuangan, tidak ada audit trail | Rendah | Sedang | Log terstruktur dengan correlation ID, audit log setiap perubahan, timestamp server | Belum diuji |
| T-08 | Elevation of privilege (manajer mengakses fitur owner) | Elevation of privilege | Data bagi hasil | Manajer bisa klik "Proses Bagi Hasil" (harus owner-only) | Sedang | Tinggi | Role-based access control di middleware, pemeriksaan role di setiap endpoint, UI menyembunyikan fitur owner untuk manajer | Belum diuji |

## 3. Tingkat Keparahan

| Tingkat | Definisi | Target Penanganan |
|---------|----------|-------------------|
| Kritis | Bisa dieksploitasi dari luar, data finansial risiko tinggi | Dalam hitungan hari |
| Tinggi | Butuh autentikasi, dampak operasional signifikan | Dalam 1-2 minggu |
| Sedang | Dampak terbatas, butuh kondisi khusus | Dalam 1 bulan |
| Rendah | Dampak kosmetik, risiko kecil | Backlog reguler |

## 4. Kontrol Keamanan yang Diterapkan

| Kontrol | Lokasi | Status | Catatan |
|---------|--------|--------|---------|
| Autentikasi server-side | `backend/internal/delivery/middleware/` | Tersedia | Perlu verifikasi session cookie |
| Otorisasi level objek (IDOR) | Setiap usecase/handler | Perlu review | Setiap endpoint harus cek `outletID` dan kepemilikan |
| Kueri berparameter (anti SQL injection) | GORM di semua repository | Tersedia | Tidak ada raw SQL dengan input pengguna |
| Validasi input allow-list | `backend/internal/delivery/request/` | Perlu review | Setiap request struct harus punya binding validation |
| Batas unggah berkas | `api-proxy.php`, handler upload | Perlu review | AGENTS.md mewajibkan multipart forwarding; perlu verifikasi tipe/ukuran |
| Output escape (anti XSS) | Templates/UI | Perlu review | Perlu verifikasi semua output di-escape sesuai konteks |
| Header keamanan | Server / web-dashboard | Perlu review | CSP, HSTS, X-Content-Type-Options, frame-ancestors |
| Rate limit (anti brute force) | Middleware | Tidak tersedia | Perlu ditambahkan |
| Audit log | `backend/internal/usecase/audit.go` | Tersedia | Perlu verifikasi semua peristiwa penting dicatat |
| Log tanpa data sensitif | Semua handler | Perlu review | Periksa tidak ada nomor HP/sandi di log |

## 5. Temuan yang Perlu Ditindaklanjuti

| ID | Temuan | Keparahan | Lokasi | Perbaikan yang Diperlukan |
|----|--------|-----------|--------|--------------------------|
| F-01 | Tidak ada rate limit pada endpoint login | Tinggi | `backend/internal/delivery/handler/auth_handler.go` | Tambahkan middleware rate limit |
| F-02 | Endpoint bagi hasil belum memverifikasi role owner pada setiap request | Tinggi | `backend/internal/usecase/profit_sharing_usecase.go` | Tambahkan pengecekan role di setiap mutasi |
| F-03 | Upload berkas belum divalidasi tipe dan ukuran secara ketat | Kritis | `backend/internal/delivery/handler/upload_handler.go`, `api-proxy.php` | Tambahkan validasi tipe MIME dan ukuran maksimal |
| F-04 | Log mungkin mencakup data pribadi (nomor HP) | Tinggi | Semua handler | Review semua log, hapus data pribadi |
| F-05 | Tidak ada header keamanan (CSP, HSTS, X-Content-Type-Options) | Sedang | `web-dashboard/`, server | Tambahkan header keamanan di server dan Next.js |

## 6. Verifikasi

| # | Pemeriksaan | Tingkat | Status |
|---|-------------|---------|--------|
| 1 | Tidak ada rahasia di repositori, log, atau bundel klien | P0 | Belum dipindai |
| 2 | Otorisasi dipaksa di server pada setiap permintaan, termasuk level objek | P0 | Perlu review kode |
| 3 | Kueri berparameter; output di-escape; unggahan dibatasi | P0 | Perlu review |
| 4 | Sandi di-hash dengan algoritma yang tepat | P0 | Perlu verifikasi |
| 5 | HTTPS/TLS untuk semua lalu lintas | P0 | Perlu verifikasi di server |
| 6 | Tidak ada kerentanan Kritis/Tinggi yang diketahui dan belum ditangani | P0 | Belum ada scan |
| 7 | Threat model ada untuk fitur berisiko tinggi | P1 | Dokumen ini |
| 8 | Header keamanan dan konfigurasi aman default | P1 | Belum diterapkan |
| 9 | Pencatatan peristiwa keamanan tanpa data sensitif | P1 | Perlu review |
| 10 | Batas laju dan perlindungan brute force | P1 | Belum diterapkan |
| 11 | Pemindaian dependensi dan rahasia berjalan di CI | P1 | Belum diterapkan |
