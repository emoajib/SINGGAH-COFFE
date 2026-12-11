package request

type LoginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type RegisterRequest struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=5"`
	Role     string `json:"role" binding:"required,oneof=owner manager cashier"`
	OutletID uint   `json:"outlet_id"` // 0 = all outlets (owner)
}

type UpdateProfileRequest struct {
	Name  string `json:"name" binding:"required"`
	Email string `json:"email" binding:"required,email"`
}

type UpdateUserRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email" binding:"omitempty,email"`
	Role     string `json:"role" binding:"omitempty,oneof=owner manager cashier"`
	Password string `json:"password"`
	OutletID *uint  `json:"outlet_id"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=5"`
}

type CreateProductRequest struct {
	Name        string  `json:"name" binding:"required"`
	Category    string  `json:"category" binding:"required"`
	Price       float64 `json:"price" binding:"required,gte=0"`
	Stock       int     `json:"stock" binding:"gte=0"`
	Sku         string  `json:"sku" binding:"required"`
	Description string  `json:"description"`
	ImageURL    string  `json:"image_url"`
	Recipe      []struct {
		IngredientID uint    `json:"ingredient_id" binding:"required"`
		Quantity     float64 `json:"quantity" binding:"required,gt=0"`
	} `json:"recipe"`
}

