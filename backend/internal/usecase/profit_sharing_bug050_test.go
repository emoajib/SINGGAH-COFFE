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

func setupBug050DB(t *testing.T) (*gorm.DB, *ProfitSharingUsecase) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:bug050_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	require.NoError(t, db.AutoMigrate(
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
		&models.ShiftConfig{},
		&models.ShiftInstance{},
		&models.Attendance{},
		&models.Schedule{},
		&models.Barista{},
		&models.Order{},
		&models.OrderItem{},
		&models.Expense{},
		&models.Setting{},
		&models.BaristaCashbon{},
		&models.CashBook{},
	))
	return db, NewProfitSharingUsecase(db)
}

// BUG-050 (1): Saat rugi bersih (NetProfit < 0) pada mode "net", baik single-pool
// maupun multi-shift wajib meng-clamp SharingBasis ke 0 (tidak fallback ke grossMargin).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG050_NetLossClampsToZero(t *testing.T) {
	// 1. Single-pool: Revenue 1jt, COGS 400rb (GrossMargin 600rb), Expenses 800rb -> NetProfit -200rb.
	peopleSingle := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "RIO", Role: "barista", SharePct: 40},
	}
	resNet := calcFinancials(1000000, 400000, 800000, 40, nil, 60, peopleSingle, 0, 0, "net", 1)
	assert.Equal(t, 600000.0, resNet.GrossMargin)
	assert.Equal(t, -200000.0, resNet.NetProfit)
	assert.Equal(t, 0.0, resNet.SharingBasis, "rugi bersih tidak boleh fallback ke GrossMargin")
	assert.Equal(t, 0.0, resNet.OwnerAmount)
	assert.Equal(t, 0.0, resNet.KeeperAmount)
	assert.Equal(t, 0.0, resNet.SisaKas)
	assert.Equal(t, 0.0, peopleSingle[1].Amount)
	assert.NoError(t, validateDistribution(resNet, peopleSingle))

	// Mode "gross" tetap memakai GrossMargin saat positif.
	resGross := calcFinancials(1000000, 400000, 800000, 40, nil, 60, nil, 0, 0, "gross", 1)
	assert.Equal(t, 600000.0, resGross.SharingBasis)

	// 2. Multi-shift: rugi bersih wajib menghasilkan 0 untuk setiap pihak.
	db, uc := setupBug050DB(t)
	s1 := models.ShiftConfig{OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "15:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	s2 := models.ShiftConfig{OutletID: 1, Name: "SORE", StartTime: "15:00", EndTime: "23:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	require.NoError(t, db.Create(&s1).Error)
	require.NoError(t, db.Create(&s2).Error)

	o := models.Order{
		OutletID: 1, OrderNumber: "ORD-LOSS-01", Status: "Completed",
		OrderTime: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
	require.NoError(t, db.Create(&o).Error)
	require.NoError(t, db.Create(&models.OrderItem{OrderID: o.ID, Price: 1000000, Cost: 400000, Quantity: 1}).Error)

	peopleMS := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "RIO", Role: "barista", SharePct: 40, ShiftIDs: []uint{s1.ID, s2.ID}, Attendance: `{"2026-12-01":[1]}`},
	}
	resMS, _, err := uc.calcSharing(1000000, 400000, 800000, 40, nil, 60, peopleMS, 0, 0, "net", 1,
		"2026-12-01 00:00:00", "2026-12-01 23:59:59", 1)
	require.NoError(t, err)
	assert.Equal(t, 0.0, resMS.BasisDistributed)
	assert.Equal(t, 0.0, resMS.OwnerAmount)
	assert.Equal(t, 0.0, resMS.KeeperAmount)
	assert.Equal(t, 0.0, peopleMS[1].Amount)
	assert.NoError(t, validateDistribution(resMS, peopleMS))
}

// BUG-050 (2): Finalize dan Recalculate wajib memperbarui kolom basis_distributed di DB.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG050_FinalizeAndRecalculateUpdateBasisDistributed(t *testing.T) {
	db, uc := setupBug050DB(t)

	s1 := models.ShiftConfig{OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "15:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	s2 := models.ShiftConfig{OutletID: 1, Name: "SORE", StartTime: "15:00", EndTime: "23:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	require.NoError(t, db.Create(&s1).Error)
	require.NoError(t, db.Create(&s2).Error)

	barista := models.Barista{OutletID: 1, Name: "RIO", Status: "active", DefaultSharePct: 40}
	require.NoError(t, db.Create(&barista).Error)
	instance := models.ShiftInstance{
		OutletID: 1, ShiftConfigID: s1.ID,
		Tanggal: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Status: "ditutup",
	}
	require.NoError(t, db.Create(&instance).Error)
	require.NoError(t, db.Create(&models.Attendance{
		OutletID: 1, ShiftInstanceID: instance.ID, BaristaID: barista.ID,
		BaristaName: "RIO", Status: "hadir", Disahkan: true,
	}).Error)

	addOrder := func(num string, price, cost float64) {
		o := models.Order{
			OutletID: 1, OrderNumber: num, Status: "Completed",
			OrderTime: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		}
		require.NoError(t, db.Create(&o).Error)
		require.NoError(t, db.Create(&models.OrderItem{OrderID: o.ID, Price: price, Cost: cost, Quantity: 1}).Error)
	}

	// Order #1: margin 100.000 saat Draft
	addOrder("ORD-B050-1", 150000, 50000)
	draftPeople := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{PersonID: barista.ID, Name: "RIO", Role: "barista", SharePct: 40, ShiftIDs: []uint{s1.ID}, Attendance: `{"2026-12-01":[1]}`},
	}
	period, err := uc.SaveDraft("2026-12-01 00:00:00", "2026-12-01 23:59:59", 1, 40, "net", 60, draftPeople)
	require.NoError(t, err)
	assert.Equal(t, 100000.0, period.BasisDistributed)

	// Order #2 masuk sebelum Finalize -> total margin jadi 300.000
	addOrder("ORD-B050-2", 250000, 50000)
	require.NoError(t, uc.Finalize(period.ID, 40, 1))

	var afterFinalize models.ProfitSharingPeriod
	require.NoError(t, db.First(&afterFinalize, period.ID).Error)
	assert.Equal(t, 300000.0, afterFinalize.BasisDistributed, "Finalize wajib memperbarui basis_distributed")

	// Order #3 masuk lalu Recalculate -> total margin jadi 500.000
	addOrder("ORD-B050-3", 250000, 50000)
	require.NoError(t, uc.Recalculate(period.ID, 40, 1))

	var afterRecalc models.ProfitSharingPeriod
	require.NoError(t, db.First(&afterRecalc, period.ID).Error)
	assert.Equal(t, 500000.0, afterRecalc.BasisDistributed, "Recalculate wajib memperbarui basis_distributed")
}
