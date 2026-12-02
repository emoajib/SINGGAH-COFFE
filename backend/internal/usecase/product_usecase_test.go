package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/models"
)

func setupProductTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("Failed to connect to database: " + err.Error())
	}
	db.AutoMigrate(&models.Product{}, &models.Ingredient{}, &models.RecipeItem{}, &models.PSAKEventOutbox{}, &models.Setting{})
	return db
}

func createProductUsecase(db *gorm.DB) *ProductUsecase {
	return NewProductUsecase(db)
}

func seedIngredient(db *gorm.DB, name, unit string, costPerUnit float64) *entity.Ingredient {
	ing := &entity.Ingredient{
		Name:        name,
		Unit:        unit,
		CostPerUnit: costPerUnit,
		CurrentStock: 1000,
		MinStock:    100,
	}
	db.Create(ing)
	return ing
}

func TestProductUsecase_CreateSuccess(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	ing := seedIngredient(db, "Kopi Bubuk", "gram", 100)

	req := CreateProductRequest{
		Name:     "Kopi Susu",
		Category: "Minuman",
		Price:    25000,
		Stock:    100,
		Sku:      "KOPI-001",
		Recipe: []struct {
			IngredientID uint    `json:"ingredient_id"`
			Quantity     float64 `json:"quantity"`
		}{
			{IngredientID: ing.ID, Quantity: 20},
		},
	}

	resp, err := uc.Create(req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Kopi Susu", resp.Name)
	assert.Equal(t, "Minuman", resp.Category)
	assert.Equal(t, 25000.0, resp.Price)
	assert.Equal(t, 2000.0, resp.Cost) // 20 * 100
	assert.Equal(t, "KOPI-001", resp.Sku)
	assert.Len(t, resp.Recipe, 1)
}

func TestProductUsecase_GetAllEmpty(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	products, err := uc.GetAll(10, 0)

	assert.NoError(t, err)
	assert.NotNil(t, products)
	assert.Len(t, products, 0)
}

func TestProductUsecase_GetAllWithData(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	uc.Create(CreateProductRequest{
		Name: "Kopi Hitam", Category: "Minuman", Price: 15000, Stock: 50, Sku: "KOPI-002",
	})
	uc.Create(CreateProductRequest{
		Name: "Teh Manis", Category: "Minuman", Price: 10000, Stock: 50, Sku: "TEH-001",
	})

	products, err := uc.GetAll(10, 0)

	assert.NoError(t, err)
	assert.Len(t, products, 2)
}

func TestProductUsecase_GetByIDSuccess(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	created, _ := uc.Create(CreateProductRequest{
		Name: "Cappuccino", Category: "Minuman", Price: 30000, Stock: 50, Sku: "CAP-001",
	})

	resp, err := uc.GetByID(created.ID)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "Cappuccino", resp.Name)
}

func TestProductUsecase_GetByIDNotFound(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	_, err := uc.GetByID(999)

	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrNotFound)
}

func TestProductUsecase_UpdateSuccess(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	created, _ := uc.Create(CreateProductRequest{
		Name: "Old Name", Category: "Minuman", Price: 20000, Stock: 50, Sku: "OLD-001",
	})

	req := CreateProductRequest{
		Name: "New Name", Category: "Makanan", Price: 25000, Stock: 100, Sku: "OLD-001",
	}
	resp, err := uc.Update(created.ID, req)

	assert.NoError(t, err)
	assert.Equal(t, "New Name", resp.Name)
	assert.Equal(t, "Makanan", resp.Category)
	assert.Equal(t, 25000.0, resp.Price)
}

func TestProductUsecase_UpdateNotFound(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	_, err := uc.Update(999, CreateProductRequest{
		Name: "Ghost", Category: "X", Price: 100, Stock: 1, Sku: "NONE",
	})

	assert.Error(t, err)
	assert.ErrorIs(t, err, errors.ErrNotFound)
}

func TestProductUsecase_DeleteSuccess(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	created, _ := uc.Create(CreateProductRequest{
		Name: "To Delete", Category: "Test", Price: 10000, Stock: 10, Sku: "DEL-001",
	})

	err := uc.Delete(created.ID)
	assert.NoError(t, err)

	products, _ := uc.GetAll(10, 0)
	assert.Len(t, products, 0)
}

