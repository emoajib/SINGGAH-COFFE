package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupBug038DB menyiapkan DB minimal untuk mode multi-shift: 2 shift aktif,
// satu order Completed di shift pagi, dan tabel orang/kehadiran.
func setupBug038DB(t *testing.T) (*gorm.DB, *ProfitSharingUsecase) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:bug038_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.ShiftConfig{},
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
		&models.Order{},
		&models.OrderItem{},
		&models.Expense{},
	))
	require.NoError(t, db.Create(&models.ShiftConfig{
		OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00",
		OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}).Error)
	require.NoError(t, db.Create(&models.ShiftConfig{
		OutletID: 1, Name: "SORE", StartTime: "19:00", EndTime: "07:00",
		OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}).Error)

	order := &models.Order{
		OrderNumber: "BUG038-1", Status: "Completed", PaymentStatus: "Paid",
		OutletID: 1, OrderTime: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		TotalAmount: 100000,
	}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.OrderItem{
		OrderID: order.ID, ProductID: 1, Quantity: 1, Price: 100000, Cost: 0,
	}).Error)

	return db, NewProfitSharingUsecase(db)
}

// BUG-038: mode multi-shift harus mengisi keeper_amount dari total jatah
// barista, bukan 0. Sebelumnya daftar periode menampilkan "Jatah Barista 0"
// walau rincian per orang sudah punya nilai.
func TestBUG038_MultiShiftKeeperAmount(t *testing.T) {
	_, uc := setupBug038DB(t)

	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "ADIL", Role: "barista", SharePct: 20, Attendance: `{"2026-12-01":[1]}`},
		{Name: "RIO", Role: "barista", SharePct: 20, Attendance: `{"2026-12-01":[1]}`},
	}

	result, _, err := uc.calcSharing(100000, 0, 0, 40, nil, 60, people, 0, 0, "net", 1, "2026-12-01", "2026-12-01", 1)
	require.NoError(t, err)

	// Shift pagi: basis 100.000 -> owner 60.000, pool 40.000 dibagi 2 = 20.000/orang.
	assert.Equal(t, 60000.0, result.OwnerAmount)
	assert.Equal(t, 40000.0, result.KeeperAmount, "keeper_amount harus total jatah barista")
	assert.Equal(t, 40000.0, sumBaristaAmounts(people))
}

// Barista sudah di-assign ke shift tetapi kehadirannya belum disinkronkan:
// pool tidak jadi milik siapa pun (keeper 0, sisa ke kas), bukan dibagi diam-diam.
func TestBUG038_NoAttendanceKeepsZero(t *testing.T) {
	_, uc := setupBug038DB(t)

	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "ADIL", Role: "barista", SharePct: 20, ShiftIDs: []uint{1}, Attendance: `{}`},
	}

	result, _, err := uc.calcSharing(100000, 0, 0, 40, nil, 60, people, 0, 0, "net", 1, "2026-12-01", "2026-12-01", 1)
	require.NoError(t, err)
	assert.Equal(t, 0.0, result.KeeperAmount)
	assert.Equal(t, 0.0, sumBaristaAmounts(people))
}
