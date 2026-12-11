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

func setupBug039DB(t *testing.T) (*gorm.DB, *ProfitSharingUsecase) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:bug039_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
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

// BUG-039 (1): keeper_amount diturunkan dari rincian orang saat dibaca, jadi
// kolom DB yang basi (0) tidak lagi membuat daftar Bagi Hasil menampilkan
// "Jatah Barista Rp 0".
func TestBUG039_KeeperDerivedOnRead(t *testing.T) {
	db, uc := setupBug039DB(t)

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	period := &models.ProfitSharingPeriod{
		OutletID: 1, PeriodStart: start, PeriodEnd: start.AddDate(0, 0, 30),
		Status: "draft", BasisType: "net", OwnerPct: 60, PoolPct: 40,
		KeeperAmount: 0, // sengaja basi
	}
	require.NoError(t, db.Create(period).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, Name: "Owner", Role: "owner", SharePct: 60, Amount: 612034,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, Name: "ADIL", Role: "barista", SharePct: 20, Amount: 100000,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, Name: "RIO", Role: "barista", SharePct: 20, Amount: 50000,
	}).Error)

	periods, err := uc.GetAll(1)
	require.NoError(t, err)
	require.Len(t, periods, 1)
	assert.Equal(t, 150000.0, periods[0].KeeperAmount, "keeper = jumlah jatah barista, bukan kolom DB")
}

// BUG-039 (2): "Update Data" (Recalculate) menarik kehadiran dari Jadwal &
// Shift sendiri, tanpa perlu menekan "Sinkron Kehadiran" lebih dulu.
func TestBUG039_RecalculateAutoSyncsAttendance(t *testing.T) {
	db, uc := setupBug039DB(t)

	pagi := &models.ShiftConfig{OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	sore := &models.ShiftConfig{OutletID: 1, Name: "SORE", StartTime: "19:00", EndTime: "07:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true}
	require.NoError(t, db.Create(pagi).Error)
	require.NoError(t, db.Create(sore).Error)

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	period := &models.ProfitSharingPeriod{
		OutletID: 1, PeriodStart: start, PeriodEnd: time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC),
		Status: "draft", BasisType: "gross", OwnerPct: 60, PoolPct: 40,
	}
	require.NoError(t, db.Create(period).Error)

	adil := &models.ProfitSharingPerson{PeriodID: period.ID, Name: "ADIL", Role: "barista", SharePct: 20}
	require.NoError(t, db.Create(adil).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{PeriodID: period.ID, Name: "Owner", Role: "owner", SharePct: 60}).Error)

	order := &models.Order{
		OrderNumber: "BUG039-1", Status: "Completed", PaymentStatus: "Paid",
		OutletID: 1, OrderTime: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		TotalAmount: 100000,
	}
	require.NoError(t, db.Create(order).Error)
	require.NoError(t, db.Create(&models.OrderItem{
		OrderID: order.ID, ProductID: 1, Quantity: 1, Price: 100000, Cost: 0,
	}).Error)

	instance := &models.ShiftInstance{
		OutletID: 1, ShiftConfigID: pagi.ID,
		Tanggal: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Status: "ditutup",
	}
	require.NoError(t, db.Create(instance).Error)
	require.NoError(t, db.Create(&models.Attendance{
		OutletID: 1, ShiftInstanceID: instance.ID, BaristaID: 7,
		BaristaName: "ADIL", Status: "hadir", Disahkan: true,
	}).Error)

	require.NoError(t, uc.Recalculate(period.ID, 40, 1))

	var saved models.ProfitSharingPerson
	require.NoError(t, db.Where("period_id = ? AND name = ?", period.ID, "ADIL").First(&saved).Error)
	assert.Contains(t, saved.Attendance, "2026-12-01", "kehadiran harus otomatis tersinkron saat recalculate")
	assert.Contains(t, saved.Attendance, "\"", "attendance harus berupa JSON map tanggal -> shift")
	assert.Equal(t, 30, saved.LeaveDays, "hari libur ikut dihitung dari kehadiran (31 hari periode, 1 hari hadir)")
	assert.Greater(t, saved.Amount, 0.0, "barista yang hadir harus mendapat jatah")

	var updated models.ProfitSharingPeriod
	require.NoError(t, db.First(&updated, period.ID).Error)
	assert.Greater(t, updated.KeeperAmount, 0.0, "keeper_amount tidak boleh 0 saat barista punya jatah")
}

// BUG-039 (3): finalisasi menolak pembagian yang tidak konservatif.
func TestBUG039_ValidateDistribution(t *testing.T) {
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", Amount: 600000},
		{Name: "ADIL", Role: "barista", Amount: 400000},
	}
	ok := calcResult{SharingBasis: 1000000, BasisDistributed: 1000000, OwnerAmount: 600000, KeeperAmount: 400000}
	assert.NoError(t, validateDistribution(ok, people))

	// Pembulatan 1-2 rupiah masih ditoleransi.
	rounding := calcResult{SharingBasis: 1000002, BasisDistributed: 1000002, OwnerAmount: 600000, SisaKas: 2}
	assert.NoError(t, validateDistribution(rounding, people))

	// Rp 100.000 hilang dari pembagian -> wajib ditolak.
	broken := calcResult{SharingBasis: 1000000, BasisDistributed: 1000000, OwnerAmount: 500000}
	err := validateDistribution(broken, people)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tidak konservatif")
}
