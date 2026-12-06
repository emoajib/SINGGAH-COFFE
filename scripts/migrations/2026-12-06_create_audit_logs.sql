-- Migration: Pastikan tabel audit_logs ada.
-- Dibuat: 2026-12-06
-- Alasan (BUG-041/L5): models.AuditLog hanya dibuat lewat GORM AutoMigrate,
-- sedangkan AutoMigrate default OFF di produksi (RUN_MIGRATIONS=0). Tanpa tabel
-- ini, penulisan audit (absensi, jadwal, hak akses, bagi hasil) gagal 1146 dan
-- bisa membatalkan transaksi bisnis yang memanggilnya.
-- Idempoten: CREATE TABLE IF NOT EXISTS, aman dijalankan berulang.
--
-- Vetted by AI - Manual Review Required by Senior Engineer/Manager

CREATE TABLE IF NOT EXISTS `audit_logs` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `created_at`    DATETIME(3)     NULL,
  `outlet_id`     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `pengguna_id`   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `pengguna_nama` VARCHAR(100)    NOT NULL DEFAULT '',
  `aksi`          VARCHAR(50)     NOT NULL DEFAULT '',
  `entitas`       VARCHAR(50)     NOT NULL DEFAULT '',
  `entitas_id`    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `nilai_lama`    TEXT            NULL,
  `nilai_baru`    TEXT            NULL,
  `alasan`        TEXT            NULL,
  `status`        VARCHAR(30)     NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  INDEX `idx_audit_logs_created_at`   (`created_at`),
  INDEX `idx_audit_logs_outlet_id`    (`outlet_id`),
  INDEX `idx_audit_logs_pengguna_id`  (`pengguna_id`),
  INDEX `idx_audit_logs_aksi`         (`aksi`),
  INDEX `idx_audit_logs_entitas`      (`entitas`),
  INDEX `idx_audit_logs_entitas_id`   (`entitas_id`),
  INDEX `idx_audit_logs_status`       (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
