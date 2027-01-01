package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestCashBookUsecase_ExchangeCash(t *testing.T) {
	db := setupSimulationDB(t)
	uc := NewCashBookUsecase(db)

	outletID := uint(1)
	createdBy := uint(10)

	t.Run("Success Cash to QRIS", func(t *testing.T) {
		req := ExchangeCashRequest{
			FromMethod:  "Cash",
			ToMethod:    "QRIS",
			Amount:      200000,
			Date:        time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC),
			Description: "RIO TUKAR QRIS KE CASH",
		}

		res, err := uc.ExchangeCash(req, outletID, createdBy)
		require.NoError(t, err)
		require.NotNil(t, res)

		assert.Equal(t, "expense", res.DebitEntry.Type)
		assert.Equal(t, "Cash", res.DebitEntry.Method)
		assert.Equal(t, "Tukar Kas", res.DebitEntry.Category)
		assert.Equal(t, float64(200000), res.DebitEntry.Amount)

		assert.Equal(t, "income", res.CreditEntry.Type)
		assert.Equal(t, "QRIS", res.CreditEntry.Method)
		assert.Equal(t, "Tukar Kas", res.CreditEntry.Category)
		assert.Equal(t, float64(200000), res.CreditEntry.Amount)

		// Verify in DB directly
		var all []models.CashBook
		err = db.Where("outlet_id = ?", outletID).Find(&all).Error
		require.NoError(t, err)
		assert.Len(t, all, 2)

		// Fase 3: outbox event cash_book.exchanged ikut tercatat atomik.
		var outbox []models.PSAKEventOutbox
		err = db.Where("event_type = ? AND reference_type = ?", "cash_book.exchanged", "cash_exchange").Find(&outbox).Error
		require.NoError(t, err)
		assert.Len(t, outbox, 1)
		assert.Equal(t, res.DebitEntry.ID, outbox[0].ReferenceID)
	})

	t.Run("Fails Same Method", func(t *testing.T) {
		req := ExchangeCashRequest{
			FromMethod: "Cash",
			ToMethod:   "Cash",
			Amount:     100000,
		}
		res, err := uc.ExchangeCash(req, outletID, createdBy)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "tidak boleh sama")
	})

	t.Run("Fails Zero or Negative Amount", func(t *testing.T) {
		req := ExchangeCashRequest{
			FromMethod: "Cash",
			ToMethod:   "QRIS",
			Amount:     0,
		}
		res, err := uc.ExchangeCash(req, outletID, createdBy)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "harus lebih dari 0")
	})

	t.Run("Fails Invalid Method", func(t *testing.T) {
		req := ExchangeCashRequest{
			FromMethod: "Bitcoin",
			ToMethod:   "Cash",
			Amount:     50000,
		}
		res, err := uc.ExchangeCash(req, outletID, createdBy)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "metode tidak valid")
	})
}

// B4 regression: entri Buku Kas hanya boleh dibaca/diubah/dihapus outlet pemiliknya.
func TestCashBookUsecase_OutletScoped(t *testing.T) {
	db := setupSimulationDB(t)
	uc := NewCashBookUsecase(db)

	created, err := uc.Create(&entity.CashBook{
		Date: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), Method: "Cash", Type: "income", Amount: 50000, Description: "Setoran",
	}, 1)
	require.NoError(t, err)

	_, err = uc.GetByID(created.ID, 2)
	assert.ErrorIs(t, err, errors.ErrNotFound)

	_, err = uc.Update(created.ID, &entity.CashBook{
		Date: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), Method: "QRIS", Type: "income", Amount: 1, Description: "Diubah outlet 2",
	}, 2)
	assert.ErrorIs(t, err, errors.ErrNotFound)

	err = uc.Delete(created.ID, 2)
	assert.ErrorIs(t, err, errors.ErrNotFound)

	// Outlet pemilik tetap boleh membaca & mengubah.
	got, err := uc.GetByID(created.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, 50000.0, got.Amount)

	_, err = uc.Update(created.ID, &entity.CashBook{
		Date: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), Method: "Cash", Type: "income", Amount: 75000, Description: "Setoran revisi",
	}, 1)
	assert.NoError(t, err)
}

