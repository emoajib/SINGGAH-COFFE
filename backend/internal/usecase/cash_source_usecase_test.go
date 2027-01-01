package usecase

import (
	"testing"

	"singgah-pos-backend/internal/domain/entity"

	"github.com/stretchr/testify/assert"
)

// TestCashSource_SaldoBalance memastikan identitas dasar laporan:
// saldo akhir = saldo awal + pemasukan − pengeluaran, per metode.
func TestCashSource_SaldoBalance(t *testing.T) {
	rows := []entity.CashSourceRow{
		// saldo awal (sebelum periode)
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, OpeningAmount: 800_000},
		{Method: "Cash", Type: "expense", Category: "Operasional", OpeningAmount: 300_000},
		{Method: "QRIS", Type: "income", Category: "Penjualan", IsSales: true, OpeningAmount: 1_200_000},
		{Method: "Lainnya", Type: "income", Category: "Modal", OpeningAmount: 200_000},
		// aktivitas periode
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 500_000},
		{Method: "Cash", Type: "expense", Category: "Bahan Baku", PeriodAmount: 250_000},
		{Method: "QRIS", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 700_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	assert.Equal(t, 500_000.0, out.OpeningCash)  // 800k - 300k
	assert.Equal(t, 1_200_000.0, out.OpeningQRIS)
	assert.Equal(t, 200_000.0, out.OpeningOther)

	assert.Equal(t, 500_000.0, out.SalesCash)
	assert.Equal(t, 700_000.0, out.SalesQRIS)

	assert.Equal(t, 250_000.0, out.ExpenseCash)
	assert.Equal(t, 0.0, out.ExpenseQRIS)

	// saldo akhir = awal + masuk - keluar
	assert.Equal(t, 750_000.0, out.ClosingCash) // 500k + 500k - 250k
	assert.Equal(t, 1_900_000.0, out.ClosingQRIS)
	assert.Equal(t, 200_000.0, out.ClosingOther)
}

// TestCashSource_SalesVsOtherIncome memastikan penjualan (reference order:*)
// tidak tercampur dengan pemasukan lain agar tidak dobel hitung di laporan.
func TestCashSource_SalesVsOtherIncome(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 1_000_000},
		{Method: "Cash", Type: "income", Category: "Modal Investor", IsSales: false, PeriodAmount: 400_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	assert.Equal(t, 1_000_000.0, out.SalesCash)
	assert.Equal(t, 400_000.0, out.OtherIncomeCash)
	assert.Equal(t, 1_400_000.0, out.IncomeCash)

	if assert.Len(t, out.IncomeCategories, 1) {
		assert.Equal(t, "Modal Investor", out.IncomeCategories[0].Category)
		assert.Equal(t, 400_000.0, out.IncomeCategories[0].Cash)
		assert.Equal(t, 400_000.0, out.IncomeCategories[0].Total)
	}
}

// TestCashSource_ExpenseCategoriesPerMethod memastikan rincian pengeluaran
// dipisah per metode dan diurutkan dari nominal terbesar.
func TestCashSource_ExpenseCategoriesPerMethod(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "expense", Category: "Bahan Baku", PeriodAmount: 300_000},
		{Method: "QRIS", Type: "expense", Category: "Bahan Baku", PeriodAmount: 200_000},
		{Method: "Cash", Type: "expense", Category: "Gaji & Upah", PeriodAmount: 900_000},
		{Method: "Transfer", Type: "expense", Category: "Operasional", PeriodAmount: 50_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	// BUG-057: Transfer masuk bucket QRIS/Bank (200k QRIS + 50k Transfer).
	assert.Equal(t, 1_200_000.0, out.ExpenseCash)
	assert.Equal(t, 250_000.0, out.ExpenseQRIS)
	assert.Equal(t, 0.0, out.ExpenseOther)

	if assert.Len(t, out.ExpenseCategories, 3) {
		// terbesar dulu: Gaji 900k, Bahan Baku 500k, Operasional 50k
		assert.Equal(t, "Gaji & Upah", out.ExpenseCategories[0].Category)
		assert.Equal(t, 900_000.0, out.ExpenseCategories[0].Cash)

		assert.Equal(t, "Bahan Baku", out.ExpenseCategories[1].Category)
		assert.Equal(t, 300_000.0, out.ExpenseCategories[1].Cash)
		assert.Equal(t, 200_000.0, out.ExpenseCategories[1].QRIS)
		assert.Equal(t, 500_000.0, out.ExpenseCategories[1].Total)

		assert.Equal(t, "Operasional", out.ExpenseCategories[2].Category)
		assert.Equal(t, 50_000.0, out.ExpenseCategories[2].QRIS)
	}
}

