package psak

import (
	"encoding/json"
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

func setupJournalDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.PSAKJournalEntry{}, &models.PSAKJournalEntryItem{}, &models.PSAKAccount{},
	))
	return db
}

// D3 regression: CreateIdempotent hanya menyimpan satu jurnal + satu set item
// walaupun dipanggil berulang dengan kunci yang sama.
func TestJournalRepository_CreateIdempotent(t *testing.T) {
	db := setupJournalDB(t)
	repo := postgres.NewJournalRepository(db)

	entry := &entity.JournalEntry{
		EntryNumber:    "JE-TEST-001",
		Date:           time.Now(),
		Description:    "Test",
		SourceType:     "expense",
		Status:         "posted",
		OutletID:       1,
		IdempotencyKey: "outbox:42",
	}
	items := []entity.JournalEntryItem{
		{AccountID: 1, AccountCode: "5201", AccountName: "Beban", Debit: 10000, OutletID: 1},
		{AccountID: 2, AccountCode: "1101", AccountName: "Kas", Credit: 10000, OutletID: 1},
	}

	created, err := repo.CreateIdempotent(entry, items)
	require.NoError(t, err)
	assert.True(t, created)

	duplicate := &entity.JournalEntry{
		EntryNumber:    "JE-TEST-002",
		Date:           time.Now(),
		Description:    "Test retry",
		SourceType:     "expense",
		Status:         "posted",
		OutletID:       1,
		IdempotencyKey: "outbox:42",
	}
	created, err = repo.CreateIdempotent(duplicate, items)
	require.NoError(t, err, "duplicate-key tidak boleh jadi error")
	assert.False(t, created)

	var entryCount int64
	db.Model(&models.PSAKJournalEntry{}).Count(&entryCount)
	assert.Equal(t, int64(1), entryCount)

	var itemCount int64
	db.Model(&models.PSAKJournalEntryItem{}).Count(&itemCount)
	assert.Equal(t, int64(2), itemCount, "item tidak boleh ikut tergandakan")
}

// D3 regression: replay event outbox yang sama tidak membuat jurnal ganda.
func TestJournalEventHandler_ReplayIsIdempotent(t *testing.T) {
	db := setupJournalDB(t)

	for _, acc := range []models.PSAKAccount{
		{Code: "5201", Name: "Beban Operasional", Type: "expense", OutletID: 1},
		{Code: "1101", Name: "Kas", Type: "asset", OutletID: 1},
	} {
		require.NoError(t, db.Create(&acc).Error)
	}

	handler := NewJournalEventHandler(db)

	payload, err := json.Marshal(ExpenseEventPayload{
		ID: 5, Title: "Listrik", Amount: 250000, Category: "Operasional",
		PaymentMethod: "Cash", OutletID: 1, Date: "2026-11-06",
	})
	require.NoError(t, err)

	event := &entity.EventOutbox{
		ID: 100, EventType: "expense.created", ReferenceType: "expense", ReferenceID: 5,
		Payload: payload, Status: "pending",
	}

	require.NoError(t, handler.ProcessEvent(event))
	require.NoError(t, handler.ProcessEvent(event), "replay harus no-op, bukan error")

	var entryCount int64
	db.Model(&models.PSAKJournalEntry{}).Count(&entryCount)
	assert.Equal(t, int64(1), entryCount, "replay event tidak boleh membuat jurnal ganda")

	var itemCount int64
	db.Model(&models.PSAKJournalEntryItem{}).Count(&itemCount)
	assert.Equal(t, int64(2), itemCount)

	var posted models.PSAKJournalEntry
	require.NoError(t, db.First(&posted).Error)
	require.NotNil(t, posted.IdempotencyKey)
	assert.Equal(t, "outbox:100", *posted.IdempotencyKey)
}

