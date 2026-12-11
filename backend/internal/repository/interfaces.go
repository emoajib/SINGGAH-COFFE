package repository

import (
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"gorm.io/gorm"
)

// UserRepository defines data access for users
type UserRepository interface {
	FindByID(id uint) (*entity.User, error)
	FindByEmail(email string) (*entity.User, error)
	FindByIdentifier(identifier string) (*entity.User, error)
	FindAll() ([]entity.User, error)
	Create(user *entity.User) error
	Update(user *entity.User) error
	Delete(id uint) error
}

// ProductRepository defines data access for products
type ProductRepository interface {
	FindByID(id uint) (*entity.Product, error)
	FindByIDWithRecipe(id uint) (*entity.Product, error)
	FindByIDWithRecipeForUpdate(id uint) (*entity.Product, error)
	FindAll(limit, offset int) ([]entity.Product, error)
	Create(product *entity.Product) error
	Update(product *entity.Product) error
	UpdateStockAtomic(id uint, delta float64, operator string) error
	UpdateStockAtomicGuarded(id uint, delta float64, operator string) error
	Delete(id uint) error
	DeleteRecipeByProductID(productID uint) error
	CreateRecipeItems(items []entity.RecipeItem) error
	RecalculateCosts(ingredientID ...uint) error
}

// IngredientRepository defines data access for ingredients
type IngredientRepository interface {
	FindByID(id uint) (*entity.Ingredient, error)
	FindByIDForUpdate(id uint) (*entity.Ingredient, error)
	FindAll(outletID ...uint) ([]entity.Ingredient, error)
	Create(ingredient *entity.Ingredient) error
	Update(ingredient *entity.Ingredient) error
	UpdateStock(id uint, newStock float64) error
	UpdateStockAtomic(id uint, delta float64, operator string) error
	// UpdateStockAtomicByLocation updates warehouse_stock or kedai_stock based on location.
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	UpdateStockAtomicByLocation(id uint, delta float64, operator string, location string) error
	UpdateStockAtomicByLocationGuarded(id uint, delta float64, operator string, location string) error
	UpdateCostPerUnit(id uint, cost float64) error
	TouchCostUpdatedAt(id uint) error
	FindValuation(outletID uint, withCostUpdatedAt bool) ([]entity.IngredientValuation, error)
	Delete(id uint) error
	CountLowStock(outletID ...uint) (int64, error)
	FindLowStock(limit int, outletID ...uint) ([]entity.Ingredient, error)
}

// StockMutationRepository defines data access for stock mutations
type StockMutationRepository interface {
	Create(mutation *entity.StockMutation) error
	// CreateIdempotent menyimpan mutasi hanya jika idempotency_key belum ada (C4).
	CreateIdempotent(mutation *entity.StockMutation) (bool, error)
	FindByIngredientID(ingredientID uint, outletID ...uint) ([]entity.StockMutation, error)
}

// OrderRepository defines data access for orders
type OrderRepository interface {
	FindByID(id uint) (*entity.Order, error)
	FindByIDWithItems(id uint) (*entity.Order, error)
	// FindByOrderNumber mencari order berdasarkan order_number (untuk webhook).
	// Order number format ORD-<timestamp>-<pickupcode> dijamin globally unique.
	FindByOrderNumber(orderNumber string) (*entity.Order, error)
	FindAll(limit, offset int, outletID ...uint) ([]entity.Order, error)
	FindAllFiltered(start, end, status string, limit, offset int, outletID ...uint) ([]entity.Order, error)
	Create(order *entity.Order) error
	Update(order *entity.Order) error
	// UpdateIfUnpaid updates order fields only if the order is not already
	// Paid/Void (conditional UPDATE). Returns RowsAffected for race handling.
	UpdateIfUnpaid(order *entity.Order) (int64, error)
	GetTotalSalesSince(since string, outletID ...uint) (float64, error)
	GetTotalSalesRange(start, end string, outletID ...uint) (float64, error)
	GetSalesByPaymentMethod(start, end string, outletID ...uint) ([]entity.PaymentBreakdown, error)
	CountSince(since string, outletID ...uint) (int64, error)
	CountRange(start, end string, outletID ...uint) (int64, error)
	CountByStatus(status string, outletID ...uint) (int64, error)
	GetSumByStatusSince(status, start, end, timeFormat string, outletID ...uint) ([]entity.TrendPoint, error)
	// BEP
	GetDailySalesRange(start, end string, outletID ...uint) ([]entity.DailySales, error)
	GetAverageOrderValue(start, end string, outletID ...uint) (float64, error)
	// KDS (Kitchen Display System) - Vetted by AI - Manual Review Required by Senior Engineer/Manager
	FindActiveKitchenQueue(outletID ...uint) ([]entity.Order, error)
	FindUnpaidOrders(outletID ...uint) ([]entity.Order, error)
	UpdateKitchenStatus(id uint, status string, notes string, outletID ...uint) error
	ClearActiveKitchenQueue(outletID ...uint) error
	// Self-Order (Public Mobile Ordering) - Vetted by AI - Manual Review Required by Senior Engineer/Manager
	FindByTrackingToken(token string) (*entity.Order, error)
	CountActiveUnpaidSelfOrders(outletID ...uint) (int64, error)
}

