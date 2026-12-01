# Changelog — Singgah Coffee POS

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]
### Added
- Simulasi **Hitung Preview (Lihat Saja)** untuk manajer: memakai `GET /profit-sharing/preview-readonly` yang tidak menyimpan/menimpa draft, dengan rincian per orang, potongan kasbon, dan cetak bukti.
- Sinkronisasi kehadiran barista dari modul Jadwal & Shift ke Bagi Hasil (`POST /profit-sharing/:id/sync-attendance`) + tombol **Sinkron Kehadiran** di detail periode draft.
- `docs/BUG_REGISTRY.md` — registry tunggal bug/temuan.
- `docs/POSTMORTEM_TEMPLATE.md` — template postmortem insiden.
- `CHANGELOG.md` — changelog terpusat.

### Changed
- Manajer kini bisa membuka **Bagi Hasil & Kasbon Barista** dalam mode lihat saja: melihat laba, jatah owner/barista, potongan kasbon, menandai baris "Jatah Anda", dan mencetak bukti. Semua aksi hitung/simpan/proses/sinkron tetap khusus owner (API memblokir). Manajer tetap boleh mencatat kasbon.
- `GET /profit-sharing` dan `GET /profit-sharing/:id/people` dibuka untuk manajer dengan scoping outlet (manajer tidak bisa membaca periode outlet lain).
- Default seed pajak & service charge menjadi `0` (Singgah Coffee tidak menerapkan keduanya).
- Vite `manualChunks` memisahkan vendor xlsx/charts/react agar chunk utama lebih kecil.
- Sinkronisasi versi Go (1.25) dan referensi usang di `AGENT.md`, `PROJECT_STATUS.md`, `known-issues.md`, `DEPLOY.md`.
- CI: lint workflow (actionlint) dijalankan di job backend; tag rilis memakai output step
  (`steps.sha.outputs.short`) alih-alih `env.SHORT_SHA` agar lolos validasi workflow.
- CI: hapus `setup-node` yang tidak terpakai di job constraint & backend (lebih cepat, tanpa noise).

## [2026-11] - Profit sharing multi-shift
### Fixed
- `fix(report)`: cache dashboard memakai key komposit `start|end|outlet` (bukan hash 32-bit) untuk mencegah kebocoran data antar-outlet/periode.
- `fix(report)`: dashboard summary kini menghormati tanggal `end` untuk total sales, transaksi, COGS, dan expense.
- `fix(profit-sharing)`: aktifkan multi-shift untuk staf all-day yang punya attendance.

## [2026-10] - Infra & offline
### Added
- `feat(ops-offline-01)`: IndexedDB mirror, retry backoff, dead-letter.
- `feat(db-01)`: versioned migration runner scaffold.
### Fixed
- `fix(bagi-hasil)`: sinkronisasi kasbon pending barista.
- `fix`: hard-delete cash_book by reference.

## Catatan
- Rilis sebelumnya tercatat di git history (`git log`) dan `AUDIT_REPORT.md`.