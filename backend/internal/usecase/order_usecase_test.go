package usecase

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"singgah-pos-backend/internal/delivery/request"
	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/models"
)

func setupOrderTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("Failed to connect to database: " + err.Error())
	}
	db.AutoMigrate(
		&models.Order{}, &models.OrderItem{}, &models.OrderMaterial{}, &models.Product{}, &models.Ingredient{},
		&models.RecipeItem{}, &models.StockMutation{}, &models.Setting{},
		&models.Expense{}, &models.CashBook{}, &models.PSAKEventOutbox{},
		&models.Customer{}, &models.LoyaltyProgram{}, &models.LoyaltyStamp{},
	)
	return db
}

func createOrderUsecase(db *gorm.DB) *OrderUsecase {
	return NewOrderUsecase(db)
}

func seedProductWithRecipe(db *gorm.DB, name, sku string, price float64, ingID uint, qty float64) uint {
	product := &models.Product{
		Name:  name,
		Price: price,
		Cost:  qty * 100,
		Stock: 100,
		Sku:   sku,
	}
	db.Create(product)

	recipe := &models.RecipeItem{
		ProductID:    product.ID,
		IngredientID: ingID,
		Quantity:     qty,
	}
	db.Create(recipe)
	return product.ID
}

func TestOrderUsecase_GetAllEmpty(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	orders, err := uc.GetAll(10, 0)

	assert.NoError(t, err)
	assert.Len(t, orders, 0)
}

func TestOrderUsecase_GetByIDNotFound(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	_, err := uc.GetByID(999)

	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrNotFound)
}

func TestOrderUsecase_CreateSuccess(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Kopi Bubuk", Unit: "gram", CurrentStock: 1000, KedaiStock: 1000, MinStock: 100, CostPerUnit: 100}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Kopi Susu", "KS-001", 25000, ing.ID, 20)

	req := CreateOrderRequest{
		OrderNumber:   "ORD-TEST-001",
		PaymentMethod: "Cash",
		CashierName:   "Test Cashier",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 2},
		},
	}

	resp, err := uc.Create(req, 1, "Test Cashier", "")

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "ORD-TEST-001", resp.Order.OrderNumber)
	assert.Equal(t, "Completed", resp.Order.Status)
	assert.Equal(t, "Paid", resp.Order.PaymentStatus)
	assert.Equal(t, "Cash", resp.Order.PaymentMethod)
	assert.Len(t, resp.Order.OrderItems, 1)
	assert.Equal(t, "Kopi Susu", resp.Order.OrderItems[0].Product.Name)

	expectedTotal := 25000.0 * 2
	assert.Equal(t, expectedTotal, resp.Order.TotalAmount)

	var cb models.CashBook
	db.Where("reference = ?", fmt.Sprintf("order:%d", resp.Order.ID)).First(&cb)
	assert.Equal(t, "income", cb.Type)
	assert.Equal(t, "Cash", cb.Method)
	assert.Equal(t, expectedTotal, cb.Amount)

	var updatedIng entity.Ingredient
	db.First(&updatedIng, ing.ID)
	assert.Equal(t, 960.0, updatedIng.CurrentStock) // 1000 - (20 * 2)
}

func TestOrderUsecase_CreateWithQRIS(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Gula", Unit: "gram", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 20}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Es Teh", "ET-001", 10000, ing.ID, 10)

	req := CreateOrderRequest{
		OrderNumber:   "ORD-QRIS-001",
		PaymentMethod: "QRIS",
		CashierName:   "Test Cashier",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 1},
		},
	}

	resp, err := uc.Create(req, 1, "Test Cashier", "")

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Pending", resp.Order.Status)
	assert.Equal(t, "Unpaid", resp.Order.PaymentStatus)
}

func TestOrderUsecase_VoidSuccess(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Susu", Unit: "ml", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 30}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Susu Segar", "SS-001", 15000, ing.ID, 50)

	created, _ := uc.Create(CreateOrderRequest{
		OrderNumber: "ORD-VOID-001", PaymentMethod: "Cash", CashierName: "CS",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 1},
		},
	}, 1, "CS", "")

	resp, err := uc.Void(created.Order.ID)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Void", resp.Status)

	var updatedIng entity.Ingredient
	db.First(&updatedIng, ing.ID)
	assert.Equal(t, 500.0, updatedIng.CurrentStock) // Restored to original
}

