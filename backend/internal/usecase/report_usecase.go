package usecase

import (
	"fmt"
	"log"
	"sync"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type cacheEntry struct {
	data      *entity.DashboardSummary
	timestamp time.Time
}

var (
	// Cache key is a composite string (start|end|outlet) to avoid hash
	// collisions that could leak dashboard data across outlets/periods.
	dashboardCache   map[string]*cacheEntry
	dashboardMu      sync.RWMutex
	cacheTTL         = 30 * time.Second
	cacheCleanupOnce sync.Once
)

// Shared-hosting hardening: background goroutine yang membersihkan cache
// expired secara proaktif. Tanpa ini, dashboardCache tumbuh tanpa batas
// dan menyebabkan OOM kill di shared hosting dengan GOMEMLIMIT=256MiB.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func startDashboardCacheCleanup() {
	cacheCleanupOnce.Do(func() {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[DashboardCacheCleanup] PANIC recovered: %v", r)
				}
			}()
			ticker := time.NewTicker(cacheTTL)
			defer ticker.Stop()
			for range ticker.C {
				dashboardMu.Lock()
				now := time.Now()
				for k, v := range dashboardCache {
					if now.Sub(v.timestamp) > cacheTTL {
						delete(dashboardCache, k)
					}
				}
				dashboardMu.Unlock()
			}
		}()
	})
}

type ReportUsecase struct {
	orderRepo      repository.OrderRepository
	orderItemRepo  repository.OrderItemRepository
	expenseRepo    repository.ExpenseRepository
	ingredientRepo repository.IngredientRepository
	cashBookRepo   repository.CashBookRepository
	settingRepo    repository.SettingRepository
}

func NewReportUsecase(db *gorm.DB) *ReportUsecase {
	startDashboardCacheCleanup()
	return &ReportUsecase{
		orderRepo:      postgres.NewOrderRepository(db),
		orderItemRepo:  postgres.NewOrderItemRepository(db),
		expenseRepo:    postgres.NewExpenseRepository(db),
		ingredientRepo: postgres.NewIngredientRepository(db),
		cashBookRepo:   postgres.NewCashBookRepository(db),
		settingRepo:    postgres.NewSettingRepository(db),
	}
}

