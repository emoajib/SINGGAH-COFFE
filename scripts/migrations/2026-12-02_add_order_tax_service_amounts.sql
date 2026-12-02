-- Migration: Tambah kolom orders.tax_amount & orders.service_amount
-- Dibuat: 2026-12-02
-- Alasan: BUG-015 — porsi pajak & service charge harus disimpan saat order
--         dibuat agar jurnal PSAK (2102 Utang Pajak / 4102 Pendapatan Service)
--         tetap benar pada semua jalur pelunasan (kasir, QRIS webhook,
--         CompletePaymentWithMethod). Tanpa kolom ini, jalur pelunasan
--         mengirim tax/service = 0.
--         RUN_MIGRATIONS default off → tambahkan manual atau via update-webhosting.sh.
--
-- Jalankan di server produksi:
--   mysql -u <user> -p <database> < 2026-12-02_add_order_tax_service_amounts.sql
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

SET @tax_exists = (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'orders' AND COLUMN_NAME = 'tax_amount'
);
SET @ddl = IF(@tax_exists = 0,
  'ALTER TABLE `orders` ADD COLUMN `tax_amount` DOUBLE NOT NULL DEFAULT 0 AFTER `total_amount`',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @service_exists = (
  SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'orders' AND COLUMN_NAME = 'service_amount'
);
SET @ddl = IF(@service_exists = 0,
  'ALTER TABLE `orders` ADD COLUMN `service_amount` DOUBLE NOT NULL DEFAULT 0 AFTER `tax_amount`',
  'SELECT 1');
PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
