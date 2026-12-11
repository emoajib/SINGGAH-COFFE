package usecase

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"singgah-pos-backend/internal/models"
)

func setupProfitSharingSyncDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
		&models.ShiftConfig{},
		&models.ShiftInstance{},
		&models.Attendance{},
		&models.Schedule{},
		// BUG-040: sinkron kehadiran me-join baristas untuk fallback nama.
		&models.Barista{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// TestSyncAttendanceFromOps memastikan kehadiran aktual dari modul Jadwal &
// Shift (attendances + shift_instances) tersalin ke Attendance JSON Bagi Hasil.
func TestSyncAttendanceFromOps(t *testing.T) {
	db := setupProfitSharingSyncDB(t)
	uc := NewProfitSharingUsecase(db)

	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC)
	period := &models.ProfitSharingPeriod{
		OutletID: 1, PeriodStart: start, PeriodEnd: end,
		Status: "draft", BasisType: "gross", OwnerPct: 60, PoolPct: 40,
	}
	assert.NoError(t, db.Create(period).Error)

	person := &models.ProfitSharingPerson{
		PeriodID: period.ID, Name: "ADIL", Role: "barista", SharePct: 20,
	}
	assert.NoError(t, db.Create(person).Error)

	shift := &models.ShiftConfig{OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", IsActive: true}
	assert.NoError(t, db.Create(shift).Error)

	instance := &models.ShiftInstance{
		OutletID: 1, ShiftConfigID: shift.ID,
		Tanggal: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
		Status:  "ditutup",
	}
	assert.NoError(t, db.Create(instance).Error)

	attendance := &models.Attendance{
		OutletID: 1, ShiftInstanceID: instance.ID, BaristaID: 7,
		BaristaName: "ADIL", Status: "hadir", Disahkan: true,
	}
	assert.NoError(t, db.Create(attendance).Error)

	result, err := uc.SyncAttendanceFromOps(period.ID, 1)
	assert.NoError(t, err)
	assert.Equal(t, 1, result.Updated)
	assert.Equal(t, 0, result.Skipped)

	var saved models.ProfitSharingPerson
	assert.NoError(t, db.First(&saved, person.ID).Error)
	var attendanceMap map[string][]uint
	assert.NoError(t, json.Unmarshal([]byte(saved.Attendance), &attendanceMap))
	assert.Equal(t, []uint{shift.ID}, attendanceMap["2026-11-02"])
	// 30 hari periode, 1 hari hadir -> 29 hari libur.
	assert.Equal(t, 29, saved.LeaveDays)
}

// TestGetPeople_OutletScope memastikan manajer hanya dapat membaca orang pada
// periode milik outletnya (K4 read-only manajer), sedangkan owner global
// (tanpa outlet scope) tetap dapat membaca semua periode.
func TestGetPeople_OutletScope(t *testing.T) {
	db := setupProfitSharingSyncDB(t)
	uc := NewProfitSharingUsecase(db)

	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	periodA := &models.ProfitSharingPeriod{OutletID: 1, PeriodStart: now, PeriodEnd: now.AddDate(0, 0, 29), Status: "draft", BasisType: "net", OwnerPct: 60, PoolPct: 40}
	periodB := &models.ProfitSharingPeriod{OutletID: 2, PeriodStart: now, PeriodEnd: now.AddDate(0, 0, 29), Status: "draft", BasisType: "net", OwnerPct: 60, PoolPct: 40}
	assert.NoError(t, db.Create(periodA).Error)
	assert.NoError(t, db.Create(periodB).Error)

	assert.NoError(t, db.Create(&models.ProfitSharingPerson{PeriodID: periodA.ID, Name: "ADIL", Role: "barista", SharePct: 20}).Error)
	assert.NoError(t, db.Create(&models.ProfitSharingPerson{PeriodID: periodB.ID, Name: "RIO", Role: "barista", SharePct: 20}).Error)

	// Outlet sendiri: boleh.
	people, err := uc.GetPeople(periodA.ID, 1)
	assert.NoError(t, err)
	assert.Len(t, people, 1)
	assert.Equal(t, "ADIL", people[0].Name)

	// Outlet lain: ditolak (not found) agar data antar-outlet tidak bocor.
	_, err = uc.GetPeople(periodB.ID, 1)
	assert.Error(t, err)

	// Tanpa scope (owner global): boleh.
	people, err = uc.GetPeople(periodB.ID)
	assert.NoError(t, err)
	assert.Len(t, people, 1)
	assert.Equal(t, "RIO", people[0].Name)
}