// OrderItemRepository defines data access for order items
type OrderItemRepository interface {
	Create(items []entity.OrderItem) error
	GetTotalCogsByStatus(status string, outletID ...uint) (float64, error)
	GetTotalCogsSince(status, since string, outletID ...uint) (float64, error)
	GetTotalCogsRange(start, end string, outletID ...uint) (float64, error)
	GetCategoryBreakdown(start, end string, outletID ...uint) ([]entity.CatBreakdown, error)
	GetTopProducts(limit int, start, end string, outletID ...uint) ([]entity.TopProduct, error)
	// BEP
	GetProductSalesVolume(start, end string, outletID ...uint) ([]entity.ProductSalesVolume, error)
}

// ExpenseRepository defines data access for expenses
type ExpenseRepository interface {
	FindAll(outletID ...uint) ([]entity.Expense, error)
	FindAllRange(start, end, category string, outletID ...uint) ([]entity.Expense, error)
	FindByID(id uint) (*entity.Expense, error)
	Create(expense *entity.Expense) error
	Update(expense *entity.Expense) error
	Delete(id uint) error
	GetTotal(outletID ...uint) (float64, error)
	GetTotalSince(since string, outletID ...uint) (float64, error)
	GetTotalRange(start, end string, outletID ...uint) (float64, error)
	GetBreakdownRange(start, end string, outletID ...uint) ([]entity.ExpenseDetail, error)
	// BEP
	GetTotalByCostType(costType, start, end string, outletID ...uint) (float64, error)
	GetTotalVariableExcludingCategories(start, end string, excludeCategories []string, outletID ...uint) (float64, error)
	GetTotalFixedExcludingCategories(start, end string, excludeCategories []string, outletID ...uint) (float64, error)
	GetFixedCostBreakdown(start, end string, outletID ...uint) ([]entity.FixedCostItem, error)
	// SumByShiftInstance menjumlahkan biaya LANGSUNG satu shift (Fase C).
	SumByShiftInstance(shiftInstanceID uint, outletID uint) (float64, error)
	// CountUnclassified menghitung biaya yang belum diklasifikasi
	// (bukan langsung shift mana pun dan bukan biaya bersama) — dibatasi sejak
	// tanggal tertentu agar widget tugas menampilkan beban aktual, bukan arsip.
	CountUnclassified(outletID uint, since string) (int64, error)
	// ClassifyBulkShared menandai semua biaya belum-klasifikasi pada rentang
	// tanggal sebagai biaya bersama. Mengembalikan jumlah baris terdampak.
	ClassifyBulkShared(outletID uint, start, end string) (int64, error)
}

// SettingRepository defines data access for settings
type SettingRepository interface {
	FindAll() ([]entity.Setting, error)
	FindByGroup(group string) ([]entity.Setting, error)
	FindByKey(key string) (*entity.Setting, error)
	Upsert(key, value, group string) error
}

// WebhookRepository defines data access for processed webhooks
type WebhookRepository interface {
	FindByWebhookID(webhookID string) (*entity.ProcessedWebhook, error)
	Create(webhook *entity.ProcessedWebhook) error
	Update(order *entity.Order) error
	FindAll(limit int) ([]entity.ProcessedWebhook, error)
}

