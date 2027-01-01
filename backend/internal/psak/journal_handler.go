package psak

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

// JournalEventHandler implements EventHandler to process journal events.
type JournalEventHandler struct {
	db          *gorm.DB
	accountRepo repository.AccountRepository
	journalRepo repository.JournalRepository
}

// OrderEventPayload is the JSON structure for order.completed / order.voided events.
type OrderEventPayload struct {
	ID            uint              `json:"id"`
	OrderNumber   string            `json:"order_number"`
	TotalAmount   float64           `json:"total_amount"`
	TaxAmount     float64           `json:"tax_amount"`
	ServiceAmount float64           `json:"service_amount"`
	Items         []OrderEventItem  `json:"items"`
	OutletID      uint              `json:"outlet_id"`
	CashierName   string            `json:"cashier_name"`
	PaymentMethod string            `json:"payment_method"`
	OrderTime     string            `json:"order_time"`
}

// OrderEventItem carries per-line COGS for HPP journal posting.
type OrderEventItem struct {
	ProductID uint    `json:"product_id"`
	Name      string  `json:"name"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
	Cost      float64 `json:"cost"`
}

// ExpenseEventPayload is the JSON structure for expense.* events.
type ExpenseEventPayload struct {
	ID            uint    `json:"id"`
	Title         string  `json:"title"`
	Amount        float64 `json:"amount"`
	Category      string  `json:"category"`
	PaymentMethod string  `json:"payment_method"`
	OutletID      uint    `json:"outlet_id"`
	Date          string  `json:"date"`
}

// CashbonEventPayload is the JSON structure for cashbon.* events (BUG-013).
// Kasbon adalah piutang karyawan: kas keluar saat diberikan, dan lunas saat
// dipotong dari bagi hasil.
type CashbonEventPayload struct {
	ID          uint   `json:"id"`
	BaristaName string `json:"barista_name"`
	// RecipientType: "barista" (default, piutang karyawan 1106) atau "owner"
	// (prive langsung 3103). Kosong = barista untuk kompatibilitas data lama.
	RecipientType string  `json:"recipient_type"`
	Amount        float64 `json:"amount"`
	PaymentMethod string  `json:"payment_method"`
	OutletID      uint    `json:"outlet_id"`
	Date          string  `json:"date"`
}

// CashbonSettlementPayload adalah bagian kasbon yang dipotong dari bagi hasil.
// Reference-nya adalah ID baris Expense pembayaran (unik per siklus bayar),
// sehingga event tetap idempoten walau periode dibayar ulang.
type CashbonSettlementPayload struct {
	ExpenseID   uint    `json:"expense_id"`
	CashbonID   uint    `json:"cashbon_id"`
	BaristaName string  `json:"barista_name"`
	Amount      float64 `json:"amount"`
	OutletID    uint    `json:"outlet_id"`
	Date        string  `json:"date"`
}

// OwnerPayoutPayload adalah pembayaran bagian owner pada bagi hasil.
type OwnerPayoutPayload struct {
	CashBookID  uint    `json:"cash_book_id"`
	PeriodID    uint    `json:"period_id"`
	Amount      float64 `json:"amount"`
	OutletID    uint    `json:"outlet_id"`
	Date        string  `json:"date"`
}

// CashExchangePayload adalah JSON structure untuk event cash_book.exchanged (Fase 3).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CashExchangePayload struct {
	DebitCashBookID  uint    `json:"debit_cash_book_id"`
	CreditCashBookID uint    `json:"credit_cash_book_id"`
	FromMethod       string  `json:"from_method"`
	ToMethod         string  `json:"to_method"`
	Amount           float64 `json:"amount"`
	OutletID         uint    `json:"outlet_id"`
	Date             string  `json:"date"`
	Description      string  `json:"description"`
}

// expenseCategoryToAccount maps expense categories to PSAK account codes.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
var expenseCategoryToAccount = map[string]string{
	"Operational":            "5201",
	"Operasional":            "5201",
	"Bahan Baku (HPP)":       "1103", // Standar PSAK Perpetual: Pembelian bahan baku masuk ke Persediaan (Aset)
	"Bahan Baku":             "1103",
	"Marketing":              "5201", // Beban Operasional
	"Pemasaran / Marketing":  "5201",
	"Maintenance":            "5206", // Beban Pemeliharaan Peralatan
	"Pemeliharaan & Servis":  "5206",
	"Pemeliharaan Peralatan": "5206",
	"Salary":                 "5202", // Beban Gaji
	"Gaji & Upah":            "5202",
	"Sewa":                   "5203", // Beban Sewa
	"Beban Sewa":             "5203",
	"Rent":                   "5203",
	"Utilities":              "5204", // Beban Listrik & Air
	"Listrik & Air":          "5204",
	"Peralatan":              "5206", // Beban Pemeliharaan Peralatan (CapEx kecil yang diexpensed)
	"Equipment":              "5206",
	"Lainnya":                "5302", // Beban Lain-lain
	"Other":                  "5302",
}

// NewJournalEventHandler creates a handler with repos wired from db.
func NewJournalEventHandler(db *gorm.DB) *JournalEventHandler {
	return &JournalEventHandler{
		db:          db,
		accountRepo: postgres.NewAccountRepository(db),
		journalRepo: postgres.NewJournalRepository(db),
	}
}

// ProcessEvent dispatches to specific handlers based on event type.
func (h *JournalEventHandler) ProcessEvent(event *entity.EventOutbox) error {
	switch event.EventType {
	case "order.completed":
		return h.handleOrderCompleted(event)
	case "order.voided":
		return h.handleOrderVoided(event)
	case "expense.created":
		return h.handleExpenseCreated(event)
	case "expense.updated":
		return h.handleExpenseUpdated(event)
	case "expense.deleted":
		return h.handleExpenseDeleted(event)
	case "cashbon.created":
		return h.handleCashbonCreated(event)
	case "cashbon.updated":
		return h.handleCashbonUpdated(event)
	case "cashbon.deleted":
		return h.handleCashbonDeleted(event)
	case "cashbon.settled":
		return h.handleCashbonSettled(event)
	case "cashbon.settlement_voided":
		return h.handleCashbonSettlementVoided(event)
	case "profit_sharing.owner_paid":
		return h.handleOwnerPayout(event)
	case "profit_sharing.owner_void":
		return h.handleOwnerPayoutVoided(event)
	case "investor.capital_in":
		return h.handleInvestorCapitalIn(event)
	case "investor.loan_in":
		return h.handleInvestorLoanIn(event)
	case "investor.loan_payment":
		return h.handleInvestorLoanPayment(event)
	case "cash_book.exchanged":
		return h.handleCashBookExchanged(event)
	default:
		// Unknown events: log and skip (jangan block queue processing)
		log.Printf("[JournalHandler] WARN: unknown event type %s (id=%d), skipping", event.EventType, event.ID)
		return nil
	}
}

// postJournal menyimpan jurnal secara idempoten berdasarkan event outbox.
//
// D3: setiap event mendapat kunci `outbox:<id>` (+suffix untuk entri turunan
// seperti reversal), sehingga retry worker tidak pernah membuat jurnal ganda.
func (h *JournalEventHandler) postJournal(event *entity.EventOutbox, entry *entity.JournalEntry, items []entity.JournalEntryItem, suffix string) error {
	if event == nil || event.ID == 0 {
		// Tanpa id event (mis. pemanggilan manual) → perilaku lama.
		return h.journalRepo.Create(entry, items)
	}
	entry.IdempotencyKey = fmt.Sprintf("outbox:%d%s", event.ID, suffix)
	_, err := h.journalRepo.CreateIdempotent(entry, items)
	return err
}

// parseEventTime parses RFC3339/datetime timestamps from outbox payloads, falling back to time.Now().
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func parseEventTime(raw string) time.Time {
	if raw == "" {
		return time.Now()
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local); err == nil {
		return t
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		return t
	}
	return time.Now()
}

// handleOrderCompleted creates a double-entry journal for a completed order.
//
//	DR 1101 Kas (totalAmount)            — or DR 1102 Piutang if QRIS
//	CR 4101 Pendapatan Penjualan (net)
//	CR 2102 Utang Pajak PPN (tax)
//	CR 4102 Pendapatan Service (service)
//
// If COGS items exist:
//
//	DR 5101 HPP (totalCOGS)
//	CR 1103 Persediaan (totalCOGS)
func (h *JournalEventHandler) handleOrderCompleted(event *entity.EventOutbox) error {
	var payload OrderEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal order payload: %w", err)
	}

	netRevenue := payload.TotalAmount - payload.TaxAmount - payload.ServiceAmount
	if netRevenue < 0 {
		netRevenue = 0
	}

	// Determine cash vs bank vs receivable account
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	cashAccountCode := "1101" // Kas
	if payload.PaymentMethod == "QRIS" || payload.PaymentMethod == "Transfer" {
		cashAccountCode = "1104" // Bank / QRIS
	} else if payload.PaymentMethod == "Unpaid" || payload.PaymentMethod == "Belum Bayar" {
		cashAccountCode = "1102" // Piutang Usaha
	}

	// Look up all needed accounts
	accounts, err := h.lookupAccounts(payload.OutletID,
		cashAccountCode, "4101", "2102", "4102", "5101", "1103")
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}

	now := parseEventTime(payload.OrderTime)
	sourceID := payload.ID
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}

	// Build journal items
	var items []entity.JournalEntryItem
	addItem := func(code string, debit, credit int64, desc string) {
		a := accounts[code]
		items = append(items, entity.JournalEntryItem{
			AccountID:   a.ID,
			AccountCode: a.Code,
			AccountName: a.Name,
			Debit:       debit,
			Credit:      credit,
			Description: desc,
			OutletID:    payload.OutletID,
		})
	}

	// Revenue entry
	addItem(cashAccountCode, toIDR(payload.TotalAmount), 0,
		fmt.Sprintf("Order #%s - %s", payload.OrderNumber, payload.CashierName))
	addItem("4101", 0, toIDR(netRevenue),
		fmt.Sprintf("Pendapatan Penjualan #%s", payload.OrderNumber))
	if payload.TaxAmount > 0 {
		addItem("2102", 0, toIDR(payload.TaxAmount),
			fmt.Sprintf("PPN Order #%s", payload.OrderNumber))
	}
	if payload.ServiceAmount > 0 {
		addItem("4102", 0, toIDR(payload.ServiceAmount),
			fmt.Sprintf("Service Charge #%s", payload.OrderNumber))
	}

	// COGS entry
	var totalCOGS float64
	for _, item := range payload.Items {
		totalCOGS += item.Cost * float64(item.Quantity)
	}
	if totalCOGS > 0 {
		addItem("5101", toIDR(totalCOGS), 0,
			fmt.Sprintf("HPP Order #%s", payload.OrderNumber))
		addItem("1103", 0, toIDR(totalCOGS),
			fmt.Sprintf("Persediaan Order #%s", payload.OrderNumber))
	}

	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        now,
		Description: fmt.Sprintf("Order #%s - %s", payload.OrderNumber, payload.CashierName),
		SourceType:  "order",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}

	return h.postJournal(event, entry, items, "")
}

// handleOrderVoided creates a reversing journal entry for a voided order.
// It finds the original posted entry by source_type="order" and source_id,
// then creates a new entry with DR↔CR swapped.
func (h *JournalEventHandler) handleOrderVoided(event *entity.EventOutbox) error {
	var payload OrderEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal order payload: %w", err)
	}

	// Find the original journal entry
	originalEntry, err := h.findOriginalEntry("order", payload.ID)
	if err != nil {
		return fmt.Errorf("find original entry for order %d: %w", payload.ID, err)
	}
	if originalEntry == nil {
		log.Printf("[JournalHandler] WARN: no posted entry found for order %d, skipping void", payload.ID)
		return nil
	}

	// Load original items
	originalItems, err := h.journalRepo.FindItemsByEntryID(originalEntry.ID)
	if err != nil {
		return fmt.Errorf("find original items: %w", err)
	}

	// Build reversing items (swap DR↔CR)
	reverseItems := make([]entity.JournalEntryItem, len(originalItems))
	for i, item := range originalItems {
		reverseItems[i] = entity.JournalEntryItem{
			AccountID:   item.AccountID,
			AccountCode: item.AccountCode,
			AccountName: item.AccountName,
			Debit:       item.Credit, // swapped
			Credit:      item.Debit,  // swapped
			Description: fmt.Sprintf("REVERSAL: %s", item.Description),
			OutletID:    item.OutletID,
		}
	}

	now := parseEventTime(payload.OrderTime)
	sourceID := payload.ID
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}

	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        now,
		Description: fmt.Sprintf("VOID Order #%s", payload.OrderNumber),
		SourceType:  "order",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}

	return h.postJournal(event, entry, reverseItems, ":void")
}

// handleExpenseCreated creates a journal entry for a new expense.
//
//	DR 5201-5205 Beban (amount, mapped by category)
//	CR 1101 Kas (amount) — or CR 1102 if non-cash
func (h *JournalEventHandler) handleExpenseCreated(event *entity.EventOutbox) error {
	var payload ExpenseEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal expense payload: %w", err)
	}

	// Determine expense account code from category
	expenseCode, ok := expenseCategoryToAccount[payload.Category]
	if !ok {
		expenseCode = "5201" // default to Operational
	}

	// Determine credit account (cash vs bank vs accounts payable)
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	creditCode := "1101" // Kas Tunai
	if payload.PaymentMethod == "QRIS" || payload.PaymentMethod == "Transfer" || payload.PaymentMethod == "Bank" {
		creditCode = "1104" // Bank / QRIS
	} else if payload.PaymentMethod == "Lainnya" || payload.PaymentMethod == "Bon" || payload.PaymentMethod == "Tempo" || payload.PaymentMethod == "Utang" {
		creditCode = "2101" // Utang Usaha
	}

	accounts, err := h.lookupAccounts(payload.OutletID, expenseCode, creditCode)
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}

	// Parse date
	expenseDate := time.Now()
	if payload.Date != "" {
		if t, err := time.Parse("2006-01-02", payload.Date); err == nil {
			expenseDate = t
		}
	}

	sourceID := payload.ID
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}

	expenseAcc := accounts[expenseCode]
	creditAcc := accounts[creditCode]

	items := []entity.JournalEntryItem{
		{
			AccountID:   expenseAcc.ID,
			AccountCode: expenseAcc.Code,
			AccountName: expenseAcc.Name,
			Debit:       toIDR(payload.Amount),
			Credit:      0,
			Description: fmt.Sprintf("Beban %s: %s", payload.Category, payload.Title),
			OutletID:    payload.OutletID,
		},
		{
			AccountID:   creditAcc.ID,
			AccountCode: creditAcc.Code,
			AccountName: creditAcc.Name,
			Debit:       0,
			Credit:      toIDR(payload.Amount),
			Description: fmt.Sprintf("Pembayaran %s", payload.Title),
			OutletID:    payload.OutletID,
		},
	}

	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        expenseDate,
		Description: fmt.Sprintf("Beban %s: %s", payload.Category, payload.Title),
		SourceType:  "expense",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}

	return h.postJournal(event, entry, items, "")
}

// handleExpenseUpdated voids the original expense journal and creates a new one.
func (h *JournalEventHandler) handleExpenseUpdated(event *entity.EventOutbox) error {
	// Void the original entry
	var payload ExpenseEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal expense payload: %w", err)
	}

	if err := h.voidOriginalEntry(event, "expense", payload.ID, fmt.Sprintf("VOID (update) Expense: %s", payload.Title)); err != nil {
		return fmt.Errorf("void original expense entry: %w", err)
	}

	// Create new entry with updated data
	return h.handleExpenseCreated(event)
}

// handleExpenseDeleted voids the original expense journal entry.
func (h *JournalEventHandler) handleExpenseDeleted(event *entity.EventOutbox) error {
	var payload ExpenseEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal expense payload: %w", err)
	}

	return h.voidOriginalEntry(event, "expense", payload.ID, fmt.Sprintf("VOID (delete) Expense: %s", payload.Title))
}

// ─── Cashbon & Profit-Sharing Payout Handlers (BUG-013) ─────────────────────
// Vetted by AI - Manual Review Required by Senior Engineer/Manager

// handleCashbonCreated mencatat kasbon sebagai piutang karyawan:
//
//	DR 1106 Piutang Karyawan (amount)
//	CR 1101 Kas / 1104 Bank (amount)
func (h *JournalEventHandler) handleCashbonCreated(event *entity.EventOutbox) error {
	var payload CashbonEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cashbon payload: %w", err)
	}
	return h.postCashbonJournal(event, payload, "")
}

func (h *JournalEventHandler) postCashbonJournal(event *entity.EventOutbox, payload CashbonEventPayload, suffix string) error {
	if payload.Amount <= 0 {
		return nil
	}
	creditCode := "1101" // Kas
	switch payload.PaymentMethod {
	case "Transfer", "QRIS", "Bank":
		creditCode = "1104"
	}
	// Barista: kasbon = piutang karyawan (1106). Owner: prive langsung (3103)
	// karena pemilik bukan karyawan dan tidak ada perjanjian piutang tertulis.
	debitCode := "1106"
	desc := fmt.Sprintf("Kasbon Barista: %s", payload.BaristaName)
	if payload.RecipientType == "owner" {
		debitCode = "3103"
		desc = fmt.Sprintf("Kasbon Pemilik (prive): %s", payload.BaristaName)
	}
	accounts, err := h.lookupAccounts(payload.OutletID, debitCode, creditCode)
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}
	sourceID := payload.ID
	items := []entity.JournalEntryItem{
		{
			AccountID:   accounts[debitCode].ID,
			AccountCode: accounts[debitCode].Code,
			AccountName: accounts[debitCode].Name,
			Debit:       toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
		{
			AccountID:   accounts[creditCode].ID,
			AccountCode: accounts[creditCode].Code,
			AccountName: accounts[creditCode].Name,
			Credit:      toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
	}
	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        parseEventTime(payload.Date),
		Description: desc,
		SourceType:  "cashbon",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}
	return h.postJournal(event, entry, items, suffix)
}

// handleCashbonUpdated membatalkan jurnal kasbon lama lalu membuat yang baru.
func (h *JournalEventHandler) handleCashbonUpdated(event *entity.EventOutbox) error {
	var payload CashbonEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cashbon payload: %w", err)
	}
	if err := h.voidOriginalEntry(event, "cashbon", payload.ID, fmt.Sprintf("VOID (update) Kasbon: %s", payload.BaristaName)); err != nil {
		return fmt.Errorf("void original cashbon entry: %w", err)
	}
	return h.postCashbonJournal(event, payload, ":new")
}

// handleCashbonDeleted membatalkan jurnal kasbon yang dihapus.
func (h *JournalEventHandler) handleCashbonDeleted(event *entity.EventOutbox) error {
	var payload CashbonEventPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cashbon payload: %w", err)
	}
	return h.voidOriginalEntry(event, "cashbon", payload.ID, fmt.Sprintf("VOID (delete) Kasbon: %s", payload.BaristaName))
}

// handleCashbonSettled mencatat kasbon yang dipotong dari bagi hasil:
//
//	DR 5202 Beban Gaji (amount)
//	CR 1106 Piutang Karyawan (amount)
func (h *JournalEventHandler) handleCashbonSettled(event *entity.EventOutbox) error {
	var payload CashbonSettlementPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cashbon settlement payload: %w", err)
	}
	if payload.Amount <= 0 {
		return nil
	}
	accounts, err := h.lookupAccounts(payload.OutletID, "5202", "1106")
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}
	sourceID := payload.ExpenseID
	desc := fmt.Sprintf("Potong kasbon %s dari bagi hasil", payload.BaristaName)
	items := []entity.JournalEntryItem{
		{
			AccountID:   accounts["5202"].ID,
			AccountCode: accounts["5202"].Code,
			AccountName: accounts["5202"].Name,
			Debit:       toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
		{
			AccountID:   accounts["1106"].ID,
			AccountCode: accounts["1106"].Code,
			AccountName: accounts["1106"].Name,
			Credit:      toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
	}
	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        parseEventTime(payload.Date),
		Description: desc,
		SourceType:  "cashbon_settlement",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}
	return h.postJournal(event, entry, items, "")
}

// handleCashbonSettlementVoided membatalkan jurnal potongan kasbon.
func (h *JournalEventHandler) handleCashbonSettlementVoided(event *entity.EventOutbox) error {
	var payload CashbonSettlementPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cashbon settlement payload: %w", err)
	}
	return h.voidOriginalEntry(event, "cashbon_settlement", payload.ExpenseID,
		fmt.Sprintf("VOID (recalculate) Potong kasbon: %s", payload.BaristaName))
}

// handleOwnerPayout mencatat pembayaran bagian owner sebagai prive:
//
//	DR 3103 Prive (amount)
//	CR 1101 Kas (amount)
func (h *JournalEventHandler) handleOwnerPayout(event *entity.EventOutbox) error {
	var payload OwnerPayoutPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal owner payout payload: %w", err)
	}
	if payload.Amount <= 0 {
		return nil
	}
	accounts, err := h.lookupAccounts(payload.OutletID, "3103", "1101")
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}
	sourceID := payload.CashBookID
	desc := fmt.Sprintf("Bagi hasil owner periode #%d", payload.PeriodID)
	items := []entity.JournalEntryItem{
		{
			AccountID:   accounts["3103"].ID,
			AccountCode: accounts["3103"].Code,
			AccountName: accounts["3103"].Name,
			Debit:       toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
		{
			AccountID:   accounts["1101"].ID,
			AccountCode: accounts["1101"].Code,
			AccountName: accounts["1101"].Name,
			Credit:      toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
	}
	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        parseEventTime(payload.Date),
		Description: desc,
		SourceType:  "profit_sharing_owner",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}
	return h.postJournal(event, entry, items, "")
}

// methodToCashAccountCode memetakan metode Buku Kas ke akun kas/bank PSAK.
func methodToCashAccountCode(method string) string {
	switch method {
	case "QRIS", "Transfer", "Bank":
		return "1104" // Bank / QRIS
	default:
		return "1101" // Kas
	}
}

// handleCashBookExchanged mencatat mutasi antar akun kas (Tukar Kas):
//
//	DR akun tujuan (1101 Kas atau 1104 Bank/QRIS)
//	CR akun asal   (1101 Kas atau 1104 Bank/QRIS)
//
// Jika kedua metode bermuara ke akun yang sama (mis. Cash <-> Lainnya),
// jurnal dilewati agar tidak membuat entri DR/CR pada akun identik.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *JournalEventHandler) handleCashBookExchanged(event *entity.EventOutbox) error {
	var payload CashExchangePayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal cash exchange payload: %w", err)
	}
	if payload.Amount <= 0 {
		return nil
	}
	fromCode := methodToCashAccountCode(payload.FromMethod)
	toCode := methodToCashAccountCode(payload.ToMethod)
	if fromCode == toCode {
		log.Printf("[JournalHandler] INFO: skip cash_book.exchanged id=%d (%s -> %s sama-sama akun %s)", event.ID, payload.FromMethod, payload.ToMethod, fromCode)
		return nil
	}
	accounts, err := h.lookupAccounts(payload.OutletID, fromCode, toCode)
	if err != nil {
		return fmt.Errorf("lookup accounts: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(payload.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}
	desc := payload.Description
	if desc == "" {
		desc = fmt.Sprintf("Tukar Kas %s -> %s", payload.FromMethod, payload.ToMethod)
	}
	sourceID := payload.DebitCashBookID
	items := []entity.JournalEntryItem{
		{
			AccountID:   accounts[toCode].ID,
			AccountCode: accounts[toCode].Code,
			AccountName: accounts[toCode].Name,
			Debit:       toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
		{
			AccountID:   accounts[fromCode].ID,
			AccountCode: accounts[fromCode].Code,
			AccountName: accounts[fromCode].Name,
			Credit:      toIDR(payload.Amount),
			Description: desc,
			OutletID:    payload.OutletID,
		},
	}
	entry := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        parseEventTime(payload.Date),
		Description: desc,
		SourceType:  "cash_exchange",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    payload.OutletID,
	}
	return h.postJournal(event, entry, items, "")
}

// handleOwnerPayoutVoided membatalkan jurnal pembayaran owner.
func (h *JournalEventHandler) handleOwnerPayoutVoided(event *entity.EventOutbox) error {
	var payload OwnerPayoutPayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("unmarshal owner payout payload: %w", err)
	}
	return h.voidOriginalEntry(event, "profit_sharing_owner", payload.CashBookID,
		fmt.Sprintf("VOID (recalculate) Bagi hasil owner periode #%d", payload.PeriodID))
}

// lookupAccounts fetches multiple accounts by code, returning a map keyed by code.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *JournalEventHandler) lookupAccounts(outletID uint, codes ...string) (map[string]*entity.Account, error) {
	result := make(map[string]*entity.Account, len(codes))
	for _, code := range codes {
		if _, exists := result[code]; exists {
			continue
		}
		acc, err := h.accountRepo.FindByCode(code, outletID)
		if err != nil {
			// Graceful fallback for non-seeded auxiliary accounts in older databases
			// Vetted by AI - Manual Review Required by Senior Engineer/Manager
			if code == "1104" { // Fallback Bank/QRIS to Kas
				if fallback, fbErr := h.accountRepo.FindByCode("1101", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "2201" { // Fallback Utang Jangka Panjang to Utang Usaha
				if fallback, fbErr := h.accountRepo.FindByCode("2101", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "5206" || code == "5302" || code == "5301" { // Fallback to Beban Operasional
				if fallback, fbErr := h.accountRepo.FindByCode("5201", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "4103" { // Fallback to Pendapatan Penjualan
				if fallback, fbErr := h.accountRepo.FindByCode("4101", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "3103" { // Fallback to Modal Usaha
				if fallback, fbErr := h.accountRepo.FindByCode("3101", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "1106" { // BUG-013: Piutang Karyawan → Piutang Usaha
				if fallback, fbErr := h.accountRepo.FindByCode("1102", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			} else if code == "5202" { // Beban Gaji → Beban Operasional
				if fallback, fbErr := h.accountRepo.FindByCode("5201", outletID); fbErr == nil {
					result[code] = fallback
					continue
				}
			}
			return nil, fmt.Errorf("account code %s: %w", code, err)
		}
		result[code] = acc
	}
	return result, nil
}

// findOriginalEntry finds a posted journal entry by source type and ID.
func (h *JournalEventHandler) findOriginalEntry(sourceType string, sourceID uint) (*entity.JournalEntry, error) {
	entries, err := h.journalRepo.FindAllFiltered("", "", "posted", sourceType, 100, 0, 0)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].SourceID != nil && *entries[i].SourceID == sourceID {
			return &entries[i], nil
		}
	}
	return nil, nil
}

// voidOriginalEntry finds and voids a journal entry by source type and ID.
func (h *JournalEventHandler) voidOriginalEntry(event *entity.EventOutbox, sourceType string, sourceID uint, reason string) error {
	original, err := h.findOriginalEntry(sourceType, sourceID)
	if err != nil {
		return fmt.Errorf("find original entry: %w", err)
	}
	if original == nil {
		log.Printf("[JournalHandler] WARN: no posted entry found for %s/%d, skipping void", sourceType, sourceID)
		return nil
	}

	// Load original items to create reversal
	originalItems, err := h.journalRepo.FindItemsByEntryID(original.ID)
	if err != nil {
		return fmt.Errorf("find original items: %w", err)
	}

	reverseItems := make([]entity.JournalEntryItem, len(originalItems))
	for i, item := range originalItems {
		reverseItems[i] = entity.JournalEntryItem{
			AccountID:   item.AccountID,
			AccountCode: item.AccountCode,
			AccountName: item.AccountName,
			Debit:       item.Credit, // swapped
			Credit:      item.Debit,  // swapped
			Description: fmt.Sprintf("REVERSAL: %s", item.Description),
			OutletID:    item.OutletID,
		}
	}

	entryNumber, err := h.journalRepo.GetNextEntryNumber(original.OutletID)
	if err != nil {
		return fmt.Errorf("get entry number: %w", err)
	}

	reversal := &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        time.Now(),
		Description: reason,
		SourceType:  sourceType,
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    original.OutletID,
	}

	return h.postJournal(event, reversal, reverseItems, ":void")
}

// toIDR converts float64 amount to int64 (Rupiah has no fractional unit).
func toIDR(amount float64) int64 {
	return int64(math.Round(amount))
}

// ─── Investor Journal Handlers ───────────────────────────────────────────────
// Vetted by AI - Manual Review Required by Senior Engineer/Manager

// InvestorEventPayload adalah payload JSON untuk event investor.capital_in/loan_in/loan_payment.
type InvestorEventPayload struct {
	ID           uint    `json:"id"`
	InvestorName string  `json:"investor_name"`
	Amount       float64 `json:"amount"`
	Method       string  `json:"method"` // Cash, Transfer, QRIS
	OutletID     uint    `json:"outlet_id"`
	Notes        string  `json:"notes"`
}

// handleInvestorCapitalIn: Investor setor modal ekuitas.
// DR 1101 Kas (atau 1104 Bank/QRIS jika Transfer) / CR 3101 Modal Disetor
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *JournalEventHandler) handleInvestorCapitalIn(event *entity.EventOutbox) error {
	var p InvestorEventPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		return fmt.Errorf("unmarshal investor capital payload: %w", err)
	}
	cashCode := "1101"
	if p.Method == "Transfer" || p.Method == "QRIS" {
		cashCode = "1104"
	}
	accounts, err := h.lookupAccounts(p.OutletID, cashCode, "3101")
	if err != nil {
		return fmt.Errorf("lookup accounts investor capital: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(p.OutletID)
	if err != nil {
		return err
	}
	desc := fmt.Sprintf("Setoran Modal Investor — %s", p.InvestorName)
	if p.Notes != "" {
		desc += " (" + p.Notes + ")"
	}
	sourceID := p.ID
	items := []entity.JournalEntryItem{
		{AccountID: accounts[cashCode].ID, AccountCode: cashCode, AccountName: accounts[cashCode].Name,
			Debit: toIDR(p.Amount), Credit: 0, Description: desc, OutletID: p.OutletID},
		{AccountID: accounts["3101"].ID, AccountCode: "3101", AccountName: accounts["3101"].Name,
			Debit: 0, Credit: toIDR(p.Amount), Description: desc, OutletID: p.OutletID},
	}
	return h.postJournal(event, &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        time.Now(),
		Description: desc,
		SourceType:  "investor",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    p.OutletID,
	}, items, "")
}

// handleInvestorLoanIn: Investor pinjamkan dana (hutang).
// DR 1101 Kas (atau 1104 Bank/QRIS jika Transfer) / CR 2201 Hutang Jangka Panjang
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *JournalEventHandler) handleInvestorLoanIn(event *entity.EventOutbox) error {
	var p InvestorEventPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		return fmt.Errorf("unmarshal investor loan payload: %w", err)
	}
	cashCode := "1101"
	if p.Method == "Transfer" || p.Method == "QRIS" {
		cashCode = "1104"
	}
	accounts, err := h.lookupAccounts(p.OutletID, cashCode, "2201")
	if err != nil {
		return fmt.Errorf("lookup accounts investor loan: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(p.OutletID)
	if err != nil {
		return err
	}
	desc := fmt.Sprintf("Pinjaman dari Investor — %s", p.InvestorName)
	if p.Notes != "" {
		desc += " (" + p.Notes + ")"
	}
	sourceID := p.ID
	items := []entity.JournalEntryItem{
		{AccountID: accounts[cashCode].ID, AccountCode: cashCode, AccountName: accounts[cashCode].Name,
			Debit: toIDR(p.Amount), Credit: 0, Description: desc, OutletID: p.OutletID},
		{AccountID: accounts["2201"].ID, AccountCode: "2201", AccountName: accounts["2201"].Name,
			Debit: 0, Credit: toIDR(p.Amount), Description: desc, OutletID: p.OutletID},
	}
	return h.postJournal(event, &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        time.Now(),
		Description: desc,
		SourceType:  "investor",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    p.OutletID,
	}, items, "")
}

// handleInvestorLoanPayment: Bayar cicilan/angsuran hutang investor.
// DR 2201 Hutang Jangka Panjang / CR 1101 Kas (atau 1104 Bank/QRIS jika Transfer)
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *JournalEventHandler) handleInvestorLoanPayment(event *entity.EventOutbox) error {
	var p InvestorEventPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		return fmt.Errorf("unmarshal investor loan payment payload: %w", err)
	}
	cashCode := "1101"
	if p.Method == "Transfer" || p.Method == "QRIS" {
		cashCode = "1104"
	}
	accounts, err := h.lookupAccounts(p.OutletID, "2201", cashCode)
	if err != nil {
		return fmt.Errorf("lookup accounts loan payment: %w", err)
	}
	entryNumber, err := h.journalRepo.GetNextEntryNumber(p.OutletID)
	if err != nil {
		return err
	}
	desc := fmt.Sprintf("Pembayaran Hutang Investor — %s", p.InvestorName)
	if p.Notes != "" {
		desc += " (" + p.Notes + ")"
	}
	sourceID := p.ID
	items := []entity.JournalEntryItem{
		{AccountID: accounts["2201"].ID, AccountCode: "2201", AccountName: accounts["2201"].Name,
			Debit: toIDR(p.Amount), Credit: 0, Description: desc, OutletID: p.OutletID},
		{AccountID: accounts[cashCode].ID, AccountCode: cashCode, AccountName: accounts[cashCode].Name,
			Debit: 0, Credit: toIDR(p.Amount), Description: desc, OutletID: p.OutletID},
	}
	return h.postJournal(event, &entity.JournalEntry{
		EntryNumber: entryNumber,
		Date:        time.Now(),
		Description: desc,
		SourceType:  "investor",
		SourceID:    &sourceID,
		Status:      "posted",
		OutletID:    p.OutletID,
	}, items, "")
}
