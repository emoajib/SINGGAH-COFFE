package database

import (
	"context"
	"database/sql"
	"log"
	"os"
	"singgah-pos-backend/internal/config"
	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/pkg/password"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	bootSchemaRepairVersion = 202612260
	bootSchemaRepairName    = "boot_schema_repair_v1"
)

// configurePool sets strict connection limits immediately after opening a sql.DB
// so go-sql-driver/mysql never spawns excess watcher threads on low ulimit -u.
func configurePool(sqlDB *sql.DB) {
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxIdleTime(60 * time.Second)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
}

func openDBWithRetry(dsn string, maxWait time.Duration) (*gorm.DB, error) {
	var db *gorm.DB
	var lastErr error
	deadline := time.Now().Add(maxWait)
	attempt := 0
	for {
		attempt++
		candidate, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, e := candidate.DB()
			if e == nil {
				// Apply pool bounds BEFORE PingContext so even failed candidates stay bounded.
				configurePool(sqlDB)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				pingErr := sqlDB.PingContext(ctx)
				cancel()
				if pingErr == nil {
					db = candidate
					lastErr = nil
					break
				}
				// Ping gagal: tutup pool kandidat agar thread watcher per
				// koneksi tidak bocor dan menumpuk hingga ulimit -u tercapai.
				_ = sqlDB.Close()
				lastErr = pingErr
			} else {
				lastErr = e
			}
		} else {
			lastErr = err
		}
		log.Printf("DB connect attempt %d failed: %v", attempt, lastErr)
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(2 * time.Second)
	}
	return db, lastErr
}

