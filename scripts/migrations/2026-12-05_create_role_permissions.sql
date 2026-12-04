-- Role-based access control: per-role, per-module permission overrides.
-- Default permission levels live in code (permission.Defaults); this table
-- only stores deviations so a fresh deploy keeps current behaviour.
CREATE TABLE IF NOT EXISTS role_permissions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  role VARCHAR(20) NOT NULL,
  module VARCHAR(64) NOT NULL,
  level TINYINT NOT NULL DEFAULT 0 COMMENT '0=none 1=view 2=manage',
  updated_by BIGINT UNSIGNED NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uq_role_module (role, module),
  KEY idx_role (role)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
