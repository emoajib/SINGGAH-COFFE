package entity

// CashSourceRow adalah agregat Buku Kas per (method, type, category, sales/other)
// untuk rentang periode + saldo awal (sebelum start). Dihitung dalam SATU query
// agar tidak N+1 di shared hosting.
type CashSourceRow struct {
	Method        string
	Type          string
	Category      string
	IsSales       bool
	PeriodAmount  float64
	OpeningAmount float64
}

// CashSourceCategory adalah rincian per kategori untuk satu sisi (pemasukan
// atau pengeluaran), dipecah per metode pembayaran.
type CashSourceCategory struct {
	Category string  `json:"category"`
	Cash     float64 `json:"cash"`
	QRIS     float64 `json:"qris"`
	Other    float64 `json:"other"`
	Total    float64 `json:"total"`
}

// CashSourceBreakdown menjawab "uang Cash/QRIS berasal dari mana":
// saldo awal, pemasukan (penjualan vs lainnya), pengeluaran per kategori,
// saldo akhir, margin (laba kotor & bersih), dan nilai aset persediaan.
//
// Catatan akuntansi: InventoryTotal adalah ASET (uang tertanam di bahan),
// BUKAN saldo kas. Jangan pernah dijumlahkan ke ClosingCash/ClosingQRIS.
type CashSourceBreakdown struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	AsOf      string `json:"as_of"`

	OpeningCash  float64 `json:"opening_cash"`
	OpeningQRIS  float64 `json:"opening_qris"`
	OpeningOther float64 `json:"opening_other"`

	SalesCash        float64 `json:"sales_cash"`
	SalesQRIS        float64 `json:"sales_qris"`
	SalesOther       float64 `json:"sales_other"`
	OtherIncomeCash  float64 `json:"other_income_cash"`
	OtherIncomeQRIS  float64 `json:"other_income_qris"`
	OtherIncomeOther float64 `json:"other_income_other"`
	IncomeCash       float64 `json:"income_cash"`
	IncomeQRIS       float64 `json:"income_qris"`
	IncomeOther      float64 `json:"income_other"`

	ExpenseCash       float64               `json:"expense_cash"`
	ExpenseQRIS       float64               `json:"expense_qris"`
	ExpenseOther      float64               `json:"expense_other"`
	ExpenseCategories []CashSourceCategory  `json:"expense_categories"`
	IncomeCategories  []CashSourceCategory  `json:"income_categories"`
	KasbonCategories  []CashSourceCategory  `json:"kasbon_categories"`

	ClosingCash  float64 `json:"closing_cash"`
	ClosingQRIS  float64 `json:"closing_qris"`
	ClosingOther float64 `json:"closing_other"`

	// Total otoritatif dari backend (BUG-057) — frontend WAJIB memakai field
	// ini dan tidak menjumlahkan komponen per-metode sendiri, agar angka
	// kartu, tabel, dan ekspor selalu identik dengan backend.
	OpeningTotal     float64 `json:"opening_total"`
	SalesTotal       float64 `json:"sales_total"`
	OtherIncomeTotal float64 `json:"other_income_total"`
	IncomeTotal      float64 `json:"income_total"`
	ExpenseTotal     float64 `json:"expense_total"`
	ClosingTotal     float64 `json:"closing_total"`

	Revenue          float64 `json:"revenue"`
	Cogs             float64 `json:"cogs"`
	GrossProfit      float64 `json:"gross_profit"`
	TotalExpenses    float64 `json:"total_expenses"`
	NetProfit        float64 `json:"net_profit"`
	FinancialsHidden bool    `json:"financials_hidden"`

	InventoryWarehouse float64 `json:"inventory_warehouse"`
	InventoryKedai     float64 `json:"inventory_kedai"`
	InventoryTotal     float64 `json:"inventory_total"`
	InventoryAsOf      string  `json:"inventory_as_of"`
	PriceBasis         string  `json:"price_basis"`
}
