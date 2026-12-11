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

func setupBug040DB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:bug040_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Barista{},
		&models.ShiftConfig{},
		&models.ShiftInstance{},
		&models.Attendance{},
		&models.Schedule{},
		&models.AuditLog{},
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
	))
	return db
}

// BUG-040 (1): kehadiran yang dicatat tanpa nama (UI hanya mengirim
// barista_id) harus tetap menyimpan nama dari tabel baristas.
func TestBUG040_RecordFillsBaristaName(t *testing.T) {
	db := setupBug040DB(t)
	require.NoError(t, db.Create(&models.Barista{OutletID: 1, Name: "RIO", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.ShiftConfig{
		OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}).Error)
	require.NoError(t, db.Create(&models.ShiftInstance{
		OutletID: 1, ShiftConfigID: 1, Tanggal: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Status: "dibuka",
	}).Error)

	uc := NewAttendanceUsecase(db)
	a := &entity.Attendance{OutletID: 1, ShiftInstanceID: 1, BaristaID: 1, Status: "hadir", Alasan: "uji nama"}
	require.NoError(t, uc.Record(a, 2, "manajer", "manager"))
	assert.Equal(t, "RIO", a.BaristaName, "nama harus diambil dari tabel baristas")

	var saved models.Attendance
	require.NoError(t, db.First(&saved, a.ID).Error)
	assert.Equal(t, "RIO", saved.BaristaName)

	// Barista yang tidak ada di outlet ini tidak boleh tercatat tanpa nama.
	invalid := &entity.Attendance{OutletID: 1, ShiftInstanceID: 1, BaristaID: 99, Status: "hadir"}
	assert.Error(t, uc.Record(invalid, 2, "manajer", "manager"))
}

// BUG-040 (2): baris attendance lama yang namanya kosong tetap bisa
// disinkronkan ke Bagi Hasil (fallback nama dari tabel baristas).
func TestBUG040_SyncAttendanceFallsBackToBaristaName(t *testing.T) {
	db := setupBug040DB(t)

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	period := &models.ProfitSharingPeriod{
		OutletID: 1, PeriodStart: start, PeriodEnd: time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC),
		Status: "draft", BasisType: "net", OwnerPct: 60, PoolPct: 40,
	}
	require.NoError(t, db.Create(period).Error)

	person := &models.ProfitSharingPerson{PeriodID: period.ID, Name: "RIO", Role: "barista", SharePct: 20}
	require.NoError(t, db.Create(person).Error)

	require.NoError(t, db.Create(&models.Barista{OutletID: 1, Name: "RIO", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.ShiftConfig{
		OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}).Error)
	instance := &models.ShiftInstance{
		OutletID: 1, ShiftConfigID: 1, Tanggal: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Status: "ditutup",
	}
	require.NoError(t, db.Create(instance).Error)

	// Data lama: barista_name kosong.
	require.NoError(t, db.Create(&models.Attendance{
		OutletID: 1, ShiftInstanceID: instance.ID, BaristaID: 1,
		BaristaName: "", Status: "hadir", Disahkan: true,
	}).Error)

	uc := NewProfitSharingUsecase(db)
	res, err := uc.SyncAttendanceFromOps(period.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Updated, "kehadiran tanpa nama tetap harus cocok lewat barista_id")
	assert.Equal(t, 0, res.Skipped)

	var saved models.ProfitSharingPerson
	require.NoError(t, db.First(&saved, person.ID).Error)
	assert.Contains(t, saved.Attendance, "2026-12-02")
}

// BUG-040 (3): periode legacy (outlet_id = 0) tetap bisa sinkron — outletnya
// diadopsi ke outlet aktif seperti pada Recalculate/Finalize.
func TestBUG040_SyncLegacyPeriodOutlet(t *testing.T) {
	db := setupBug040DB(t)

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	period := &models.ProfitSharingPeriod{
		OutletID: 0, PeriodStart: start, PeriodEnd: time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC),
		Status: "draft", BasisType: "net", OwnerPct: 60, PoolPct: 40,
	}
	require.NoError(t, db.Create(period).Error)
	person := &models.ProfitSharingPerson{PeriodID: period.ID, Name: "RIO", Role: "barista", SharePct: 20}
	require.NoError(t, db.Create(person).Error)

	require.NoError(t, db.Create(&models.Barista{OutletID: 1, Name: "RIO", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.ShiftConfig{
		OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true,
	}).Error)
	instance := &models.ShiftInstance{
		OutletID: 1, ShiftConfigID: 1, Tanggal: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Status: "ditutup",
	}
	require.NoError(t, db.Create(instance).Error)
	require.NoError(t, db.Create(&models.Attendance{
		OutletID: 1, ShiftInstanceID: instance.ID, BaristaID: 1, BaristaName: "RIO",
		Status: "hadir", Disahkan: true,
	}).Error)

	uc := NewProfitSharingUsecase(db)
	res, err := uc.SyncAttendanceFromOps(period.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Updated)

	var adopted models.ProfitSharingPeriod
	require.NoError(t, db.First(&adopted, period.ID).Error)
	assert.Equal(t, uint(1), adopted.OutletID, "periode legacy harus diadopsi ke outlet aktif")
}
