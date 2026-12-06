package models

import (
	"time"

	"gorm.io/gorm"
)

// BaseModel overrides gorm.Model to provide lowercase JSON tags for ID and other fields
type BaseModel struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time      `gorm:"index" json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type Outlet struct {
	BaseModel
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
	Code    string `json:"code" gorm:"unique"` // short code eg. "pusat", "cabang-a"
}

type User struct {
	BaseModel
	Name     string `json:"name"`
	Email    string `json:"email" gorm:"unique"`
	Password string `json:"-"`                          // Don't return password in JSON
	Role     string `json:"role"`                       // owner, manager, cashier
	OutletID uint   `json:"outlet_id" gorm:"default:0"` // 0 = all outlets (owner only)
}

type Product struct {
	BaseModel
	Name        string       `json:"name"`
	Category    string       `json:"category"`
	Price       float64      `json:"price"`
	Cost        float64      `json:"cost"`  // Calculated from recipe or manual
	Stock       int          `json:"stock"` // For direct items like cans/pastries
	Sku         string       `json:"sku" gorm:"unique"`
	Description string       `json:"description"`
	ImageURL    string       `json:"image_url"`
	Recipe      []RecipeItem `json:"recipe" gorm:"foreignKey:ProductID"`
}

type Ingredient struct {
	BaseModel
	Name             string  `json:"name"`
	Category         string  `json:"category"`           // Kopi, Susu, Pemanis, Kemasan, etc.
	Unit             string  `json:"unit"`               // gram, ml, pcs
	PurchaseUnit     string  `json:"purchase_unit"`      // kg, liter, gram, pcs
	PurchaseUnitSize float64 `json:"purchase_unit_size"` // isi per satuan beli (1000 gr/kg, 100 gr/pack)
	CurrentStock     float64 `json:"current_stock"`
	WarehouseStock   float64 `json:"warehouse_stock" gorm:"default:0"` // Stok penyimpanan gudang utama
	KedaiStock       float64 `json:"kedai_stock" gorm:"default:0"`     // Stok operasional meja bar barista
	MinStock         float64    `json:"min_stock"`
	CostPerUnit      float64    `json:"cost_per_unit"`
	CostUpdatedAt    *time.Time `json:"cost_updated_at"`
	OutletID         uint       `json:"outlet_id" gorm:"index"`
}

type ProductionTarget struct {
	BaseModel
	ProductID uint    `json:"product_id" gorm:"uniqueIndex:uq_product_outlet"`
	TargetCup float64 `json:"target_cup"`
	OutletID  uint    `json:"outlet_id" gorm:"uniqueIndex:uq_product_outlet;default:1"`
}

type StockOpname struct {
	BaseModel
	OutletID   uint              `json:"outlet_id" gorm:"index"`
	PeriodFrom time.Time         `json:"period_from"`
	PeriodTo   time.Time         `json:"period_to"`
	Notes      string            `json:"notes"`
	CreatedBy  uint              `json:"created_by"`
	Items      []StockOpnameItem `json:"items" gorm:"foreignKey:OpnameID"`
}

type StockOpnameItem struct {
	BaseModel
	OpnameID      uint       `json:"opname_id" gorm:"index"`
	IngredientID  uint       `json:"ingredient_id" gorm:"index"`
	Ingredient    Ingredient `json:"ingredient" gorm:"foreignKey:IngredientID"`
	SystemStock   float64    `json:"system_stock"`
	PhysicalStock float64    `json:"physical_stock"`
	Difference    float64    `json:"difference"`
	Unit          string     `json:"unit"`
	Note          string     `json:"note"`
}

type RecipeItem struct {
	BaseModel
	ProductID    uint       `json:"product_id"`
	IngredientID uint       `json:"ingredient_id"`
	Ingredient   Ingredient `json:"ingredient"`
	Quantity     float64    `json:"quantity"` // Amount needed for 1 product
}

type StockMutation struct {
	BaseModel
	IngredientID uint      `json:"ingredient_id" gorm:"index"`
	Type         string    `json:"type"` // IN (Purchase), OUT (Sales), ADJ, TRANSFER
	Location     string    `json:"location" gorm:"size:20;default:'kedai'"`
	FromLocation string    `json:"from_location" gorm:"size:20;default:''"`
	ToLocation   string    `json:"to_location" gorm:"size:20;default:''"`
	Quantity     float64   `json:"quantity"`
	ReferenceID  string    `json:"reference_id"` // PO Number or Order Number
	Notes        string    `json:"notes"`
	Date         time.Time `json:"date"`
	OutletID     uint      `json:"outlet_id" gorm:"index"`
	// C4: kunci idempotensi agar retry (webhook/sync offline) tidak menggandakan mutasi.
	// NULL diizinkan (mutasi lama/manual) — unique index MySQL & SQLite mengizinkan banyak NULL.
	IdempotencyKey *string `json:"idempotency_key" gorm:"size:191;uniqueIndex:ux_stock_mutations_idem"`
}

type Order struct {
	BaseModel
	OrderNumber string  `json:"order_number" gorm:"unique"`
	TotalAmount float64 `json:"total_amount"`
	// Porsi pajak & service charge yang terkandung dalam TotalAmount.
	// Disimpan saat order dibuat agar jurnal 2102/4102 konsisten di semua jalur
	// pelunasan (kasir, QRIS webhook) — BUG-015.
	TaxAmount     float64     `json:"tax_amount" gorm:"default:0"`
	ServiceAmount float64     `json:"service_amount" gorm:"default:0"`
	PaymentMethod string      `json:"payment_method"`      // Cash, QRIS, Transfer
	PaymentStatus string      `json:"payment_status"`      // Unpaid, Paid, Cancelled
	PaymentRef    string      `json:"payment_ref"`         // ID from Xendit/Midtrans
	Status        string      `json:"status" gorm:"index"` // Completed, Pending, Void
	UserID        uint        `json:"user_id"`
	CashierName   string      `json:"cashier_name"`
	OrderItems    []OrderItem `json:"items" gorm:"foreignKey:OrderID"`
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	OrderTime        time.Time  `json:"order_time" gorm:"index:idx_orders_outlet_time,priority:2;index"`
	OutletID         uint       `json:"outlet_id" gorm:"index:idx_orders_outlet_time,priority:1;index"`
	CustomerName     string     `json:"customer_name" gorm:"size:100;default:''"`
	QueueNumber      int        `json:"queue_number" gorm:"default:0;index:idx_orders_kitchen"`
	KitchenStatus    string     `json:"kitchen_status" gorm:"size:20;default:'queued';index:idx_orders_kitchen"`
	PreparationNotes string     `json:"preparation_notes" gorm:"type:text"`
	OrderSource      string     `json:"order_source" gorm:"type:varchar(20);default:'cashier';index"` // cashier, self_order
	IdempotencyKey   *string    `json:"idempotency_key" gorm:"size:191;uniqueIndex:ux_orders_idempotency"`
	CustomerPhone    string     `json:"customer_phone" gorm:"type:varchar(30);default:''"`
	TrackingToken    string     `json:"tracking_token" gorm:"type:varchar(64);index;default:''"`
	PickupCode       string     `json:"pickup_code" gorm:"type:varchar(10);default:''"`
	QueuedAt         *time.Time `json:"queued_at"`
	PreparingAt      *time.Time `json:"preparing_at"`
	ReadyAt          *time.Time `json:"ready_at"`
	ServedAt         *time.Time `json:"served_at"`
	// ShiftInstanceID mengikat order ke shift operasional (nullable untuk
	// kompatibilitas historis; order lama dihitung via segmentasi jam).
	ShiftInstanceID *uint `json:"shift_instance_id" gorm:"index"`
}

type OrderItem struct {
	BaseModel
	OrderID   uint    `json:"order_id" gorm:"index"`
	ProductID uint    `json:"product_id"`
	Product   Product `json:"product"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"` // Price at moment of sale
	Cost      float64 `json:"cost"`  // HPP at moment of sale (for P&L)
	Notes     string  `json:"notes" gorm:"type:varchar(100);default:''"`
}