// BUG-057: Transfer masuk bucket QRIS/Bank; metode kosong/tak dikenal tetap
// masuk "Lainnya" agar tidak hilang dari saldo.
func TestCashSource_UnknownMethodFallsBackToOther(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 100_000},
		{Method: "Transfer", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 50_000},
		{Method: "qris", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 75_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	assert.Equal(t, 100_000.0, out.SalesOther)
	assert.Equal(t, 125_000.0, out.SalesQRIS)
	assert.Equal(t, 100_000.0, out.ClosingOther)
	assert.Equal(t, 125_000.0, out.ClosingQRIS)
}

// BUG-057: field total otoritatif backend harus sama dengan jumlah komponen
// per-metodenya, agar frontend tidak perlu menjumlah sendiri.
func TestCashSource_TotalsAuthoritative(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, OpeningAmount: 800_000},
		{Method: "Cash", Type: "expense", Category: "Operasional", OpeningAmount: 300_000},
		{Method: "QRIS", Type: "income", Category: "Penjualan", IsSales: true, OpeningAmount: 1_200_000},
		{Method: "Lainnya", Type: "income", Category: "Modal", OpeningAmount: 200_000},
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 500_000},
		{Method: "Cash", Type: "expense", Category: "Bahan Baku", PeriodAmount: 250_000},
		{Method: "QRIS", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 700_000},
		{Method: "Transfer", Type: "income", Category: "Modal", IsSales: false, PeriodAmount: 100_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	assert.Equal(t, out.OpeningCash+out.OpeningQRIS+out.OpeningOther, out.OpeningTotal)
	assert.Equal(t, out.SalesCash+out.SalesQRIS+out.SalesOther, out.SalesTotal)
	assert.Equal(t, out.OtherIncomeCash+out.OtherIncomeQRIS+out.OtherIncomeOther, out.OtherIncomeTotal)
	assert.Equal(t, out.IncomeCash+out.IncomeQRIS+out.IncomeOther, out.IncomeTotal)
	assert.Equal(t, out.ExpenseCash+out.ExpenseQRIS+out.ExpenseOther, out.ExpenseTotal)
	assert.Equal(t, out.ClosingCash+out.ClosingQRIS+out.ClosingOther, out.ClosingTotal)
	// Identitas akuntansi total: akhir = awal + masuk − keluar.
	assert.Equal(t, out.OpeningTotal+out.IncomeTotal-out.ExpenseTotal, out.ClosingTotal)
	// Transfer 100k adalah pemasukan lain bucket QRIS.
	assert.Equal(t, 100_000.0, out.OtherIncomeQRIS)
	assert.Equal(t, 100_000.0, out.OtherIncomeTotal)
}

// TestCashSource_EmptyPeriod memastikan periode tanpa transaksi tetap
// menghasilkan struktur valid (tidak nil, kategori kosong) agar UI aman.
func TestCashSource_EmptyPeriod(t *testing.T) {
	out := SummarizeCashSources(nil, "2026-11-01", "2026-11-30")

	assert.NotNil(t, out)
	assert.Equal(t, 0.0, out.ClosingCash)
	assert.Empty(t, out.ExpenseCategories)
	assert.Empty(t, out.IncomeCategories)
	assert.Empty(t, out.KasbonCategories)
}

