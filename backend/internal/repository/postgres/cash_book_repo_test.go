package postgres

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestCashBookRepo_GetOperationalTotalsRange_ExcludesFloatAndExchange verifies BUG-008:
// modal laci kasir (cash_register_open:*) dan tukar uang (exchange:*) tidak boleh dihitung
// sebagai pendapatan/pengeluaran operasional, sementara reference NULL atau kosong tetap masuk.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestCashBookRepo_GetOperationalTotalsRange_ExcludesFloatAndExchange(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, db.AutoMigrate(&models.CashBook{}))
	repo := NewCashBookRepository(db)

	day := time.Date(2026, 11, 24, 12, 0, 0, 0, time.Local)
	entries := []models.CashBook{
		{OutletID: 1, Date: day, Method: "Cash", Type: "income", Amount: 50000, Description: "Masuk operasional", Reference: ""},
		{OutletID: 1, Date: day, Method: "Cash", Type: "expense", Amount: 12000, Description: "Keluar operasional", Reference: ""},
		{OutletID: 1, Date: day, Method: "Cash", Type: "income", Amount: 300000, Description: "Modal awal kasir", Reference: "cash_register_open:99"},
		{OutletID: 1, Date: day, Method: "Cash", Type: "expense", Amount: 50000, Description: "Koreksi kasir", Reference: "cash_register_open:100"},
		{OutletID: 1, Date: day, Method: "QRIS", Type: "income", Amount: 100000, Description: "Tukar uang masuk", Reference: "exchange:12"},
		{OutletID: 1, Date: day, Method: "Cash", Type: "expense", Amount: 100000, Description: "Tukar uang keluar", Reference: "exchange:12"},
		{OutletID: 1, Date: day, Method: "Transfer", Type: "income", SubType: "investor_capital", Amount: 5000000, Description: "Modal investor"},
	}
	for i := range entries {
		require.NoError(t, db.Create(&entries[i]).Error)
	}
	// Simulasi baris lama dengan reference NULL (dibolehkan di SQLite/MySQL)
	require.NoError(t, db.Exec(
		`INSERT INTO cash_books (outlet_id, date, method, type, sub_type, amount, description, reference) VALUES (?, ?, ?, ?, '', ?, ?, NULL)`,
		1, day, "Cash", "income", 8000.0, "Legacy NULL ref",
	).Error)

	income, expense, err := repo.GetOperationalTotalsRange("2026-11-24", "2026-11-24", 1)
	require.NoError(t, err)
	assert.Equal(t, 58000.0, income)
	assert.Equal(t, 12000.0, expense)
}


// TestCashBookRepo_SumBySource verifies the SQL proyeksi laporan "Sumber Dana":
// agregasi per (method,type,category,sales) + saldo awal sebelum periode,
// dengan filter outlet dan soft-delete. Menjaga query tetap valid di MySQL
// (GROUP BY alias) sekaligus mencegah baris outlet lain ikut terhitung.
func TestCashBookRepo_SumBySource(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, db.AutoMigrate(&models.CashBook{}))
	repo := NewCashBookRepository(db)

	before := time.Date(2026, 10, 31, 10, 0, 0, 0, time.Local)
	inside := time.Date(2026, 11, 10, 10, 0, 0, 0, time.Local)
	after := time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local)

	entries := []models.CashBook{
		// saldo awal (sebelum 2026-11-01 → Oktober)
		{OutletID: 1, Date: before, Method: "Cash", Type: "income", Category: "Penjualan", Amount: 400_000, Reference: "order:1"},
		{OutletID: 1, Date: before, Method: "Cash", Type: "expense", Category: "Operasional", Amount: 100_000},
		// periode
		{OutletID: 1, Date: inside, Method: "Cash", Type: "income", Category: "Penjualan", Amount: 250_000, Reference: "order:2"},
		{OutletID: 1, Date: inside, Method: "QRIS", Type: "income", Category: "Penjualan", Amount: 300_000, Reference: "order:3"},
		{OutletID: 1, Date: inside, Method: "QRIS", Type: "expense", Category: "Bahan Baku", Amount: 120_000},
		{OutletID: 1, Date: inside, Method: "Transfer", Type: "income", Category: "Modal", Amount: 50_000},
		// di luar periode (setelah end) & outlet lain (harus diabaikan)
		{OutletID: 1, Date: after, Method: "Cash", Type: "income", Category: "Penjualan", Amount: 999_000, Reference: "order:4"},
		{OutletID: 2, Date: inside, Method: "Cash", Type: "income", Category: "Penjualan", Amount: 777_000, Reference: "order:5"},
	}
	for i := range entries {
		require.NoError(t, db.Create(&entries[i]).Error)
	}

	rows, err := repo.SumBySource("2026-11-01", "2026-11-30", 1)
	require.NoError(t, err)
	require.NotEmpty(t, rows)

	var openingCash, periodCashSales, periodQrisExpense float64
	for _, r := range rows {
		switch {
		case r.Method == "Cash" && r.Type == "income" && r.IsSales:
			openingCash += r.OpeningAmount
			periodCashSales += r.PeriodAmount
		case r.Method == "QRIS" && r.Type == "expense":
			periodQrisExpense += r.PeriodAmount
		}
	}

	assert.Equal(t, 400_000.0, openingCash, "saldo awal hanya dari entri sebelum start")
	assert.Equal(t, 250_000.0, periodCashSales, "hanya transaksi periode & outlet 1")
	assert.Equal(t, 120_000.0, periodQrisExpense)
}