func (uc *ReportUsecase) GetDashboardSummary(start, end string, outletID ...uint) (*entity.DashboardSummary, error) {
	if start == "" {
		now := time.Now()
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Format("2006-01-02 15:04:05")
	}
	if end == "" {
		now := time.Now()
		end = time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location()).Format("2006-01-02 15:04:05")
	}
	effectiveOutletID := uint(0)
	if len(outletID) > 0 {
		effectiveOutletID = outletID[0]
	}
	key := fmt.Sprintf("%s|%s|%d", start, end, effectiveOutletID)

	// Fast path: return cached copy if fresh
	dashboardMu.RLock()
	if entry := dashboardCache[key]; entry != nil && time.Since(entry.timestamp) < cacheTTL {
		copy := *entry.data
		dashboardMu.RUnlock()
		return &copy, nil
	}
	dashboardMu.RUnlock()

	// Slow path: acquire write lock and double-check
	dashboardMu.Lock()
	defer dashboardMu.Unlock()

	if entry := dashboardCache[key]; entry != nil && time.Since(entry.timestamp) < cacheTTL {
		copy := *entry.data
		return &copy, nil
	}

	since := start
	sinceWeek := time.Now().AddDate(0, 0, -6).Format("2006-01-02 00:00:00")
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	sinceMonth := time.Now().AddDate(0, 0, -29).Format("2006-01-02 00:00:00")
	sinceYear := time.Now().AddDate(-1, 0, 0).Format("2006-01-02 00:00:00")

	totalSales, err := uc.orderRepo.GetTotalSalesRange(start, end, outletID...)
	if err != nil {
		log.Printf("[WARN] dashboard: failed to fetch total sales: %v", err)
	}
	transactionsToday, _ := uc.orderRepo.CountRange(start, end, outletID...)
	activeOrders, _ := uc.orderRepo.CountByStatus("Pending", outletID...)

	// Check if stock alerts are enabled
	lowStockCount := int64(0)
	setting, err := uc.settingRepo.FindByKey("enable_stock_alerts")
	if err == nil && setting != nil && setting.Value == "true" {
		if c, err := uc.ingredientRepo.CountLowStock(outletID...); err != nil {
			log.Printf("[WARN] dashboard: failed to count low stock: %v", err)
		} else {
			lowStockCount = c
		}
	}

	totalCogs, err := uc.orderItemRepo.GetTotalCogsRange(start, end, outletID...)
	if err != nil {
		log.Printf("[WARN] dashboard: failed to fetch COGS: %v", err)
	}
	var totalExpenses, inventoryPurchases float64
	if expenseBreakdown, err := uc.expenseRepo.GetBreakdownRange(start, end, outletID...); err != nil {
		log.Printf("[WARN] dashboard: failed to fetch expenses: %v", err)
	} else {
		_, totalExpenses, inventoryPurchases = summarizeExpenses(expenseBreakdown)
	}

	hourlyTrend, _ := uc.orderRepo.GetSumByStatusSince("Completed", since, end, "%H:00", outletID...)
	weeklyTrend, _ := uc.orderRepo.GetSumByStatusSince("Completed", sinceWeek, end, "%d %b", outletID...)
	monthlyTrend, _ := uc.orderRepo.GetSumByStatusSince("Completed", sinceMonth, end, "%d %b", outletID...)
	yearlyTrend, _ := uc.orderRepo.GetSumByStatusSince("Completed", sinceYear, end, "%b %Y", outletID...)
	categoryBreakdown, _ := uc.orderItemRepo.GetCategoryBreakdown(start, end, outletID...)
	topProducts, _ := uc.orderItemRepo.GetTopProducts(5, start, end, outletID...)
	productSales, _ := uc.orderItemRepo.GetProductSalesVolume(since, end, outletID...)
	totalCups := 0
	for _, ps := range productSales {
		totalCups += ps.Quantity
	}

	if hourlyTrend == nil {
		hourlyTrend = []entity.TrendPoint{}
	}
	if weeklyTrend == nil {
		weeklyTrend = []entity.TrendPoint{}
	}
	if monthlyTrend == nil {
		monthlyTrend = []entity.TrendPoint{}
	}
	if yearlyTrend == nil {
		yearlyTrend = []entity.TrendPoint{}
	}
	if categoryBreakdown == nil {
		categoryBreakdown = []entity.CatBreakdown{}
	}
	if topProducts == nil {
		topProducts = []entity.TopProduct{}
	}

	netProfit := totalSales - totalCogs - totalExpenses

	summary := &entity.DashboardSummary{
		TotalSales:         totalSales,
		ActiveOrders:       activeOrders,
		LowStockCount:      lowStockCount,
		TransactionsToday:  transactionsToday,
		TotalCogs:          totalCogs,
		TotalExpenses:      totalExpenses,
		InventoryPurchases: inventoryPurchases,
		NetProfit:          netProfit,
		SalesTrend:         hourlyTrend,
		WeeklyTrend:        weeklyTrend,
		MonthlyTrend:       monthlyTrend,
		YearlyTrend:        yearlyTrend,
		CategoryBreakdown:  categoryBreakdown,
		TopProducts:        topProducts,
		ProductSales:       productSales,
		TotalCups:          totalCups,
	}

	if dashboardCache == nil {
		dashboardCache = make(map[string]*cacheEntry)
	} else {
		// Evict expired entries to prevent unbounded memory growth
		now := time.Now()
		for k, v := range dashboardCache {
			if now.Sub(v.timestamp) > cacheTTL*2 {
				delete(dashboardCache, k)
			}
		}
	}
	dashboardCache[key] = &cacheEntry{
		data:      summary,
		timestamp: time.Now(),
	}
	return summary, nil
}

// summarizeExpenses consolidates raw expense breakdown rows, separating "Bahan Baku (HPP)"
// inventory purchases from operating expenses so Dashboard and P&L use identical logic.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func summarizeExpenses(expenses []entity.ExpenseDetail) ([]entity.ExpenseDetail, float64, float64) {
	consolidated := make(map[string]float64)
	var catOrder []string
	var totalExpenses float64
	var inventoryPurchases float64
	for _, e := range expenses {
		cat := NormalizeCategory(e.Category)
		if cat == "Bahan Baku (HPP)" {
			inventoryPurchases += e.Amount
			continue
		}
		if _, exists := consolidated[cat]; !exists {
			catOrder = append(catOrder, cat)
		}
		consolidated[cat] += e.Amount
		totalExpenses += e.Amount
	}
	merged := make([]entity.ExpenseDetail, 0, len(catOrder))
	for _, cat := range catOrder {
		merged = append(merged, entity.ExpenseDetail{
			Category: cat,
			Amount:   consolidated[cat],
		})
	}
	return merged, totalExpenses, inventoryPurchases
}

