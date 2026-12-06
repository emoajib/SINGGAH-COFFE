package postgres

import (
	"fmt"
	"math"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ingredientRepository struct {
	db *gorm.DB
}

func NewIngredientRepository(db *gorm.DB) *ingredientRepository {
	return &ingredientRepository{db: db}
}

func (r *ingredientRepository) FindByID(id uint) (*entity.Ingredient, error) {
	var m models.Ingredient
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return toDomainIngredient(&m), nil
}

func (r *ingredientRepository) FindByIDForUpdate(id uint) (*entity.Ingredient, error) {
	var m models.Ingredient
	if err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&m, id).Error; err != nil {
		return nil, err
	}
	return toDomainIngredient(&m), nil
}

func (r *ingredientRepository) FindAll(outletID ...uint) ([]entity.Ingredient, error) {
	tx := r.db
	tx = scopeOutlet(tx, "ingredients", outletID...)
	var ms []models.Ingredient
	if err := tx.Find(&ms).Error; err != nil {
		return nil, err
	}
	result := make([]entity.Ingredient, len(ms))
	for i, m := range ms {
		result[i] = *toDomainIngredient(&m)
	}
	return result, nil
}

func (r *ingredientRepository) Create(ingredient *entity.Ingredient) error {
	m := toModelIngredient(ingredient)
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	ingredient.ID = m.ID
	return nil
}

func (r *ingredientRepository) Update(ingredient *entity.Ingredient) error {
	return r.db.Model(&models.Ingredient{}).Where("id = ?", ingredient.ID).Updates(map[string]interface{}{
		"name":               ingredient.Name,
		"category":           ingredient.Category,
		"unit":               ingredient.Unit,
		"purchase_unit":      ingredient.PurchaseUnit,
		"purchase_unit_size": ingredient.PurchaseUnitSize,
		"cost_per_unit":      ingredient.CostPerUnit,
		"min_stock":          ingredient.MinStock,
	}).Error
}

func (r *ingredientRepository) UpdateStock(id uint, newStock float64) error {
	return r.db.Model(&models.Ingredient{}).Where("id = ?", id).Update("current_stock", newStock).Error
}

func (r *ingredientRepository) UpdateStockAtomic(id uint, delta float64, operator string) error {
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	absDelta := math.Abs(delta)
	expr := gorm.Expr("current_stock + ?", absDelta)
	if operator == "sub" {
		expr = gorm.Expr("current_stock - ?", absDelta)
	}
	return r.db.Model(&models.Ingredient{}).Where("id = ?", id).UpdateColumn("current_stock", expr).Error
}

// UpdateStockAtomicByLocation updates warehouse_stock or kedai_stock atomically.
// location: "warehouse" → column warehouse_stock, "kedai" → column kedai_stock.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *ingredientRepository) UpdateStockAtomicByLocation(id uint, delta float64, operator string, location string) error {
	col := "kedai_stock"
	if location == "warehouse" {
		col = "warehouse_stock"
	}
	absDelta := math.Abs(delta)
	colExpr := gorm.Expr(col+" + ?", absDelta)
	totalExpr := gorm.Expr("current_stock + ?", absDelta)
	if operator == "sub" {
		colExpr = gorm.Expr(col+" - ?", absDelta)
		totalExpr = gorm.Expr("current_stock - ?", absDelta)
	}
	return r.db.Model(&models.Ingredient{}).Where("id = ?", id).Updates(map[string]interface{}{
		col:            colExpr,
		"current_stock": totalExpr,
	}).Error
}

// UpdateStockAtomicGuarded menolak sub yang membuat current_stock negatif.
func (r *ingredientRepository) UpdateStockAtomicGuarded(id uint, delta float64, operator string) error {
	absDelta := math.Abs(delta)
	if operator != "sub" {
		return r.UpdateStockAtomic(id, absDelta, operator)
	}
	res := r.db.Model(&models.Ingredient{}).Where("id = ? AND current_stock >= ?", id, absDelta).
		UpdateColumn("current_stock", gorm.Expr("current_stock - ?", absDelta))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("stok bahan tidak cukup")
	}
	return nil
}

