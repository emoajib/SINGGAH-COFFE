package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/repository/postgres"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupCashbonSettlementDB menyiapkan DB minimal untuk pengujian settlement kasbon.
func setupCashbonSettlementDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.BaristaCashbon{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func loadCashbon(t *testing.T, db *gorm.DB, id uint) models.BaristaCashbon {
	t.Helper()
	var m models.BaristaCashbon
	require.NoError(t, db.First(&m, id).Error)
	return m
}

// BUG-011: kasbon yang lebih besar dari potongan tidak boleh langsung lunas.
// Hanya sebesar potongan yang dianggap lunas; sisanya menjadi status partial
// dengan RemainingBalance dibawa ke periode berikutnya. Amount asli tetap.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestSettlePeriodCashbons_PartialSettlementKeepsRemainingBalance(t *testing.T) {
	db := setupCashbonSettlementDB(t)

	cb := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 300000,
		RemainingBalance: 300000, Status: "pending", CashbonDate: time.Now(),
	}
	require.NoError(t, db.Create(&cb).Error)

	people := []entity.ProfitSharingPerson{
		{ID: 11, Name: "Rio", Role: "barista", CashbonReduction: 100000},
	}
	cashbons := []entity.BaristaCashbon{{
		ID: cb.ID, OutletID: 1, BaristaName: "Rio", Amount: 300000,
		RemainingBalance: 300000, Status: "pending",
	}}

	require.NoError(t, settlePeriodCashbons(db, 77, people, cashbons))

	got := loadCashbon(t, db, cb.ID)
	assert.Equal(t, "partial", got.Status, "kasbon belum lunas harus partial")
	assert.Equal(t, 200000.0, got.RemainingBalance, "sisa utang = 300rb - 100rb")
	assert.Equal(t, 100000.0, got.PeriodSettledAmount, "potongan periode ini tercatat")
	assert.Equal(t, 300000.0, got.Amount, "Amount asli tidak boleh berubah")
	assert.Equal(t, uint(77), got.PeriodID)
	assert.Equal(t, uint(11), got.PersonID)
	assert.Equal(t, 0.0, people[0].RemainingBalance, "sisa yang tak terpotong = 0")
}

// BUG-011: potongan yang menutup seluruh kasbon harus melunasi (settled).
func TestSettlePeriodCashbons_FullSettlement(t *testing.T) {
	db := setupCashbonSettlementDB(t)

	cb := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 80000,
		RemainingBalance: 80000, Status: "pending", CashbonDate: time.Now(),
	}
	require.NoError(t, db.Create(&cb).Error)

	people := []entity.ProfitSharingPerson{
		{ID: 12, Name: "Rio", Role: "barista", CashbonReduction: 80000},
	}
	cashbons := []entity.BaristaCashbon{{
		ID: cb.ID, OutletID: 1, BaristaName: "Rio", Amount: 80000,
		RemainingBalance: 80000, Status: "pending",
	}}
	require.NoError(t, settlePeriodCashbons(db, 88, people, cashbons))

	got := loadCashbon(t, db, cb.ID)
	assert.Equal(t, "settled", got.Status)
	assert.Equal(t, 0.0, got.RemainingBalance)
	assert.Equal(t, 80000.0, got.PeriodSettledAmount)
}

// BUG-011: potongan FIFO — kasbon terlama dilunasi lebih dulu, sisanya partial.
func TestSettlePeriodCashbons_FIFOAcrossCashbons(t *testing.T) {
	db := setupCashbonSettlementDB(t)

	older := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 50000,
		RemainingBalance: 50000, Status: "pending",
		CashbonDate: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	}
	newer := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 50000,
		RemainingBalance: 50000, Status: "pending",
		CashbonDate: time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
	}
	require.NoError(t, db.Create(&older).Error)
	require.NoError(t, db.Create(&newer).Error)

	people := []entity.ProfitSharingPerson{
		{ID: 13, Name: "Rio", Role: "barista", CashbonReduction: 70000},
	}
	cashbons := []entity.BaristaCashbon{
		{ID: older.ID, BaristaName: "Rio", Amount: 50000, RemainingBalance: 50000, Status: "pending"},
		{ID: newer.ID, BaristaName: "Rio", Amount: 50000, RemainingBalance: 50000, Status: "pending"},
	}
	require.NoError(t, settlePeriodCashbons(db, 99, people, cashbons))

	gotOlder := loadCashbon(t, db, older.ID)
	gotNewer := loadCashbon(t, db, newer.ID)
	assert.Equal(t, "settled", gotOlder.Status, "kasbon terlama lunas lebih dulu")
	assert.Equal(t, 0.0, gotOlder.RemainingBalance)
	assert.Equal(t, "partial", gotNewer.Status)
	assert.Equal(t, 30000.0, gotNewer.RemainingBalance)
}

// BUG-011: Recalculate/Delete harus mengembalikan kasbon persis sebesar potongan
// periode tersebut, tanpa mengubah Amount dan tanpa kehilangan sisa periode lain.
func TestRestorePeriodCashbons_RestoresExactly(t *testing.T) {
	db := setupCashbonSettlementDB(t)

	cb := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 300000,
		RemainingBalance: 200000, Status: "partial", PeriodID: 77,
		PersonID: 11, PeriodSettledAmount: 100000, CashbonDate: time.Now(),
	}
	require.NoError(t, db.Create(&cb).Error)

	require.NoError(t, restorePeriodCashbons(db, 77, 1))

	got := loadCashbon(t, db, cb.ID)
	assert.Equal(t, "pending", got.Status)
	assert.Equal(t, 300000.0, got.RemainingBalance, "sisa kembali penuh")
	assert.Equal(t, 0.0, got.PeriodSettledAmount)
	assert.Equal(t, uint(0), got.PeriodID)
	assert.Equal(t, uint(0), got.PersonID)
	assert.Equal(t, 300000.0, got.Amount)
}

