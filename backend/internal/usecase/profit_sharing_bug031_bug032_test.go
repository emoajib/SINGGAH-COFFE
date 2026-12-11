package usecase

import (
	"fmt"
	"os"
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupBug031DB menyiapkan DB file (bukan :memory:) dengan unique index
// ux_cash_books_reference (mirip produksi) + semua model yang dibutuhkan
// MarkAsPaid. File-based + WAL + busy_timeout agar read lewat uc.db saat
// tx aktif tidak mati locked di SQLite.
func setupBug031DB(t *testing.T) *gorm.DB {
	t.Helper()
	path := "/tmp/bug031_" + t.Name() + ".db"
	_ = os.Remove(path)
	db, err := gorm.Open(sqlite.Open("file:"+path+"?mode=rwc&_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Outlet{}, &models.User{}, &models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{}, &models.CashBook{}, &models.Expense{},
		&models.Setting{}, &models.PSAKEventOutbox{}, &models.BaristaCashbon{}))
	require.NoError(t,
		db.Exec("CREATE UNIQUE INDEX ux_cash_books_reference ON cash_books (reference)").Error)
	t.Cleanup(func() {
		sqlDB, _ := db.DB()
		sqlDB.Close()
		_ = os.Remove(path)
	})
	return db
}

// BUG-031 regression: MarkAsPaid pada periode dengan >1 orang (owner + banyak
// barista) tidak boleh gagal dengan Error 1062 Duplicate entry
// 'profit-sharing:<id>' karena setiap barista kini pakai reference unik
// profit-sharing:<id>:person:<personID>.
func TestMarkAsPaid_MultiplePeople_NoDuplicateReference(t *testing.T) {
	db := setupBug031DB(t)
	uc := NewProfitSharingUsecase(db)

	var outlet models.Outlet
	require.NoError(t, db.Create(&models.Outlet{Name: "Outlet 1", Code: "o1"}).Scan(&outlet).Error)

	period := &models.ProfitSharingPeriod{
		OutletID:     outlet.ID,
		PeriodStart:  time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:    time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC),
		Status:       "finalized",
		OwnerPct:     60,
		PoolPct:      40,
		KeeperAmount: 0,
		OwnerAmount:  0,
		BasisType:    "net",
	}
	require.NoError(t, db.Create(period).Error)

	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, PersonID: 1, Name: "ADIL", Role: "barista",
		SharePct: 20, Amount: 100000, IsOnLeave: false,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, PersonID: 2, Name: "RIO", Role: "barista",
		SharePct: 20, Amount: 100000, IsOnLeave: false,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, PersonID: 3, Name: "SALMAN", Role: "barista",
		SharePct: 20, Amount: 100000, IsOnLeave: false,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID: period.ID, PersonID: 0, Name: "Owner", Role: "owner",
		SharePct: 60, Amount: 200000, IsOnLeave: false,
	}).Error)

	// MarkAsPaid harus sukses tanpa Error 1062.
	err := uc.MarkAsPaid(period.ID, 1)
	require.NoError(t, err, "MarkAsPaid dengan multi-orang tidak boleh gagal duplicate reference")

	// Verifikasi semua cashbook entri tercatat (owner + 3 barista = 4).
	var count int64
	db.Model(&models.CashBook{}).
		Where("reference LIKE ?", "profit-sharing:%:person:%").
		Or("reference LIKE ?", fmt.Sprintf("profit-sharing-owner:%d:person:%%", period.ID)).
		Count(&count)
	assert.Equal(t, int64(4), count, "harus ada 4 entri Buku Kas (1 owner + 3 barista)")
}

// BUG-032 regression: resolvePeriodOutlet — periode legacy (outlet_id = 0)
// boleh diadopsi ke outlet yang aktif, owner global (0) pakai outlet periode,
// dan periode milik outlet lain ditolak.
func TestResolvePeriodOutlet_LegacyAdoption(t *testing.T) {
	uc := &ProfitSharingUsecase{}

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.ProfitSharingPeriod{}))
	tx := db.Begin()
	require.NoError(t, err)

	periodLegacy := &entity.ProfitSharingPeriod{OutletID: 0}
	periodOutlet1 := &entity.ProfitSharingPeriod{OutletID: 1}

	// Legacy periode + outlet 1 → diadopsi ke 1.
	eff, err := uc.resolvePeriodOutlet(periodLegacy, 1, tx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), eff)

	// Legacy periode + outlet 0 (owner global) → error (outlet wajib diisi).
	periodLegacy2 := &entity.ProfitSharingPeriod{OutletID: 0}
	_, err = uc.resolvePeriodOutlet(periodLegacy2, 0, tx)
	require.Error(t, err)

	// Periode outlet 1 + outlet 1 → OK.
	eff, err = uc.resolvePeriodOutlet(periodOutlet1, 1, tx)
	require.NoError(t, err)
	assert.Equal(t, uint(1), eff)

	// Periode outlet 1 + outlet 2 → unauthorized.
	_, err = uc.resolvePeriodOutlet(periodOutlet1, 2, tx)
	require.Error(t, err)
	tx.Rollback()
}