// OutletRepository defines data access for outlets
type OutletRepository interface {
	FindAll() ([]entity.Outlet, error)
	FindByID(id uint) (*entity.Outlet, error)
	Create(outlet *entity.Outlet) error
	Update(outlet *entity.Outlet) error
	Delete(id uint) error
}

// RolePermissionRepository stores per-role, per-module permission overrides.
type RolePermissionRepository interface {
	FindAll() ([]models.RolePermission, error)
	FindByRole(role string) ([]models.RolePermission, error)
	Upsert(rp *models.RolePermission) error
	Delete(role, module string) error
}

// ProductionTargetRepository defines data access for production targets
type ProductionTargetRepository interface {
	FindAll(outletID ...uint) ([]entity.ProductionTarget, error)
	FindAllWithProduct(outletID ...uint) ([]entity.ProductionTargetDetail, error)
	ReplaceAll(targets []entity.ProductionTarget, outletID uint) error
	UpsertAll(targets []entity.ProductionTarget, outletID uint) error
}

// StockOpnameRepository defines data access for stock opname
type StockOpnameRepository interface {
	Create(opname *entity.StockOpname) error
	Update(opname *entity.StockOpname) error
	Delete(id uint) error
	FindByID(id uint) (*entity.StockOpname, error)
	FindAll(outletID ...uint) ([]entity.StockOpname, error)
}

// TokenBlacklistRepository defines data access for token blacklist
type TokenBlacklistRepository interface {
	Create(blacklist *entity.TokenBlacklist) error
	FindByJti(jti string) (*entity.TokenBlacklist, error)
	FindByTokenHash(tokenHash string) (*entity.TokenBlacklist, error)
	IsJtiBlacklisted(jti string) (bool, error)
	DeleteExpired() error
}

// CashRegisterRepository defines data access for cash registers
type CashRegisterRepository interface {
	FindByID(id uint) (*entity.CashRegister, error)
	FindOpenByUserID(userID uint) (*entity.CashRegister, error)
	FindAll(outletID uint, cashierName string, dateFrom string, dateTo string, status string, limit int, offset int) ([]entity.CashRegister, error)
	Create(cashRegister *entity.CashRegister) error
	Update(cashRegister *entity.CashRegister) error
	Delete(id uint) error
	Close(userID uint, closingAmount, expectedCash, variance float64) error
	SumCashSalesForShift(cashierName string, openedAt, closedAt time.Time, outletID ...uint) (float64, error)
	FindLatestClosed(userID uint, outletID uint) (*entity.CashRegister, error)
}

// ProfitSharingPeriodRepository defines data access for profit sharing periods
type ProfitSharingPeriodRepository interface {
	FindByID(id uint) (*entity.ProfitSharingPeriod, error)
	FindByIDForUpdate(id uint, tx *gorm.DB) (*entity.ProfitSharingPeriod, error)
	FindAll(outletID ...uint) ([]entity.ProfitSharingPeriod, error)
	FindOverlappingPeriod(outletID uint, start, end time.Time, excludeID uint) (*entity.ProfitSharingPeriod, error)
	Create(period *entity.ProfitSharingPeriod) error
	Update(period *entity.ProfitSharingPeriod) error
	Delete(id uint) error
	GetTotalRevenue(start, end string, outletID ...uint) (float64, error)
	GetShiftRevenue(start, end, startTime, endTime string, outletID ...uint) (float64, error)
	// GetDailyShiftFigures memecah revenue + COGS per tanggal dalam jendela jam
	// shift (satu query GROUP BY, mendukung overnight). Dasar pool harian.
	GetDailyShiftFigures(start, end, startTime, endTime string, outletID ...uint) ([]entity.DailyShiftFigure, error)
	GetTotalExpensesExcluding(start, end string, excluded []string, outletID ...uint) (float64, error)
	GetExpensesList(start, end string, excluded []string, outletID ...uint) ([]entity.ExpenseBreakdown, error)
	GetProductSales(start, end string, outletID ...uint) ([]entity.ProductSalesVolume, error)
	GetShiftProductSales(start, end, startTime, endTime string, outletID ...uint) ([]entity.ProductSalesVolume, error)
}

