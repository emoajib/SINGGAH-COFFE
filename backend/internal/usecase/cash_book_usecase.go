package usecase

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type CashBookUsecase struct {
	db           *gorm.DB
	cashBookRepo repository.CashBookRepository
}

func NewCashBookUsecase(db *gorm.DB) *CashBookUsecase {
	return &CashBookUsecase{
		db:           db,
		cashBookRepo: postgres.NewCashBookRepository(db),
	}
}

// mapCashBookMethod memetakan metode pembayaran order ke metode Buku Kas.
// BUG-057: Transfer masuk bucket QRIS/Bank (satu definisi di semua lapisan:
// Buku Kas, Sumber Dana, dan kartu frontend QRIS+Transfer).
func mapCashBookMethod(paymentMethod string) string {
	switch strings.ToLower(strings.TrimSpace(paymentMethod)) {
	case "cash":
		return "Cash"
	case "qris", "transfer":
		return "QRIS"
	default:
		return "Lainnya"
	}
}

// normalizeCashBookMethod menormalkan & memvalidasi metode entri manual.
// Mengembalikan error untuk metode di luar daftar kanonis.
func normalizeCashBookMethod(method string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "cash":
		return "Cash", nil
	case "qris", "transfer":
		return "QRIS", nil
	case "lainnya":
		return "Lainnya", nil
	default:
		return "", fmt.Errorf("metode tidak valid: %s", method)
	}
}

// normalizeCashBookCategory menormalkan kategori entri Buku Kas.
// Kategori khusus "Kasbon" & "Bagi Hasil Owner" dipertahankan apa adanya
// (bucket Sumber Dana memisahkannya); sisanya memakai NormalizeCategory.
func normalizeCashBookCategory(cat string) string {
	lower := strings.ToLower(strings.TrimSpace(cat))
	switch {
	case lower == "kasbon" || strings.HasPrefix(lower, "kasbon"):
		return "Kasbon"
	case strings.HasPrefix(lower, "bagi hasil owner"):
		return "Bagi Hasil Owner"
	case strings.HasPrefix(lower, "bagi hasil"):
		return "Gaji & Upah"
	default:
		return NormalizeCategory(cat)
	}
}

// validateCashBookEntry memvalidasi & menormalkan entri Buku Kas sebelum tulis.
// Dipakai Create/Update agar data tidak valid tidak pernah mencapai DB
// (selain validasi binding di handler).
func validateCashBookEntry(c *entity.CashBook) error {
	if c.Amount <= 0 {
		return fmt.Errorf("nominal harus lebih dari 0")
	}
	t := strings.ToLower(strings.TrimSpace(c.Type))
	if t != "income" && t != "expense" {
		return fmt.Errorf("tipe tidak valid: %s (harus income/expense)", c.Type)
	}
	c.Type = t
	method, err := normalizeCashBookMethod(c.Method)
	if err != nil {
		return err
	}
	c.Method = method
	switch strings.TrimSpace(c.SubType) {
	case "", "investor_capital", "investor_loan", "loan_payment":
	default:
		return fmt.Errorf("sub_type tidak valid: %s", c.SubType)
	}
	c.Category = normalizeCashBookCategory(c.Category)
	return nil
}

func (uc *CashBookUsecase) GetAllFiltered(start, end, method, tipe, category string, outletID ...uint) ([]entity.CashBookResponse, error) {
	items, err := uc.cashBookRepo.FindAllRange(start, end, method, tipe, category, outletID...)
	if err != nil {
		return nil, err
	}
	resp := make([]entity.CashBookResponse, len(items))
	for i, c := range items {
		resp[i] = c.ToResponse()
	}
	return resp, nil
}

func (uc *CashBookUsecase) GetByID(id uint, outletID ...uint) (*entity.CashBookResponse, error) {
	c, err := uc.cashBookRepo.FindByID(id)
	if err != nil {
		return nil, err
	}
	// B4: cegah baca lintas outlet.
	if err := assertOutletAccess("cash book", c.OutletID, outletID); err != nil {
		return nil, err
	}
	resp := c.ToResponse()
	return &resp, nil
}

