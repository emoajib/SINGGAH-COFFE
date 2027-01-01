package psak

import (
	"encoding/json"
	"testing"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// setupCashbonJournalDB menyiapkan akun yang dibutuhkan jurnal kasbon/bagi hasil.
func setupCashbonJournalDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupJournalDB(t)
	for _, acc := range []models.PSAKAccount{
		{Code: "1101", Name: "Kas", Type: "asset", OutletID: 1},
		{Code: "1104", Name: "Bank / QRIS", Type: "asset", OutletID: 1},
		{Code: "1106", Name: "Piutang Karyawan", Type: "asset", OutletID: 1},
		{Code: "3103", Name: "Prive", Type: "equity", OutletID: 1},
		{Code: "5202", Name: "Beban Gaji", Type: "expense", OutletID: 1},
	} {
		require.NoError(t, db.Create(&acc).Error)
	}
	return db
}

func loadJournalItemsBySource(t *testing.T, db *gorm.DB, sourceType string, sourceID uint) []models.PSAKJournalEntryItem {
	t.Helper()
	var entry models.PSAKJournalEntry
	require.NoError(t, db.Where("source_type = ? AND source_id = ? AND status = ?", sourceType, sourceID, "posted").
		First(&entry).Error)
	var items []models.PSAKJournalEntryItem
	require.NoError(t, db.Where("journal_entry_id = ?", entry.ID).Find(&items).Error)
	return items
}

// debitCreditByCode merangkum total debit/kredit per kode akun.
func debitCreditByCode(items []models.PSAKJournalEntryItem) map[string][2]int64 {
	out := make(map[string][2]int64)
	for _, it := range items {
		v := out[it.AccountCode]
		out[it.AccountCode] = [2]int64{v[0] + it.Debit, v[1] + it.Credit}
	}
	return out
}

// BUG-013: kasbon harus tercatat sebagai piutang karyawan.
// DR 1106 Piutang Karyawan / CR 1101 Kas.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestJournalEventHandler_CashbonCreatedJournal(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, err := json.Marshal(CashbonEventPayload{
		ID: 5, BaristaName: "Rio", Amount: 100000,
		PaymentMethod: "Cash", OutletID: 1, Date: "2026-11-24",
	})
	require.NoError(t, err)

	event := &entity.EventOutbox{
		ID: 900, EventType: "cashbon.created", ReferenceType: "cashbon",
		ReferenceID: 5, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	items := loadJournalItemsBySource(t, db, "cashbon", 5)
	require.Len(t, items, 2)
	got := debitCreditByCode(items)
	assert.Equal(t, [2]int64{100000, 0}, got["1106"], "piutang karyawan didebit")
	assert.Equal(t, [2]int64{0, 100000}, got["1101"], "kas dikredit")
}

// BUG-013: kasbon transfer harus mengkredit Bank/QRIS, bukan Kas.
func TestJournalEventHandler_CashbonCreatedTransfer(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, _ := json.Marshal(CashbonEventPayload{
		ID: 6, BaristaName: "Rio", Amount: 75000,
		PaymentMethod: "Transfer", OutletID: 1, Date: "2026-11-24",
	})
	event := &entity.EventOutbox{
		ID: 901, EventType: "cashbon.created", ReferenceType: "cashbon",
		ReferenceID: 6, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "cashbon", 6))
	assert.Equal(t, [2]int64{75000, 0}, got["1106"])
	assert.Equal(t, [2]int64{0, 75000}, got["1104"])
}

// BUG-049: kasbon owner dicatat sebagai prive langsung, bukan piutang karyawan
// (UMKM perorangan tanpa surat pernyataan piutang).
// DR 3103 Prive / CR 1101 Kas.
func TestJournalEventHandler_CashbonOwnerPriveJournal(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, _ := json.Marshal(CashbonEventPayload{
		ID: 7, BaristaName: "Owner", RecipientType: "owner", Amount: 200000,
		PaymentMethod: "Cash", OutletID: 1, Date: "2026-12-01",
	})
	event := &entity.EventOutbox{
		ID: 904, EventType: "cashbon.created", ReferenceType: "cashbon",
		ReferenceID: 7, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "cashbon", 7))
	assert.Equal(t, [2]int64{200000, 0}, got["3103"], "prive didebit")
	assert.Equal(t, [2]int64{0, 200000}, got["1101"], "kas dikredit")
	_, has1106 := got["1106"]
	assert.False(t, has1106, "kasbon owner tidak boleh menyentuh piutang karyawan 1106")
}

