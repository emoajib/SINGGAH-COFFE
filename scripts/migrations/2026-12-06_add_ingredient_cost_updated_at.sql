-- Migration: tambah kolom ingredients.cost_updated_at
-- Dibuat: 2026-12-06
-- Alasan (BUG-044): nilai persediaan memakai "harga terakhir yang diinput".
-- UI wajib bisa menyatakan kapan harga terakhir berubah, dan audit perubahan
-- harga butuh penanda waktu. Tanpa kolom ini, nilai stok tidak dapat
-- dipertanggungjawabkan tanggalnya.
--
-- Idempoten: cek information_schema + PREPARE (kompatibel MySQL 5.7/MariaDB,
-- tidak memakai ADD COLUMN IF NOT EXISTS yang baru ada di MySQL 8.0.29+).
-- Backfill: TIDAK diisi dari updated_at (menyesatkan karena updated_at berubah
-- untuk alasan lain) — dibiarkan NULL dan UI menampilkan "belum tercatat".
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

SET @col_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'ingredients'
    AND COLUMN_NAME = 'cost_updated_at'
);

SET @ddl := IF(@col_exists = 0,
  'ALTER TABLE `ingredients` ADD COLUMN `cost_updated_at` DATETIME(3) NULL',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