// CashBookRepository defines data access for the owner-only Buku Kas
type CashBookRepository interface {
	FindAllRange(start, end, method, tipe, category string, outletID ...uint) ([]entity.CashBook, error)
	FindByID(id uint) (*entity.CashBook, error)
	Create(c *entity.CashBook) error
	// CreateIfAbsent menyimpan entri hanya jika `reference` belum ada (D2, race-safe).
	CreateIfAbsent(c *entity.CashBook) (bool, error)
	// CreateIfAbsentTx sama dengan CreateIfAbsent tetapi dalam transaction `tx`.
	CreateIfAbsentTx(tx *gorm.DB, c *entity.CashBook) (bool, error)
	Update(c *entity.CashBook) error
	Delete(id uint) error
	GetTotalsSince(since string, outletID ...uint) (income float64, expense float64, err error)
	GetTotalsRange(start, end string, outletID ...uint) (income float64, expense float64, err error)
	// GetOperationalTotalsRange excludes investor sub_types (investor_capital, investor_loan, loan_payment)
	// agar modal/pinjaman investor tidak inflate CashBookIncome di P&L report.
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	GetOperationalTotalsRange(start, end string, outletID ...uint) (income float64, expense float64, err error)
	ExistsByReference(ref string, outletID ...uint) (bool, error)
	// FindIDByReference mengembalikan ID entri Buku Kas pertama dengan reference tertentu.
	FindIDByReference(ref string, outletID ...uint) (uint, error)
	// FindIDsByReferencePrefix mengembalikan semua ID Buku Kas dengan awalan
	// reference tertentu (dipakai void pembayaran owner per-orang).
	FindIDsByReferencePrefix(prefix string, outletID ...uint) ([]uint, error)
	DeleteByReference(ref string, outletID ...uint) (int64, error)
	ExistsByProfitSharingPeriod(periodID uint, outletID ...uint) (bool, error)
	DeleteByProfitSharingPeriod(periodID uint, outletID ...uint) (int64, error)
	// SumCashOutForShift menjumlahkan pengeluaran Cash selama shift (untuk ekspektasi laci).
	SumCashOutForShift(cashierName string, openedAt, closedAt time.Time, outletID ...uint) (float64, error)
	// SumBySource mengagregasi Buku Kas per method/type/category + saldo awal
	// (sebelum `start`) dalam satu query — dipakai laporan "Sumber Dana Cash & QRIS".
	SumBySource(start, end string, outletID ...uint) ([]entity.CashSourceRow, error)
}

type ProfitSharingPersonRepository interface {
	GetByPeriodID(periodID uint) ([]entity.ProfitSharingPerson, error)
	GetByID(id uint) (*entity.ProfitSharingPerson, error)
	BulkUpsert(people []entity.ProfitSharingPerson) error
	DeleteByPeriodID(periodID uint) error
	DeleteByID(id uint) error
	UpdateLeaveStatus(id uint, isOnLeave bool, leaveDays int, leaveDates string, reduction float64) error
	UpdateAttendance(id uint, attendance string) error
	WithTx(tx *gorm.DB) ProfitSharingPersonRepository
}

// BaristaCashbonRepository defines data access for barista cashbons
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type BaristaCashbonRepository interface {
	Create(cashbon *entity.BaristaCashbon) error
	FindByID(id uint, outletID uint) (*entity.BaristaCashbon, error)
	FindByOutlet(outletID uint, status string) ([]entity.BaristaCashbon, error)
	// FindOutstandingByOutlet mengembalikan kasbon yang belum lunas (pending/partial).
	FindOutstandingByOutlet(outletID uint) ([]entity.BaristaCashbon, error)
	FindByPeriodID(periodID uint, outletID uint) ([]entity.BaristaCashbon, error)
	FindPendingByDateRange(start, end string, outletID uint) ([]entity.BaristaCashbon, error)
	Update(cashbon *entity.BaristaCashbon) error
	Delete(id uint, outletID uint) error
	MarkSettledByPeriodID(periodID uint, outletID uint, tx ...*gorm.DB) error
}