// BUG-049: kasbon owner via transfer mengkredit Bank/QRIS (1104), bukan Kas.
func TestJournalEventHandler_CashbonOwnerPriveTransfer(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, _ := json.Marshal(CashbonEventPayload{
		ID: 8, BaristaName: "Owner", RecipientType: "owner", Amount: 125000,
		PaymentMethod: "Transfer", OutletID: 1, Date: "2026-12-01",
	})
	event := &entity.EventOutbox{
		ID: 905, EventType: "cashbon.created", ReferenceType: "cashbon",
		ReferenceID: 8, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "cashbon", 8))
	assert.Equal(t, [2]int64{125000, 0}, got["3103"])
	assert.Equal(t, [2]int64{0, 125000}, got["1104"])
}

// BUG-013: potongan kasbon dari bagi hasil melunasi piutang karyawan.
// DR 5202 Beban Gaji / CR 1106 Piutang Karyawan.
func TestJournalEventHandler_CashbonSettledJournal(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, _ := json.Marshal(CashbonSettlementPayload{
		ExpenseID: 42, CashbonID: 5, BaristaName: "Rio",
		Amount: 40000, OutletID: 1, Date: "2026-11-24",
	})
	event := &entity.EventOutbox{
		ID: 902, EventType: "cashbon.settled", ReferenceType: "cashbon_settlement",
		ReferenceID: 42, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "cashbon_settlement", 42))
	assert.Equal(t, [2]int64{40000, 0}, got["5202"], "beban gaji didebit")
	assert.Equal(t, [2]int64{0, 40000}, got["1106"], "piutang karyawan dikredit")
}

// BUG-013: pembayaran bagian owner dicatat sebagai prive.
// DR 3103 Prive / CR 1101 Kas.
func TestJournalEventHandler_OwnerPayoutJournal(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, _ := json.Marshal(OwnerPayoutPayload{
		CashBookID: 77, PeriodID: 3, Amount: 250000,
		OutletID: 1, Date: "2026-11-24",
	})
	event := &entity.EventOutbox{
		ID: 903, EventType: "profit_sharing.owner_paid", ReferenceType: "profit_sharing_owner",
		ReferenceID: 77, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "profit_sharing_owner", 77))
	assert.Equal(t, [2]int64{250000, 0}, got["3103"], "prive didebit")
	assert.Equal(t, [2]int64{0, 250000}, got["1101"], "kas dikredit")
}

// Fase 3: jurnal Tukar Kas antar akun kas (Cash <-> QRIS).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestJournalEventHandler_CashBookExchangedJournal(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, err := json.Marshal(CashExchangePayload{
		DebitCashBookID:  101,
		CreditCashBookID: 102,
		FromMethod:       "Cash",
		ToMethod:         "QRIS",
		Amount:           150000,
		OutletID:         1,
		Date:             "2027-01-01",
		Description:      "[TUKAR KAS] Cash -> QRIS: setor kas",
	})
	require.NoError(t, err)
	event := &entity.EventOutbox{
		ID: 910, EventType: "cash_book.exchanged", ReferenceType: "cash_exchange",
		ReferenceID: 101, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	got := debitCreditByCode(loadJournalItemsBySource(t, db, "cash_exchange", 101))
	assert.Equal(t, [2]int64{150000, 0}, got["1104"], "Bank/QRIS tujuan didebit")
	assert.Equal(t, [2]int64{0, 150000}, got["1101"], "Kas asal dikredit")
}

// Fase 3: Tukar Kas ke akun PSAK yang sama (Cash <-> Lainnya -> sama-sama 1101)
// dilewati agar tidak membuat jurnal semu pada akun identik.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestJournalEventHandler_CashBookExchangedSameAccountSkipped(t *testing.T) {
	db := setupCashbonJournalDB(t)

	payload, err := json.Marshal(CashExchangePayload{
		DebitCashBookID:  103,
		CreditCashBookID: 104,
		FromMethod:       "Cash",
		ToMethod:         "Lainnya",
		Amount:           50000,
		OutletID:         1,
		Date:             "2027-01-01",
	})
	require.NoError(t, err)
	event := &entity.EventOutbox{
		ID: 911, EventType: "cash_book.exchanged", ReferenceType: "cash_exchange",
		ReferenceID: 103, Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))
	var count int64
	require.NoError(t, db.Model(&models.PSAKJournalEntry{}).Where("source_type = ? AND source_id = ?", "cash_exchange", 103).Count(&count).Error)
	assert.Zero(t, count, "jurnal dilewati bila akun asal dan tujuan sama")
}