// TestCashSource_KasbonTerpisahDariLainnya memastikan entri kategori "Kasbon"
// masuk bucket KasbonCategories, bukan ExpenseCategories, sehingga tidak
// menumpuk kategori "Lainnya" 93%.
func TestCashSource_KasbonTerpisahDariLainnya(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "expense", Category: "Kasbon", PeriodAmount: 500_000},
		{Method: "Cash", Type: "expense", Category: "Bahan Baku", PeriodAmount: 300_000},
		{Method: "Cash", Type: "expense", Category: "Lainnya", PeriodAmount: 100_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	// Kasbon harus dipisah, bukan masuk ExpenseCategories
	if assert.Len(t, out.KasbonCategories, 1) {
		assert.Equal(t, "Kasbon", out.KasbonCategories[0].Category)
		assert.Equal(t, 500_000.0, out.KasbonCategories[0].Total)
	}

	// Expense hanya Bahan Baku dan Lainnya (tanpa Kasbon)
	if assert.Len(t, out.ExpenseCategories, 2) {
		assert.Equal(t, "Bahan Baku", out.ExpenseCategories[0].Category)
		assert.Equal(t, 300_000.0, out.ExpenseCategories[0].Total)
		assert.Equal(t, "Lainnya", out.ExpenseCategories[1].Category)
		assert.Equal(t, 100_000.0, out.ExpenseCategories[1].Total)
	}
}

// TestCashSource_BagiHasilOwnerTerpisah memastikan "Bagi Hasil Owner" masuk
// bucket KasbonCategories, bukan ExpenseCategories.
func TestCashSource_BagiHasilOwnerTerpisah(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "expense", Category: "Bagi Hasil Owner", PeriodAmount: 1_500_000},
		{Method: "Cash", Type: "expense", Category: "Gaji & Upah", PeriodAmount: 900_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	if assert.Len(t, out.KasbonCategories, 1) {
		assert.Equal(t, "Bagi Hasil Owner", out.KasbonCategories[0].Category)
		assert.Equal(t, 1_500_000.0, out.KasbonCategories[0].Total)
	}

	// Expense hanya Gaji & Upah
	if assert.Len(t, out.ExpenseCategories, 1) {
		assert.Equal(t, "Gaji & Upah", out.ExpenseCategories[0].Category)
		assert.Equal(t, 900_000.0, out.ExpenseCategories[0].Total)
	}
}

// TestCashSource_KategoriKosongTetapLainnya memastikan entri dengan kategori
// kosong dan tanpa reference profit-sharing tetap masuk "Lainnya", bukan hilang.
func TestCashSource_KategoriKosongTetapLainnya(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "expense", Category: "", PeriodAmount: 200_000},
		{Method: "QRIS", Type: "expense", Category: "   ", PeriodAmount: 50_000},
	}

	out := SummarizeCashSources(rows, "2026-11-01", "2026-11-30")

	if assert.Len(t, out.ExpenseCategories, 1) {
		assert.Equal(t, "Lainnya", out.ExpenseCategories[0].Category)
		assert.Equal(t, 250_000.0, out.ExpenseCategories[0].Total)
	}
	assert.Empty(t, out.KasbonCategories)
}

// Fase 3: Entri internal ("Modal Awal Laci" & "Tukar Kas") tetap mengubah saldo
// per metode agar cocok dengan Buku Kas, tetapi tidak mencemari breakdown
// pemasukan lain maupun pengeluaran operasional.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestCashSource_InternalEntriesExcludedFromCategoryBuckets(t *testing.T) {
	rows := []entity.CashSourceRow{
		{Method: "Cash", Type: "income", Category: "Modal Awal Laci", PeriodAmount: 300_000},
		{Method: "Cash", Type: "expense", Category: "Tukar Kas", PeriodAmount: 100_000},
		{Method: "QRIS", Type: "income", Category: "Tukar Kas", PeriodAmount: 100_000},
		{Method: "Cash", Type: "income", Category: "Penjualan", IsSales: true, PeriodAmount: 50_000},
		{Method: "Cash", Type: "expense", Category: "Operasional", PeriodAmount: 20_000},
	}

	out := SummarizeCashSources(rows, "2027-01-01", "2027-01-31")

	assert.Equal(t, 230_000.0, out.ClosingCash)
	assert.Equal(t, 100_000.0, out.ClosingQRIS)
	assert.Equal(t, 330_000.0, out.ClosingTotal)
	assert.Equal(t, 50_000.0, out.SalesTotal)
	assert.Equal(t, 0.0, out.OtherIncomeTotal)
	assert.Empty(t, out.IncomeCategories)
	if assert.Len(t, out.ExpenseCategories, 1) {
		assert.Equal(t, "Operasional", out.ExpenseCategories[0].Category)
		assert.Equal(t, 20_000.0, out.ExpenseCategories[0].Total)
	}
}
