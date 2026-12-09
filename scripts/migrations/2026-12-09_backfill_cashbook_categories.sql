-- Migration: backfill kategori cash_books untuk entri profit sharing & kasbon.
-- Dibuat: 2026-12-09 (Opsi A: kategori sebagai source of truth)
-- Idempoten: hanya update baris yang category masih kosong ('' atau NULL)
--            dan deleted_at IS NULL, sehingga aman dijalankan berulang kali.
--
-- Pola reference yang ditangani:
--   profit-sharing-owner:<id>  -> "Bagi Hasil Owner"   (pemilik)
--   profit-sharing:<id>:person:<id> -> "Gaji & Upah"   (barista)
--   cashbon:<id>               -> "Kasbon"             (kasbon barista)

-- profit-sharing-owner:<id> -> "Bagi Hasil Owner"
UPDATE `cash_books`
SET `category` = 'Bagi Hasil Owner'
WHERE `deleted_at` IS NULL
  AND (`category` IS NULL OR `category` = '')
  AND `reference` LIKE 'profit-sharing-owner:%';

-- profit-sharing:<id>:person:<id> -> "Gaji & Upah"
UPDATE `cash_books`
SET `category` = 'Gaji & Upah'
WHERE `deleted_at` IS NULL
  AND (`category` IS NULL OR `category` = '')
  AND `reference` LIKE 'profit-sharing:%:person:%';

-- cashbon:<id> -> "Kasbon"
UPDATE `cash_books`
SET `category` = 'Kasbon'
WHERE `deleted_at` IS NULL
  AND (`category` IS NULL OR `category` = '')
  AND `reference` LIKE 'cashbon:%';