// BUG-032 regression: periodReadableBy — owner global (0) boleh baca semua,
// periode legacy (0) boleh dibaca dari outlet mana pun, periode outlet 1
// hanya boleh dibaca outlet 1.
func TestPeriodReadableBy(t *testing.T) {
	assert.True(t, periodReadableBy(1, 0))  // owner global baca semua
	assert.True(t, periodReadableBy(0, 1))  // legacy dari outlet 1
	assert.True(t, periodReadableBy(0, 2))  // legacy dari outlet 2
	assert.True(t, periodReadableBy(1, 1))  // milik sendiri
	assert.False(t, periodReadableBy(1, 2)) // milik outlet lain
	assert.False(t, periodReadableBy(2, 1)) // milik outlet lain
}

// BUG-052 regression: MarkAsPaid saat p.Amount == 0 && p.CashbonReduction > 0
// harus tetap terbitkan outbox cashbon.settled (tidak skip jurnal).
// Setelah Recalculate (yang memanggil voidProfitSharingJournals), outbox
// cashbon.settlement_voided harus juga terbit agar tidak ada desinkron
// Piutang Karyawan 1106 dan Beban Gaji 5202.
func TestMarkAsPaid_AmountZero_CashbonSettledStillEmitted(t *testing.T) {
	db := setupBug031DB(t)
	uc := NewProfitSharingUsecase(db)

	var outlet models.Outlet
	require.NoError(t, db.Create(&models.Outlet{Name: "Outlet 1", Code: "o1"}).Scan(&outlet).Error)

	period := &models.ProfitSharingPeriod{
		OutletID:     outlet.ID,
		PeriodStart:  time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:    time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC),
		Status:       "finalized",
		OwnerPct:     60,
		PoolPct:      40,
		KeeperAmount: 0,
		OwnerAmount:  0,
		BasisType:    "net",
	}
	require.NoError(t, db.Create(period).Error)

	// Barista dengan Amount = 0 (kasbon >= share) tapi CashbonReduction > 0.
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID:      period.ID,
		PersonID:      1,
		Name:          "RIO",
		Role:          "barista",
		SharePct:      20,
		Amount:        0,
		CashbonReduction: 150000,
		IsOnLeave:     false,
	}).Error)
	require.NoError(t, db.Create(&models.ProfitSharingPerson{
		PeriodID:   period.ID,
		PersonID:   0,
		Name:       "Owner",
		Role:       "owner",
		SharePct:   60,
		Amount:     200000,
		IsOnLeave:  false,
	}).Error)

	// MarkAsPaid harus sukses dan tidak skip barista dengan Amount == 0.
	err := uc.MarkAsPaid(period.ID, outlet.ID)
	require.NoError(t, err, "MarkAsPaid harus sukses saat Amount == 0 + CashbonReduction > 0")

	// Verifikasi outbox cashbon.settled masih terbit meskipun Amount == 0.
	var settledCount int64
	db.Model(&models.PSAKEventOutbox{}).
		Where("event_type = ?", "cashbon.settled").
		Count(&settledCount)
	assert.Greater(t, settledCount, int64(0), "cashbon.settled harus terbit meskipun Amount == 0")

	// Verifikasi outbox expense.created juga terbit (expense dengan Amount 0).
	var expenseCount int64
	db.Model(&models.PSAKEventOutbox{}).
		Where("event_type = ?", "expense.created").
		Count(&expenseCount)
	assert.Greater(t, expenseCount, int64(0), "expense.created harus terbit untuk barista Amount == 0")

	// voidProfitSharingJournals harus membatalkan jurnal (emit cashbon.settlement_voided).
	require.NoError(t, uc.voidProfitSharingJournals(db, period.ID, outlet.ID))

	var voidedCount int64
	db.Model(&models.PSAKEventOutbox{}).
		Where("event_type = ?", "cashbon.settlement_voided").
		Count(&voidedCount)
	assert.Greater(t, voidedCount, int64(0), "cashbon.settlement_voided harus terbit saat void")
}
