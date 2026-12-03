package usecase

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"singgah-pos-backend/internal/models"
)

func setupReportTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("Failed to connect to database: " + err.Error())
	}
	db.AutoMigrate(&models.Order{}, &models.OrderItem{}, &models.Expense{}, &models.Ingredient{}, &models.Product{}, &models.CashBook{}, &models.PSAKEventOutbox{}, &models.Setting{})
	return db
}

func createReportUsecase(db *gorm.DB) *ReportUsecase {
	return NewReportUsecase(db)
}

func TestReportUsecase_GetProfitLossReportEmpty(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	report, err := uc.GetProfitLossReport("2020-01-01", "2030-12-31")

	assert.NoError(t, err)
	assert.NotNil(t, report)
	assert.Equal(t, 0.0, report.Revenue)
	assert.Equal(t, 0.0, report.Cogs)
	assert.Equal(t, 0.0, report.GrossProfit)
	assert.Equal(t, 0.0, report.TotalExpenses)
	assert.Equal(t, 0.0, report.NetProfit)
	assert.Len(t, report.Expenses, 0)
}

func TestReportUsecase_GetProfitLossReportWithData(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	order := &models.Order{
		OrderNumber:   "ORD-TEST-001",
		TotalAmount:   50000,
		PaymentMethod: "Cash",
		PaymentStatus: "Paid",
		Status:        "Completed",
		OrderTime:     time.Now(),
	}
	db.Create(order)
	db.Create(&models.OrderItem{
		OrderID:   order.ID,
		ProductID: 1,
		Quantity:  2,
		Price:     25000,
		Cost:      10000,
	})

	db.Create(&models.Expense{
		Title:    "Test Expense",
		Amount:   5000,
		Category: "Operational",
		CostType: "fixed",
		Date:     time.Now(),
	})

	report, err := uc.GetProfitLossReport("2020-01-01", "2030-12-31")

	assert.NoError(t, err)
	assert.Equal(t, 50000.0, report.Revenue)
	assert.Equal(t, 20000.0, report.Cogs)        // cost(10000) * quantity(2)
	assert.Equal(t, 30000.0, report.GrossProfit) // 50000 - 20000
	assert.Equal(t, 5000.0, report.TotalExpenses)
	assert.Equal(t, 25000.0, report.NetProfit) // 30000 - 5000
	assert.Len(t, report.Expenses, 1)
}

func TestReportUsecase_GetDashboardSummary(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	// Seed the enable_stock_alerts setting
	db.Create(&models.Setting{
		Key:          "enable_stock_alerts",
		Value:        "true",
		SettingGroup: "notifications",
	})

	order := &models.Order{
		OrderNumber:   "ORD-DASH-001",
		TotalAmount:   75000,
		PaymentMethod: "Cash",
		PaymentStatus: "Paid",
		Status:        "Completed",
		OrderTime:     time.Now(),
	}
	db.Create(order)
	db.Create(&models.OrderItem{
		OrderID:   order.ID,
		ProductID: 1,
		Quantity:  3,
		Price:     25000,
		Cost:      12000,
	})

	db.Create(&models.Ingredient{
		Name:         "Critical Item",
		Unit:         "pcs",
		CurrentStock: 5, KedaiStock: 5,
		MinStock:    10,
		CostPerUnit: 100,
	})

	summary, err := uc.GetDashboardSummary("2020-01-01 00:00:00", "2030-12-31 23:59:59")

	assert.NoError(t, err)
	assert.NotNil(t, summary)
	assert.Equal(t, 75000.0, summary.TotalSales)
	assert.Equal(t, int64(1), summary.TransactionsToday)
	assert.GreaterOrEqual(t, summary.LowStockCount, int64(1))
}