type UpdateProductRequest struct {
	Name        string  `json:"name" binding:"required"`
	Category    string  `json:"category" binding:"required"`
	Price       float64 `json:"price" binding:"required,gte=0"`
	Stock       int     `json:"stock" binding:"gte=0"`
	Sku         string  `json:"sku"`
	Description string  `json:"description"`
	ImageURL    string  `json:"image_url"`
	Recipe      []struct {
		IngredientID uint    `json:"ingredient_id" binding:"required"`
		Quantity     float64 `json:"quantity" binding:"required,gt=0"`
	} `json:"recipe"`
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CreateOrderRequest struct {
	OrderNumber      string `json:"order_number"`
	PaymentMethod    string `json:"payment_method" binding:"required"`
	CashierName      string `json:"cashier_name"`
	CustomerEmail    string `json:"customer_email"`
	CustomerName     string `json:"customer_name"`
	CustomerPhone    string `json:"customer_phone"`
	PreparationNotes string `json:"preparation_notes"`
	Items            []struct {
		ProductID uint `json:"product_id" binding:"required"`
		Quantity  int  `json:"quantity" binding:"required,gt=0"`
	} `json:"items" binding:"required,min=1"`
}

type UpdateKitchenStatusRequest struct {
	KitchenStatus    string `json:"kitchen_status" binding:"required,oneof=queued preparing ready served"`
	PreparationNotes string `json:"preparation_notes"`
}

type CreateIngredientRequest struct {
	Name             string  `json:"name" binding:"required"`
	Category         string  `json:"category"`
	Unit             string  `json:"unit" binding:"required"`
	PurchaseUnit     string  `json:"purchase_unit"`
	PurchaseUnitSize float64 `json:"purchase_unit_size" binding:"gte=0"`
	CurrentStock     float64 `json:"current_stock" binding:"gte=0"`
	WarehouseStock   float64 `json:"warehouse_stock" binding:"gte=0"` // Stok awal di gudang
	KedaiStock       float64 `json:"kedai_stock" binding:"gte=0"`     // Stok awal di kedai
	MinStock         float64 `json:"min_stock" binding:"gte=0"`
	CostPerUnit      float64 `json:"cost_per_unit" binding:"required,gt=0"`
}

type UpdateIngredientRequest struct {
	Name             string  `json:"name" binding:"required"`
	Category         string  `json:"category"`
	Unit             string  `json:"unit" binding:"required"`
	PurchaseUnit     string  `json:"purchase_unit"`
	PurchaseUnitSize float64 `json:"purchase_unit_size" binding:"gte=0"`
	MinStock         float64 `json:"min_stock" binding:"gte=0"`
	CostPerUnit      float64 `json:"cost_per_unit" binding:"required,gt=0"`
}

// AdjustValuationRequest adalah permintaan penyesuaian saldo 1103 Persediaan
// agar sama dengan nilai fisik (BUG-045). TargetValue opsional: bila kosong,
// dipakai nilai fisik hasil valuation.
type AdjustValuationRequest struct {
	TargetValue    *float64 `json:"target_value"`
	Reason         string   `json:"reason"`
	IdempotencyKey string   `json:"idempotency_key"`
}

type StockMutationRequest struct {
	IngredientID      uint    `json:"ingredient_id" binding:"required"`
	Type              string  `json:"type" binding:"required,oneof=IN OUT ADJ ADJ_ADD ADJ_SUB TRANSFER"`
	Location          string  `json:"location"` // warehouse, kedai
	Quantity          float64 `json:"quantity" binding:"required,gt=0"`
	Notes             string  `json:"notes"`
	IsPurchase        bool    `json:"is_purchase"`
	UpdateMasterPrice bool    `json:"update_master_price"`
	NewCostPerUnit    float64 `json:"new_cost_per_unit"`
	PaymentMethod     string  `json:"payment_method" binding:"omitempty,oneof=Cash QRIS Lainnya"`
}

type TransferStockRequest struct {
	IngredientID uint    `json:"ingredient_id" binding:"required"`
	Quantity     float64 `json:"quantity" binding:"required,gt=0"`
	FromLocation string  `json:"from_location"` // "warehouse" atau "kedai" (default: "warehouse")
	ToLocation   string  `json:"to_location"`   // "warehouse" atau "kedai" (default: "kedai")
	Notes        string  `json:"notes"`
}

// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
type CreateExpenseRequest struct {
	Title         string  `json:"title" binding:"required"`
	Amount        float64 `json:"amount" binding:"required,gt=0"`
	Category      string  `json:"category" binding:"required"`
	CostType      string  `json:"cost_type" binding:"omitempty,oneof=fixed variable"`
	PaymentMethod string  `json:"payment_method" binding:"omitempty,oneof=Cash QRIS Lainnya"`
	Date          string  `json:"date" binding:"required"`
	Description   string  `json:"description"`
	Notes         string  `json:"notes"`
	ProofURL      string  `json:"proof_url"`
}

// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
type UpdateCostTypeRequest struct {
	CostType string `json:"cost_type" binding:"required,oneof=fixed variable"`
}

type UpdateSettingsRequest struct {
	Key   string `json:"key" binding:"required"`
	Value string `json:"value"`
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type OpenCashRegisterRequest struct {
	OpeningAmount float64 `json:"opening_amount" binding:"gte=0"`
	Notes         string  `json:"notes"`
}

type UpdateCashRegisterRequest struct {
	Notes string `json:"notes"`
}

type CloseCashRegisterRequest struct {
	ClosingAmount float64 `json:"closing_amount" binding:"gte=0"`
}

// Buku Kas (owner-only)
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CreateCashBookRequest struct {
	Date         string  `json:"date" binding:"required"`
	Method       string  `json:"method" binding:"required,oneof=Cash QRIS Lainnya Transfer"`
	Type         string  `json:"type" binding:"required,oneof=income expense"`
	SubType      string  `json:"sub_type"` // "" | "investor_capital" | "investor_loan" | "loan_payment"
	InvestorName string  `json:"investor_name"`
	Category     string  `json:"category"` // "" | "Bahan Baku" | "Gaji & Upah" | "Operasional" | "Kasbon" | "Bagi Hasil Owner" | "Lainnya"
	Amount       float64 `json:"amount" binding:"required,gt=0"`
	Description  string  `json:"description"`
	Reference    string  `json:"reference"`
}

type UpdateCashBookRequest struct {
	Date         string  `json:"date" binding:"required"`
	Method       string  `json:"method" binding:"required,oneof=Cash QRIS Lainnya Transfer"`
	Type         string  `json:"type" binding:"required,oneof=income expense"`
	SubType      string  `json:"sub_type"`
	InvestorName string  `json:"investor_name"`
	Category     string  `json:"category"` // "" | "Bahan Baku" | "Gaji & Upah" | "Operasional" | "Kasbon" | "Bagi Hasil Owner" | "Lainnya"
	Amount       float64 `json:"amount" binding:"required,gt=0"`
	Description  string  `json:"description"`
	Reference    string  `json:"reference"`
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type ExchangeCashRequest struct {
	FromMethod  string  `json:"from_method" binding:"required,oneof=Cash QRIS Lainnya Transfer"`
	ToMethod    string  `json:"to_method" binding:"required,oneof=Cash QRIS Lainnya Transfer"`
	Amount      float64 `json:"amount" binding:"required,gt=0"`
	Date        string  `json:"date"`
	Description string  `json:"description"`
}

type ProductionTargetInput struct {
	ProductID uint    `json:"product_id" binding:"required"`
	TargetCup float64 `json:"target_cup" binding:"gte=0"`
}

type SaveProductionTargetsRequest struct {
	PeriodDays int                     `json:"period_days"`
	Targets    []ProductionTargetInput `json:"targets"`
}

type StockOpnameItemInput struct {
	IngredientID  uint    `json:"ingredient_id" binding:"required"`
	PhysicalStock float64 `json:"physical_stock" binding:"gte=0"`
	Note          string  `json:"note"`
}

type CreateStockOpnameRequest struct {
	PeriodFrom string                 `json:"period_from" binding:"required"`
	PeriodTo   string                 `json:"period_to" binding:"required"`
	Notes      string                 `json:"notes"`
	Items      []StockOpnameItemInput `json:"items" binding:"required,min=1"`
}

// PSAK — Chart of Accounts
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CreateAccountRequest struct {
	Code          string `json:"code" binding:"required"`
	Name          string `json:"name" binding:"required"`
	Type          string `json:"type" binding:"required"`
	ParentID      *uint  `json:"parent_id"`
	Level         int    `json:"level"`
	IsHeader      bool   `json:"is_header"`
	IsContra      bool   `json:"is_contra"`
	NormalBalance string `json:"normal_balance"`
	Description   string `json:"description"`
}

type UpdateAccountRequest struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Type          string `json:"type"`
	ParentID      *uint  `json:"parent_id"`
	Level         *int   `json:"level"`
	IsHeader      *bool  `json:"is_header"`
	IsContra      *bool  `json:"is_contra"`
	NormalBalance string `json:"normal_balance"`
	IsActive      *bool  `json:"is_active"`
	Description   string `json:"description"`
}

// PSAK Journal Entry requests
type CreateJournalRequest struct {
	Date        string                     `json:"date" binding:"required"`
	Description string                     `json:"description" binding:"required"`
	SourceType  string                     `json:"source_type"`
	SourceID    *uint                      `json:"source_id"`
	Items       []CreateJournalItemRequest `json:"items" binding:"required,min=2"`
}

type CreateJournalItemRequest struct {
	AccountID   uint   `json:"account_id" binding:"required"`
	AccountCode string `json:"account_code" binding:"required"`
	AccountName string `json:"account_name" binding:"required"`
	Debit       int64  `json:"debit"`
	Credit      int64  `json:"credit"`
	Description string `json:"description"`
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type CreateCashbonRequest struct {
	PersonID      uint    `json:"person_id"`
	RecipientType string  `json:"recipient_type"`
	BaristaName   string  `json:"barista_name" binding:"required"`
	Amount        float64 `json:"amount" binding:"required,gt=0"`
	CashbonDate   string  `json:"cashbon_date"`
	PaymentMethod string  `json:"payment_method"`
	Reason        string  `json:"reason"`
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type UpdateCashbonRequest struct {
	PersonID      uint    `json:"person_id"`
	RecipientType string  `json:"recipient_type"`
	BaristaName   string  `json:"barista_name"`
	Amount        float64 `json:"amount"`
	CashbonDate   string  `json:"cashbon_date"`
	PaymentMethod string  `json:"payment_method"`
	Reason        string  `json:"reason"`
}

// Self-Order Public Request DTOs — Zero Client Trust
// Price is deliberately omitted: server recalculates all prices directly from database
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type PublicOrderItemRequest struct {
	ProductID uint   `json:"product_id" binding:"required,gt=0"`
	Quantity  int    `json:"quantity" binding:"required,gt=0,lte=50"`
	Notes     string `json:"notes" binding:"omitempty,max=100"`
}

type PublicCreateOrderRequest struct {
	CustomerName  string                   `json:"customer_name" binding:"required,min=2,max=40"`
	CustomerPhone string                   `json:"customer_phone" binding:"omitempty,max=20"`
	Notes         string                   `json:"notes" binding:"omitempty,max=255"`
	Items         []PublicOrderItemRequest `json:"items" binding:"required,min=1,max=20,dive"`
}
