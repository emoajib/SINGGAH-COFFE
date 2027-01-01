package usecase

import (
	"math"
	"sort"
	"strings"
	"time"

	"singgah-pos-backend/internal/domain/entity"
)

// methodIndex memetakan metode pembayaran Buku Kas ke kolom laporan:
// 0=Cash, 1=QRIS/Bank (termasuk Transfer), 2=Lainnya.
// BUG-057: Transfer satu bucket dengan QRIS di semua lapisan.
func methodIndex(method string) int {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "cash":
		return 0
	case "qris", "transfer":
		return 1
	default:
		return 2
	}
}

func addSourceCategory(bucket map[string]*entity.CashSourceCategory, order *[]string, name string, idx int, amount float64) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Lainnya"
	}
	c, ok := bucket[name]
	if !ok {
		c = &entity.CashSourceCategory{Category: name}
		bucket[name] = c
		*order = append(*order, name)
	}
	switch idx {
	case 0:
		c.Cash += amount
	case 1:
		c.QRIS += amount
	default:
		c.Other += amount
	}
	c.Total += amount
}

func sortedCategories(bucket map[string]*entity.CashSourceCategory, order []string) []entity.CashSourceCategory {
	out := make([]entity.CashSourceCategory, 0, len(order))
	for _, name := range order {
		c := *bucket[name]
		c.Cash = math.Round(c.Cash)
		c.QRIS = math.Round(c.QRIS)
		c.Other = math.Round(c.Other)
		c.Total = math.Round(c.Total)
		out = append(out, c)
	}
	// Terbesar lebih dulu agar pengeluaran dominan langsung terlihat.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Total == out[j].Total {
			return out[i].Category < out[j].Category
		}
		return out[i].Total > out[j].Total
	})
	return out
}

// SummarizeCashSources adalah fungsi murni (tanpa DB) agar mudah diuji.
// Input: agregat per (method, type, category, sales/other) dari satu query.
//
// Prinsip:
//   - Saldo awal = akumulasi entri sebelum `start` (income − expense) per metode.
//   - Saldo akhir = saldo awal + pemasukan − pengeluaran periode per metode.
//   - Nilai persediaan TIDAK dihitung di sini (diisi pemanggil) karena itu aset.
func SummarizeCashSources(rows []entity.CashSourceRow, start, end string) *entity.CashSourceBreakdown {
	opening := [3]float64{}
	sales := [3]float64{}
	otherIncome := [3]float64{}
	income := [3]float64{}
	expense := [3]float64{}

	expenseBucket := map[string]*entity.CashSourceCategory{}
	incomeBucket := map[string]*entity.CashSourceCategory{}
	var expenseOrder, incomeOrder, kasbonOrder []string
	kasbonBucket := map[string]*entity.CashSourceCategory{}

	for _, row := range rows {
		idx := methodIndex(row.Method)
		catLower := strings.ToLower(strings.TrimSpace(row.Category))
		isInternal := catLower == "modal awal laci" || catLower == "tukar kas"
		if strings.EqualFold(row.Type, "expense") {
			opening[idx] -= row.OpeningAmount
			expense[idx] += row.PeriodAmount
			// Entri internal (Tukar Kas) tetap memengaruhi saldo per metode,
			// tetapi tidak mencemari breakdown pengeluaran operasional.
			if isInternal {
				continue
			}
			// Filter: Kelompokkan kasbon/bagi hasil ke bucket terpisah,
			// bukan sampai "Lainnya" di chart "per Bahan"
			if strings.HasPrefix(catLower, "kasbon") || strings.HasPrefix(catLower, "bagi hasil") {
				addSourceCategory(kasbonBucket, &kasbonOrder, row.Category, idx, row.PeriodAmount)
			} else {
				addSourceCategory(expenseBucket, &expenseOrder, row.Category, idx, row.PeriodAmount)
			}
			continue
		}
		opening[idx] += row.OpeningAmount
		income[idx] += row.PeriodAmount
		if row.IsSales {
			sales[idx] += row.PeriodAmount
		} else if row.PeriodAmount != 0 && !isInternal {
			otherIncome[idx] += row.PeriodAmount
			addSourceCategory(incomeBucket, &incomeOrder, row.Category, idx, row.PeriodAmount)
		}
	}

	out := &entity.CashSourceBreakdown{
		StartDate:         start,
		EndDate:           end,
		OpeningCash:       math.Round(opening[0]),
		OpeningQRIS:       math.Round(opening[1]),
		OpeningOther:      math.Round(opening[2]),
		SalesCash:         math.Round(sales[0]),
		SalesQRIS:         math.Round(sales[1]),
		SalesOther:        math.Round(sales[2]),
		OtherIncomeCash:   math.Round(otherIncome[0]),
		OtherIncomeQRIS:   math.Round(otherIncome[1]),
		OtherIncomeOther:  math.Round(otherIncome[2]),
		IncomeCash:        math.Round(income[0]),
		IncomeQRIS:        math.Round(income[1]),
		IncomeOther:       math.Round(income[2]),
		ExpenseCash:       math.Round(expense[0]),
		ExpenseQRIS:       math.Round(expense[1]),
		ExpenseOther:      math.Round(expense[2]),
		ClosingCash:       math.Round(opening[0] + income[0] - expense[0]),
		ClosingQRIS:       math.Round(opening[1] + income[1] - expense[1]),
		ClosingOther:      math.Round(opening[2] + income[2] - expense[2]),
		// BUG-057: total = jumlah komponen yang sudah dibulatkan per metode,
		// agar frontend tidak perlu (dan tidak boleh) menjumlah sendiri.
		OpeningTotal:     math.Round(opening[0]) + math.Round(opening[1]) + math.Round(opening[2]),
		SalesTotal:       math.Round(sales[0]) + math.Round(sales[1]) + math.Round(sales[2]),
		OtherIncomeTotal: math.Round(otherIncome[0]) + math.Round(otherIncome[1]) + math.Round(otherIncome[2]),
		IncomeTotal:      math.Round(income[0]) + math.Round(income[1]) + math.Round(income[2]),
		ExpenseTotal:     math.Round(expense[0]) + math.Round(expense[1]) + math.Round(expense[2]),
		ClosingTotal:     math.Round(opening[0]+income[0]-expense[0]) + math.Round(opening[1]+income[1]-expense[1]) + math.Round(opening[2]+income[2]-expense[2]),
		ExpenseCategories: sortedCategories(expenseBucket, expenseOrder),
		IncomeCategories:  sortedCategories(incomeBucket, incomeOrder),
		KasbonCategories:  sortedCategories(kasbonBucket, kasbonOrder),
	}
	return out
}

