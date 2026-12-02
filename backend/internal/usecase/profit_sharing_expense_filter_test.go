package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/repository/postgres"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupExpenseFilterDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Expense{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// BUG-012: pengeluaran bagi hasil periode sebelumnya (notes profit_sharing_period_*)
// tidak boleh dihitung sebagai beban periode berikutnya, karena akan memotong
// dasar bagi hasil dua kali. Beban operasional biasa tetap dihitung.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestProfitSharingExpenses_ExcludePreviousPayouts(t *testing.T) {
	db := setupExpenseFilterDB(t)
	repo := postgres.NewProfitSharingPeriodRepository(db)

	day := time.Date(2026, 11, 24, 10, 0, 0, 0, time.Local)
	rows := []models.Expense{
		// Beban operasional yang sah
		{OutletID: 1, Title: "Listrik", Amount: 30000, Category: "Utilities", CostType: "fixed", Date: day},
		// Kategori yang memang dikecualikan dari dasar bagi hasil
		{OutletID: 1, Title: "Beli Biji Kopi", Amount: 50000, Category: "Bahan Baku (HPP)", CostType: "variable", Date: day},
		// Pembayaran bagi hasil periode sebelumnya — harus diabaikan
		{OutletID: 1, Title: "Bagi Hasil: Rio", Amount: 70000, Category: "Gaji & Upah", CostType: "variable",
			Date: day, Notes: "profit_sharing_period_1"},
		// Outlet lain — tidak boleh ikut terhitung
		{OutletID: 2, Title: "Listrik Outlet 2", Amount: 99999, Category: "Utilities", CostType: "fixed", Date: day},
	}
	require.NoError(t, db.Create(&rows).Error)

	start := day.Format("2006-01-02")
	end := day.Format("2006-01-02")

	total, err := repo.GetTotalExpensesExcluding(start, end, alwaysExcludedFromSharing, 1)
	require.NoError(t, err)
	assert.Equal(t, 30000.0, total, "hanya beban operasional outlet 1 yang dihitung")

	list, err := repo.GetExpensesList(start, end, alwaysExcludedFromSharing, 1)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "Utilities", list[0].Category)
	assert.Equal(t, 30000.0, list[0].Amount)
}
