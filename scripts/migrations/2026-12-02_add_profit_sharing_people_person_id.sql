-- Migration: Tambah kolom profit_sharing_people.person_id
-- Dibuat: 2026-12-02
-- Alasan: BUG-017 — tautan kasbon & bagi hasil ke barista harus pakai
--         PersonID (PK tabel baristas), bukan nama. Nama boleh berubah,
--         tapi PersonID tetap stabil, sehingga kasbon historis tidak putus
--         saat barista diganti nama.
--         Kolom ini diisi otomatis saat create cashbon & finalize bagi hasil
--         dengan mencocokkan nama barista ke tabel baristas.
--         RUN_MIGRATIONS default off, jadi kolom ini wajib ditambahkan manual
--         atau via update-webhosting.sh.
--
-- Jalankan di server produksi:
--   mysql -u <user> -p <database> < 2026-12-02_add_profit_sharing_people_person_id.sql
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

-- Idempoten: hanya tambah kolom bila belum ada.
SET @col_exists = (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'profit_sharing_people'
    AND COLUMN_NAME = 'person_id'
);
SET @ddl = IF(@col_exists = 0,
  'ALTER TABLE `profit_sharing_people` ADD COLUMN `person_id` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `period_id`',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- Index untuk pencarian cepat kasbon per barista lewat person_id.
SET @idx_exists = (
  SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'profit_sharing_people'
    AND INDEX_NAME = 'idx_profit_sharing_people_person_id'
);
SET @ddl = IF(@idx_exists = 0,
  'CREATE INDEX `idx_profit_sharing_people_person_id` ON `profit_sharing_people` (`person_id`)',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
