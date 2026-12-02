package usecase

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"singgah-pos-backend/internal/delivery/request"
	"singgah-pos-backend/internal/models"
)

func setupStockOpnameTestDB() *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic(err)
	}
	db.AutoMigrate(&models.Ingredient{}, &models.StockOpname{}, &models.StockOpnameItem{}, &models.StockMutation{})
	return db
}

func TestStockOpnameUsecase_CreateSuccess(t *testing.T) {
	db := setupStockOpnameTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := NewStockOpnameUsecase(db)

	ing := &models.Ingredient{Name: "Biji Kopi", Unit: "gram", CurrentStock: 100, KedaiStock: 50, MinStock: 10, CostPerUnit: 10}
	db.Create(ing)

	req := request.CreateStockOpnameRequest{
		PeriodFrom: "2026-11-24",
		PeriodTo:   "2026-11-24",
		Notes:      "test",
		Items: []request.StockOpnameItemInput{
			{IngredientID: ing.ID, PhysicalStock: 45, Note: "ok"},
		},
	}
	op, err := uc.Create(req, 1, 1)
	assert.NoError(t, err)
	assert.NotNil(t, op)
	assert.Len(t, op.Items, 1)
	assert.Equal(t, 50.0, op.Items[0].SystemStock)
	assert.Equal(t, -5.0, op.Items[0].Difference)
}

// BUG-019: Stock Opname harus membuat mutasi ADJ dan menyesuaikan KedaiStock.
func TestStockOpnameUsecase_Create_CreatesADJMutations(t *testing.T) {
	db := setupStockOpnameTestDB()
	defer func() { sqlDB, _ := db.DB(); sqlDB.Close() }()
	uc := NewStockOpnameUsecase(db)

	// Bahan dengan KedaiStock 100.
	ing := &models.Ingredient{Name: "Biji Kopi", Unit: "gram", CurrentStock: 100, KedaiStock: 100, MinStock: 10, CostPerUnit: 200, OutletID: 1}
	require.NoError(t, db.Create(ing).Error)

	req := request.CreateStockOpnameRequest{
		PeriodFrom: "2026-12-01",
		PeriodTo:   "2026-12-02",
		Notes:      "Opname bulanan",
		Items: []request.StockOpnameItemInput{
			{IngredientID: ing.ID, PhysicalStock: 120}, // selisih +20 (ADJ_ADD)
		},
	}

	opname, err := uc.Create(req, 1, 1)
	require.NoError(t, err)
	assert.Len(t, opname.Items, 1)
	assert.Equal(t, float64(20), opname.Items[0].Difference)

	// Mutasi ADJ_ADD harus dibuat.
	var muts []models.StockMutation
	require.NoError(t, db.Where("reference_id = ? AND ingredient_id = ?", fmt.Sprintf("opname:%d", opname.ID), ing.ID).Find(&muts).Error)
	assert.Len(t, muts, 1)
	assert.Equal(t, "ADJ_ADD", muts[0].Type)
	assert.Equal(t, float64(20), muts[0].Quantity)

	// KedaiStock harus bertambah 20 → 120.
	var ingCheck models.Ingredient
	require.NoError(t, db.First(&ingCheck, ing.ID).Error)
	assert.InDelta(t, 120.0, ingCheck.KedaiStock, 0.01)
}
