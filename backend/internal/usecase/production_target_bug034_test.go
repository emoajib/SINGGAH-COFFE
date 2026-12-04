package usecase

import (
	"testing"

	"singgah-pos-backend/internal/domain/entity"

	"github.com/stretchr/testify/assert"
)

// BUG-034 regression: estimasi biaya belanja harus memakai jumlah satuan beli
// yang dibulatkan ke atas (rounded × size × cost/unit), bukan defisit murni.
func TestBUG034_EstimatedCostUsesRoundedPurchaseUnit(t *testing.T) {
	uc := &ProductionTargetUsecase{}

	ingMap := map[uint]entity.Ingredient{
		1: {ID: 1, Name: "Arabika", Unit: "gram", CostPerUnit: 240},
		2: {ID: 2, Name: "MADU", Unit: "gram", CostPerUnit: 160},
		3: {ID: 3, Name: "Sedotan", Unit: "pcs", CostPerUnit: 80},
	}

	agg := map[uint]*entity.RequirementIngredient{
		1: {
			IngredientID: 1, Name: "Arabika", Unit: "gram",
			CurrentStock: 1150, TotalNeeded: 1650,
			PurchaseUnit: "kg", PurchaseUnitSize: 1000, CostPerUnit: 240,
		},
		2: {
			IngredientID: 2, Name: "MADU", Unit: "gram",
			CurrentStock: 1120, TotalNeeded: 1200,
			PurchaseUnit: "kg", PurchaseUnitSize: 1000, CostPerUnit: 160,
		},
		3: {
			IngredientID: 3, Name: "Sedotan", Unit: "pcs",
			CurrentStock: 66, TotalNeeded: 350,
			PurchaseUnit: "pcs", PurchaseUnitSize: 1, CostPerUnit: 80,
		},
	}

	resp := uc.finalizeRequirements(nil, agg, ingMap, 10, 0)
	assert.NotNil(t, resp)

	byID := map[uint]entity.RequirementIngredient{}
	for _, i := range resp.Ingredients {
		byID[i.IngredientID] = i
	}

	// Arabika: defisit 500 g -> beli 1 kg -> biaya 1*1000*240 = 240000
	assert.Equal(t, 500.0, byID[1].DeficitQty)
	assert.Equal(t, 1.0, byID[1].RoundedPurchaseUnit)
	assert.Equal(t, 240000.0, byID[1].EstimatedCost)

	// MADU: defisit 80 g -> beli 1 kg -> biaya 1*1000*160 = 160000
	assert.Equal(t, 80.0, byID[2].DeficitQty)
	assert.Equal(t, 1.0, byID[2].RoundedPurchaseUnit)
	assert.Equal(t, 160000.0, byID[2].EstimatedCost)

	// Sedotan: defisit 284 pcs -> beli 284 pcs -> biaya 284*1*80 = 22720
	assert.Equal(t, 284.0, byID[3].DeficitQty)
	assert.Equal(t, 284.0, byID[3].RoundedPurchaseUnit)
	assert.Equal(t, 22720.0, byID[3].EstimatedCost)

	// Total estimasi = 240000 + 160000 + 22720
	assert.Equal(t, 422720.0, resp.TotalEstimatedCost)
}

// defisit 0 -> biaya 0, rounded 0
func TestBUG034_ZeroDeficitZeroCost(t *testing.T) {
	uc := &ProductionTargetUsecase{}
	ingMap := map[uint]entity.Ingredient{1: {ID: 1, Name: "X", Unit: "gram", CostPerUnit: 100}}
	agg := map[uint]*entity.RequirementIngredient{
		1: {IngredientID: 1, Name: "X", Unit: "gram", CurrentStock: 500, TotalNeeded: 300, PurchaseUnit: "kg", PurchaseUnitSize: 1000, CostPerUnit: 100},
	}
	resp := uc.finalizeRequirements(nil, agg, ingMap, 10, 0)
	assert.Equal(t, 0.0, resp.Ingredients[0].EstimatedCost)
	assert.Equal(t, 0.0, resp.Ingredients[0].RoundedPurchaseUnit)
}