// D3 regression: event berbeda tetap menghasilkan jurnal masing-masing
// (kunci idempotensi tidak boleh terlalu agresif).
func TestJournalEventHandler_DistinctEventsCreateDistinctJournals(t *testing.T) {
	db := setupJournalDB(t)

	for _, acc := range []models.PSAKAccount{
		{Code: "5201", Name: "Beban Operasional", Type: "expense", OutletID: 1},
		{Code: "1101", Name: "Kas", Type: "asset", OutletID: 1},
	} {
		require.NoError(t, db.Create(&acc).Error)
	}

	handler := NewJournalEventHandler(db)
	mkEvent := func(id uint, expenseID uint, title string) *entity.EventOutbox {
		p, err := json.Marshal(ExpenseEventPayload{
			ID: expenseID, Title: title, Amount: 10000, Category: "Operasional",
			PaymentMethod: "Cash", OutletID: 1, Date: "2026-11-06",
		})
		require.NoError(t, err)
		return &entity.EventOutbox{
			ID: id, EventType: "expense.created", ReferenceType: "expense",
			ReferenceID: expenseID, Payload: p, Status: "pending",
		}
	}

	require.NoError(t, handler.ProcessEvent(mkEvent(201, 11, "Listrik")))
	require.NoError(t, handler.ProcessEvent(mkEvent(202, 12, "Air")))

	var entryCount int64
	db.Model(&models.PSAKJournalEntry{}).Count(&entryCount)
	assert.Equal(t, int64(2), entryCount)
}

// BUG-009 regression: jurnal order.completed harus memakai waktu transaksi
// (order_time) dari payload outbox, bukan time.Now() saat worker memproses,
// agar laporan PSAK per tanggal tidak salah periode saat ada backlog.
func TestJournalEventHandler_UsesOrderTime(t *testing.T) {
	db := setupJournalDB(t)

	for _, acc := range []models.PSAKAccount{
		{Code: "1101", Name: "Kas", Type: "asset", OutletID: 1},
		{Code: "4101", Name: "Pendapatan Penjualan", Type: "revenue", OutletID: 1},
		{Code: "2102", Name: "Utang Pajak", Type: "liability", OutletID: 1},
		{Code: "4102", Name: "Pendapatan Service", Type: "revenue", OutletID: 1},
		{Code: "5101", Name: "HPP", Type: "expense", OutletID: 1},
		{Code: "1103", Name: "Persediaan", Type: "asset", OutletID: 1},
	} {
		require.NoError(t, db.Create(&acc).Error)
	}

	orderTime := time.Date(2026, 11, 24, 21, 15, 0, 0, time.Local)
	payload, err := json.Marshal(OrderEventPayload{
		ID:            77,
		OrderNumber:   "ORD-77",
		TotalAmount:   50000,
		PaymentMethod: "Cash",
		OutletID:      1,
		CashierName:   "Kasir",
		OrderTime:     orderTime.Format(time.RFC3339),
	})
	require.NoError(t, err)

	event := &entity.EventOutbox{
		ID: 501, EventType: "order.completed", ReferenceType: "order", ReferenceID: 77,
		Payload: payload, Status: "pending",
	}
	require.NoError(t, NewJournalEventHandler(db).ProcessEvent(event))

	var entry models.PSAKJournalEntry
	require.NoError(t, db.Where("source_type = ? AND source_id = ?", "order", 77).First(&entry).Error)
	assert.True(t, entry.Date.Equal(orderTime),
		"tanggal jurnal harus mengikuti order_time: got %v want %v", entry.Date, orderTime)
}

// parseEventTime harus tahan terhadap payload lama (kosong) dan format tak dikenal.
func TestParseEventTime_Fallback(t *testing.T) {
	assert.WithinDuration(t, time.Now(), parseEventTime(""), 2*time.Second)
	assert.WithinDuration(t, time.Now(), parseEventTime("bukan-tanggal"), 2*time.Second)

	// RFC3339 dengan offset +07:00 → absolutnya 14:15 UTC (timezone-independent)
	assert.True(t, parseEventTime("2026-11-24T21:15:00+07:00").Equal(time.Date(2026, 11, 24, 14, 15, 0, 0, time.UTC)))
	// Format "2006-01-02 15:04:05" di-parse dalam time.Local
	want := time.Date(2026, 11, 24, 21, 15, 0, 0, time.Local)
	assert.True(t, parseEventTime("2026-11-24 21:15:00").Equal(want))
}
