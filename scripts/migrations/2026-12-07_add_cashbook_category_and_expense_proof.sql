-- Migration: tambah kolom category ke cash_books + proof_url ke expenses.
-- Dibuat: 2026-12-07 (R5)
-- Idempoten: cek information_schema + PREPARE (kompatibel MySQL 5.7/MariaDB).
--
-- Backfill: category di cash_books diisi dari expenses berdasarkan reference
-- "expense:<id>". Entry manual (tanpa expense) dibiarkan kosong -> UI menampilkan
-- "Umum".
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

-- 1) cash_books.category
SET @col_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'cash_books'
    AND COLUMN_NAME = 'category'
);
SET @ddl := IF(@col_exists = 0,
  'ALTER TABLE `cash_books` ADD COLUMN `category` VARCHAR(50) NOT NULL DEFAULT \'\'',
  'SELECT 1');
PREPARE stmt FROM @ddl; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- Backfill category dari expenses (reference = "expense:<id>").
UPDATE `cash_books` cb
JOIN `expenses` e ON e.id = CAST(SUBSTRING_INDEX(cb.reference, ':', -1) AS UNSIGNED)
SET cb.category = e.category
WHERE cb.reference LIKE 'expense:%'
  AND (cb.category IS NULL OR cb.category = '');

-- 2) expenses.proof_url
SET @col_exists := (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'expenses'
    AND COLUMN_NAME = 'proof_url'
);
SET @ddl := IF(@col_exists = 0,
  'ALTER TABLE `expenses` ADD COLUMN `proof_url` VARCHAR(500) NOT NULL DEFAULT \'\'',
  'SELECT 1');
PREPARE stmt FROM @ddl; EXECUTE stmt; DEALLOCATE PREPARE stmt;
