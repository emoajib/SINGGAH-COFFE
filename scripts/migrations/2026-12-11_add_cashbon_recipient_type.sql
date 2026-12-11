-- Migration: Tambah kolom barista_cashbons.recipient_type
-- Dibuat: 2026-12-11
-- Alasan: BUG-049 — kasbon kini berlaku untuk barista DAN pemilik (owner).
--         recipient_type = 'barista' (piutang karyawan 1106, potongan maks 50%)
--         recipient_type = 'owner'   (prive langsung 3103, tanpa cap persentase).
--         Data lama otomatis dianggap 'barista' lewat DEFAULT.
--         RUN_MIGRATIONS default off, jadi kolom ini wajib ditambahkan manual
--         atau via update-webhosting.sh (Step 4b).
--
-- Jalankan di server produksi:
--   mysql -u <user> -p <database> < 2026-12-11_add_cashbon_recipient_type.sql
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

-- Idempoten: hanya tambah kolom bila belum ada (kompatibel MySQL 8 & MariaDB).
SET @col_exists = (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'barista_cashbons'
    AND COLUMN_NAME = 'recipient_type'
);
SET @ddl = IF(@col_exists = 0,
  'ALTER TABLE `barista_cashbons` ADD COLUMN `recipient_type` VARCHAR(20) NOT NULL DEFAULT ''barista'' AFTER `person_id`',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- Guard data: nilai kosong/NULL diperlakukan sebagai barista.
UPDATE `barista_cashbons`
SET `recipient_type` = 'barista'
WHERE `recipient_type` IS NULL OR `recipient_type` = '';