func TestProductUsecase_CreateWithRecipeCalculatesCost(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	kopi := seedIngredient(db, "Kopi Bubuk", "gram", 150)
	susu := seedIngredient(db, "Susu Cair", "ml", 50)

	req := CreateProductRequest{
		Name: "Kopi Susu Aren", Category: "Minuman", Price: 35000, Stock: 50, Sku: "KSA-001",
		Recipe: []struct {
			IngredientID uint    `json:"ingredient_id"`
			Quantity     float64 `json:"quantity"`
		}{
			{IngredientID: kopi.ID, Quantity: 15},
			{IngredientID: susu.ID, Quantity: 200},
		},
	}

	resp, err := uc.Create(req)

	assert.NoError(t, err)
	expectedCost := (15 * 150) + (200 * 50) // 2250 + 10000 = 12250
	assert.Equal(t, float64(expectedCost), resp.Cost)
	assert.Len(t, resp.Recipe, 2)
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestProductUsecase_GetPublicMenu(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	db.Create(&models.Setting{Key: "self_order_enabled", Value: "true"})
	db.Create(&models.Setting{Key: "outlet_logo_url", Value: "/uploads/logo.png"})
	db.Create(&models.Product{Name: "Signature Aren", Category: "Coffee", Price: 22000, Stock: 50, Description: "Kopi susu gula aren", Sku: "SKU-01"})
	db.Create(&models.Product{Name: "Matcha Latte", Category: "Non-Coffee", Price: 25000, Stock: 0, Description: "Matcha murni", Sku: "SKU-02"})
	db.Create(&models.Product{Name: "Kacang Kulit", Category: "Makanan", Price: 5000, Stock: 0, Description: "Snack kemasan", Sku: "SKU-03"})

	menu, err := uc.GetPublicMenu()
	assert.NoError(t, err)
	assert.NotNil(t, menu)
	assert.True(t, menu.SelfOrderEnabled)
	assert.Equal(t, "Singgah Coffee", menu.StoreName)
	assert.Equal(t, "/uploads/logo.png", menu.LogoURL)
	assert.Len(t, menu.Categories, 3)
	assert.Len(t, menu.Products, 3)
	assert.Len(t, menu.Items, 3)
	assert.True(t, menu.Products[0].Available)  // Signature Aren: Stock > 0 -> Available
	assert.True(t, menu.Products[1].Available)  // Matcha Latte: Beverage category on demand -> Available
	assert.False(t, menu.Products[2].Available) // Kacang Kulit: Makanan kemasan stock 0 -> Unavailable
}


// BUG-014: ketersediaan menu self-order harus mengikuti stok KEDAI saja.
// Stok gudang tidak boleh membuat produk ber-resep tampak tersedia, karena
// order creation menolak bila KedaiStock kurang.
func TestProductUsecase_GetPublicMenu_UsesKedaiStockOnly(t *testing.T) {
	db := setupProductTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := createProductUsecase(db)

	// Bahan hanya ada di gudang: kedai kosong.
	warehouseOnly := &entity.Ingredient{
		Name: "Susu Gudang", Unit: "ml", CostPerUnit: 20,
		CurrentStock: 5000, WarehouseStock: 5000, KedaiStock: 0, MinStock: 100,
	}
	require.NoError(t, db.Create(warehouseOnly).Error)
	// Bahan siap di bar.
	kedaiReady := &entity.Ingredient{
		Name: "Kopi Bar", Unit: "gram", CostPerUnit: 100,
		CurrentStock: 1000, WarehouseStock: 200, KedaiStock: 800, MinStock: 100,
	}
	require.NoError(t, db.Create(kedaiReady).Error)

	// Produk A butuh bahan yang hanya ada di gudang → harus unavailable.
	prodA, err := uc.Create(CreateProductRequest{
		Name: "Latte Gudang", Category: "Coffee", Price: 25000, Sku: "SKU-A",
		Recipe: []struct {
			IngredientID uint    `json:"ingredient_id"`
			Quantity     float64 `json:"quantity"`
		}{{IngredientID: warehouseOnly.ID, Quantity: 200}},
	})
	require.NoError(t, err)
	// Produk B butuh bahan yang ada di kedai → available.
	prodB, err := uc.Create(CreateProductRequest{
		Name: "Americano Bar", Category: "Coffee", Price: 20000, Sku: "SKU-B",
		Recipe: []struct {
			IngredientID uint    `json:"ingredient_id"`
			Quantity     float64 `json:"quantity"`
		}{{IngredientID: kedaiReady.ID, Quantity: 15}},
	})
	require.NoError(t, err)

	menu, err := uc.GetPublicMenu()
	require.NoError(t, err)

	byID := make(map[uint]bool, len(menu.Products))
	for _, p := range menu.Products {
		byID[p.ID] = p.Available
	}
	assert.False(t, byID[prodA.ID], "stok gudang saja tidak boleh dianggap tersedia")
	assert.True(t, byID[prodB.ID], "stok kedai cukup harus tersedia")
}
