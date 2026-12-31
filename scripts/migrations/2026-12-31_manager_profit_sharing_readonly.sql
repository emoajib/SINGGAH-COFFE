-- BUG-056: manajer read-only untuk bagi hasil.
-- Hapus override tersimpan agar default kode berlaku:
--   profit-sharing          manager = View (lihat draft owner)
--   profit-sharing-process  manager = None (tidak bisa memproses)
-- Idempoten: aman dijalankan berulang. Owner bisa menaikkan lagi
-- level manager kapan pun lewat menu Hak Akses (tersimpan sebagai override baru).
DELETE FROM role_permissions
WHERE role = 'manager'
  AND module IN ('profit-sharing', 'profit-sharing-process');