func (uc *CashBookUsecase) Create(c *entity.CashBook, outletID ...uint) (*entity.CashBookResponse, error) {
	// BUG-057: validasi & normalisasi di usecase (defense-in-depth selain binding).
	if err := validateCashBookEntry(c); err != nil {
		return nil, err
	}
	if c.Date.IsZero() {
		c.Date = time.Now()
	}
	if len(outletID) > 0 {
		c.OutletID = outletID[0]
	}
	// Reference kosong dilarang (index unik): entri manual dapat ref server-generated.
	if strings.TrimSpace(c.Reference) == "" {
		c.Reference = fmt.Sprintf("manual:%d-%d", time.Now().UnixNano(), c.CreatedBy)
	}
	// D1: Buku Kas + outbox PSAK harus atomik. Sebelumnya outbox ditulis di
	// luar transaksi dengan error diabaikan → bisa hilang tanpa jejak.
	if err := uc.db.Transaction(func(tx *gorm.DB) error {
		cashBookRepo := postgres.NewCashBookRepository(tx)
		if err := cashBookRepo.Create(c); err != nil {
			return err
		}

		// Vetted by AI - Manual Review Required by Senior Engineer/Manager
		// Publish PSAK event outbox if transaction involves investor
		var eventType string
		switch c.SubType {
		case "investor_capital":
			eventType = "investor.capital_in"
		case "investor_loan":
			eventType = "investor.loan_in"
		case "loan_payment":
			eventType = "investor.loan_payment"
		}
		if eventType == "" {
			return nil
		}

		outboxRepo := postgres.NewOutboxRepository(tx)
		return outboxRepo.Create(&entity.EventOutbox{
			EventType:     eventType,
			ReferenceType: "cash_book",
			ReferenceID:   c.ID,
			Payload: mustMarshal(map[string]interface{}{
				"id":            c.ID,
				"investor_name": c.InvestorName,
				"amount":        c.Amount,
				"method":        c.Method,
				"outlet_id":     c.OutletID,
				"notes":         c.Description,
			}),
			Status: "pending",
		})
	}); err != nil {
		return nil, err
	}

	resp := c.ToResponse()
	return &resp, nil
}

// checkSystemCashBookMutation menjaga aturan "Satu Pintu Ubah/Hapus" (BUG-062):
// entri otomatis dari dokumen sumber (order, expense, bagi hasil, kasbon)
// tidak boleh diubah/dihapus sepihak di Buku Kas agar Buku Kas, modul asal,
// dan jurnal PSAK tidak pernah timpang.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func checkSystemCashBookMutation(ref, action string) error {
	r := strings.TrimSpace(ref)
	switch {
	case strings.HasPrefix(r, "expense:"):
		return fmt.Errorf("entri berasal dari Pengeluaran (%s): %s lewat menu Pengeluaran agar Buku Kas dan jurnal tetap sinkron", r, action)
	case strings.HasPrefix(r, "order:"):
		return fmt.Errorf("entri berasal dari Order (%s): %s lewat menu Order (Void/Batal) agar Buku Kas dan jurnal tetap sinkron", r, action)
	case strings.HasPrefix(r, "profit-sharing:") || strings.HasPrefix(r, "profit-sharing-owner:"):
		return fmt.Errorf("entri berasal dari Bagi Hasil (%s): %s lewat menu Bagi Hasil agar laporan dan jurnal tetap sinkron", r, action)
	case strings.HasPrefix(r, "cashbon:"):
		return fmt.Errorf("entri berasal dari Kasbon (%s): %s lewat menu Kasbon agar saldo dan jurnal tetap sinkron", r, action)
	default:
		return nil
	}
}