// BUG-011: restore tidak boleh menyentuh kasbon milik periode lain.
func TestRestorePeriodCashbons_IgnoresOtherPeriod(t *testing.T) {
	db := setupCashbonSettlementDB(t)

	cb := models.BaristaCashbon{
		OutletID: 1, BaristaName: "Rio", Amount: 100000,
		RemainingBalance: 0, Status: "settled", PeriodID: 55,
		PeriodSettledAmount: 100000, CashbonDate: time.Now(),
	}
	require.NoError(t, db.Create(&cb).Error)

	require.NoError(t, restorePeriodCashbons(db, 77, 1))

	got := loadCashbon(t, db, cb.ID)
	assert.Equal(t, "settled", got.Status)
	assert.Equal(t, uint(55), got.PeriodID)
}

// BUG-011: query outstanding wajib menyertakan status partial.
func TestCashbonRepository_FindOutstandingIncludesPartial(t *testing.T) {
	db := setupCashbonSettlementDB(t)
	repo := postgres.NewBaristaCashbonRepository(db)

	rows := []models.BaristaCashbon{
		{OutletID: 1, BaristaName: "Pending", Amount: 10000, RemainingBalance: 10000, Status: "pending", CashbonDate: time.Now()},
		{OutletID: 1, BaristaName: "Partial", Amount: 10000, RemainingBalance: 4000, Status: "partial", CashbonDate: time.Now()},
		{OutletID: 1, BaristaName: "Settled", Amount: 10000, RemainingBalance: 0, Status: "settled", CashbonDate: time.Now()},
	}
	require.NoError(t, db.Create(&rows).Error)

	got, err := repo.FindOutstandingByOutlet(1)
	require.NoError(t, err)
	assert.Len(t, got, 2)

	names := map[string]bool{}
	for _, c := range got {
		names[c.BaristaName] = true
	}
	assert.True(t, names["Pending"])
	assert.True(t, names["Partial"])
	assert.False(t, names["Settled"])
}

// cashbonOutstanding: Amount jadi fallback bila RemainingBalance belum di-set.
func TestCashbonOutstanding(t *testing.T) {
	assert.Equal(t, 100000.0, cashbonOutstanding(entity.BaristaCashbon{Amount: 100000, Status: "pending"}))
	assert.Equal(t, 40000.0, cashbonOutstanding(entity.BaristaCashbon{Amount: 100000, RemainingBalance: 40000, Status: "partial"}))
	assert.Equal(t, 0.0, cashbonOutstanding(entity.BaristaCashbon{Amount: 100000, RemainingBalance: 0, Status: "settled"}))
}

// BUG-013: pembuatan kasbon harus mengirim event outbox PSAK (piutang karyawan).
func TestCashbonUsecase_CreateWritesPSAKOutbox(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	c, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Rio", Amount: 50000, PaymentMethod: "Cash", Reason: "Darurat",
	}, 1)
	require.NoError(t, err)

	var ob models.PSAKEventOutbox
	require.NoError(t, db.Where("event_type = ? AND reference_id = ?", "cashbon.created", c.ID).First(&ob).Error)
	assert.Equal(t, "cashbon", ob.ReferenceType)
	assert.Equal(t, "pending", ob.Status)
}

// BUG-013: penghapusan kasbon harus mengirim event void.
func TestCashbonUsecase_DeleteWritesPSAKOutbox(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	c, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Rio", Amount: 20000, PaymentMethod: "Cash",
	}, 1)
	require.NoError(t, err)
	require.NoError(t, uc.Delete(c.ID, 1))

	var ob models.PSAKEventOutbox
	require.NoError(t, db.Where("event_type = ? AND reference_id = ?", "cashbon.deleted", c.ID).First(&ob).Error)
	assert.Equal(t, "cashbon", ob.ReferenceType)
}

// BUG-017: tautan kasbon & bagi hasil ke barista harus pakai PersonID (PK),
// bukan hanya nama. Mengganti nama barista tidak boleh memutus tautan historis.
func TestCashbonUsecase_CreateResolvesPersonID(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	// Buat barista master di outlet 1.
	require.NoError(t, db.Create(&models.Barista{
		OutletID: 1, Name: "Rio Santoso", Status: "active",
	}).Error)

	c, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Rio Santoso", Amount: 50000, PaymentMethod: "Cash",
	}, 1)
	require.NoError(t, err)
	assert.Greater(t, c.PersonID, uint(0), "PersonID harus ter-resolve dari nama barista")
}

func TestMatchesBarista_PersonIDTakesPrecedence(t *testing.T) {
	// Kasbon lama untuk "Rio" dengan PersonID=5. Barista diganti nama jadi "Rio Setiawan".
	cb := entity.BaristaCashbon{PersonID: 5, BaristaName: "Rio", Amount: 100000}
	person := entity.ProfitSharingPerson{PersonID: 5, Name: "Rio Setiawan", Role: "barista"}
	assert.True(t, matchesBarista(cb, person), "PersonID cocok meski nama berbeda")
}

func TestMatchesBarista_NameFallback(t *testing.T) {
	cb := entity.BaristaCashbon{PersonID: 0, BaristaName: "Rio", Amount: 100000}
	person := entity.ProfitSharingPerson{PersonID: 0, Name: "RIO", Role: "barista"}
	assert.True(t, matchesBarista(cb, person), "nama case-insensitive sebagai fallback")

	person2 := entity.ProfitSharingPerson{PersonID: 0, Name: "Budi", Role: "barista"}
	assert.False(t, matchesBarista(cb, person2), "nama berbeda tidak boleh match")
}