// GetCashSourceBreakdown menyusun laporan "Sumber Dana Cash & QRIS":
// dari mana uang Cash/QRIS berasal (penjualan vs pemasukan lain), ke mana
// perginya (pengeluaran per kategori), serta margin dan nilai aset persediaan.
//
// Shared hosting: total query tetap (agregasi Buku Kas + P&L + valuasi), tidak
// ada loop per transaksi.
func (uc *ReportUsecase) GetCashSourceBreakdown(start, end string, outletID uint) (*entity.CashSourceBreakdown, error) {
	rows, err := uc.cashBookRepo.SumBySource(start, end, outletID)
	if err != nil {
		return nil, err
	}

	out := SummarizeCashSources(rows, start, end)
	out.AsOf = time.Now().Format(time.RFC3339)

	// Margin: reuse laporan laba-rugi agar HPP & kategori beban konsisten
	// dengan halaman Laporan Keuangan (tidak ada rumus ganda).
	pl, err := uc.GetProfitLossReport(start, end, outletID)
	if err != nil {
		return nil, err
	}
	out.Revenue = math.Round(pl.Revenue)
	out.Cogs = math.Round(pl.Cogs)
	out.GrossProfit = math.Round(pl.GrossProfit)
	out.TotalExpenses = math.Round(pl.TotalExpenses)
	out.NetProfit = math.Round(pl.NetProfit)

	// Aset persediaan (referensi): stok × harga terakhir input.
	items, err := uc.ingredientRepo.FindValuation(outletID, false)
	if err != nil {
		return nil, err
	}
	valuation := SummarizeValuation(items, time.Now())
	out.InventoryWarehouse = math.Round(valuation.WarehouseValue)
	out.InventoryKedai = math.Round(valuation.KedaiValue)
	out.InventoryTotal = math.Round(valuation.TotalValue)
	out.InventoryAsOf = valuation.AsOf
	out.PriceBasis = valuation.PriceBasis

	return out, nil
}
