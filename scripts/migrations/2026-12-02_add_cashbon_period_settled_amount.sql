-- Migration: Tambah kolom barista_cashbons.period_settled_amount
-- Dibuat: 2026-12-02
-- Alasan: BUG-011 — kasbon kini bisa lunas sebagian (status 'partial').
--         Kolom ini mencatat nominal yang dipotong oleh periode terakhir
--         (period_id) sehingga Recalculate/Delete bisa mengembalikan sisa
--         kasbon secara tepat tanpa mengubah Amount asli.
--         RUN_MIGRATIONS default off, jadi kolom ini wajib ditambahkan manual
--         atau via update-webhosting.sh (Step 4b).
--
-- Jalankan di server produksi:
--   mysql -u <user> -p <database> < 2026-12-02_add_cashbon_period_settled_amount.sql
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

-- Idempoten: hanya tambah kolom bila belum ada (kompatibel MySQL 8 & MariaDB).
SET @col_exists = (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'barista_cashbons'
    AND COLUMN_NAME = 'period_settled_amount'
);
SET @ddl = IF(@col_exists = 0,
  'ALTER TABLE `barista_cashbons` ADD COLUMN `period_settled_amount` DOUBLE NOT NULL DEFAULT 0 AFTER `remaining_balance`',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- Backfill: kasbon pending lama yang remaining_balance-nya masih 0 berarti
-- belum pernah dipotong, jadi sisa utangnya = amount.
UPDATE `barista_cashbons`
SET `remaining_balance` = `amount`
WHERE `status` = 'pending'
  AND (`remaining_balance` IS NULL OR `remaining_balance` = 0);
