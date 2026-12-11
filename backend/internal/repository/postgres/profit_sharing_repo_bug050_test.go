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

// BUG-050 (3 & 4):
// - toDomainProfitSharing wajib memetakan PersonID agar stabil saat baca ulang.
// - GetProductSales & GetShiftProductSales wajib memakai OrderTime (COALESCE order_time, created_at).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG050_RepoMapsPersonIDAndUsesOrderTime(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:repo_bug050?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, db.AutoMigrate(
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
		&models.Product{},
		&models.Order{},
		&models.OrderItem{},
	))

	repo := NewProfitSharingPeriodRepository(db)

	// 1. Verifikasi PersonID terpetakan di FindByID & FindAll.
	pModel := models.ProfitSharingPeriod{
		OutletID:    1,
		PeriodStart: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   time.Date(2026, 12, 1, 23, 59, 59, 0, time.UTC),
		Status:      "draft",
		People: []models.ProfitSharingPerson{
			{PersonID: 42, Name: "RIO", Role: "barista", SharePct: 40, Amount: 100000},
		},
	}
	require.NoError(t, db.Create(&pModel).Error)

	fetched, err := repo.FindByID(pModel.ID)
	require.NoError(t, err)
	require.Len(t, fetched.People, 1)
	assert.Equal(t, uint(42), fetched.People[0].PersonID)

	all, err := repo.FindAll(1)
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Len(t, all[0].People, 1)
	assert.Equal(t, uint(42), all[0].People[0].PersonID)

	// 2. Verifikasi GetProductSales & GetShiftProductSales memfilter pakai OrderTime.
	prod := models.Product{Name: "Kopi Susu", Category: "Coffee", Price: 20000, Cost: 8000}
	require.NoError(t, db.Create(&prod).Error)

	// Order dibuat/sync pada 2026-12-02, tetapi OrderTime aktual adalah 2026-12-01 pukul 10:00.
	order := models.Order{
		OutletID:    1,
		OrderNumber: "ORD-BACKDATED-1",
		Status:      "Completed",
		OrderTime:   time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
	require.NoError(t, db.Create(&order).Error)
	require.NoError(t, db.Model(&order).Update("created_at", time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)).Error)
	require.NoError(t, db.Create(&models.OrderItem{
		OrderID: order.ID, ProductID: prod.ID, Quantity: 2, Price: 20000, Cost: 8000,
	}).Error)

	dec1Sales, err := repo.GetProductSales("2026-12-01", "2026-12-01", 1)
	require.NoError(t, err)
	require.Len(t, dec1Sales, 1)
	assert.Equal(t, 40000.0, dec1Sales[0].Revenue)

	dec2Sales, err := repo.GetProductSales("2026-12-02", "2026-12-02", 1)
	require.NoError(t, err)
	assert.Len(t, dec2Sales, 0)

	shiftSales, err := repo.GetShiftProductSales("2026-12-01", "2026-12-01", "07:00", "15:00", 1)
	require.NoError(t, err)
	require.Len(t, shiftSales, 1)
	assert.Equal(t, 40000.0, shiftSales[0].Revenue)
}
