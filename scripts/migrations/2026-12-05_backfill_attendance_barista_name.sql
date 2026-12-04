-- Migration: Backfill attendances.barista_name dari tabel baristas
-- Dibuat: 2026-12-05
-- Alasan: BUG-040 — form "Catat kehadiran" hanya mengirim barista_id, sehingga
--         attendances.barista_name tersimpan kosong. Sinkron Bagi Hasil
--         mencocokkan kehadiran dengan nama orang di periode, jadi absensi yang
--         valid tidak pernah ikut terhitung ("Tidak ada kehadiran yang cocok").
--         Kode sudah diperbaiki (Record mengisi nama, query sinkron fallback ke
--         baristas), migration ini merapikan baris lama agar daftar kehadiran
--         juga menampilkan nama.
--
-- Idempoten: hanya mengisi baris yang namanya kosong.
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

UPDATE attendances a
JOIN baristas b ON b.id = a.barista_id
SET a.barista_name = b.name
WHERE (a.barista_name IS NULL OR TRIM(a.barista_name) = '')
  AND b.name IS NOT NULL
  AND TRIM(b.name) <> '';
