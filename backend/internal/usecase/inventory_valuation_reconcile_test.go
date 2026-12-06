package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newValuationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:valuation_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Ingredient{},
		&models.PSAKAccount{},
		&models.PSAKJournalEntry{},
		&models.PSAKJournalEntryItem{},
		&models.AuditLog{},
	))
	return db
}

func seedValuationFixture(t *testing.T, db *gorm.DB) *InventoryUsecase {
	t.Helper()
	require.NoError(t, db.Create(&models.Ingredient{
		Name: "Susu", Unit: "gram", WarehouseStock: 1000, KedaiStock: 500,
		CostPerUnit: 22, OutletID: 1,
	}).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "1103", Name: "Persediaan", Type: "asset", Level: 3, OutletID: 1}).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "5107", Name: "Beban Susut Persediaan", Type: "expense", Level: 3, OutletID: 1}).Error)

	// Saldo buku awal 50.000 (lebih besar dari fisik 33.000).
	entry := &models.PSAKJournalEntry{
		EntryNumber: "JE-TEST-001", Date: time.Now(), Description: "saldo awal",
		Status: "posted", OutletID: 1,
	}
	require.NoError(t, db.Create(entry).Error)
	require.NoError(t, db.Create(&models.PSAKJournalEntryItem{
		JournalEntryID: entry.ID, AccountID: 1, AccountCode: "1103", AccountName: "Persediaan",
		Debit: 50000, OutletID: 1,
	}).Error)
	return NewInventoryUsecase(db)
}

// BUG-045: rekonsiliasi harus membandingkan saldo 1103 posted dengan nilai fisik.
func TestBUG045_ReconciliationDetectsGap(t *testing.T) {
	db := newValuationTestDB(t)
	uc := seedValuationFixture(t, db)

	rec, err := uc.GetValuationReconciliation(1)
	require.NoError(t, err)
	require.True(t, rec.AccountFound)
	assert.Equal(t, 33000.0, rec.PhysicalValue)
	assert.Equal(t, 50000.0, rec.BookValue)
	assert.Equal(t, 17000.0, rec.Difference)
	assert.True(t, rec.NeedsAdjust)
	assert.Equal(t, "needs_adjustment", rec.Status)
	assert.Equal(t, 1000.0, rec.Tolerance) // max(1000, 0.5% x 33.000 = 165)
}

// BUG-045: penyesuaian membuat jurnal posted dan menyamakan saldo 1103.
func TestBUG045_AdjustValuationBalancesBook(t *testing.T) {
	db := newValuationTestDB(t)
	uc := seedValuationFixture(t, db)

	res, err := uc.AdjustValuation(AuditActor{ID: 1, Name: "Owner"}, AdjustmentInput{
		OutletID: 1, Reason: "Susut opname Desember belum dijurnal",
	})
	require.NoError(t, err)
	require.True(t, res.Created)
	assert.Equal(t, -17000.0, res.Adjustment)
	assert.Equal(t, 33000.0, res.BookValueAfter)
	assert.NotEmpty(t, res.EntryNumber)

	// Jurnal harus posted dan menyeimbangkan debit/kredit.
	var entry models.PSAKJournalEntry
	require.NoError(t, db.Where("entry_number = ?", res.EntryNumber).First(&entry).Error)
	assert.Equal(t, "posted", entry.Status)
	assert.Equal(t, "valuation_adjustment", entry.SourceType)

	var items []models.PSAKJournalEntryItem
	require.NoError(t, db.Where("journal_entry_id = ?", entry.ID).Find(&items).Error)
	require.Len(t, items, 2)
	var debit, credit int64
	for _, it := range items {
		debit += it.Debit
		credit += it.Credit
	}
	assert.EqualValues(t, debit, credit)
	assert.EqualValues(t, 17000, debit)

	rec, err := uc.GetValuationReconciliation(1)
	require.NoError(t, err)
	assert.Equal(t, 33000.0, rec.BookValue)
	assert.False(t, rec.NeedsAdjust)
	assert.Equal(t, "balanced", rec.Status)

	// Audit tercatat.
	var logs []models.AuditLog
	require.NoError(t, db.Where("aksi = ?", "sesuaikan_persediaan").Find(&logs).Error)
	require.Len(t, logs, 1)
	assert.Contains(t, logs[0].Alasan, "Susut opname")
}

