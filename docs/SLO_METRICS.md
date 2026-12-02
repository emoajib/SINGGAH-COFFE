# SLO & Metrik — Singgah Coffee POS

Dokumen ini mendefinisikan SLI (Service Level Indicator), SLO (Service Level Objective), dan anggaran kesalahan untuk perjalanan pengguna kritis pada produksi.

## 1. Asumsi

| Item | Nilai | Keterangan |
|------|-------|------------|
| RPO | 1 jam | Backup database per jam |
| RTO | 4 jam | Pulih dari backup dalam 4 jam |
| Jam sibuk | 07:00–22:00 WIB | Operasional kedai coffee |
| Tim siaga | 1 orang | Developer juga berperan SRE |
| Hosting | Shared hosting (rumahweb/sosiomen.com) | `GOMAXPROCS=1`, `GOMEMLIMIT=200MiB` |

## 2. SLI dan SLO

| # | SLI | Definisi | SLO (30 hari) | Anggaran Kesalahan |
|---|-----|----------|---------------|-------------------|
| SLI-01 | Kesehatan sistem | `%` permintaan `/health` yang merespons HTTP 200 | 99.5% | 0.5% |
| SLI-02 | Pembayaran berhasil | `%` order yang status `Completed` tanpa error | 99.0% | 1.0% |
| SLI-03 | Upload file | `%` file upload via `api-proxy.php` yang sukses | 98.0% | 2.0% |
| SLI-04 | Latensi API | `p95` waktu respons endpoint kasir < 2 detik | 95.0% | 5.0% |

**SLA kontrak** (jika ada) harus lebih longgar daripada SLO internal.

## 3. Empat Sinyal Emas (Golden Signals)

| Metrik | Metode Pengukuran | Target |
|--------|-------------------|--------|
| Rate (lalu lintas) | Request per menit ke `/health`, `/api/order`, `/api/upload` | Baseline harian |
| Error (kesalahan) | `%` response HTTP 5xx + error bisnis | < 1% |
| Duration (latensi) | p95 waktu respons | < 2000 ms |
| Saturasi (sumber daya) | `GOMAXPROCS=1`, `GOMEMLIMIT=200MiB`, DB connection pool | < 80% |

## 4. Daftar Peringatan (Alerts)

Setiap peringatan harus dapat ditindak, punya pemilik, dan punya runbook.

| ID | Gejala | Ambang Batasi | Tingkat | Pemilik | Runbook |
|----|--------|---------------|---------|---------|---------|
| ALR-01 | `/health` merespons non-200 atau timeout | > 5 menit | Halaman | SRE | SRE_RUNBOOK.md#HEALTH_DOWN |
| ALR-02 | Error rate pembayaran > 1% | > 5 menit | Halaman | Developer | SRE_RUNBOOK.md#PAYMENT_ERROR |
| ALR-03 | Upload file gagal | > 3 kali berturut-turut | Tiket | Developer | SRE_RUNBOOK.md#UPLOAD_FAIL |
| ALR-04 | DB connection pool mendekati batas | > 80% | Tiket | SRE | SRE_RUNBOOK.md#DB_POOL |
| ALR-05 | Memory mendekati `GOMEMLIMIT` | > 90% | Tiket | SRE | SRE_RUNBOOK.md#MEM_HIGH |

Peringatan yang diabaikan selama 1 kali siklus akan ditinjau untuk dihapus atau diperbaiki (mencegah alert fatigue).

## 5. Health Check

Endpoint `/health` wajib merespons:
- HTTP 200 dengan body `{"status":"ok"}`
- Memeriksa koneksi database (ping)
- Memeriksa ketersediaan direktori upload

Tidak boleh mencakup data pribadi atau rahasia dalam response.

## 6. Log

- Format terstruktur (JSON) dengan correlation ID
- Tanpa data pribadi (nomor HP, nama pelanggan, sandi, token)
- Retensi minimal 30 hari
- Peristiwa keamanan (login gagal, perubahan hak akses) dicatat terpisah

## 7. Verifikasi

| # | Pemeriksaan | Tingkat | Status |
|---|-------------|---------|--------|
| 1 | `/health` merespons HTTP 200 | P0 | Belum diuji di produksi |
| 2 | SLI/SLO terdefinisi dan diukur | P1 | Dokumen ini |
| 3 | Setiap peringatan punya runbook dan pemilik | P1 | Dokumen ini |
| 4 | Backup diuji restore minimal 1x | P0 | Lihat `scripts/backup.sh` |