func (uc *CashBookUsecase) Update(id uint, c *entity.CashBook, outletID ...uint) (*entity.CashBookResponse, error) {
	// BUG-057: validasi & normalisasi sebelum menimpa entri lama.
	if err := validateCashBookEntry(c); err != nil {
		return nil, err
	}
	existing, err := uc.cashBookRepo.FindByID(id)
	if err != nil {
		return nil, err
	}
	// B4: cegah update lintas outlet.
	if err := assertOutletAccess("cash book", existing.OutletID, outletID); err != nil {
		return nil, err
	}
	// BUG-062: entri sistem hanya boleh diubah dari dokumen sumbernya.
	if err := checkSystemCashBookMutation(existing.Reference, "ubah"); err != nil {
		return nil, err
	}
	existing.Date = c.Date
	existing.Method = c.Method
	existing.Type = c.Type
	existing.SubType = c.SubType
	existing.InvestorName = c.InvestorName
	existing.Amount = c.Amount
	existing.Description = c.Description
	existing.Reference = c.Reference
	if err := uc.cashBookRepo.Update(existing); err != nil {
		return nil, err
	}
	resp := existing.ToResponse()
	return &resp, nil
}

func (uc *CashBookUsecase) Delete(id uint, outletID ...uint) error {
	existing, err := uc.cashBookRepo.FindByID(id)
	if err != nil {
		return err
	}
	// B4: cegah hapus lintas outlet.
	if err := assertOutletAccess("cash book", existing.OutletID, outletID); err != nil {
		return err
	}
	// BUG-062: entri sistem hanya boleh dihapus dari dokumen sumbernya.
	if err := checkSystemCashBookMutation(existing.Reference, "hapus"); err != nil {
		return err
	}
	return uc.cashBookRepo.Delete(id)
}

func (uc *CashBookUsecase) GetTotalsSince(since string, outletID ...uint) (income float64, expense float64, err error) {
	return uc.cashBookRepo.GetTotalsSince(since, outletID...)
}

func (uc *CashBookUsecase) orderRef(orderID uint) string {
	return fmt.Sprintf("order:%d", orderID)
}

func (uc *CashBookUsecase) expenseRef(expenseID uint) string {
	return fmt.Sprintf("expense:%d", expenseID)
}

func (uc *CashBookUsecase) EnsureOrderIncome(o *entity.Order, outletID ...uint) error {
	if o == nil || o.ID == 0 || o.PaymentStatus != "Paid" || o.Status == "Void" {
		return nil
	}
	ref := uc.orderRef(o.ID)
	desc := "Penjualan " + o.OrderNumber
	if o.CashierName != "" {
		desc += " (kasir " + o.CashierName + ")"
	}
	date := o.OrderTime
	if date.IsZero() {
		date = time.Now()
	}
	// D2: insert-if-absent (bukan read-before-create) agar dua pelunasan
	// bersamaan tidak menghasilkan entri Buku Kas ganda.
	_, err := uc.cashBookRepo.CreateIfAbsent(&entity.CashBook{
		OutletID:    o.OutletID,
		Date:        date,
		Method:      mapCashBookMethod(o.PaymentMethod),
		Type:        "income",
		Amount:      o.TotalAmount,
		Description: desc,
		Reference:   ref,
	})
	return err
}

func (uc *CashBookUsecase) RemoveOrderIncome(orderID uint, outletID ...uint) error {
	_, err := uc.cashBookRepo.DeleteByReference(uc.orderRef(orderID), outletID...)
	return err
}

func (uc *CashBookUsecase) registerCloseRef(registerID uint) string {
	return fmt.Sprintf("cash-register-close:%d", registerID)
}

