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

// TestJournalDateFilter_EndInclusiveAndSingleJoin verifies BUG-009:
// 1) FindByAccountID & GetBalanceByAccount tidak error akibat JOIN psak_journal_entries ganda
//    saat start dan end keduanya terisi.
// 2) Filter end='YYYY-MM-DD' mencakup seluruh entri pada hari tsb hingga pukul 23:59:59.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestJournalDateFilter_EndInclusiveAndSingleJoin(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, db.AutoMigrate(&models.PSAKAccount{}, &models.PSAKJournalEntry{}, &models.PSAKJournalEntryItem{}))

	accCash := models.PSAKAccount{Code: "1101", Name: "Kas", Type: "asset", NormalBalance: "debit", Level: 3, OutletID: 1}
	accRev := models.PSAKAccount{Code: "4101", Name: "Pendapatan Penjualan", Type: "revenue", NormalBalance: "credit", Level: 3, OutletID: 1}
	require.NoError(t, db.Create(&accCash).Error)
	require.NoError(t, db.Create(&accRev).Error)

	// Entri malam pada 2026-11-24 pukul 23:30 (sebelumnya terlewat oleh `date <= '2026-11-24'`)
	e1 := models.PSAKJournalEntry{
		EntryNumber: "JRN-001",
		Date:        time.Date(2026, 11, 24, 23, 30, 0, 0, time.Local),
		Description: "Penjualan malam",
		Status:      "posted",
		OutletID:    1,
	}
	// Entri hari berikutnya 2026-11-25 pukul 10:00 (harus di luar rentang)
	e2 := models.PSAKJournalEntry{
		EntryNumber: "JRN-002",
		Date:        time.Date(2026, 11, 25, 10, 0, 0, 0, time.Local),
		Description: "Penjualan esok",
		Status:      "posted",
		OutletID:    1,
	}
	require.NoError(t, db.Create(&e1).Error)
	require.NoError(t, db.Create(&e2).Error)

	require.NoError(t, db.Create(&models.PSAKJournalEntryItem{
		JournalEntryID: e1.ID, AccountID: accCash.ID, AccountCode: "1101", AccountName: "Kas", Debit: 50000, OutletID: 1,
	}).Error)
	require.NoError(t, db.Create(&models.PSAKJournalEntryItem{
		JournalEntryID: e1.ID, AccountID: accRev.ID, AccountCode: "4101", AccountName: "Pendapatan Penjualan", Credit: 50000, OutletID: 1,
	}).Error)
	require.NoError(t, db.Create(&models.PSAKJournalEntryItem{
		JournalEntryID: e2.ID, AccountID: accCash.ID, AccountCode: "1101", AccountName: "Kas", Debit: 20000, OutletID: 1,
	}).Error)
	require.NoError(t, db.Create(&models.PSAKJournalEntryItem{
		JournalEntryID: e2.ID, AccountID: accRev.ID, AccountCode: "4101", AccountName: "Pendapatan Penjualan", Credit: 20000, OutletID: 1,
	}).Error)

	itemRepo := NewJournalItemRepository(db)
	journalRepo := NewJournalRepository(db)

	items, err := itemRepo.FindByAccountID(accCash.ID, "2026-11-24", "2026-11-24", 1)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, int64(50000), items[0].Debit)

	debit, credit, err := itemRepo.GetBalanceByAccount(accCash.ID, "2026-11-24", "2026-11-24", 1)
	require.NoError(t, err)
	assert.Equal(t, int64(50000), debit)
	assert.Equal(t, int64(0), credit)

	tbRows, err := itemRepo.GetTrialBalance("2026-11-24", "2026-11-24", 1)
	require.NoError(t, err)
	require.Len(t, tbRows, 2)
	assert.Equal(t, int64(50000), tbRows[0].Debit+tbRows[0].Credit)

	glRows, err := itemRepo.GetGeneralLedger(accCash.ID, "2026-11-24", "2026-11-24", 100, 0, 1)
	require.NoError(t, err)
	require.Len(t, glRows, 1)
	assert.Equal(t, "JRN-001", glRows[0].EntryNumber)

	totalD, totalC, err := journalRepo.GetTotalDebitCredit("2026-11-24", "2026-11-24", 1)
	require.NoError(t, err)
	assert.Equal(t, int64(50000), totalD)
	assert.Equal(t, int64(50000), totalC)
}