// TestReportUsecase_DashboardCache_IsolatedPerOutletAndPeriod memastikan cache
// dashboard tidak bocor antar-outlet maupun antar-periode (regresi A5).
func TestReportUsecase_DashboardCache_IsolatedPerOutletAndPeriod(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	now := time.Now()
	db.Create(&models.Order{
		OrderNumber: "ORD-OUTLET-1", OutletID: 1, TotalAmount: 10000,
		PaymentMethod: "Cash", PaymentStatus: "Paid", Status: "Completed", OrderTime: now,
	})
	db.Create(&models.Order{
		OrderNumber: "ORD-OUTLET-2", OutletID: 2, TotalAmount: 20000,
		PaymentMethod: "Cash", PaymentStatus: "Paid", Status: "Completed", OrderTime: now,
	})

	start, end := "2020-01-01 00:00:00", "2030-12-31 23:59:59"
	s1, err := uc.GetDashboardSummary(start, end, 1)
	assert.NoError(t, err)
	s2, err := uc.GetDashboardSummary(start, end, 2)
	assert.NoError(t, err)
	assert.Equal(t, 10000.0, s1.TotalSales)
	assert.Equal(t, 20000.0, s2.TotalSales)

	// Periode berbeda harus memakai entri cache berbeda dan menghormati `end`.
	s3, err := uc.GetDashboardSummary("2020-01-01 00:00:00", "2020-01-02 00:00:00", 1)
	assert.NoError(t, err)
	assert.Equal(t, 0.0, s3.TotalSales)
	assert.Equal(t, int64(0), s3.TransactionsToday)
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestReportUsecase_GetProfitLossReport_ExcludesInvestorCashBook(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	now := time.Now()
	// 1. Entri operasional biasa di cash book
	db.Create(&models.CashBook{
		OutletID:    1,
		Date:        now,
		Method:      "Cash",
		Type:        "income",
		SubType:     "",
		Amount:      50000,
		Description: "Penjualan offline / tip",
	})
	db.Create(&models.CashBook{
		OutletID:    1,
		Date:        now,
		Method:      "Cash",
		Type:        "expense",
		SubType:     "",
		Amount:      10000,
		Description: "Beli sabun cuci",
	})

	// 2. Entri investor: modal disetor Rp 10.000.000 & pinjaman Rp 5.000.000
	db.Create(&models.CashBook{
		OutletID:     1,
		Date:         now,
		Method:       "Transfer",
		Type:         "income",
		SubType:      "investor_capital",
		InvestorName: "Investor A",
		Amount:       10000000,
		Description:  "Setoran modal awal",
	})
	db.Create(&models.CashBook{
		OutletID:     1,
		Date:         now,
		Method:       "Transfer",
		Type:         "income",
		SubType:      "investor_loan",
		InvestorName: "Investor B",
		Amount:       5000000,
		Description:  "Pinjaman ekspansi",
	})
	db.Create(&models.CashBook{
		OutletID:     1,
		Date:         now,
		Method:       "Transfer",
		Type:         "expense",
		SubType:      "loan_payment",
		InvestorName: "Investor B",
		Amount:       1000000,
		Description:  "Cicilan pinjaman",
	})

	report, err := uc.GetProfitLossReport("2020-01-01", "2030-12-31", 1)
	assert.NoError(t, err)
	assert.NotNil(t, report)

	// Pastikan CashBookIncome hanya 50.000 (bukan 15.050.000!)
	assert.Equal(t, 50000.0, report.CashBookIncome)
	// Pastikan CashBookExpense hanya 10.000 (bukan 1.010.000!)
	assert.Equal(t, 10000.0, report.CashBookExpense)
}

// BUG-029 regression: transaksi legacy tanpa outlet (outlet_id = 0) harus ikut
// terhitung di kartu total MAUPUN di rincian menu/BCG. Dulu kartu total memakai
// scopeOutlet() (ikut outlet 0/NULL) sedangkan raw SQL menu strict, sehingga
// dashboard menampilkan total besar tetapi rincian menu hampir kosong.
func TestReportUsecase_DashboardTotalsMatchMenuBreakdown_LegacyOutletZero(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	// Tengah hari lokal agar DATE() SQLite tidak bergeser ke tanggal kemarin.
	now := time.Now()
	now = time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())

	assert.NoError(t, db.Create(&models.Product{
		Name: "Kopsu Tanggal Tua", Category: "Kopi Susu", Price: 25000, Cost: 10000,
	}).Error)
	order := &models.Order{
		OutletID:      0, // legacy: belum punya outlet
		OrderNumber:   "ORD-LEGACY-001",
		TotalAmount:   50000,
		PaymentMethod: "Cash",
		PaymentStatus: "Paid",
		Status:        "Completed",
		OrderTime:     now,
	}
	assert.NoError(t, db.Create(order).Error)
	assert.NoError(t, db.Create(&models.OrderItem{
		OrderID: order.ID, ProductID: 1, Quantity: 2, Price: 25000, Cost: 10000,
	}).Error)

	day := now.Format("2006-01-02")
	summary, err := uc.GetDashboardSummary(day, day, 1)
	assert.NoError(t, err)

	assert.Equal(t, 50000.0, summary.TotalSales, "kartu total harus menghitung order legacy")
	assert.Equal(t, int64(1), summary.TransactionsToday)

	if assert.Len(t, summary.ProductSales, 1) {
		assert.Equal(t, 2, summary.ProductSales[0].Quantity)
		assert.Equal(t, 50000.0, summary.ProductSales[0].Revenue)
	}
	assert.Equal(t, 2, summary.TotalCups)
	if assert.Len(t, summary.TopProducts, 1) {
		assert.Equal(t, 2, summary.TopProducts[0].Sales)
	}
}

