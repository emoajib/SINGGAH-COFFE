package entity

import "time"

// Vetted by AI - Manual Review Required by Senior Engineer/Manager

type Ingredient struct {
	ID               uint
	Name             string
	Category         string
	Unit             string
	PurchaseUnit     string
	PurchaseUnitSize float64
	CurrentStock     float64 // Total stok (warehouse_stock + kedai_stock) untuk backward compatibility
	WarehouseStock   float64 // Stok penyimpanan gudang utama
	KedaiStock       float64 // Stok operasional meja bar barista
	MinStock         float64
	CostPerUnit      float64
	CostUpdatedAt    *time.Time
	OutletID         uint
}

type IngredientResponse struct {
	ID               uint    `json:"id"`
	Name             string  `json:"name"`
	Category         string  `json:"category"`
	Unit             string  `json:"unit"`
	PurchaseUnit     string  `json:"purchase_unit"`
	PurchaseUnitSize float64 `json:"purchase_unit_size"`
	CurrentStock     float64 `json:"current_stock"`
	WarehouseStock   float64 `json:"warehouse_stock"`
	KedaiStock       float64 `json:"kedai_stock"`
	MinStock         float64    `json:"min_stock"`
	CostPerUnit      float64    `json:"cost_per_unit"`
	CostUpdatedAt    *time.Time `json:"cost_updated_at"`
}

func (i *Ingredient) ToResponse() IngredientResponse {
	return IngredientResponse{
		ID:               i.ID,
		Name:             i.Name,
		Category:         i.Category,
		Unit:             i.Unit,
		PurchaseUnit:     i.PurchaseUnit,
		PurchaseUnitSize: i.PurchaseUnitSize,
		CurrentStock:     i.CurrentStock,
		WarehouseStock:   i.WarehouseStock,
		KedaiStock:       i.KedaiStock,
		MinStock:         i.MinStock,
		CostPerUnit:      i.CostPerUnit,
		CostUpdatedAt:    i.CostUpdatedAt,
	}
}

// IngredientValuation adalah satu baris nilai persediaan per bahan.
// Nilai = stok lokasi x harga per satuan terakhir yang diinput (bukan moving
// average). Dipakai endpoint GET /api/inventory/valuation.
type IngredientValuation struct {
	ID               uint       `json:"ingredient_id"`
	Name             string     `json:"name"`
	Unit             string     `json:"unit"`
	WarehouseStock   float64    `json:"warehouse_stock"`
	KedaiStock       float64    `json:"kedai_stock"`
	CostPerUnit      float64    `json:"cost_per_unit"`
	CostUpdatedAt    *time.Time `json:"cost_updated_at"`
	WarehouseValue   float64    `json:"warehouse_value"`
	KedaiValue       float64    `json:"kedai_value"`
	TotalValue       float64    `json:"total_value"`
	MissingCost      bool       `json:"missing_cost"`
	NegativeStock    bool       `json:"negative_stock"`
}

// StockValuation adalah ringkasan nilai persediaan satu outlet.
type StockValuation struct {
	AsOf             string                `json:"as_of"`
	PriceBasis       string                `json:"price_basis"`
	Currency         string                `json:"currency"`
	WarehouseValue   float64               `json:"warehouse_value"`
	KedaiValue       float64               `json:"kedai_value"`
	TotalValue       float64               `json:"total_value"`
	MissingCostCount int                   `json:"missing_cost_count"`
	NegativeStockCount int                 `json:"negative_stock_count"`
	Items            []IngredientValuation `json:"items"`
}

// ValuationReconciliation membandingkan saldo buku besar 1103 Persediaan
// dengan nilai fisik persediaan (stok x harga terakhir).
//
// BUG-045: stock opname sebelumnya hanya mengubah stok fisik tanpa jurnal,
// sehingga saldo 1103 tidak pernah sama dengan fisik. Endpoint ini membuat
// selisih itu terlihat dan dapat disesuaikan oleh owner.
type ValuationReconciliation struct {
	OutletID      uint    `json:"outlet_id"`
	AsOf          string  `json:"as_of"`
	AccountCode   string  `json:"account_code"`
	AccountName   string  `json:"account_name"`
	AccountFound  bool    `json:"account_found"`
	BookValue     float64 `json:"book_value"`
	PhysicalValue float64 `json:"physical_value"`
	Difference    float64 `json:"difference"`
	Tolerance     float64 `json:"tolerance"`
	NeedsAdjust   bool    `json:"needs_adjustment"`
	Status        string  `json:"status"`
	Note          string  `json:"note"`
}

// ValuationAdjustmentResult adalah hasil penyesuaian saldo 1103 ke nilai fisik.
type ValuationAdjustmentResult struct {
	OutletID       uint    `json:"outlet_id"`
	BookValueBefore float64 `json:"book_value_before"`
	TargetValue    float64 `json:"target_value"`
	Adjustment     float64 `json:"adjustment"`
	BookValueAfter float64 `json:"book_value_after"`
	EntryNumber    string  `json:"entry_number,omitempty"`
	Created        bool    `json:"created"`
	Message        string  `json:"message"`
}