func TestOrderUsecase_VoidAlreadyVoided(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Teh", Unit: "gram", CurrentStock: 200, KedaiStock: 200, MinStock: 20, CostPerUnit: 10}
	db.Create(ing)
	prodID := seedProductWithRecipe(db, "Teh Botol", "TB-001", 7000, ing.ID, 5)

	created, _ := uc.Create(CreateOrderRequest{
		OrderNumber: "ORD-VOID2-001", PaymentMethod: "Cash", CashierName: "CS",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{{ProductID: prodID, Quantity: 1}},
	}, 1, "CS", "")

	uc.Void(created.Order.ID)

	_, err := uc.Void(created.Order.ID)
	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrOrderAlreadyVoided)
}

func TestOrderUsecase_VoidNotFound(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	_, err := uc.Void(999)

	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrNotFound)
}

func TestOrderUsecase_CreateInsufficientStock(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Limited Stock", Unit: "pcs", CurrentStock: 5, KedaiStock: 5, MinStock: 1, CostPerUnit: 100}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Limited Item", "LIM-001", 50000, ing.ID, 10)

	req := CreateOrderRequest{
		OrderNumber: "ORD-LIM-001", PaymentMethod: "Cash", CashierName: "CS",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 1},
		},
	}

	_, err := uc.Create(req, 1, "CS", "")

	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrInsufficientStock)
}

func TestOrderUsecase_CompletePayment(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Kopi", Unit: "gram", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 20}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Kopi Hitam", "KH-001", 12000, ing.ID, 15)

	created, err := uc.Create(CreateOrderRequest{
		OrderNumber:   "ORD-QRIS-TEST-001",
		PaymentMethod: "QRIS",
		CashierName:   "Kasir Ari",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 1},
		},
	}, 1, "Kasir Ari", "")

	assert.NoError(t, err)
	assert.Equal(t, "Pending", created.Order.Status)
	assert.Equal(t, "Unpaid", created.Order.PaymentStatus)

	// Complete payment manually
	completed, err := uc.CompletePayment(created.Order.ID)
	assert.NoError(t, err)
	assert.NotNil(t, completed)
	assert.Equal(t, "Completed", completed.Status)
	assert.Equal(t, "Paid", completed.PaymentStatus)
	assert.Equal(t, "queued", completed.KitchenStatus)
	assert.NotNil(t, completed.QueuedAt)
}

// B3 regression: stok produk non-resep tidak boleh minus saat pelunasan
// order deferred (QRIS/unpaid) jika stok sudah terpakai transaksi lain.
func TestOrderUsecase_CompletePayment_ProductStockGuarded(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	product := &models.Product{Name: "Air Mineral", Sku: "AM-001", Price: 5000, Cost: 2000, Stock: 3}
	db.Create(product)

	created, err := uc.Create(CreateOrderRequest{
		OrderNumber:   "ORD-GUARD-001",
		PaymentMethod: "QRIS",
		CashierName:   "Kasir Test",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{{ProductID: product.ID, Quantity: 2}},
	}, 1, "Kasir Test", "")
	assert.NoError(t, err)
	assert.Equal(t, "Unpaid", created.Order.PaymentStatus)

	// Simulasi stok produk terpakai lebih dulu oleh transaksi lain.
	db.Model(&models.Product{}).Where("id = ?", product.ID).Update("stock", 1)

	_, err = uc.CompletePayment(created.Order.ID)
	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrInsufficientStock)

	var updated models.Product
	db.First(&updated, product.ID)
	assert.Equal(t, 1, updated.Stock, "stok produk tidak boleh minus")

	var reloaded models.Order
	db.First(&reloaded, created.Order.ID)
	assert.Equal(t, "Unpaid", reloaded.PaymentStatus, "pelunasan gagal harus rollback status")
}