// BUG-045: selisih dalam toleransi tidak boleh membuat jurnal.
func TestBUG045_ToleranceSkipsAdjustment(t *testing.T) {
	db := newValuationTestDB(t)
	uc := seedValuationFixture(t, db)

	target := 50500.0 // selisih 500 < toleransi 1000
	res, err := uc.AdjustValuation(AuditActor{ID: 1, Name: "Owner"}, AdjustmentInput{
		OutletID: 1, Reason: "Pembulatan kecil", TargetValue: &target,
	})
	require.NoError(t, err)
	assert.False(t, res.Created)
	assert.Empty(t, res.EntryNumber)

	var count int64
	require.NoError(t, db.Model(&models.PSAKJournalEntry{}).Where("source_type = ?", "valuation_adjustment").Count(&count).Error)
	assert.EqualValues(t, 0, count)
}

// BUG-045: kunci idempoten mencegah jurnal ganda saat tombol ditekan dua kali.
func TestBUG045_AdjustIsIdempotent(t *testing.T) {
	db := newValuationTestDB(t)
	uc := seedValuationFixture(t, db)

	// Simulasikan jurnal dengan kunci yang sama sudah ada.
	key := "valuation-adjust:klik-ganda"
	require.NoError(t, db.Create(&models.PSAKJournalEntry{
		EntryNumber: "JE-TEST-IDEM", Date: time.Now(), Status: "posted", OutletID: 1,
		IdempotencyKey: &key,
	}).Error)

	res, err := uc.AdjustValuation(AuditActor{ID: 1, Name: "Owner"}, AdjustmentInput{
		OutletID: 1, Reason: "Penyesuaian ganda", IdempotencyKey: "klik-ganda",
	})
	require.NoError(t, err)
	assert.False(t, res.Created)

	var count int64
	require.NoError(t, db.Model(&models.PSAKJournalEntry{}).Where("source_type = ?", "valuation_adjustment").Count(&count).Error)
	assert.EqualValues(t, 0, count)
}

// BUG-045: akun 1103 yang belum ada harus dilaporkan, bukan panic.
func TestBUG045_MissingAccountReported(t *testing.T) {
	db := newValuationTestDB(t)
	require.NoError(t, db.Create(&models.Ingredient{
		Name: "Gula", Unit: "gram", WarehouseStock: 100, CostPerUnit: 15, OutletID: 2,
	}).Error)
	uc := NewInventoryUsecase(db)

	rec, err := uc.GetValuationReconciliation(2)
	require.NoError(t, err)
	assert.False(t, rec.AccountFound)
	assert.Equal(t, "account_missing", rec.Status)

	_, err = uc.AdjustValuation(AuditActor{ID: 1, Name: "Owner"}, AdjustmentInput{
		OutletID: 2, Reason: "Coba sesuaikan",
	})
	require.Error(t, err)
}

// BUG-045: alasan wajib diisi agar audit penyesuaian dapat dipertanggungjawabkan.
func TestBUG045_AdjustRequiresReason(t *testing.T) {
	db := newValuationTestDB(t)
	uc := seedValuationFixture(t, db)

	_, err := uc.AdjustValuation(AuditActor{ID: 1, Name: "Owner"}, AdjustmentInput{
		OutletID: 1, Reason: "  ",
	})
	require.Error(t, err)
}

// Nilai toleransi harus mengikuti aturan max(Rp 1.000, 0,5% nilai fisik).
func TestBUG045_ToleranceRule(t *testing.T) {
	assert.Equal(t, 1000.0, ValuationTolerance(0))
	assert.Equal(t, 1000.0, ValuationTolerance(100000))
	assert.Equal(t, 5000.0, ValuationTolerance(1000000))
}
