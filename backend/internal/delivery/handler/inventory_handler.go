package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"singgah-pos-backend/internal/delivery/request"
	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
)

type InventoryHandler struct {
	inventoryUsecase *usecase.InventoryUsecase
}

func NewInventoryHandler(inventoryUsecase *usecase.InventoryUsecase) *InventoryHandler {
	return &InventoryHandler{inventoryUsecase: inventoryUsecase}
}

func (h *InventoryHandler) GetIngredients(c *gin.Context) {
	ingredients, err := h.inventoryUsecase.GetIngredients(getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch ingredients"})
		return
	}

	c.JSON(http.StatusOK, ingredients)
}

// GetValuation handles GET /api/inventory/valuation — nilai persediaan per
// lokasi (gudang & kedai) memakai harga terakhir yang diinput.
func (h *InventoryHandler) GetValuation(c *gin.Context) {
	result, err := h.inventoryUsecase.GetValuation(getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghitung nilai persediaan"})
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetValuationReconciliation handles GET /api/inventory/valuation/reconciliation.
func (h *InventoryHandler) GetValuationReconciliation(c *gin.Context) {
	result, err := h.inventoryUsecase.GetValuationReconciliation(getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

// AdjustValuation handles POST /api/inventory/valuation/adjust — KHUSUS OWNER.
// Penyesuaian mengubah saldo buku besar, jadi tidak boleh dilakukan manajer
// walau modul psak-reports-nya "Kelola".
func (h *InventoryHandler) AdjustValuation(c *gin.Context) {
	role := strings.ToLower(strings.TrimSpace(c.GetString("user_role")))
	if role != "owner" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Penyesuaian nilai persediaan hanya dapat dilakukan Pemilik"})
		return
	}
	var req request.AdjustValuationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format permintaan tidak valid"})
		return
	}
	result, err := h.inventoryUsecase.AdjustValuation(auditActorFrom(c), usecase.AdjustmentInput{
		OutletID:       getOutletID(c),
		TargetValue:    req.TargetValue,
		Reason:         req.Reason,
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *InventoryHandler) GetLowStockAlerts(c *gin.Context) {
	alerts, err := h.inventoryUsecase.GetLowStockAlerts(getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch low stock alerts"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"count":  len(alerts),
		"alerts": alerts,
	})
}

func (h *InventoryHandler) CreateIngredient(c *gin.Context) {
	var req request.CreateIngredientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	// Hitung current_stock dari dual-location jika diisi
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	warehouseStock := req.WarehouseStock
	kedaiStock := req.KedaiStock
	currentStock := req.CurrentStock
	if warehouseStock > 0 || kedaiStock > 0 {
		currentStock = warehouseStock + kedaiStock
	} else if currentStock > 0 {
		// backward-compat: stok lama diasumsikan semua di kedai
		kedaiStock = currentStock
	}

	ingredient := &entity.Ingredient{
		Name:             req.Name,
		Category:         req.Category,
		Unit:             req.Unit,
		PurchaseUnit:     req.PurchaseUnit,
		PurchaseUnitSize: req.PurchaseUnitSize,
		CurrentStock:     currentStock,
		WarehouseStock:   warehouseStock,
		KedaiStock:       kedaiStock,
		MinStock:         req.MinStock,
		CostPerUnit:      req.CostPerUnit,
	}

	result, err := h.inventoryUsecase.CreateIngredient(ingredient, getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create ingredient"})
		return
	}

	c.JSON(http.StatusCreated, result)
}

func (h *InventoryHandler) UpdateIngredient(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ingredient ID"})
		return
	}

	var req request.UpdateIngredientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	if err := h.inventoryUsecase.UpdateIngredientWithActor(auditActorFrom(c), uint(id), req.Name, req.Category, req.Unit, req.PurchaseUnit, req.PurchaseUnitSize, req.CostPerUnit, req.MinStock, getOutletID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update ingredient"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ingredient updated successfully"})
}

func (h *InventoryHandler) DeleteIngredient(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ingredient ID"})
		return
	}

	if err := h.inventoryUsecase.DeleteIngredient(uint(id), getOutletID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete ingredient"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ingredient deleted successfully"})
}

func (h *InventoryHandler) GetStockHistory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ingredient ID"})
		return
	}

	// Filter riwayat per outlet agar tidak bocor data antar outlet (multi-outlet).
	outletRaw, _ := c.Get("outlet_id")
	oid, _ := outletRaw.(uint)

	history, err := h.inventoryUsecase.GetStockHistory(uint(id), oid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch stock history"})
		return
	}

	c.JSON(http.StatusOK, history)
}

func (h *InventoryHandler) UpdateStock(c *gin.Context) {
	var req request.StockMutationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input"})
		return
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Zero Trust Input Validation: kuantitas mutasi harus berupa skalar positif (> 0).
	// Arah pergerakan stok (inflow/outflow) sepenuhnya dikendalikan oleh req.Type.
	if req.Quantity <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Kuantitas mutasi harus lebih besar dari 0"})
		return
	}

	quantity := req.Quantity

	location := req.Location
	if location == "" {
		location = "kedai"
	}

	if err := h.inventoryUsecase.UpdateStockWithLocation(
		req.IngredientID,
		req.Type,
		quantity,
		req.Notes,
		req.IsPurchase,
		req.UpdateMasterPrice,
		req.NewCostPerUnit,
		req.PaymentMethod,
		location,
		idempotencyKeyFromHeader(c),
		getOutletID(c),
	); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update stock"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Stock updated successfully"})
}

// TransferStock handles POST /inventory/transfer
// Memindahkan stok dari gudang ↔ kedai secara atomik.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (h *InventoryHandler) TransferStock(c *gin.Context) {
	var req request.TransferStockRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid input: " + err.Error()})
		return
	}

	from := req.FromLocation
	to := req.ToLocation
	if from == "" {
		from = "warehouse"
	}
	if to == "" {
		to = "kedai"
	}

	if err := h.inventoryUsecase.TransferStock(
		req.IngredientID,
		req.Quantity,
		from,
		to,
		req.Notes,
		idempotencyKeyFromHeader(c),
		getOutletID(c),
	); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Transfer stok berhasil"})
}

func parseDate(dateStr string) time.Time {
	if dateStr == "" {
		return time.Now()
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, dateStr, time.Local); err == nil {
			return t
		}
	}
	return time.Now()
}
