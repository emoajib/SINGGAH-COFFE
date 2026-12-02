package entity

import "time"

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
type Order struct {
	ID               uint
	OrderNumber      string
	TotalAmount      float64
	TaxAmount        float64
	ServiceAmount    float64
	PaymentMethod    string
	PaymentStatus    string
	PaymentRef       string
	Status           string
	UserID           uint
	CashierName      string
	OrderItems       []OrderItem
	OrderTime        time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	OutletID         uint
	CustomerName     string
	QueueNumber      int
	KitchenStatus    string
	PreparationNotes string
	OrderSource      string // cashier, self_order
	IdempotencyKey   string
	CustomerPhone    string
	TrackingToken    string
	PickupCode       string
	QueuedAt         *time.Time
	PreparingAt      *time.Time
	ReadyAt          *time.Time
	ServedAt         *time.Time
	ShiftInstanceID *uint
}

type OrderItem struct {
	ID        uint
	OrderID   uint
	ProductID uint
	Product   Product
	Quantity  int
	Price     float64
	Cost      float64
	Notes     string
}

type OrderResponse struct {
	ID               uint                `json:"id"`
	OrderNumber      string              `json:"order_number"`
	TotalAmount      float64             `json:"total_amount"`
	TaxAmount        float64             `json:"tax_amount"`
	ServiceAmount    float64             `json:"service_amount"`
	PaymentMethod    string              `json:"payment_method"`
	PaymentStatus    string              `json:"payment_status"`
	PaymentRef       string              `json:"payment_ref"`
	Status           string              `json:"status"`
	UserID           uint                `json:"user_id"`
	CashierName      string              `json:"cashier_name"`
	OrderItems       []OrderItemResponse `json:"items"`
	OrderTime        time.Time           `json:"order_time"`
	CreatedAt        time.Time           `json:"created_at"`
	UpdatedAt        time.Time           `json:"updated_at"`
	OutletID         uint                `json:"outlet_id"`
	CustomerName     string              `json:"customer_name"`
	QueueNumber      int                 `json:"queue_number"`
	KitchenStatus    string              `json:"kitchen_status"`
	PreparationNotes string              `json:"preparation_notes"`
	OrderSource      string              `json:"order_source"`
	CustomerPhone    string              `json:"customer_phone"`
	TrackingToken    string              `json:"tracking_token"`
	PickupCode       string              `json:"pickup_code"`
	QueuedAt         *time.Time          `json:"queued_at"`
	PreparingAt      *time.Time          `json:"preparing_at"`
	ReadyAt          *time.Time          `json:"ready_at"`
	ServedAt         *time.Time          `json:"served_at"`
}

type OrderItemResponse struct {
	ID        uint            `json:"id"`
	OrderID   uint            `json:"order_id"`
	ProductID uint            `json:"product_id"`
	Product   ProductResponse `json:"product"`
	Quantity  int             `json:"quantity"`
	Price     float64         `json:"price"`
	Cost      float64         `json:"cost"`
	Notes     string          `json:"notes"`
}

func (o *Order) ToResponse() OrderResponse {
	items := make([]OrderItemResponse, len(o.OrderItems))
	for i, item := range o.OrderItems {
		items[i] = OrderItemResponse{
			ID:        item.ID,
			OrderID:   item.OrderID,
			ProductID: item.ProductID,
			Product:   item.Product.ToResponse(),
			Quantity:  item.Quantity,
			Price:     item.Price,
			Cost:      item.Cost,
			Notes:     item.Notes,
		}
	}
	return OrderResponse{
		ID:               o.ID,
		OrderNumber:      o.OrderNumber,
		TotalAmount:      o.TotalAmount,
		TaxAmount:        o.TaxAmount,
		ServiceAmount:    o.ServiceAmount,
		PaymentMethod:    o.PaymentMethod,
		PaymentStatus:    o.PaymentStatus,
		PaymentRef:       o.PaymentRef,
		Status:           o.Status,
		UserID:           o.UserID,
		CashierName:      o.CashierName,
		OrderItems:       items,
		OrderTime:        o.OrderTime,
		CreatedAt:        o.CreatedAt,
		UpdatedAt:        o.UpdatedAt,
		OutletID:         o.OutletID,
		CustomerName:     o.CustomerName,
		QueueNumber:      o.QueueNumber,
		KitchenStatus:    o.KitchenStatus,
		PreparationNotes: o.PreparationNotes,
		OrderSource:      o.OrderSource,
		CustomerPhone:    o.CustomerPhone,
		TrackingToken:    o.TrackingToken,
		PickupCode:       o.PickupCode,
		QueuedAt:         o.QueuedAt,
		PreparingAt:      o.PreparingAt,
		ReadyAt:          o.ReadyAt,
		ServedAt:         o.ServedAt,
	}
}