type ProcessedWebhook struct {
	BaseModel
	WebhookID string `json:"webhook_id" gorm:"unique"`
	Status    string `json:"status"`
}

// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
type Expense struct {
	BaseModel
	Title         string    `json:"title"`
	Amount        float64   `json:"amount"`
	Category      string    `json:"category"`                           // Operational, Marketing, Maintenance
	CostType      string    `json:"cost_type" gorm:"default:fixed"`     // fixed, variable
	PaymentMethod string    `json:"payment_method" gorm:"default:Cash"` // Cash, QRIS, Lainnya
	Date          time.Time `json:"date" gorm:"index;index:idx_expenses_outlet_date"`
	Description   string    `json:"description"`
	Notes         string    `json:"notes"`
	ProofURL      string    `json:"proof_url" gorm:"type:varchar(500);default:''"`
	OutletID      uint      `json:"outlet_id" gorm:"index;index:idx_expenses_outlet_date"`
	// ShiftInstanceID menandai biaya LANGSUNG shift; NULL + IsShared=true
	// berarti biaya BERSAMA periode yang dialokasikan proporsional.
	ShiftInstanceID *uint `json:"shift_instance_id" gorm:"index"`
	IsShared        bool  `json:"is_shared" gorm:"default:false;index"`
}

type Setting struct {
	BaseModel
	Key          string `json:"key" gorm:"uniqueIndex:idx_key_outlet"`
	Value        string `json:"value"`
	SettingGroup string `json:"group" gorm:"column:setting_group"` // profile, tax, printer, etc.
	OutletID     uint   `json:"outlet_id" gorm:"uniqueIndex:idx_key_outlet;default:0"`
}

