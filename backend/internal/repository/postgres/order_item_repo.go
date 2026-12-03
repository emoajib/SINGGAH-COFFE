package postgres

import (
	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"gorm.io/gorm"
)

type orderItemRepository struct {
	db *gorm.DB
}

func NewOrderItemRepository(db *gorm.DB) *orderItemRepository {
	return &orderItemRepository{db: db}
}

func (r *orderItemRepository) Create(items []entity.OrderItem) error {
	ms := make([]models.OrderItem, len(items))
	for i, item := range items {
		ms[i] = models.OrderItem{
			OrderID:   item.OrderID,
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
			Price:     item.Price,
			Cost:      item.Cost,
			Notes:     item.Notes,
		}
	}
	return r.db.Create(&ms).Error
}

// outletWhere menghasilkan klausa scope outlet untuk query RAW SQL.
//
// BUG-029: klausa ini WAJIB identik dengan scopeOutlet() (query GORM) yang
// dipakai GetTotalSalesRange/CountRange/expense, yaitu ikut menghitung baris
// dengan outlet_id = 0 / NULL (data legacy sebelum multi-outlet). Dulu helper
// ini strict (outlet_id = ? saja), sehingga "Total Penjualan" menghitung order
// legacy tetapi rincian menu/BCG tidak — angka dashboard jadi tidak sinkron.
func outletWhere(table string, outletID ...uint) (string, []interface{}) {
	if len(outletID) > 0 && outletID[0] > 0 {
		return " AND (" + table + ".outlet_id = ? OR " + table + ".outlet_id = 0 OR " + table + ".outlet_id IS NULL)",
			[]interface{}{outletID[0]}
	}
	return "", nil
}

func (r *orderItemRepository) GetTotalCogsByStatus(status string, outletID ...uint) (float64, error) {
	ow, args := outletWhere("orders", outletID...)
	var total float64
	err := r.db.Model(&models.OrderItem{}).
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("orders.status = ?"+ow, append([]interface{}{status}, args...)...).
		Select("COALESCE(SUM(order_items.cost * order_items.quantity), 0)").
		Row().Scan(&total)
	return total, err
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *orderItemRepository) GetTotalCogsSince(status, since string, outletID ...uint) (float64, error) {
	ow, args := outletWhere("orders", outletID...)
	var total float64
	err := r.db.Model(&models.OrderItem{}).
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("orders.status = ? AND COALESCE(orders.order_time, orders.created_at) >= ?"+ow, append([]interface{}{status, since}, args...)...).
		Select("COALESCE(SUM(order_items.cost * order_items.quantity), 0)").
		Row().Scan(&total)
	return total, err
}

func (r *orderItemRepository) GetTotalCogsRange(start, end string, outletID ...uint) (float64, error) {
	ow, args := outletWhere("orders", outletID...)
	baseArgs := []interface{}{start, end, "Completed"}
	var total float64
	err := r.db.Model(&models.OrderItem{}).
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("DATE(COALESCE(orders.order_time, orders.created_at)) BETWEEN DATE(?) AND DATE(?) AND orders.status = ?"+ow, append(baseArgs, args...)...).
		Select("COALESCE(SUM(order_items.cost * order_items.quantity), 0)").
		Row().Scan(&total)
	return total, err
}

// Query dasar rincian menu. Semua WAJIB memakai filter tanggal yang sama
// dengan kartu total penjualan (DATE(COALESCE(order_time, created_at))) agar
// angka dashboard tidak saling bertentangan (BUG-030).
const (
	categoryBreakdownBaseQuery = `
		SELECT p.category, SUM(oi.price * oi.quantity) as total
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		JOIN orders o ON o.id = oi.order_id
		WHERE o.status = 'Completed' AND DATE(COALESCE(o.order_time, o.created_at)) BETWEEN DATE(?) AND DATE(?)`

	topProductsBaseQuery = `
		SELECT p.name, p.category, SUM(oi.quantity) as sales
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		JOIN orders o ON o.id = oi.order_id
		WHERE o.status = 'Completed' AND DATE(COALESCE(o.order_time, o.created_at)) BETWEEN DATE(?) AND DATE(?)`

	productSalesVolumeBaseQuery = `
		SELECT
			p.id as product_id,
			p.name,
			p.category,
			SUM(oi.quantity) as quantity,
			AVG(oi.price) as avg_price,
			AVG(oi.cost) as avg_cost,
			SUM(oi.price * oi.quantity) as revenue,
			SUM(oi.cost * oi.quantity) as total_cogs
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		JOIN orders o ON o.id = oi.order_id
		WHERE o.status = 'Completed' AND DATE(COALESCE(o.order_time, o.created_at)) BETWEEN DATE(?) AND DATE(?)`
)

func (r *orderItemRepository) GetCategoryBreakdown(start, end string, outletID ...uint) ([]entity.CatBreakdown, error) {
	ow, args := outletWhere("o", outletID...)
	allArgs := append([]interface{}{start, end}, args...)
	var results []entity.CatBreakdown
	err := r.db.Raw(categoryBreakdownBaseQuery+ow+`
		GROUP BY p.category
	`, allArgs...).Scan(&results).Error
	return results, err
}

// GetTopProducts mengembalikan produk terlaris pada rentang tanggal tertentu.
// Sebelum BUG-030 diperbaiki, fungsi ini mengabaikan tanggal sehingga kartu
// "Top Selling Items" menampilkan angka sepanjang masa sementara kartu lain
// memakai periode terpilih.
func (r *orderItemRepository) GetTopProducts(limit int, start, end string, outletID ...uint) ([]entity.TopProduct, error) {
	ow, args := outletWhere("o", outletID...)
	allArgs := append([]interface{}{start, end}, args...)
	allArgs = append(allArgs, limit)
	var results []entity.TopProduct
	err := r.db.Raw(topProductsBaseQuery+ow+`
		GROUP BY p.name, p.category
		ORDER BY sales DESC
		LIMIT ?
	`, allArgs...).Scan(&results).Error
	return results, err
}

// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func (r *orderItemRepository) GetProductSalesVolume(start, end string, outletID ...uint) ([]entity.ProductSalesVolume, error) {
	ow, args := outletWhere("o", outletID...)
	baseArgs := []interface{}{start, end}
	allArgs := append(baseArgs, args...)
	var results []entity.ProductSalesVolume
	err := r.db.Raw(productSalesVolumeBaseQuery+ow+`
		GROUP BY p.id, p.name, p.category
		ORDER BY quantity DESC
	`, allArgs...).Scan(&results).Error
	return results, err
}
