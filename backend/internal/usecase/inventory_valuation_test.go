package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"

	"github.com/stretchr/testify/assert"
)

// BUG-044: nilai persediaan = stok lokasi x harga terakhir, dipisah gudang/kedai.
func TestBUG044_SummarizeValuation(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	items := []entity.IngredientValuation{
		{ID: 1, Name: "Susu", Unit: "ml", WarehouseStock: 1000, KedaiStock: 500, CostPerUnit: 22},
		{ID: 2, Name: "Gula", Unit: "gram", WarehouseStock: 0, KedaiStock: 0, CostPerUnit: 15},
		{ID: 3, Name: "Kopi", Unit: "gram", WarehouseStock: 200, KedaiStock: -50, CostPerUnit: 100},
		{ID: 4, Name: "Cup", Unit: "pcs", WarehouseStock: 10, KedaiStock: 5, CostPerUnit: 0},
	}

	res := SummarizeValuation(items, now)

	assert.Equal(t, 1000.0*22+200*100, res.WarehouseValue)
	assert.Equal(t, 500.0*22+(-50)*100, res.KedaiValue)
	assert.Equal(t, res.WarehouseValue+res.KedaiValue, res.TotalValue)
	assert.Equal(t, 1, res.MissingCostCount)
	assert.Equal(t, 1, res.NegativeStockCount)
	assert.Equal(t, "last_input_cost", res.PriceBasis)
	assert.Equal(t, "IDR", res.Currency)
	assert.Len(t, res.Items, 4)

	// Split per bahan harus konsisten.
	for _, it := range res.Items {
		assert.InDelta(t, it.WarehouseValue+it.KedaiValue, it.TotalValue, 0.0001)
	}

	// Bahan tanpa harga tetap tampil (tidak dihilangkan diam-diam).
	assert.True(t, res.Items[3].MissingCost)
	assert.Equal(t, 0.0, res.Items[3].TotalValue)
}

// Stok nol tidak boleh menimbulkan peringatan palsu.
func TestBUG044_ZeroStockNoWarnings(t *testing.T) {
	res := SummarizeValuation([]entity.IngredientValuation{
		{ID: 1, Name: "Susu", WarehouseStock: 0, KedaiStock: 0, CostPerUnit: 22},
	}, time.Now())
	assert.Equal(t, 0.0, res.TotalValue)
	assert.Equal(t, 0, res.MissingCostCount)
	assert.Equal(t, 0, res.NegativeStockCount)
}
