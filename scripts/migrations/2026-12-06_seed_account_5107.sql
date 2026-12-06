-- Migration: tambah akun 5107 Beban Susut Persediaan untuk setiap outlet.
-- Dibuat: 2026-12-06
-- Alasan (BUG-045): selisih stock opname (susut) wajib punya lawan jurnal.
-- Tanpa akun 5107, jurnal penyesuaian persediaan tidak bisa dibuat dan saldo
-- 1103 Persediaan di buku besar akan terus berbeda dari nilai fisik.
--
-- Idempoten: INSERT ... SELECT ... WHERE NOT EXISTS, aman diulang.
-- Hanya membuat akun untuk outlet yang BELUM punya 5107. Akun induk 5100
-- (Harga Pokok Penjualan) dicari per outlet; bila outlet belum punya 5100,
-- akun dibuat tanpa induk (parent_id NULL) agar seed bisa dilengkapi manual.
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

INSERT INTO `psak_accounts`
  (`code`, `name`, `type`, `parent_id`, `level`, `is_header`, `is_contra`,
   `normal_balance`, `is_active`, `description`, `outlet_id`,
   `created_at`, `updated_at`)
SELECT
  '5107',
  'Beban Susut Persediaan',
  'expense',
  (SELECT p.id FROM `psak_accounts` p
     WHERE p.code = '5100' AND p.outlet_id = o.outlet_id AND p.deleted_at IS NULL
     LIMIT 1),
  3, 0, 0, 'debit', 1,
  'Selisih kurang persediaan hasil stock opname (susut)',
  o.outlet_id,
  NOW(), NOW()
FROM (
  SELECT DISTINCT outlet_id FROM `psak_accounts` WHERE deleted_at IS NULL
) AS o
WHERE NOT EXISTS (
  SELECT 1 FROM `psak_accounts` a
  WHERE a.code = '5107' AND a.outlet_id = o.outlet_id AND a.deleted_at IS NULL
);