// BaristaRepository defines data access for master barista/staff
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type BaristaRepository interface {
	Create(barista *entity.Barista) error
	FindByID(id uint, outletID uint) (*entity.Barista, error)
	FindByOutlet(outletID uint, status string) ([]entity.Barista, error)
	// FindByName mencari barista by nama (case-insensitive). Dipakai BUG-017
	// untuk meng-resolve PersonID dari nama barista saat membuat kasbon /
	// finalize bagi hasil.
	FindByName(outletID uint, name string) (*entity.Barista, error)
	Update(barista *entity.Barista) error
	Delete(id uint, outletID uint) error
}

// AccountRepository defines data access for PSAK Chart of Accounts
type AccountRepository interface {
	FindAll(outletID ...uint) ([]entity.Account, error)
	FindByID(id uint, outletID ...uint) (*entity.Account, error)
	FindByCode(code string, outletID ...uint) (*entity.Account, error)
	Create(account *entity.Account) error
	Update(account *entity.Account) error
	Delete(id uint, outletID ...uint) error
	CountByCode(code string, outletID ...uint) (int64, error)
}

// JournalRepository defines data access for PSAK Journal Entries
type JournalRepository interface {
	FindAll(limit, offset int, outletID ...uint) ([]entity.JournalEntry, error)
	FindAllFiltered(start, end, status, sourceType string, limit, offset int, outletID ...uint) ([]entity.JournalEntry, error)
	FindByID(id uint) (*entity.JournalEntry, error)
	FindByIDWithItems(id uint) (*entity.JournalEntry, error)
	Create(entry *entity.JournalEntry, items []entity.JournalEntryItem) error
	// CreateIdempotent menyimpan jurnal hanya jika idempotency_key belum ada (D3).
	CreateIdempotent(entry *entity.JournalEntry, items []entity.JournalEntryItem) (bool, error)
	UpdateStatus(id uint, status string) error
	GetNextEntryNumber(outletID uint) (string, error)
	GetTotalDebitCredit(start, end string, outletID ...uint) (debit int64, credit int64, err error)
	FindItemsByEntryID(entryID uint) ([]entity.JournalEntryItem, error)
}

// JournalItemRepository defines data access for PSAK Journal Entry Items
type JournalItemRepository interface {
	FindByAccountID(accountID uint, start, end string, outletID ...uint) ([]entity.JournalEntryItem, error)
	GetBalanceByAccount(accountID uint, start, end string, outletID ...uint) (debit int64, credit int64, err error)
	GetTrialBalance(start, end string, outletID ...uint) ([]entity.TrialBalanceRow, error)
	GetGeneralLedger(accountID uint, start, end string, limit, offset int, outletID ...uint) ([]entity.GeneralLedgerRow, error)
}

// OutboxRepository defines data access for the transactional event outbox
type OutboxRepository interface {
	Create(event *entity.EventOutbox) error
	FindPending(limit int) ([]entity.EventOutbox, error)
	Claim(id uint) error
	MarkSuccess(id uint) error
	MarkFailed(id uint, errMsg string) error
	MoveToDeadLetter(id uint) error
	Cleanup(olderThanDays int) (int64, error)
	ExistsByEventRef(eventType, referenceType string, referenceID uint) (bool, error)
}

// CustomerRepository defines data access for customers
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CustomerRepository interface {
	FindByID(id uint) (*entity.Customer, error)
	FindByPhone(phone string, outletID ...uint) (*entity.Customer, error)
	FindByToken(token string) (*entity.Customer, error)
	FindAll(limit, offset int, outletID ...uint) ([]entity.Customer, error)
	Create(customer *entity.Customer) error
	Update(customer *entity.Customer) error
	IncrementStats(id uint, spend float64) error
}

// LoyaltyRepository defines data access for programs, stamps, and redemptions
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type LoyaltyRepository interface {
	FindPrograms(outletID ...uint) ([]entity.LoyaltyProgram, error)
	FindActivePrograms(outletID ...uint) ([]entity.LoyaltyProgram, error)
	FindProgramByID(id uint) (*entity.LoyaltyProgram, error)
	CreateProgram(program *entity.LoyaltyProgram) error
	UpdateProgram(program *entity.LoyaltyProgram) error
	AddStamp(stamp *entity.LoyaltyStamp) error
	CountActiveStamps(customerID, programID uint) (int, error)
	MarkStampsUsed(customerID, programID, redemptionID uint, count int) error
	CreateRedemption(redemption *entity.LoyaltyRedemption) error
	GetCustomerRedemptions(customerID uint) ([]entity.LoyaltyRedemption, error)
}

