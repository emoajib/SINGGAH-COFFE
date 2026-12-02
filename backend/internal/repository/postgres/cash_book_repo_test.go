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

