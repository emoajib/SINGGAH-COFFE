# Runbook SRE — Singgah Coffee POS

Prosedur operasi, insiden, dan pemulihan untuk produksi Singgah Coffee POS.

## 1. Tanggung Jawab

| Peran | Tanggung Jawab |
|-------|---------------|
| SRE / Operator | Memantau metrik, menanggapi peringatan, menjalankan backup |
| Developer | Memperbaiki bug, deploy, code review |
| Owner | Persetujuan deploy, keputusan risiko, kontak escalasi terakhir |

## 2. Jadwal Siaga (On-Call)

- **Pertama**: Developer utama (buka tiket, respon peringatan)
- **Escalasi**: Owner (jika developer tidak dapat dihubungi > 1 jam)
- Jadwal tidak bergilir karena tim satu orang; dokumentasi ini adalah cadangan pengetahuan

## 3. Tingkat Insiden (Severity)

| Tingkat | Definisi | Target Respons | Contoh |
|---------|----------|----------------|--------|
| SEV1 | Layanan utama tidak bisa diakses (POS mati total) | 15 menit | `/health` error, DB down |
| SEV2 | Fitur penting terganggu (pembayaran, upload) | 1 jam | Order tidak bisa diselesaikan |
| SEV3 | Fitur tidak penting terganggu | 4 hari kerja | Laporan tidak tersedia |
| SEV4 | Kosmetik / pengingat | Mingguan | Typo di UI |

## 4. Prosedur Insiden

1. **Pulihkan layanan dulu** — mitigasi/rollback/penyaringan lalu lintas, cari akar masalah sesudahnya
2. **Catat linimasa** sambil bekerja
3. **Komunikasi** pembaruan berkala yang jujur kepada pemangku kepentingan
4. **Postmortem tanpa menyalahkan** dalam beberapa hari kerja untuk SEV1/SEV2

## 5. Runbook per Peringatan

### HEALTH_DOWN — `/health` tidak merespons 200

**Dampak**: Pengguna tidak dapat memverifikasi kesiapan sistem; kasir tidak bisa memulai transaksi.

**Diagnosis**:
1. `curl -f https://sosiomen.com/health` — periksa response
2. Periksa log backend: `tail -f /var/log/singgah/backend.log`
3. Periksa proses backend: `ps aux | grep singgah`
4. Periksa database: `mysql -e "SELECT 1"`
5. Periksa `start.sh` apakah berjalan

**Mitigasi**:
1. Restart backend: `bash start.sh`
2. Jika DB down, hubungi penyedia hosting
3. Jika masih error, rollback deploy terakhir

**Eskalasi**: Owner jika tidak pulih dalam 30 menit.

**Verifikasi**: `curl -f https://sosiomen.com/health` mengembalikan `{"status":"ok"}`.

---

### PAYMENT_ERROR — Error rate pembayaran > 1%

**Dampak**: Pelanggan tidak bisa menyelesaikan pembayaran, kerugian langsung.

**Diagnosis**:
1. Periksa log backend untuk error pembayaran
2. Periksa webhook QRIS (Xendit/Midtrans) — apakah webhook ricevuti
3. Periksa status order di DB — apakah ada order yang menunggu lebih dari 15 menit
4. Periksa `api-proxy.php` — apakah forwarding berfungsi

**Mitigasi**:
1. Aktifkan mode "Cash only" sementara (nonaktifkan QRIS/Transfer)
2. Proses pembayaran secara manual via Buku Kas
3. Rollback jika disebabkan oleh deploy terbaru

**Eskalasi**: Owner segera.

**Verifikasi**: Satu pembaharan uji coba berhasil (uji upload file kecil).

---

### UPLOAD_FAIL — Upload file gagal

**Dampak**: Tidak dapat mengunggah logo, stempel, atau berkas pendukung.

**Diagnosis**:
1. Periksa `api-proxy.php` — apakah multipart forwarding berfungsi
2. Periksa izin direktori upload di server
3. Periksa ruang disk: `df -h`
4. Periksa log `api-proxy.php`