// FeedbackRepository defines data access for customer feedback
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type FeedbackRepository interface {
	Create(feedback *entity.CustomerFeedback) error
	FindAll(limit, offset int, status string, outletID ...uint) ([]entity.CustomerFeedback, error)
	FindByID(id uint) (*entity.CustomerFeedback, error)
	FindByToken(token string, limit int) ([]entity.CustomerFeedback, error)
	Reply(id uint, reply string, repliedBy uint, outletID uint) error
	GetAverageRating(outletID ...uint) (float64, int64, error)
}

// ShiftConfigRepository defines data access for multi-shift profit sharing configurations
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type ShiftConfigRepository interface {
	FindByID(id uint, outletID ...uint) (*entity.ShiftConfig, error)
	FindByOutletID(outletID uint, activeOnly bool) ([]entity.ShiftConfig, error)
	Create(shift *entity.ShiftConfig) error
	Update(shift *entity.ShiftConfig) error
	Delete(id uint, outletID ...uint) error
	// CountPeopleByShiftID menghitung barista yang mereferensikan shift ini
	// di kolom JSON shift_ids (format "[1,2]"). Dipakai sebagai guard hapus.
	CountPeopleByShiftID(shiftID uint) (int64, error)
}

// ScheduleRepository: jadwal barista per tanggal+shift (Fase C).
type ScheduleRepository interface {
	Create(s *entity.Schedule) error
	Update(s *entity.Schedule) error
	Delete(id uint, outletID uint) error
	DeleteByBaristaDate(baristaID uint, tanggal string, outletID uint) error
	FindByID(id uint, outletID uint) (*entity.Schedule, error)
	FindByDate(tanggal string, outletID uint) ([]entity.Schedule, error)
	FindByRange(start, end string, outletID uint) ([]entity.Schedule, error)
	FindByBaristaDate(baristaID uint, tanggal string, outletID uint) ([]entity.Schedule, error)
	Exists(baristaID uint, tanggal string, shiftConfigID uint, outletID uint) (bool, error)
}

// AttendanceRepository: kehadiran per shift, terpisah dari jadwal (Fase C).
type AttendanceRepository interface {
	Create(a *entity.Attendance) error
	Update(a *entity.Attendance) error
	FindByID(id uint, outletID uint) (*entity.Attendance, error)
	FindByIDForUpdate(id uint, tx *gorm.DB) (*entity.Attendance, error)
	FindByShiftInstance(shiftInstanceID uint, outletID uint) ([]entity.Attendance, error)
	FindPending(outletID uint) ([]entity.Attendance, error)
	// FindByOutletRange mengambil kehadiran per outlet dalam rentang tanggal
	// (join shift instance) untuk sinkronisasi ke Bagi Hasil.
	FindByOutletRange(outletID uint, start, end string) ([]entity.Attendance, error)
	CountPending(outletID uint) (int64, error)
}

// ShiftInstanceRepository: catatan operasional per tanggal+shift (Fase C).
type ShiftInstanceRepository interface {
	Create(s *entity.ShiftInstance) error
	Update(s *entity.ShiftInstance) error
	UpdateStatusIfActive(id, outletID uint, s *entity.ShiftInstance) error
	FindByID(id uint, outletID uint) (*entity.ShiftInstance, error)
	FindByOutletDate(outletID uint, tanggal string) ([]entity.ShiftInstance, error)
	FindOpen(outletID uint) ([]entity.ShiftInstance, error)
	CountByStatus(outletID uint, statuses ...string) (int64, error)
}

// ScheduleRequestRepository: titipan libur/izin/sakit per barista.
type ScheduleRequestRepository interface {
	Create(r *entity.ScheduleRequest) error
	Delete(id uint, outletID uint) error
	FindByMonth(outletID uint, bulan string) ([]entity.ScheduleRequest, error)
}

// AuditLogRepository: jejak audit append-only (Fase C).
type AuditLogRepository interface {
	Create(l *entity.AuditLog) error
	FindByEntity(entitas string, entitasID uint, outletID uint) ([]entity.AuditLog, error)
}