// UpdateStockAtomicByLocationGuarded menolak sub yang membuat stok lokasi negatif.
func (r *ingredientRepository) UpdateStockAtomicByLocationGuarded(id uint, delta float64, operator string, location string) error {
	col := "kedai_stock"
	if location == "warehouse" {
		col = "warehouse_stock"
	}
	absDelta := math.Abs(delta)
	if operator != "sub" {
		return r.UpdateStockAtomicByLocation(id, absDelta, operator, location)
	}
	res := r.db.Model(&models.Ingredient{}).Where("id = ? AND "+col+" >= ?", id, absDelta).
		Updates(map[string]interface{}{
			col:            gorm.Expr(col+" - ?", absDelta),
			"current_stock": gorm.Expr("current_stock - ?", absDelta),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("stok %s tidak cukup", location)
	}
	return nil
}

func (r *ingredientRepository) UpdateCostPerUnit(id uint, cost float64) error {
	// cost_updated_at menandai kapan harga terakhir diubah; dipakai UI nilai
	// persediaan untuk menyatakan "harga terakhir" secara jujur.
	return r.db.Model(&models.Ingredient{}).Where("id = ?", id).Updates(map[string]interface{}{
		"cost_per_unit":   cost,
		"cost_updated_at": time.Now(),
	}).Error
}

// TouchCostUpdatedAt menandai harga bahan berubah saat update lewat form bahan.
func (r *ingredientRepository) TouchCostUpdatedAt(id uint) error {
	return r.db.Model(&models.Ingredient{}).Where("id = ?", id).
		Update("cost_updated_at", time.Now()).Error
}

// FindValuation mengambil data mentah nilai persediaan dalam SATU query
// (shared hosting: hindari N+1 / loop per bahan).
// withCostUpdatedAt=false dipakai bila migrasi kolom belum terpasang.
func (r *ingredientRepository) FindValuation(outletID uint, withCostUpdatedAt bool) ([]entity.IngredientValuation, error) {
	cols := "id, name, unit, warehouse_stock, kedai_stock, cost_per_unit"
	if withCostUpdatedAt {
		cols += ", cost_updated_at"
	}
	var out []entity.IngredientValuation
	err := r.db.Table("ingredients").
		Select(cols).
		Where("deleted_at IS NULL").
		Where("outlet_id = ?", outletID).
		Order("name ASC").
		Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ingredientRepository) Delete(id uint) error {
	return r.db.Delete(&models.Ingredient{}, id).Error
}

func (r *ingredientRepository) CountLowStock(outletID ...uint) (int64, error) {
	tx := r.db.Model(&models.Ingredient{}).Where("current_stock <= min_stock")
	tx = scopeOutlet(tx, "ingredients", outletID...)
	var count int64
	err := tx.Count(&count).Error
	return count, err
}

func (r *ingredientRepository) FindLowStock(limit int, outletID ...uint) ([]entity.Ingredient, error) {
	tx := r.db.Where("current_stock <= min_stock")
	tx = scopeOutlet(tx, "ingredients", outletID...)
	var ms []models.Ingredient
	if err := tx.Limit(limit).Find(&ms).Error; err != nil {
		return nil, err
	}
	result := make([]entity.Ingredient, len(ms))
	for i, m := range ms {
		result[i] = *toDomainIngredient(&m)
	}
	return result, nil
}

func toDomainIngredient(m *models.Ingredient) *entity.Ingredient {
	return &entity.Ingredient{
		ID:               m.ID,
		Name:             m.Name,
		Category:         m.Category,
		Unit:             m.Unit,
		PurchaseUnit:     m.PurchaseUnit,
		PurchaseUnitSize: m.PurchaseUnitSize,
		CurrentStock:     m.CurrentStock,
		WarehouseStock:   m.WarehouseStock,
		KedaiStock:       m.KedaiStock,
		MinStock:         m.MinStock,
		CostPerUnit:      m.CostPerUnit,
		CostUpdatedAt:    m.CostUpdatedAt,
		OutletID:         m.OutletID,
	}
}

func toModelIngredient(e *entity.Ingredient) *models.Ingredient {
	return &models.Ingredient{
		Name:             e.Name,
		Category:         e.Category,
		Unit:             e.Unit,
		PurchaseUnit:     e.PurchaseUnit,
		PurchaseUnitSize: e.PurchaseUnitSize,
		CurrentStock:     e.CurrentStock,
		WarehouseStock:   e.WarehouseStock,
		KedaiStock:       e.KedaiStock,
		MinStock:         e.MinStock,
		CostPerUnit:      e.CostPerUnit,
		OutletID:         e.OutletID,
	}
}