// TestReportUsecase_GetDashboardSummary_ExcludesBahanBakuFromExpenses verifies BUG-007:
// Bahan Baku (HPP) dicatat di InventoryPurchases, tidak dihitung ganda di TotalExpenses
// maupun NetProfit Dashboard Summary, sehingga selaras dengan Laporan Laba Rugi.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestReportUsecase_GetDashboardSummary_ExcludesBahanBakuFromExpenses(t *testing.T) {
	dashboardMu.Lock()
	dashboardCache = nil
	dashboardMu.Unlock()

	db := setupReportTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createReportUsecase(db)

	// Pakai tengah hari waktu lokal: SQLite mengonversi offset zona waktu ke UTC
	// pada DATE(), sehingga timestamp 00:00–06:59 WIB terbaca sebagai tanggal
	// kemarin dan membuat test flaky bila dijalankan dini hari.
	now := time.Now()
	now = time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())

	order := &models.Order{
		OutletID:      1,
		OrderNumber:   "ORD-HPP-001",
		TotalAmount:   100000,
		PaymentMethod: "Cash",
		PaymentStatus: "Paid",
		Status:        "Completed",
		OrderTime:     now,
	}
	assert.NoError(t, db.Create(order).Error)
	assert.NoError(t, db.Create(&models.OrderItem{
		OrderID: order.ID, ProductID: 1, Quantity: 2, Price: 50000, Cost: 15000,
	}).Error)

	// 1. Pembelian Bahan Baku (HPP) Rp 80.000 -> bukan biaya operasional
	assert.NoError(t, db.Create(&models.Expense{
		OutletID: 1, Title: "Beli Biji Kopi", Amount: 80000, Category: "Bahan Baku (HPP)", CostType: "variable", Date: now,
	}).Error)
	// 2. Pengeluaran operasional Listrik Rp 20.000 -> masuk TotalExpenses
	assert.NoError(t, db.Create(&models.Expense{
		OutletID: 1, Title: "Listrik", Amount: 20000, Category: "Utilities", CostType: "fixed", Date: now,
	}).Error)

	start := now.Format("2006-01-02")
	summary, err := uc.GetDashboardSummary(start, start, 1)
	assert.NoError(t, err)
	assert.Equal(t, 100000.0, summary.TotalSales)
	assert.Equal(t, 30000.0, summary.TotalCogs)
	assert.Equal(t, 20000.0, summary.TotalExpenses)
	assert.Equal(t, 80000.0, summary.InventoryPurchases)
	assert.Equal(t, 50000.0, summary.NetProfit)

	pl, err := uc.GetProfitLossReport(start, start, 1)
	assert.NoError(t, err)
	assert.Equal(t, pl.TotalExpenses, summary.TotalExpenses)
	assert.Equal(t, pl.InventoryPurchases, summary.InventoryPurchases)
	assert.Equal(t, pl.NetProfit, summary.NetProfit)
}