// RolePermission stores per-role, per-module permission OVERRIDES.
// Default levels live in code (permission.Defaults); this table only stores
// deviations so a fresh deploy preserves current behaviour.
//
// BUG-041: tabel ini dibuat oleh
// scripts/migrations/2026-12-05_create_role_permissions.sql yang TIDAK punya
// kolom deleted_at. JANGAN embed BaseModel di sini — GORM akan menambahkan
// `deleted_at IS NULL` ke setiap query dan memunculkan Error 1054.
// Override yang dihapus harus hilang permanen (hard delete) karena unique key
// (role, module) akan bentrok bila baris lama hanya di-soft-delete (Error 1062).
type RolePermission struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Role      string    `json:"role" gorm:"size:20;index;uniqueIndex:uq_role_module"`
	Module    string    `json:"module" gorm:"size:64;index;uniqueIndex:uq_role_module"`
	Level     int       `json:"level" gorm:"default:0"` // 0=none 1=view 2=manage
	UpdatedBy uint      `json:"updated_by" gorm:"default:0"`
}

type CashRegister struct {
	BaseModel
	UserID        uint       `json:"user_id" gorm:"index"`
	CashierName   string     `json:"cashier_name"`
	OutletID      uint       `json:"outlet_id" gorm:"index"`
	OpeningAmount float64    `json:"opening_amount"` // Uang receh / kas awal saat buka kas
	Notes         string     `json:"notes"`
	OpenedAt      time.Time  `json:"opened_at" gorm:"index"`           // Waktu buka kas
	ClosedAt      *time.Time `json:"closed_at"`                        // Reserved: waktu tutup kas
	ClosingAmount *float64   `json:"closing_amount"`                   // Reserved: kas akhir saat tutup kas
	ExpectedCash  float64    `json:"expected_cash"`                    // kas diharapkan (awal + penjualan tunai shift)
	Variance      float64    `json:"variance"`                         // selisih: closing - expected
	Status        string     `json:"status" gorm:"default:open;index"` // open, closed
}

// CashBook — Buku Kas pemilik (distinct from CashRegister shift sessions)
// Records cash inflows/outflows with method Cash/QRIS/Lainnya
type CashBook struct {
	BaseModel
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	OutletID     uint      `json:"outlet_id" gorm:"index:idx_cb_outlet_ref,priority:1;index"`
	Date         time.Time `json:"date" gorm:"index"`
	Method       string    `json:"method" gorm:"index"`                         // Cash, QRIS, Lainnya, Transfer
	Type         string    `json:"type" gorm:"index"`                           // income, expense
	SubType      string    `json:"sub_type" gorm:"type:varchar(30);default:''"` // ""|"investor_capital"|"investor_loan"|"loan_payment"
	InvestorName string    `json:"investor_name" gorm:"type:varchar(100);default:''"`
	Amount       float64   `json:"amount"`
	Description  string    `json:"description"`
	Category     string    `json:"category" gorm:"type:varchar(50);default:'';index"` // kategori pengeluaran (Bahan Baku, Gaji & Upah, ...)
	Reference    string    `json:"reference" gorm:"index:idx_cb_outlet_ref,priority:2;index"` // optional: order_id, expense_id, etc.
	CreatedBy    uint      `json:"created_by" gorm:"index"`
}