// EnsureRegisterClose records the cashier shift variance (selisih) into Buku Kas.
// Surplus (variance > 0) is an income; shortage (variance < 0) is an expense.
// No entry is written when variance is exactly zero. Idempotent via reference.
func (uc *CashBookUsecase) EnsureRegisterClose(cr *entity.CashRegister, outletID uint) error {
	if cr == nil || cr.ID == 0 || cr.Variance == 0 {
		return nil
	}
	ref := uc.registerCloseRef(cr.ID)
	tipe := "income"
	label := "surplus"
	if cr.Variance < 0 {
		tipe = "expense"
		label = "kekurangan"
	}
	desc := fmt.Sprintf("Selisih tutup kas %s (%s) Rp %.0f", cr.CashierName, label, math.Abs(cr.Variance))
	// D2: insert-if-absent agar tutup kas berulang/paralel tidak menggandakan selisih.
	_, err := uc.cashBookRepo.CreateIfAbsent(&entity.CashBook{
		OutletID:    outletID,
		Date:        time.Now(),
		Method:      "Lainnya",
		Type:        tipe,
		Amount:      math.Abs(cr.Variance),
		Description: desc,
		Reference:   ref,
	})
	return err
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CashBookSyncResult struct {
	OrdersSynced    int64 `json:"orders_synced"`
	ExpensesSynced  int64 `json:"expenses_synced"`
	RegistersSynced int64 `json:"registers_synced"`
}

func (uc *CashBookUsecase) SyncFromTransactions(outletID uint) (*CashBookSyncResult, error) {
	result := &CashBookSyncResult{}

	var queryOrders string
	var argsOrders []interface{}
	if outletID > 0 {
		queryOrders = "SELECT id, order_number, total_amount, payment_method, payment_status, status, cashier_name, outlet_id, order_time " +
			"FROM orders WHERE status = 'Completed' AND payment_status = 'Paid' AND deleted_at IS NULL AND (outlet_id = ? OR outlet_id = 0 OR outlet_id IS NULL) " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('order:', orders.id) AND cb.deleted_at IS NULL)"
		argsOrders = []interface{}{outletID}
	} else {
		queryOrders = "SELECT id, order_number, total_amount, payment_method, payment_status, status, cashier_name, outlet_id, order_time " +
			"FROM orders WHERE status = 'Completed' AND payment_status = 'Paid' AND deleted_at IS NULL " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('order:', orders.id) AND cb.deleted_at IS NULL)"
	}

	var orders []entity.Order
	err := uc.db.Raw(queryOrders, argsOrders...).Scan(&orders).Error
	if err != nil {
		return nil, err
	}
	for i := range orders {
		if orders[i].OutletID == 0 && outletID > 0 {
			orders[i].OutletID = outletID
		}
		if err := uc.EnsureOrderIncome(&orders[i]); err != nil {
			return nil, err
		}
		result.OrdersSynced++
	}

	type expenseRow struct {
		ID            uint
		Title         string
		Amount        float64
		PaymentMethod string
		Date          time.Time
		OutletID      uint
	}
	var queryExpenses string
	var argsExpenses []interface{}
	if outletID > 0 {
		queryExpenses = "SELECT id, title, amount, date, outlet_id, COALESCE(payment_method, 'Cash') as payment_method FROM expenses WHERE deleted_at IS NULL AND (outlet_id = ? OR outlet_id = 0 OR outlet_id IS NULL) " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('expense:', expenses.id) AND cb.deleted_at IS NULL)"
		argsExpenses = []interface{}{outletID}
	} else {
		queryExpenses = "SELECT id, title, amount, date, outlet_id, COALESCE(payment_method, 'Cash') as payment_method FROM expenses WHERE deleted_at IS NULL " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('expense:', expenses.id) AND cb.deleted_at IS NULL)"
	}

	var expenses []expenseRow
	err = uc.db.Raw(queryExpenses, argsExpenses...).Scan(&expenses).Error
	if err != nil {
		return nil, err
	}
	for _, e := range expenses {
		if e.Amount <= 0 {
			continue
		}
		method := e.PaymentMethod
		if method == "" {
			method = "Cash"
		}
		oid := e.OutletID
		if oid == 0 && outletID > 0 {
			oid = outletID
		}
		// D2: insert-if-absent agar sync paralel tidak gagal duplicate-key
		// dan tidak membuat entri ganda.
		created, err := uc.cashBookRepo.CreateIfAbsent(&entity.CashBook{
			OutletID:    oid,
			Date:        e.Date,
			Method:      method,
			Type:        "expense",
			Amount:      e.Amount,
			Description: "Pengeluaran: " + e.Title,
			Reference:   uc.expenseRef(e.ID),
		})
		if err != nil {
			return nil, err
		}
		if created {
			result.ExpensesSynced++
		}
	}

	// Sinkronkan modal kas awal dari cash registers yang belum tercatat di Buku Kas
	type registerRow struct {
		ID            uint
		CashierName   string
		OpeningAmount float64
		OpenedAt      time.Time
		OutletID      uint
	}
	var registers []registerRow
	var queryRegs string
	var argsRegs []interface{}
	if outletID > 0 {
		queryRegs = "SELECT id, cashier_name, opening_amount, opened_at, outlet_id FROM cash_registers WHERE deleted_at IS NULL AND opening_amount > 0 AND (outlet_id = ? OR outlet_id = 0 OR outlet_id IS NULL) " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('cash_register_open:', cash_registers.id) AND cb.deleted_at IS NULL)"
		argsRegs = []interface{}{outletID}
	} else {
		queryRegs = "SELECT id, cashier_name, opening_amount, opened_at, outlet_id FROM cash_registers WHERE deleted_at IS NULL AND opening_amount > 0 " +
			"AND NOT EXISTS (SELECT 1 FROM cash_books cb WHERE cb.reference = CONCAT('cash_register_open:', cash_registers.id) AND cb.deleted_at IS NULL)"
	}
	if err := uc.db.Raw(queryRegs, argsRegs...).Scan(&registers).Error; err == nil {
		for _, r := range registers {
			oid := r.OutletID
			if oid == 0 && outletID > 0 {
				oid = outletID
			}
			cashier := r.CashierName
			if cashier == "" {
				cashier = "Kasir"
			}
			// D1: jangan telan error — hanya hitung yang benar-benar tersimpan.
			// D2: insert-if-absent agar sync paralel tidak gagal duplicate-key.
			created, err := uc.cashBookRepo.CreateIfAbsent(&entity.CashBook{
				OutletID:    oid,
				Date:        r.OpenedAt,
				Method:      "Cash",
				Type:        "income",
				Category:    "Modal Awal Laci",
				Amount:      r.OpeningAmount,
				Description: fmt.Sprintf("Modal Awal Kasir (%s)", cashier),
				Reference:   fmt.Sprintf("cash_register_open:%d", r.ID),
			})
			if err != nil {
				log.Printf("[WARN] SyncFromTransactions: gagal membuat modal awal kasir %d: %v", r.ID, err)
				continue
			}
			if created {
				result.RegistersSynced++
			}
		}
	}

	return result, nil
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type ExchangeCashRequest struct {
	FromMethod  string    `json:"from_method"` // "Cash", "QRIS", "Lainnya"
	ToMethod    string    `json:"to_method"`   // "QRIS", "Cash", "Lainnya"
	Amount      float64   `json:"amount"`
	Date        time.Time `json:"date"`
	Description string    `json:"description"`
}