// needsBootSchemaRepair returns true once per DB (until bootSchemaRepairVersion
// is recorded in schema_migrations) or when forced via RUN_MIGRATIONS / RUN_STARTUP_REPAIR,
// avoiding ~90 synchronous information_schema and full-table UPDATE queries on every restart.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func needsBootSchemaRepair(db *gorm.DB, force bool) bool {
	if force {
		return true
	}
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INT PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`).Error; err != nil {
		return true
	}
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE name = ?", bootSchemaRepairName).Scan(&count).Error; err != nil {
		return true
	}
	return count == 0
}

func markBootSchemaRepairDone(db *gorm.DB) error {
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM schema_migrations WHERE name = ?", bootSchemaRepairName).Scan(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return db.Exec("INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
		bootSchemaRepairVersion, bootSchemaRepairName, time.Now()).Error
}

func Connect(cfg config.Config) *gorm.DB {
	// Retry koneksi agar backend tidak langsung mati bila DB sedang
	// start/recover (mis. MariaDB restart singkat). Batas in-process ±2 menit;
	// setelah itu proses keluar dan restart loop di start.sh melanjutkan
	// dengan pool bersih (hindari mati permanen saat DB down lebih lama dari
	// window retry singkat).
	db, lastErr := openDBWithRetry(cfg.DatabaseURL, 2*time.Minute)
	if db == nil {
		log.Fatalf("Failed to connect to database after retries: %v", lastErr)
	}

	// Shared-hosting hardening: pastikan pool aktif tetap memakai batas ketat.
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Failed to get sql.DB: %v", err)
	}
	configurePool(sqlDB)

	// Peringatan dini bila DB yang dipakai punya bug crash yang diketahui
	// (MariaDB 12.2.x crash pada query information_schema). Backend tetap
	// jalan, tapi user disarankan downgrade ke LTS (11.4) atau MySQL 8.
	var version string
	if err := db.Raw("SELECT VERSION()").Scan(&version).Error; err == nil && version != "" {
		log.Printf("Database version: %s", version)
		lv := strings.ToLower(version)
		if strings.Contains(lv, "mariadb") && strings.Contains(lv, "12.2") {
			log.Printf("WARNING: MariaDB %s has a known crash bug on information_schema queries (used by AutoMigrate). This can make the DB (and backend startup) die. Recommend MariaDB 11.4 LTS or MySQL 8.", version)
		}
	}

	// Auto Migrate the schema with error checking.
	// Dapat dilewati di dev (SKIP_AUTOMIGRATE=1) atau otomatis pada
	// MariaDB 12.2.x (bug crash pada query information_schema).
	// Default: jangan AutoMigrate di startup (DB-01). Aktifkan eksplisit via RUN_MIGRATIONS=1
	// atau SKIP_AUTOMIGRATE=false untuk kompatibilitas lama.
	runMigrate := strings.EqualFold(os.Getenv("RUN_MIGRATIONS"), "1") || strings.EqualFold(os.Getenv("RUN_MIGRATIONS"), "true")
	skipMigrate := !runMigrate
	if os.Getenv("SKIP_AUTOMIGRATE") == "1" || strings.EqualFold(os.Getenv("SKIP_AUTOMIGRATE"), "true") {
		skipMigrate = true
	}
	if strings.Contains(strings.ToLower(version), "mariadb") && strings.Contains(strings.ToLower(version), "12.2") {
		skipMigrate = true
		log.Println("WARNING: MariaDB 12.2.x terdeteksi — AutoMigrate otomatis dilewati untuk mencegah crash DB. Gunakan MariaDB 11.4 LTS/MySQL 8 untuk migrasi skema.")
	}
	if skipMigrate {
		log.Println("Skipping GORM AutoMigrate")
	} else {
		log.Println("Running Auto Migration...")
		err = db.AutoMigrate(
			&models.User{},
			&models.Product{},
			&models.Ingredient{},
			&models.RecipeItem{},
			&models.StockMutation{},
			&models.Order{},
			&models.OrderItem{},
			&models.OrderMaterial{},
			&models.Setting{},
			&models.Expense{},
			&models.ProcessedWebhook{},
			&entity.TokenBlacklist{},
			&models.Outlet{},
			&models.CashRegister{},
			&models.CashBook{},
			&models.ProductionTarget{},
			&models.StockOpname{},
			&models.StockOpnameItem{},
			&models.ProfitSharingPeriod{},
			&models.PSAKAccount{},
			&models.PSAKJournalEntry{},
			&models.PSAKJournalEntryItem{},
			&models.PSAKEventOutbox{},
			&models.PSAKSchemaVersion{},
			&models.ProfitSharingPerson{},
			&models.BaristaCashbon{},
			&models.ShiftConfig{}, // Multi-shift bagi hasil - Vetted by AI
			// Bagi hasil per-shift: jadwal, kehadiran, instance shift, audit (tanpa soft-delete, K1)
			&models.ShiftInstance{},
			&models.Schedule{},
			&models.ScheduleRequest{},
			&models.Attendance{},
			&models.AuditLog{},
			// Loyalty & Customer Feedback - Vetted by AI
			&models.Customer{},
			&models.LoyaltyProgram{},
			&models.LoyaltyStamp{},
			&models.LoyaltyRedemption{},
			&models.CustomerFeedback{},
			// Master Data Barista - Vetted by AI
			&models.Barista{},
		)
		if err != nil {
			log.Printf("AutoMigrate failed: %v", err)
		}
	}

	// DB-01: versioned migrations (opt-in via RUN_MIGRATIONS=1).
	if runMigrate {
		runVersionedMigrations(db)
	}

	// Seed Default Owner hanya jika operator menyediakan kredensial bootstrap
	// via environment (BOOTSTRAP_ADMIN_EMAIL/BOOTSTRAP_ADMIN_PASSWORD).
	// Tidak ada lagi password tetap yang dibuat otomatis (SEC-01).
	var userCount int64
	db.Model(&models.User{}).Count(&userCount)
	if userCount == 0 {
		email := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL"))
		pass := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
		if email != "" && pass != "" {
			hashedPassword, err := password.HashPassword(pass)
			if err != nil {
				log.Printf("Failed to hash bootstrap admin password: %v", err)
			} else {
				admin := models.User{
					Name:     "Owner Singgah",
					Email:    email,
					Password: hashedPassword,
					Role:     "owner",
				}
				if result := db.Create(&admin); result.Error != nil {
					log.Printf("Failed to seed bootstrap admin user: %v", result.Error)
				} else {
					log.Println("Seeded bootstrap admin user from environment")
				}
			}
		} else {
			log.Println("WARNING: No users found and BOOTSTRAP_ADMIN_EMAIL/PASSWORD not set. Complete first-run setup manually before using the app.")
		}
	}

	// Seed Default Settings if not exists
	var settingCount int64
	db.Model(&models.Setting{}).Count(&settingCount)
	if settingCount == 0 {
		defaultSettings := []models.Setting{
			{Key: "outlet_name", Value: "Singgah Coffee", SettingGroup: "profile"},
			{Key: "outlet_phone", Value: "", SettingGroup: "profile"},
			{Key: "outlet_address", Value: "", SettingGroup: "profile"},
			// Singgah Coffee tidak menerapkan pajak & service charge.
			// Nilai default 0; owner tetap dapat mengubahnya di Settings bila perlu.
			{Key: "tax_percentage", Value: "0", SettingGroup: "tax"},
			{Key: "service_charge", Value: "0", SettingGroup: "tax"},
			{Key: "printer_connection", Value: "network", SettingGroup: "printer"},
			{Key: "printer_ip", Value: "", SettingGroup: "printer"},
			{Key: "printer_bluetooth_address", Value: "", SettingGroup: "printer"},
			{Key: "printer_width", Value: "80mm", SettingGroup: "printer"},
			{Key: "auto_print", Value: "true", SettingGroup: "printer"},
			{Key: "pwa_background_color", Value: "#4B3621", SettingGroup: "appearance"},
			{Key: "pwa_theme_color", Value: "#F5F0E6", SettingGroup: "appearance"},
		}
		db.Create(&defaultSettings)
		log.Println("Seeded default settings")
	}

	// Ensure PWA color settings and alert settings exist for older databases
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	requiredSettings := map[string]struct {
		value string
		group string
	}{
		"pwa_background_color": {"#4B3621", "appearance"},
		"pwa_theme_color":      {"#F5F0E6", "appearance"},
		"enable_stock_alerts":  {"true", "notifications"},
	}
	for key, meta := range requiredSettings {
		var count int64
		db.Model(&models.Setting{}).Where("`key` = ?", key).Count(&count)
		if count == 0 {
			db.Create(&models.Setting{Key: key, Value: meta.value, SettingGroup: meta.group})
			log.Printf("Seeded missing setting: %s", key)
		}
	}

	// Seed Default Outlet if not exists
	var outletCount int64
	db.Model(&models.Outlet{}).Count(&outletCount)
	if outletCount == 0 {
		defaultOutlet := models.Outlet{
			Name: "Singgah Coffee",
			Code: "SGH-001",
		}
		db.Create(&defaultOutlet)

		// Assign existing users to default outlet
		db.Model(&models.User{}).Where("outlet_id = 0 OR outlet_id IS NULL").Update("outlet_id", defaultOutlet.ID)
		log.Println("Seeded default outlet and assigned users")
	}

	forceRepair := runMigrate || strings.EqualFold(os.Getenv("RUN_STARTUP_REPAIR"), "1") || strings.EqualFold(os.Getenv("RUN_STARTUP_REPAIR"), "true")
	runRepair := needsBootSchemaRepair(db, forceRepair)
	if runRepair {
		ensureColumn(db, "orders", "kitchen_status", "VARCHAR(20) NOT NULL DEFAULT 'queued'")
	} else {
		log.Println("Skipping legacy boot schema repair (already applied; set RUN_STARTUP_REPAIR=1 to force)")
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Bersihkan antrian lampau: pesanan dari sebelum hari ini yang berstatus Completed
	// otomatis diset kitchen_status = 'served' agar tidak memenuhi antrian aktif barista.
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if err := db.Model(&models.Order{}).
		Where("order_time < ? AND kitchen_status IN ('queued', 'preparing', 'ready') AND status = 'Completed'", startOfDay).
		Update("kitchen_status", "served").Error; err != nil {
		log.Printf("Notice: historical kitchen queue cleanup skipped: %v", err)
	}

	// Seed Default Baristas if not exists (Salman & Rio)
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	var baristaCount int64
	db.Model(&models.Barista{}).Count(&baristaCount)
	if baristaCount == 0 {
		defaultBaristas := []models.Barista{
			{
				OutletID:        1,
				Name:            "SALMAN",
				DefaultSharePct: 20.0,
				Status:          "active",
				Notes:           "Barista Utama",
			},
			{
				OutletID:        1,
				Name:            "RIO",
				DefaultSharePct: 20.0,
				Status:          "active",
				Notes:           "Barista Utama",
			},
		}
		db.Create(&defaultBaristas)
		log.Println("Seeded default active baristas (SALMAN & RIO)")
	}

	// Ensure self_order & accounting access settings exist (lightweight lookup)
	var soCount int64
	db.Model(&models.Setting{}).Where("`key` = ?", "self_order_enabled").Count(&soCount)
	if soCount == 0 {
		db.Create(&models.Setting{Key: "self_order_enabled", Value: "true", SettingGroup: "general"})
	}
	var accSettingCount int64
	db.Model(&models.Setting{}).Where("`key` = ?", "manager_accounting_access").Count(&accSettingCount)
	if accSettingCount == 0 {
		db.Create(&models.Setting{Key: "manager_accounting_access", Value: "false", SettingGroup: "security", OutletID: 1})
	}

	if runRepair {
		runLegacyBootSchemaRepair(db)
		if err := markBootSchemaRepairDone(db); err != nil {
			log.Printf("WARNING: failed to record boot schema repair marker: %v", err)
		}
	}

	return db
}

func runLegacyBootSchemaRepair(db *gorm.DB) {
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Standardize historical expense categories in database to the 6 canonical categories:
	// 1. Operasional
	// 2. Bahan Baku (HPP)
	// 3. Gaji & Upah
	// 4. Pemeliharaan & Servis
	// 5. Pemasaran / Marketing
	// 6. Lainnya
	db.Exec("UPDATE expenses SET category = 'Operasional' WHERE LOWER(TRIM(category)) IN ('operational', 'biaya tetap', 'fixed', 'beban operasional', 'operasional rutin')")
	db.Exec("UPDATE expenses SET category = 'Bahan Baku (HPP)' WHERE LOWER(TRIM(category)) IN ('bahan baku', 'hpp', 'cogs', 'raw material')")
	db.Exec("UPDATE expenses SET category = 'Gaji & Upah' WHERE LOWER(TRIM(category)) IN ('salary', 'gaji', 'upah', 'honor', 'bagi hasil')")
	db.Exec("UPDATE expenses SET category = 'Pemeliharaan & Servis' WHERE LOWER(TRIM(category)) IN ('maintenance', 'pemeliharaan', 'servis', 'perawatan')")
	db.Exec("UPDATE expenses SET category = 'Pemasaran / Marketing' WHERE LOWER(TRIM(category)) IN ('marketing', 'pemasaran', 'promosi', 'iklan')")
	db.Exec("UPDATE expenses SET category = 'Peralatan' WHERE LOWER(TRIM(category)) IN ('peralatan', 'equipment', 'alat', 'perlengkapan alat', 'tools', 'inventaris')")
	db.Exec("UPDATE expenses SET category = 'Lainnya' WHERE LOWER(TRIM(category)) IN ('other', 'misc') OR category = '' OR category IS NULL")

	// Ensure cash_books has sub_type and investor_name (idempotent / non-blocking)
	// Uses ensureColumn helper for MySQL version compatibility (< 8.0.29 doesn't support IF NOT EXISTS)
	ensureColumn(db, "cash_books", "sub_type", "VARCHAR(30) NOT NULL DEFAULT ''")
	ensureColumn(db, "cash_books", "investor_name", "VARCHAR(100) NOT NULL DEFAULT ''")

	// Ensure orders has self-order tracking columns (idempotent / non-blocking)
	ensureColumn(db, "orders", "order_source", "VARCHAR(20) NOT NULL DEFAULT 'cashier'")
	ensureColumn(db, "orders", "customer_phone", "VARCHAR(30) NOT NULL DEFAULT ''")
	ensureColumn(db, "orders", "tracking_token", "VARCHAR(64) NOT NULL DEFAULT ''")
	ensureColumn(db, "orders", "pickup_code", "VARCHAR(10) NOT NULL DEFAULT ''")
	ensureColumn(db, "orders", "kitchen_status", "VARCHAR(20) NOT NULL DEFAULT 'queued'")
	ensureColumn(db, "orders", "queued_at", "DATETIME NULL")
	ensureColumn(db, "orders", "preparing_at", "DATETIME NULL")
	ensureColumn(db, "orders", "ready_at", "DATETIME NULL")
	ensureColumn(db, "orders", "served_at", "DATETIME NULL")
	ensureColumn(db, "order_items", "notes", "VARCHAR(100) NOT NULL DEFAULT ''")

	// Ensure ingredients has warehouse_stock & kedai_stock for dual-location stock (idempotent / non-blocking)
	ensureColumn(db, "ingredients", "warehouse_stock", "DECIMAL(10,3) NOT NULL DEFAULT 0")
	ensureColumn(db, "ingredients", "kedai_stock", "DECIMAL(10,3) NOT NULL DEFAULT 0")
	ensureColumn(db, "stock_mutations", "location", "VARCHAR(20) NOT NULL DEFAULT 'kedai'")
	ensureColumn(db, "stock_mutations", "from_location", "VARCHAR(20) NOT NULL DEFAULT ''")
	ensureColumn(db, "stock_mutations", "to_location", "VARCHAR(20) NOT NULL DEFAULT ''")
	// C4: kunci idempotensi mutasi stok (NULL agar baris lama & manual tetap boleh berulang).
	ensureColumn(db, "stock_mutations", "idempotency_key", "VARCHAR(191) NULL DEFAULT NULL")

	// Idempotency key untuk order (OPS-OFFLINE-01)
	ensureColumn(db, "orders", "idempotency_key", "VARCHAR(191) NULL DEFAULT NULL")
	// Create unique index for orders.idempotency_key if not exists
	var orderIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'orders' AND INDEX_NAME = 'ux_orders_idempotency'`).Scan(&orderIdxCount)
	if orderIdxCount == 0 {
		if err := db.Exec("CREATE UNIQUE INDEX ux_orders_idempotency ON orders (idempotency_key)").Error; err != nil {
			log.Printf("WARNING: gagal membuat ux_orders_idempotency: %v", err)
		} else {
			log.Printf("ensureColumn: created unique index ux_orders_idempotency")
		}
	}

	// Bagi hasil per-shift: kolom baru idempoten untuk database lama.
	ensureColumn(db, "orders", "shift_instance_id", "BIGINT UNSIGNED NULL")
	ensureColumn(db, "expenses", "shift_instance_id", "BIGINT UNSIGNED NULL")
	ensureColumn(db, "expenses", "is_shared", "BOOLEAN NOT NULL DEFAULT FALSE")
	ensureColumn(db, "profit_sharing_periods", "pool_pct", "DOUBLE NOT NULL DEFAULT 40")
	ensureColumn(db, "profit_sharing_periods", "ratio_effective_date", "DATETIME NULL")
	ensureColumn(db, "profit_sharing_periods", "ratio_locked_at", "DATETIME NULL")
	ensureColumn(db, "profit_sharing_periods", "rounding_remainder", "DOUBLE NOT NULL DEFAULT 0")
	ensureColumn(db, "profit_sharing_periods", "shifts_breakdown", "TEXT NULL")
	ensureColumn(db, "barista_cashbons", "remaining_balance", "DOUBLE NOT NULL DEFAULT 0")
	ensureColumn(db, "barista_cashbons", "recorded_by", "BIGINT UNSIGNED NOT NULL DEFAULT 0")
	ensureColumn(db, "barista_cashbons", "approved_by", "BIGINT UNSIGNED NULL")
	ensureColumn(db, "barista_cashbons", "recipient_type", "VARCHAR(20) NOT NULL DEFAULT 'barista'")
	ensureColumn(db, "shift_configs", "kode", "VARCHAR(3) NOT NULL DEFAULT ''")

	// Backfill: jika kedai_stock masih 0 dan current_stock > 0, set kedai_stock = current_stock (backward compatibility)
	_ = db.Exec("UPDATE ingredients SET kedai_stock = current_stock WHERE (kedai_stock = 0 OR kedai_stock IS NULL) AND current_stock > 0")

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Rekonsiliasi data stok otomatis (Self-Healing Migration):
	// Menyelaraskan kedai_stock yang tidak sinkron akibat transaksi POS versi terdahulu.
	_ = db.Exec("UPDATE ingredients SET kedai_stock = CASE WHEN current_stock >= warehouse_stock THEN current_stock - warehouse_stock ELSE 0 END WHERE ((warehouse_stock + kedai_stock) - current_stock > 0.001 OR current_stock - (warehouse_stock + kedai_stock) > 0.001) AND (warehouse_stock > 0 OR kedai_stock > 0)")
	_ = db.Exec("UPDATE ingredients SET kedai_stock = 0 WHERE kedai_stock < 0")
	_ = db.Exec("UPDATE ingredients SET warehouse_stock = 0 WHERE warehouse_stock < 0")
	_ = db.Exec("UPDATE ingredients SET current_stock = 0 WHERE current_stock < 0")

	// Backfill: reference kosong (entri manual lama) diberi label unik per baris
	// agar index unik reference bisa dipasang. Tanpa data loss (hanya pelabelan).
	_ = db.Exec("UPDATE cash_books SET reference = CONCAT('manual:', id) WHERE reference = '' OR reference IS NULL")

	// Anti kas ganda: unique index reference Buku Kas (idempotency EnsureOrderIncome/Sync).
	// Aman diulang (Cek information_schema dulu untuk MySQL < 8.0).
	var cbIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'cash_books' AND INDEX_NAME = 'ux_cash_books_reference'`).Scan(&cbIdxCount)
	if cbIdxCount == 0 {
		if err := db.Exec("CREATE UNIQUE INDEX ux_cash_books_reference ON cash_books (reference(191))").Error; err != nil {
			// D2: index ini adalah pengaman race pada Buku Kas. Jika gagal (mis. masih
			// ada reference duplikat lama), jangan hapus data otomatis — laporkan agar
			// dideduplikasi manual, selagi insert-if-absent tetap mencegah duplikat baru.
			log.Printf("WARNING: gagal membuat ux_cash_books_reference: %v — periksa reference duplikat di cash_books secara manual", err)
		}
	}
	// Anti jurnal ganda: unique entry_number.
	var jeIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'psak_journal_entries' AND INDEX_NAME = 'ux_journal_entry_number'`).Scan(&jeIdxCount)
	if jeIdxCount == 0 {
		_ = db.Exec("CREATE UNIQUE INDEX ux_journal_entry_number ON psak_journal_entries (entry_number(191))").Error
	}
	// D3: kunci idempotensi jurnal per event outbox (retry worker tidak menggandakan jurnal).
	ensureColumn(db, "psak_journal_entries", "idempotency_key", "VARCHAR(191) NULL DEFAULT NULL")
	var jiIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'psak_journal_entries' AND INDEX_NAME = 'ux_journal_idem'`).Scan(&jiIdxCount)
	if jiIdxCount == 0 {
		if err := db.Exec("CREATE UNIQUE INDEX ux_journal_idem ON psak_journal_entries (idempotency_key)").Error; err != nil {
			log.Printf("WARNING: gagal membuat ux_journal_idem: %v — periksa idempotency_key duplikat di psak_journal_entries secara manual", err)
		}
	}
	// Anti stamp ganda: unique (order_id, program_id).
	var stIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'loyalty_stamps' AND INDEX_NAME = 'ux_stamps_order_program'`).Scan(&stIdxCount)
	if stIdxCount == 0 {
		_ = db.Exec("CREATE UNIQUE INDEX ux_stamps_order_program ON loyalty_stamps (order_id, program_id)").Error
	}
	// C4: anti mutasi stok ganda saat retry (webhook / sync offline).
	var smIdxCount int64
	db.Raw(`SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'stock_mutations' AND INDEX_NAME = 'ux_stock_mutations_idem'`).Scan(&smIdxCount)
	if smIdxCount == 0 {
		_ = db.Exec("CREATE UNIQUE INDEX ux_stock_mutations_idem ON stock_mutations (idempotency_key)").Error
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Ensure psak_accounts has hierarchy and contra columns (idempotent / non-blocking)
	_ = db.Exec("ALTER TABLE psak_accounts ADD COLUMN IF NOT EXISTS level INT NOT NULL DEFAULT 3")
	_ = db.Exec("ALTER TABLE psak_accounts ADD COLUMN IF NOT EXISTS is_header BOOLEAN NOT NULL DEFAULT FALSE")
	_ = db.Exec("ALTER TABLE psak_accounts ADD COLUMN IF NOT EXISTS is_contra BOOLEAN NOT NULL DEFAULT FALSE")
	_ = db.Exec("ALTER TABLE psak_accounts ADD COLUMN IF NOT EXISTS normal_balance VARCHAR(10) NOT NULL DEFAULT 'debit'")

	// Update existing account classifications for contra accounts and naming
	_ = db.Exec("UPDATE psak_accounts SET is_contra = TRUE, normal_balance = 'credit' WHERE code = '1202'")
	_ = db.Exec("UPDATE psak_accounts SET type = 'asset', normal_balance = 'debit' WHERE code = '1104'")
	_ = db.Exec("UPDATE psak_accounts SET name = 'Beban Pemeliharaan Peralatan' WHERE code = '5206' AND (name = 'Beban Peralatan' OR name = '')")

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Rekonsiliasi Akun PSAK (Self-Healing Migration):
	// Pastikan akun Bank/QRIS (1104), Utang Jangka Panjang (2201), dan Beban Pemeliharaan Peralatan (5206) tersedia.
	requiredPSAKAccounts := []models.PSAKAccount{
		{Code: "1104", Name: "Bank / QRIS", Type: "asset", NormalBalance: "debit", Level: 3, IsActive: true, OutletID: 1},
		// BUG-013: piutang karyawan untuk kasbon barista.
		{Code: "1106", Name: "Piutang Karyawan", Type: "asset", NormalBalance: "debit", Level: 3, IsActive: true, OutletID: 1},
		{Code: "2201", Name: "Utang Jangka Panjang", Type: "liability", NormalBalance: "credit", Level: 3, IsActive: true, OutletID: 1},
		{Code: "5206", Name: "Beban Pemeliharaan Peralatan", Type: "expense", NormalBalance: "debit", Level: 3, IsActive: true, OutletID: 1},
	}
	for _, acc := range requiredPSAKAccounts {
		var cnt int64
		db.Model(&models.PSAKAccount{}).Where("code = ? AND outlet_id = ?", acc.Code, acc.OutletID).Count(&cnt)
		if cnt == 0 {
			db.Create(&acc)
			log.Printf("Seeded missing PSAK Account: %s (%s)", acc.Code, acc.Name)
		}
	}

	var bankAcc models.PSAKAccount
	if err := db.Where("code = '1104' AND outlet_id = 1").First(&bankAcc).Error; err == nil && bankAcc.ID > 0 {
		// 1. Relokasi entri jurnal Penjualan (Order) QRIS/Transfer yang sebelumnya salah tercatat ke 1102 (Piutang) menjadi 1104 (Bank / QRIS)
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			JOIN orders o ON o.id = je.source_id AND je.source_type = 'order'
			SET jitem.account_id = ?, jitem.account_code = '1104', jitem.account_name = 'Bank / QRIS'
			WHERE jitem.account_code = '1102' AND o.payment_method IN ('QRIS', 'Transfer') AND (o.payment_status = 'Paid' OR o.status = 'Completed')
		`, bankAcc.ID)

		// 2. Relokasi entri jurnal Pengeluaran (Expense) yang sebelumnya salah dikreditkan ke 1102 (Piutang) menjadi 1104 (Bank / QRIS)
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			JOIN expenses e ON e.id = je.source_id AND je.source_type = 'expense'
			SET jitem.account_id = ?, jitem.account_code = '1104', jitem.account_name = 'Bank / QRIS'
			WHERE jitem.account_code = '1102'
		`, bankAcc.ID)

		// 3. Relokasi entri jurnal reversal atau sisa expense/investor yang tercatat di 1102
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			SET jitem.account_id = ?, jitem.account_code = '1104', jitem.account_name = 'Bank / QRIS'
			WHERE jitem.account_code = '1102' AND je.source_type IN ('expense', 'investor')
		`, bankAcc.ID)
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// 4. Rekonsiliasi Pembelian Bahan Baku ke 1103 (Persediaan) - Standar PSAK Sistem Perpetual
	var invAcc models.PSAKAccount
	if err := db.Where("code = '1103' AND outlet_id = 1").First(&invAcc).Error; err == nil && invAcc.ID > 0 {
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			JOIN expenses e ON e.id = je.source_id AND je.source_type = 'expense'
			SET jitem.account_id = ?, jitem.account_code = '1103', jitem.account_name = 'Persediaan'
			WHERE jitem.account_code = '5101' AND (e.category = 'Bahan Baku (HPP)' OR e.category = 'Bahan Baku')
		`, invAcc.ID)
	}

	// 5. Rekonsiliasi Kategori Beban ke Akun CoA yang Tepat
	var opAcc, salaryAcc models.PSAKAccount
	if err := db.Where("code = '5201' AND outlet_id = 1").First(&opAcc).Error; err == nil && opAcc.ID > 0 {
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			JOIN expenses e ON e.id = je.source_id AND je.source_type = 'expense'
			SET jitem.account_id = ?, jitem.account_code = '5201', jitem.account_name = 'Beban Operasional'
			WHERE jitem.account_code IN ('5202', '5203') AND (
				e.category LIKE '%Marketing%' OR e.category LIKE '%Pemasaran%' OR 
				e.category LIKE '%Maintenance%' OR e.category LIKE '%Pemeliharaan%'
			)
		`, opAcc.ID)
	}
	if err := db.Where("code = '5202' AND outlet_id = 1").First(&salaryAcc).Error; err == nil && salaryAcc.ID > 0 {
		_ = db.Exec(`
			UPDATE psak_journal_entry_items jitem
			JOIN psak_journal_entries je ON je.id = jitem.journal_entry_id
			JOIN expenses e ON e.id = je.source_id AND je.source_type = 'expense'
			SET jitem.account_id = ?, jitem.account_code = '5202', jitem.account_name = 'Beban Gaji'
			WHERE jitem.account_code = '5204' AND (e.category LIKE '%Gaji%' OR e.category LIKE '%Salary%')
		`, salaryAcc.ID)
	}
}

// ensureColumn adds a column to a table if it doesn't exist.
// Uses information_schema to check first — compatible with all MySQL versions,
// including < 8.0.29 which doesn't support ALTER TABLE ... ADD COLUMN IF NOT EXISTS.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func ensureColumn(db *gorm.DB, table, column, definition string) {
	var count int64
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`,
		table, column).Scan(&count).Error; err != nil {
		log.Printf("WARNING: ensureColumn query failed for %s.%s: %v", table, column, err)
		// Try to add column anyway in case query failed
		if err := db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition).Error; err != nil {
			log.Printf("WARNING: ensureColumn ALTER TABLE failed for %s.%s: %v", table, column, err)
		} else {
			log.Printf("ensureColumn: added column %s.%s", table, column)
		}
		return
	}
	if count == 0 {
		if err := db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition).Error; err != nil {
			log.Printf("WARNING: ensureColumn ALTER TABLE failed for %s.%s: %v", table, column, err)
		} else {
			log.Printf("ensureColumn: added column %s.%s", table, column)
		}
	} else {
		log.Printf("ensureColumn: column %s.%s already exists", table, column)
	}
}
