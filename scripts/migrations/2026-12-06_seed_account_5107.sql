-- Migration: tambah akun 5107 Beban Susut Persediaan untuk setiap outlet.
-- Dibuat: 2026-12-06
-- Alasan (BUG-045): selisih stock opname (susut) wajib punya lawan jurnal.
-- Tanpa akun 5107, jurnal penyesuaian persediaan tidak bisa dibuat dan saldo
-- 1103 Persediaan di buku besar akan terus berbeda dari nilai fisik.
--
-- Idempoten & aman diulang:
--   1) pulihkan 5107 yang terlanjur soft-delete (agar unique key code+outlet
--      tidak bentrok saat INSERT),
--   2) buat 5107 untuk outlet yang belum punya.
-- Akun induk 5100 dicari per outlet; bila tidak ada, parent_id NULL.
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

-- 1) Pulihkan akun 5107 yang pernah dihapus (soft delete).
UPDATE `psak_accounts`
SET `deleted_at` = NULL, `is_active` = 1, `updated_at` = NOW()
WHERE `code` = '5107' AND `deleted_at` IS NOT NULL;

-- 2) Buat akun 5107 untuk setiap outlet yang belum memilikinya.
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