func (uc *ReportUsecase) GetSalesSummary(outletID ...uint) *entity.SalesSummaryResponse {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endOfDay := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	since := startOfDay.Format("2006-01-02 15:04:05")
	until := endOfDay.Format("2006-01-02 15:04:05")

	totalSales, _ := uc.orderRepo.GetTotalSalesSince(since, outletID...)
	totalOrders, _ := uc.orderRepo.CountSince(since, outletID...)
	// BUG-030: produk terlaris harus memakai rentang hari ini, bukan sepanjang masa.
	topProducts, _ := uc.orderItemRepo.GetTopProducts(5, since, until, outletID...)
	if topProducts == nil {
		topProducts = []entity.TopProduct{}
	}

	var avg float64
	if totalOrders > 0 {
		avg = totalSales / float64(totalOrders)
	}

	return &entity.SalesSummaryResponse{
		TotalSales:        totalSales,
		TotalOrders:       totalOrders,
		AverageOrderValue: avg,
		TopProducts:       topProducts,
	}
}

func (uc *ReportUsecase) GetProfitLossReport(start, end string, outletID ...uint) (*entity.ProfitLossReport, error) {
	revenue, err := uc.orderRepo.GetTotalSalesRange(start, end, outletID...)
	if err != nil {
		return nil, err
	}
	cogs, err := uc.orderItemRepo.GetTotalCogsRange(start, end, outletID...)
	if err != nil {
		return nil, err
	}
	expenses, err := uc.expenseRepo.GetBreakdownRange(start, end, outletID...)
	if err != nil {
		return nil, err
	}
	if expenses == nil {
		expenses = []entity.ExpenseDetail{}
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Konsolidasi kategori pengeluaran: lebur ke 6 kategori standar baku.
	// Pembelian Bahan Baku (HPP) dikecualikan dari beban P&L karena HPP sudah
	// dihitung via COGS resep terjual (sistem perpetual); pembelian menambah
	// persediaan, bukan beban. Konsisten dengan BEP & profit sharing.
	mergedExpenses, totalExpenses, inventoryPurchases := summarizeExpenses(expenses)

	paymentBreakdown, err := uc.orderRepo.GetSalesByPaymentMethod(start, end, outletID...)
	if err != nil {
		return nil, err
	}
	if paymentBreakdown == nil {
		paymentBreakdown = []entity.PaymentBreakdown{}
	}

	displayOrder := []string{"Cash", "QRIS"}
	bucketed := []entity.PaymentBreakdown{}
	byMethod := make(map[string]entity.PaymentBreakdown)
	var otherTotal float64
	var otherCount int64
	for _, pb := range paymentBreakdown {
		if pb.PaymentMethod == "Cash" || pb.PaymentMethod == "QRIS" {
			byMethod[pb.PaymentMethod] = pb
		} else {
			otherTotal += pb.Total
			otherCount += pb.Count
		}
	}
	for _, m := range displayOrder {
		if pb, ok := byMethod[m]; ok {
			bucketed = append(bucketed, pb)
		}
	}
	if otherCount > 0 {
		bucketed = append(bucketed, entity.PaymentBreakdown{
			PaymentMethod: "Lainnya",
			Total:         otherTotal,
			Count:         otherCount,
		})
	}
	cbIncome, cbExpense, err := uc.cashBookRepo.GetOperationalTotalsRange(start, end, outletID...)
	if err != nil {
		return nil, err
	}
	grossProfit := revenue - cogs
	netProfit := grossProfit - totalExpenses

	return &entity.ProfitLossReport{
		StartDate:          start,
		EndDate:            end,
		Revenue:            revenue,
		Cogs:               cogs,
		GrossProfit:        grossProfit,
		Expenses:           mergedExpenses,
		TotalExpenses:      totalExpenses,
		InventoryPurchases: inventoryPurchases,
		NetProfit:          netProfit,
		CashBookIncome:     cbIncome,
		CashBookExpense:    cbExpense,
		PaymentBreakdown:   bucketed,
	}, nil
}

// GetProductPerformance returns per-product sales volume & revenue for a date range.
func (uc *ReportUsecase) GetProductPerformance(start, end string, outletID ...uint) ([]entity.ProductSalesVolume, error) {
	if start == "" || end == "" {
		now := time.Now()
		start = now.Format("2006-01-02")
		end = now.Format("2006-01-02")
	}
	return uc.orderItemRepo.GetProductSalesVolume(start, end, outletID...)
}