type ExchangeCashResult struct {
	DebitEntry  entity.CashBookResponse `json:"debit_entry"`
	CreditEntry entity.CashBookResponse `json:"credit_entry"`
	Message     string                  `json:"message"`
}

// ExchangeCash mencatat pertukaran dana antar metode kas (Cash ↔ QRIS).
// Membuat 2 entri Buku Kas dalam 1 transaksi atomik:
// - Debit (expense) dari FromMethod
// - Kredit (income) ke ToMethod
// Total saldo keseluruhan tidak berubah (net-zero), hanya distribusi Cash vs QRIS.
// Tidak berdampak ke P&L karena bukan pendapatan/pengeluaran operasional.
func (uc *CashBookUsecase) ExchangeCash(req ExchangeCashRequest, outletID uint, createdBy uint) (*ExchangeCashResult, error) {
	// BUG-057: normalisasi metode (Transfer → QRIS) sebelum cek kesamaan,
	// supaya Transfer↔QRIS tidak tercatat sebagai tukar kas semu.
	fromMethod, err := normalizeCashBookMethod(req.FromMethod)
	if err != nil {
		return nil, fmt.Errorf("metode tidak valid: %s → %s", req.FromMethod, req.ToMethod)
	}
	toMethod, err := normalizeCashBookMethod(req.ToMethod)
	if err != nil {
		return nil, fmt.Errorf("metode tidak valid: %s → %s", req.FromMethod, req.ToMethod)
	}
	if fromMethod == toMethod {
		return nil, fmt.Errorf("metode asal dan tujuan tidak boleh sama")
	}
	req.FromMethod = fromMethod
	req.ToMethod = toMethod
	if req.Amount <= 0 {
		return nil, fmt.Errorf("jumlah harus lebih dari 0")
	}
	if req.Date.IsZero() {
		req.Date = time.Now()
	}

	ref := fmt.Sprintf("exchange:%d:%d", time.Now().UnixNano(), createdBy)
	desc := req.Description
	if desc == "" {
		desc = fmt.Sprintf("Tukar Kas %s → %s", req.FromMethod, req.ToMethod)
	}
	fullDesc := fmt.Sprintf("[TUKAR KAS] %s → %s: %s", req.FromMethod, req.ToMethod, desc)

	var debitEntry, creditEntry entity.CashBook
	err = uc.db.Transaction(func(tx *gorm.DB) error {
		repo := postgres.NewCashBookRepository(tx)

		debitEntry = entity.CashBook{
			OutletID:    outletID,
			Date:        req.Date,
			Method:      req.FromMethod,
			Type:        "expense",
			Category:    "Tukar Kas",
			Amount:      req.Amount,
			Description: fullDesc,
			Reference:   ref + ":out",
			CreatedBy:   createdBy,
		}
		if err := repo.Create(&debitEntry); err != nil {
			return err
		}

		creditEntry = entity.CashBook{
			OutletID:    outletID,
			Date:        req.Date,
			Method:      req.ToMethod,
			Type:        "income",
			Category:    "Tukar Kas",
			Amount:      req.Amount,
			Description: fullDesc,
			Reference:   ref + ":in",
			CreatedBy:   createdBy,
		}
		if err := repo.Create(&creditEntry); err != nil {
			return err
		}

		// Fase 3: emit jurnal PSAK untuk mutasi antar akun kas (DR tujuan / CR asal)
		// secara atomik melalui outbox.
		outboxRepo := postgres.NewOutboxRepository(tx)
		return outboxRepo.Create(&entity.EventOutbox{
			EventType:     "cash_book.exchanged",
			ReferenceType: "cash_exchange",
			ReferenceID:   debitEntry.ID,
			Payload: mustMarshal(map[string]interface{}{
				"debit_cash_book_id":  debitEntry.ID,
				"credit_cash_book_id": creditEntry.ID,
				"from_method":         req.FromMethod,
				"to_method":           req.ToMethod,
				"amount":              req.Amount,
				"outlet_id":           outletID,
				"date":                req.Date.Format("2006-01-02"),
				"description":         fullDesc,
			}),
			Status: "pending",
		})
	})
	if err != nil {
		return nil, err
	}
	return &ExchangeCashResult{
		DebitEntry:  debitEntry.ToResponse(),
		CreditEntry: creditEntry.ToResponse(),
		Message:     fmt.Sprintf("Tukar kas Rp %.0f dari %s ke %s berhasil", req.Amount, req.FromMethod, req.ToMethod),
	}, nil
}
