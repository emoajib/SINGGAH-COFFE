package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupShiftCloseDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.ShiftInstance{}, &models.ShiftConfig{}, &models.AuditLog{},
		&models.Order{}, &models.OrderItem{}, &models.Expense{}, &models.Setting{},
		&models.Attendance{},
	))
	return db
}

// BUG-016: penutupan shift harus memakai alokasi beban bersama yang sama
// dengan perhitungan Bagi Hasil. Sebelumnya hanya biaya bertanda
// shift_instance_id yang dipotong, sehingga owner/pool shift lebih besar
// daripada angka final di Bagi Hasil periode yang sama.
func TestShiftInstance_Close_AllocatesSharedExpensesLikeProfitSharing(t *testing.T) {
	db := setupShiftCloseDB(t)
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()

	cfg := models.ShiftConfig{
		OutletID: 1, Name: "Pagi", StartTime: "07:00", EndTime: "14:00",
		OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}
	require.NoError(t, db.Create(&cfg).Error)

	uc := NewShiftInstanceUsecase(db)
	shift, err := uc.Create(1, cfg.ID, "2026-10-09", 1, "owner")
	require.NoError(t, err)
	require.NoError(t, uc.SetStatus(shift.ID, 1, "aktif", 1, "owner"))

	// Pakai UTC agar TIME()/DATE() SQLite tidak bergeser zona waktu.
	day := time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC)
	mkOrder := func(number string, at time.Time, price float64) {
		o := models.Order{
			OrderNumber: number, TotalAmount: price, PaymentMethod: "Cash",
			PaymentStatus: "Paid", Status: "Completed", OrderTime: at,
			OrderSource: "cashier", OutletID: 1,
		}
		require.NoError(t, db.Create(&o).Error)
		require.NoError(t, db.Create(&models.OrderItem{
			OrderID: o.ID, ProductID: 1, Quantity: 1, Price: price, Cost: 0,
		}).Error)
	}
	// Revenue shift Pagi = 300.000 (di dalam 07:00-14:00).
	mkOrder("ORD-PAGI", day.Add(9*time.Hour), 300000)
	// Revenue shift lain di hari yang sama = 100.000 (di luar jendela Pagi).
	mkOrder("ORD-MALAM", day.Add(18*time.Hour), 100000)

	// Beban bersama (tanpa shift_instance_id) yang MEMOTONG bagi hasil.
	require.NoError(t, db.Create(&models.Expense{
		Title: "Gaji Barista", Amount: 80000, Category: "Gaji & Upah",
		Date: day, OutletID: 1,
	}).Error)
	// Beban kategori yang dikecualikan dari bagi hasil: tidak boleh memotong.
	require.NoError(t, db.Create(&models.Expense{
		Title: "Beli Lampu", Amount: 50000, Category: "Operasional",
		Date: day, OutletID: 1,
	}).Error)

	warnings, err := uc.Close(shift.ID, 1, "net", 60, 1, "owner")
	require.NoError(t, err)
	_ = warnings

	got, err := uc.repo.FindByID(shift.ID, 1)
	require.NoError(t, err)

	assert.InDelta(t, 300000.0, got.Revenue, 0.01)
	// Alokasi beban = 80.000 x (300.000 / 400.000) = 60.000
	assert.InDelta(t, 60000.0, got.BiayaAlokasi, 0.01, "beban bersama dialokasikan proporsional revenue shift")
	assert.InDelta(t, 0.0, got.BiayaLangsung, 0.01)
	// Dasar = 300.000 - 60.000 = 240.000
	assert.InDelta(t, 240000.0, got.DasarBagiHasil, 0.01, "dasar bagi hasil memakai beban teralokasi")
	assert.InDelta(t, 144000.0, got.OwnerShare, 0.01, "owner 60% dari 240.000")
	assert.InDelta(t, 96000.0, got.PoolBarista, 0.01)
	assert.Equal(t, "ditutup", got.Status)
}
