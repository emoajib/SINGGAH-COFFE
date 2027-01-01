-- Fase 3: Backfill kategori entri internal Buku Kas (idempoten).
-- Hanya mengisi baris yang kolom category-nya masih kosong/NULL.
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

UPDATE cash_books
SET category = 'Modal Awal Laci'
WHERE (category IS NULL OR TRIM(category) = '')
  AND reference LIKE 'cash_register_open:%';

UPDATE cash_books
SET category = 'Tukar Kas'
WHERE (category IS NULL OR TRIM(category) = '')
  AND reference LIKE 'exchange:%';
