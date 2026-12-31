-- BUG-057: samakan bucket metode Transfer ke QRIS/Bank di semua lapisan.
-- Entri Buku Kas dari order dengan payment_method Transfer sebelumnya
-- terbukukan sebagai 'Lainnya' (mapCashBookMethod lama). Pindahkan ke 'QRIS'
-- agar konsisten dengan Kartu Riwayat (QRIS+Transfer) dan bucket laporan.
-- Idempoten: hanya menyentuh entri yang masih 'Lainnya'.
UPDATE cash_books cb
JOIN orders o ON cb.reference = CONCAT('order:', o.id)
SET cb.method = 'QRIS'
WHERE o.payment_method = 'Transfer'
  AND cb.method = 'Lainnya'
  AND cb.deleted_at IS NULL;