// C4 regression: retry pelunasan tidak boleh memotong stok dua kali.
func TestOrderUsecase_CompletePaymentIdempotent(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Kopi Retry", Unit: "gram", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 20}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Kopi Retry", "KR-001", 12000, ing.ID, 15)

	created, err := uc.Create(CreateOrderRequest{
		OrderNumber:   "ORD-RETRY-001",
		PaymentMethod: "QRIS",
		CashierName:   "Kasir Retry",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{{ProductID: prodID, Quantity: 1}},
	}, 1, "Kasir Retry", "")
	assert.NoError(t, err)

	_, err = uc.CompletePayment(created.Order.ID)
	assert.NoError(t, err)

	var afterFirst entity.Ingredient
	db.First(&afterFirst, ing.ID)
	assert.Equal(t, 485.0, afterFirst.CurrentStock)

	// Retry: harus no-op, stok tidak berkurang lagi.
	_, err = uc.CompletePayment(created.Order.ID)
	assert.NoError(t, err)

	var afterRetry entity.Ingredient
	db.First(&afterRetry, ing.ID)
	assert.Equal(t, 485.0, afterRetry.CurrentStock, "retry pelunasan tidak boleh memotong stok lagi")

	var mutationCount int64
	db.Model(&models.StockMutation{}).Where("ingredient_id = ?", ing.ID).Count(&mutationCount)
	assert.Equal(t, int64(1), mutationCount)
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestOrderUsecase_KitchenQueueAndStatusProgression(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Espresso Beans", Unit: "gram", CurrentStock: 1000, KedaiStock: 1000, MinStock: 100, CostPerUnit: 50}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Caramel Macchiato", "CM-001", 25000, ing.ID, 20)

	// 1. Kasir input order dengan customer name & preparation notes
	res, err := uc.Create(CreateOrderRequest{
		OrderNumber:      "ORD-KDS-001",
		PaymentMethod:    "Cash",
		CashierName:      "Kasir Salsabil",
		CustomerName:     "Kak Dimas",
		CustomerPhone:    "081234567890",
		PreparationNotes: "Less sweet, extra drizzle",
		Items: []struct {
			ProductID uint `json:"product_id"`
			Quantity  int  `json:"quantity"`
		}{
			{ProductID: prodID, Quantity: 2},
		},
	}, 1, "Kasir Salsabil", "")

	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.Equal(t, 1, res.Order.QueueNumber, "Order pertama hari ini harus antrian #1")
	assert.Equal(t, "queued", res.Order.KitchenStatus)
	assert.Equal(t, "Kak Dimas", res.Order.CustomerName)
	assert.Equal(t, "Less sweet, extra drizzle", res.Order.PreparationNotes)
	assert.NotNil(t, res.Order.QueuedAt)

	// 2. Barista cek antrian aktif
	queue, err := uc.GetActiveKitchenQueue()
	assert.NoError(t, err)
	assert.Len(t, queue, 1)
	assert.Equal(t, res.Order.ID, queue[0].ID)

	// 3. Barista klik "Mulai Racik" (preparing)
	updated, err := uc.UpdateKitchenStatus(res.Order.ID, "preparing", "")
	assert.NoError(t, err)
	assert.Equal(t, "preparing", updated.KitchenStatus)
	assert.NotNil(t, updated.PreparingAt)

	// 4. Barista klik "Pesanan Siap" (ready)
	updated, err = uc.UpdateKitchenStatus(res.Order.ID, "ready", "")
	assert.NoError(t, err)
	assert.Equal(t, "ready", updated.KitchenStatus)
	assert.NotNil(t, updated.ReadyAt)

	// 5. Kasir/Pelayan klik "Selesai Disajikan" (served)
	updated, err = uc.UpdateKitchenStatus(res.Order.ID, "served", "")
	assert.NoError(t, err)
	assert.Equal(t, "served", updated.KitchenStatus)
	assert.NotNil(t, updated.ServedAt)

	// 6. Antrian aktif barista harus kosong karena status sudah served
	queueAfterServed, err := uc.GetActiveKitchenQueue()
	assert.NoError(t, err)
	assert.Len(t, queueAfterServed, 0)
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestOrderUsecase_CreatePublicSelfOrder_SuccessAndCompletePayment(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	ing := &entity.Ingredient{Name: "Espresso Bean", Unit: "gram", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 200}
	db.Create(ing)

	prodID := seedProductWithRecipe(db, "Kopi Gula Aren", "KGA-01", 22000, ing.ID, 15)

	req := request.PublicCreateOrderRequest{
		CustomerName:  "Budi Santoso",
		CustomerPhone: "08123456789",
		Notes:         "Es sedikit, jangan manis-manis",
		Items: []request.PublicOrderItemRequest{
			{ProductID: prodID, Quantity: 2, Notes: "Less ice"},
		},
	}

	// 1. Pelanggan submit pesanan mandiri
	res, err := uc.CreatePublicSelfOrder(req)
	assert.NoError(t, err)
	assert.NotNil(t, res)
	assert.Equal(t, "Budi Santoso", res.CustomerName)
	assert.Equal(t, 44000.0, res.TotalAmount)
	assert.Equal(t, "waiting_payment", res.KitchenStatus)
	assert.Equal(t, "Unpaid", res.PaymentStatus)
	assert.Equal(t, "Pending", res.Status)
	assert.Len(t, res.PickupCode, 4)
	assert.NotEmpty(t, res.TrackingToken)
	assert.Len(t, res.Items, 1)
	assert.Equal(t, "Less ice", res.Items[0].Notes)

	// Pastikan stok bahan baku BELUM berkurang karena status masih Unpaid
	var ingCheck entity.Ingredient
	db.First(&ingCheck, ing.ID)
	assert.Equal(t, 500.0, ingCheck.CurrentStock, "Stok tidak boleh terpotong sebelum pesanan lunas")

	// 2. Barista queue TIDAK boleh memuat pesanan ini (karena belum lunas)
	activeQueue, err := uc.GetActiveKitchenQueue()
	assert.NoError(t, err)
	assert.Len(t, activeQueue, 0, "Pesanan unpaid tidak boleh masuk antrian racik barista")

	// 3. Pelanggan melacak status via tracking token
	trackStatus, err := uc.GetPublicOrderStatus(res.TrackingToken)
	assert.NoError(t, err)
	assert.NotNil(t, trackStatus)
	assert.Equal(t, 0, trackStatus.QueueNumber, "QueueNumber masih 0 karena belum bayar di kasir")
	assert.Equal(t, res.PickupCode, trackStatus.PickupCode)
	assert.Equal(t, "waiting_payment", trackStatus.KitchenStatus)

	// 4. Kasir memproses pelunasan pesanan mandiri di POS
	var dbOrder models.Order
	db.Where("tracking_token = ?", res.TrackingToken).First(&dbOrder)
	assert.NotZero(t, dbOrder.ID)

	completed, err := uc.CompletePaymentWithMethod(dbOrder.ID, "Cash")
	assert.NoError(t, err)
	assert.NotNil(t, completed)
	assert.Equal(t, "Paid", completed.PaymentStatus)
	assert.Equal(t, "Completed", completed.Status)
	assert.Equal(t, "queued", completed.KitchenStatus)
	assert.Greater(t, completed.QueueNumber, 0, "QueueNumber resmi harus diterbitkan setelah lunas")

	// 5. Stok bahan baku sekarang HARUS terpotong sesuai resep (15g * 2 = 30g)
	db.First(&ingCheck, ing.ID)
	assert.Equal(t, 470.0, ingCheck.CurrentStock, "Stok harus berkurang 30g setelah lunas")

	// 6. Sekarang barista melihat pesanan di antrian aktif
	activeQueueAfterPay, err := uc.GetActiveKitchenQueue()
	assert.NoError(t, err)
	assert.Len(t, activeQueueAfterPay, 1, "Pesanan harus masuk antrian racik setelah lunas")
	assert.Equal(t, completed.QueueNumber, activeQueueAfterPay[0].QueueNumber)

	// 7. Pelanggan cek kembali via tracking token, QueueNumber & KitchenStatus sudah terupdate
	trackStatusAfterPay, err := uc.GetPublicOrderStatus(res.TrackingToken)
	assert.NoError(t, err)
	assert.Equal(t, completed.QueueNumber, trackStatusAfterPay.QueueNumber)
	assert.Equal(t, "queued", trackStatusAfterPay.KitchenStatus)
	assert.Equal(t, "Paid", trackStatusAfterPay.PaymentStatus)

	// 8. Verifikasi sinkronisasi loyalitas & member pelanggan dari self-order
	var cust models.Customer
	err = db.Where("phone = ?", "08123456789").First(&cust).Error
	assert.NoError(t, err, "Pelanggan dari self-order harus otomatis tersinkron ke data member loyalitas")
	assert.Equal(t, "Budi Santoso", cust.Name)
	assert.Equal(t, 1, cust.TotalOrders)
	assert.Equal(t, 44000.0, cust.TotalSpend)
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestOrderUsecase_CreatePublicSelfOrder_DisabledSetting(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	// Set self_order_enabled = "false"
	db.Create(&models.Setting{Key: "self_order_enabled", Value: "false"})

	prod := &models.Product{Name: "Americano", Price: 15000, Stock: 10}
	db.Create(prod)

	req := request.PublicCreateOrderRequest{
		CustomerName: "Deni",
		Items: []request.PublicOrderItemRequest{
			{ProductID: prod.ID, Quantity: 1},
		},
	}

	_, err := uc.CreatePublicSelfOrder(req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "dinonaktifkan")
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestOrderUsecase_CreatePublicSelfOrder_QueueLimitExceeded(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	prod := &models.Product{Name: "Latte", Price: 20000, Stock: 100}
	db.Create(prod)

	// Seed 20 unpaid self-orders
	for i := 0; i < 20; i++ {
		db.Create(&models.Order{
			OrderNumber:   fmt.Sprintf("SGH-TEST-%d", i),
			OrderSource:   "self_order",
			PaymentStatus: "Unpaid",
			Status:        "Pending",
			KitchenStatus: "waiting_payment",
			OrderTime:     time.Now(),
		})
	}

	req := request.PublicCreateOrderRequest{
		CustomerName: "Citra",
		Items: []request.PublicOrderItemRequest{
			{ProductID: prod.ID, Quantity: 1},
		},
	}

	_, err := uc.CreatePublicSelfOrder(req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Antrean pemesanan mandiri sedang penuh")
}



// BUG-015: porsi pajak & service charge harus tersimpan di order dan ikut
// terkirim pada event PSAK di semua jalur pelunasan (kasir & webhook).
// Sebelumnya CompletePaymentWithMethod/Webhook mengirim 0 sehingga jurnal
// 2102 Utang Pajak / 4102 Pendapatan Service hilang.
func TestOrderUsecase_CompletePayment_PreservesTaxAndServiceInPSAKPayload(t *testing.T) {
	db := setupOrderTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createOrderUsecase(db)

	require.NoError(t, db.Create(&models.Setting{Key: "tax_percentage", Value: "10"}).Error)
	require.NoError(t, db.Create(&models.Setting{Key: "service_charge", Value: "5"}).Error)

	ing := &entity.Ingredient{Name: "Espresso", Unit: "gram", CurrentStock: 500, KedaiStock: 500, MinStock: 50, CostPerUnit: 200}
	require.NoError(t, db.Create(ing).Error)
	prodID := seedProductWithRecipe(db, "Kopi Susu", "KS-01", 20000, ing.ID, 15)

	res, err := uc.CreatePublicSelfOrder(request.PublicCreateOrderRequest{
		CustomerName: "Sari",
		Items:        []request.PublicOrderItemRequest{{ProductID: prodID, Quantity: 1}},
	})
	require.NoError(t, err)
	// service = 20000 * 5% = 1000; tax = (20000+1000) * 10% = 2100
	assert.InDelta(t, 23100.0, res.TotalAmount, 0.01)

	var dbOrder models.Order
	require.NoError(t, db.Where("tracking_token = ?", res.TrackingToken).First(&dbOrder).Error)
	assert.InDelta(t, 1000.0, dbOrder.ServiceAmount, 0.01, "service charge harus tersimpan di order")
	assert.InDelta(t, 2100.0, dbOrder.TaxAmount, 0.01, "pajak harus tersimpan di order")
	_, err = uc.CompletePaymentWithMethod(dbOrder.ID, "Cash")
	require.NoError(t, err)

	var ob models.PSAKEventOutbox
	require.NoError(t, db.Where("event_type = ? AND reference_id = ?", "order.completed", dbOrder.ID).First(&ob).Error)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(ob.Payload), &payload))
	assert.InDelta(t, 2100.0, payload["tax_amount"], 0.01, "tax_amount harus ikut di payload PSAK")
	assert.InDelta(t, 1000.0, payload["service_amount"], 0.01, "service_amount harus ikut di payload PSAK")
}