// BUG-057: validasi usecase menolak nominal/metode/tipe tidak valid, dan
// menormalkan Transfer→QRIS serta kategori Kasbon dipertahankan (bukan Lainnya).
func TestCashBookUsecase_ValidationAndNormalization(t *testing.T) {
	db := setupSimulationDB(t)
	uc := NewCashBookUsecase(db)
	when := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	_, err := uc.Create(&entity.CashBook{Date: when, Method: "Cash", Type: "income", Amount: 0, Description: "nol"}, 1)
	assert.Error(t, err)

	_, err = uc.Create(&entity.CashBook{Date: when, Method: "Bitcoin", Type: "income", Amount: 1000, Description: "metode aneh"}, 1)
	assert.Error(t, err)

	_, err = uc.Create(&entity.CashBook{Date: when, Method: "Cash", Type: "transfer", Amount: 1000, Description: "tipe aneh"}, 1)
	assert.Error(t, err)

	created, err := uc.Create(&entity.CashBook{
		Date: when, Method: "Transfer", Type: "expense", Category: "Kasbon", Amount: 250000, Description: "Kasbon ADIL",
	}, 1)
	require.NoError(t, err)
	assert.Equal(t, "QRIS", created.Method, "Transfer ternormalisasi ke bucket QRIS")
	assert.Equal(t, "Kasbon", created.Category, "kategori Kasbon dipertahankan, tidak menjadi Lainnya")

	// Update dengan nominal tidak valid juga ditolak.
	_, err = uc.Update(created.ID, &entity.CashBook{
		Date: when, Method: "QRIS", Type: "expense", Amount: -5, Description: "negatif",
	}, 1)
	assert.Error(t, err)
}

// BUG-062: aturan Satu Pintu Ubah/Hapus melarang modifikasi/penghapusan sepihak
// entri sistem (expense, order, bagi hasil, kasbon) langsung dari Buku Kas.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG062_BlockDirectSystemEntryMutation(t *testing.T) {
	db := setupSimulationDB(t)
	uc := NewCashBookUsecase(db)
	when := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)

	cases := []struct {
		ref      string
		typ      string
		wantHint string
	}{
		{"expense:400", "expense", "menu Pengeluaran"},
		{"order:2505", "income", "menu Order"},
		{"profit-sharing:1:person:1", "expense", "menu Bagi Hasil"},
		{"profit-sharing-owner:1:person:2", "expense", "menu Bagi Hasil"},
		{"cashbon:9", "expense", "menu Kasbon"},
	}
	for _, tc := range cases {
		created, err := uc.Create(&entity.CashBook{
			Date: when, Method: "Cash", Type: tc.typ, Amount: 50000, Description: "sys", Reference: tc.ref,
		}, 1)
		require.NoError(t, err)

		_, err = uc.Update(created.ID, &entity.CashBook{
			Date: when, Method: "Cash", Type: tc.typ, Amount: 99000, Description: "ubah", Reference: tc.ref,
		}, 1)
		require.Error(t, err, "Update harus ditolak untuk %s", tc.ref)
		assert.Contains(t, err.Error(), tc.wantHint)

		err = uc.Delete(created.ID, 1)
		require.Error(t, err, "Delete harus ditolak untuk %s", tc.ref)
		assert.Contains(t, err.Error(), tc.wantHint)
	}

	// Entri manual tetap bebas diubah dan dihapus.
	manual, err := uc.Create(&entity.CashBook{
		Date: when, Method: "Cash", Type: "income", Amount: 10000, Description: "manual",
	}, 1)
	require.NoError(t, err)
	_, err = uc.Update(manual.ID, &entity.CashBook{
		Date: when, Method: "Cash", Type: "income", Amount: 20000, Description: "manual edited", Reference: manual.Reference,
	}, 1)
	assert.NoError(t, err)
	assert.NoError(t, uc.Delete(manual.ID, 1))
}