**Mitigasi**:
1. Bersihkan berkas lama di direktori upload
2. Perbaiki izin direktori: `chmod 755 uploads/`
3. Jika `api-proxy.php` error, periksa cURL error log

**Eskalasi**: Developer jika kode perlu diubah; Owner jika server perlu intervensi hosting.

**Verifikasi**: Unggah satu berkas uji (< 1 MB) berhasil.

---

### DB_POOL — Koneksi database mendekati batas

**Dampak**: Permintaan baru ditolak dengan `fatal error: newosproc` atau timeout.

**Diagnosis**:
1. Periksa `SHOW PROCESSLIST` di MySQL
2. Periksa `ulimit -u` di server
3. Periksa apakah ada goroutine bocor (`go tool pprof` jika tersedia)

**Mitigasi**:
1. Restart backend untuk membersihkan koneksi: `bash start.sh`
2. Periksa apakah ada handler yang tidak menutup `sql.Rows`
3. Pastikan DB connection pool memakai `SetMaxOpenConns(10)`, `SetMaxIdleConns(2)`

**Eskalasi**: Developer jika ada bocor koneksi dalam kode.

**Verifikasi**: `/health` merespons 200, tidak ada error koneksi di log.

---

### MEM_HIGH — Memory mendekati GOMEMLIMIT

**Dampak**: Proses backend dapat dihentikan OOM killer.

**Diagnosis**:
1. Periksa `free -m` dan `ps aux --sort=-%mem`
2. Periksa `GOMEMLIMIT` di `start.sh`
3. Periksa apakah ada polling goroutine atau unlimited retry

**Mitigasi**:
1. Restart backend: `bash start.sh`
2. Periksa tidak ada `go func()` per task/request (pakai worker pool)
3. Periksa tidak ada unlimited retries/polling goroutines

**Eskalasi**: Developer jika ada memory leak dalam kode.

**Verifikasi**: Memory usage stabil di bawah 80% `GOMEMLIMIT`.

---

## 6. Backup & Pemulihan

### Strategi 3-2-1
- 3 salinan data
- 2 media berbeda
- 1 salinan di luar lokasi/terpisah

### Jadwal
| Jenis | Frekuensi | Retensi | Lokasi |
|-------|-----------|---------|--------|
| Database dump | Per jam | 7 hari | Server lokal + terlokal |
| File upload | Per hari | 30 hari | Server lokal + terlokal |
| Full system | Per minggu | 90 hari | Terlokal |

### Uji Restore
- Diuji minimal 1x per minggu
- Hasil dan durasi dicatat
- RPO (1 jam) dan RTO (4 jam) divalidasi

Skrip backup: `scripts/backup.sh`

---

## 7. Postmortem Template

```
Judul Insiden: [Singkat]
Tanggal: [YYYY-MM-DD]
Durasi: [Mulai → Selesai]
Tingkat: [SEV1/SEV2/SEV3/SEV4]
Ringkasan: [Apa yang terjadi]
Dampak: [Apa yang dirasakan pengguna]
Linimasa: [Waktu → Aksi → Hasil]
Akar Masalah: [Penyebab utama]
Faktor Penyumbang: [Hal lain yang memperberat]
Apa yang Berjalan Baik: [Hal yang berhasil]
Apa yang Perlu Diperbaiki: [Tindakan dengan pemilik dan tenggat]
Tindakan Pencegahan: [Agar tidak berulang]
```

---

## 8. Verifikasi

| # | Pemeriksaan | Tingkat | Status |
|---|-------------|---------|--------|
| 1 | Backup berjalan dan pemulihan diuji | P0 | Belum diuji |
| 2 | Perjalanan kritis punya SLI/SLO | P0 | SLO_METRICS.md |
| 3 | Jalur escalasi dan jadwal siaga ada | P0 | Dokumen ini |
| 4 | Log, metrik, health check tersedia | P0 | `/health` endpoint |
| 5 | Setiap peringatan halaman punya runbook | P1 | Dokumen ini |
| 6 | Prosedur insiden dan postmortem ditetapkan | P1 | Dokumen ini |
