package postgres

import (
	"fmt"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type cashBookRepository struct {
	db *gorm.DB
}

func NewCashBookRepository(db *gorm.DB) *cashBookRepository {
	return &cashBookRepository{db: db}
}

func (r *cashBookRepository) FindAllRange(start, end, method, tipe, category string, outletID ...uint) ([]entity.CashBook, error) {
	tx := r.db.Order("date desc, id desc")
	if start != "" {
		tx = tx.Where("DATE(date) >= ?", start)
	}
	if end != "" {
		tx = tx.Where("DATE(date) <= ?", end)
	}
	if method != "" {
		tx = tx.Where("method = ?", method)
	}
	if tipe != "" {
		tx = tx.Where("type = ?", tipe)
	}
	if category != "" {
		tx = tx.Where("category = ?", category)
	}
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var ms []models.CashBook
	if err := tx.Find(&ms).Error; err != nil {
		return nil, err
	}
	result := make([]entity.CashBook, len(ms))
	for i, m := range ms {
		result[i] = *toDomainCashBook(&m)
	}
	return result, nil
}

func (r *cashBookRepository) FindByID(id uint) (*entity.CashBook, error) {
	var m models.CashBook
	if err := r.db.First(&m, id).Error; err != nil {
		return nil, err
	}
	return toDomainCashBook(&m), nil
}

func (r *cashBookRepository) Create(c *entity.CashBook) error {
	m := &models.CashBook{
		OutletID:     c.OutletID,
		Date:         c.Date,
		Method:       c.Method,
		Type:         c.Type,
		SubType:      c.SubType,
		InvestorName: c.InvestorName,
		Amount:       c.Amount,
		Description:  c.Description,
		Category:     c.Category,
		Reference:    c.Reference,
		CreatedBy:    c.CreatedBy,
	}
	if err := r.db.Create(m).Error; err != nil {
		return err
	}
	c.ID = m.ID
	return nil
}

// CreateIfAbsent membuat entri Buku Kas hanya jika `reference` belum ada.
//
// D2: pola read-before-create (ExistsByReference lalu Create) masih bisa
// menghasilkan duplikat saat dua request berjalan bersamaan. Method ini
// mengandalkan unique index `ux_cash_books_reference` + INSERT ... ON CONFLICT
// (MySQL: ON DUPLICATE KEY) sehingga race aman tanpa tabel/lock tambahan.
//
// Mengembalikan created=false bila entri dengan reference yang sama sudah ada.
func (r *cashBookRepository) CreateIfAbsent(c *entity.CashBook) (bool, error) {
	m := &models.CashBook{
		OutletID:     c.OutletID,
		Date:         c.Date,
		Method:       c.Method,
		Type:         c.Type,
		SubType:      c.SubType,
		InvestorName: c.InvestorName,
		Amount:       c.Amount,
		Description:  c.Description,
		Category:     c.Category,
		Reference:    c.Reference,
		CreatedBy:    c.CreatedBy,
	}
	res := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(m)
	if res.Error != nil {
		// Defensif: sebagian driver melaporkan duplicate sebagai error, bukan no-op.
		if IsDuplicateKey(res.Error) {
			return false, nil
		}
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	c.ID = m.ID
	return true, nil
}

// CreateIfAbsentTx sama dengan CreateIfAbsent tetapi dieksekusi dalam
// transaction `tx` yang diberikan (untuk atomicitas MarkAsPaid/Recalculate).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *cashBookRepository) CreateIfAbsentTx(tx *gorm.DB, c *entity.CashBook) (bool, error) {
	m := &models.CashBook{
		OutletID:     c.OutletID,
		Date:         c.Date,
		Method:       c.Method,
		Type:         c.Type,
		SubType:      c.SubType,
		InvestorName: c.InvestorName,
		Amount:       c.Amount,
		Description:  c.Description,
		Category:     c.Category,
		Reference:    c.Reference,
		CreatedBy:    c.CreatedBy,
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(m)
	if res.Error != nil {
		if IsDuplicateKey(res.Error) {
			return false, nil
		}
		return false, res.Error
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	c.ID = m.ID
	return true, nil
}

func (r *cashBookRepository) Update(c *entity.CashBook) error {
	return r.db.Model(&models.CashBook{}).Where("id = ?", c.ID).Updates(map[string]interface{}{
		"date":          c.Date,
		"method":        c.Method,
		"type":          c.Type,
		"sub_type":      c.SubType,
		"investor_name": c.InvestorName,
		"category":      c.Category,
		"amount":        c.Amount,
		"description":   c.Description,
		"reference":     c.Reference,
	}).Error
}

func (r *cashBookRepository) Delete(id uint) error {
	return r.db.Delete(&models.CashBook{}, id).Error
}

func (r *cashBookRepository) GetTotalsSince(since string, outletID ...uint) (income float64, expense float64, err error) {
	tx := r.db.Model(&models.CashBook{}).Where("date >= ?", since)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var incomeTotal, expenseTotal float64
	if err = tx.Where("type = ?", "income").Select("COALESCE(SUM(amount), 0)").Row().Scan(&incomeTotal); err != nil {
		return 0, 0, err
	}
	tx2 := r.db.Model(&models.CashBook{}).Where("date >= ?", since)
	tx2 = scopeOutlet(tx2, "cash_books", outletID...)
	if err = tx2.Where("type = ?", "expense").Select("COALESCE(SUM(amount), 0)").Row().Scan(&expenseTotal); err != nil {
		return 0, 0, err
	}
	return incomeTotal, expenseTotal, nil
}

func (r *cashBookRepository) GetTotalsRange(start, end string, outletID ...uint) (income float64, expense float64, err error) {
	tx := r.db.Model(&models.CashBook{})
	if start != "" {
		tx = tx.Where("DATE(date) >= ?", start)
	}
	if end != "" {
		tx = tx.Where("DATE(date) <= ?", end)
	}
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var incomeTotal, expenseTotal float64
	if err = tx.Where("type = ?", "income").Select("COALESCE(SUM(amount), 0)").Row().Scan(&incomeTotal); err != nil {
		return 0, 0, err
	}

	tx2 := r.db.Model(&models.CashBook{})
	if start != "" {
		tx2 = tx2.Where("DATE(date) >= ?", start)
	}
	if end != "" {
		tx2 = tx2.Where("DATE(date) <= ?", end)
	}
	tx2 = scopeOutlet(tx2, "cash_books", outletID...)
	if err = tx2.Where("type = ?", "expense").Select("COALESCE(SUM(amount), 0)").Row().Scan(&expenseTotal); err != nil {
		return 0, 0, err
	}
	return incomeTotal, expenseTotal, nil
}

func (r *cashBookRepository) ExistsByReference(ref string, outletID ...uint) (bool, error) {
	tx := r.db.Model(&models.CashBook{}).Where("reference = ?", ref)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var count int64
	if err := tx.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteByReference menghapus entri Buku Kas secara hard-delete (Unscoped).
// Soft-delete (deleted_at) TIDAK digunakan di sini karena unique index
// ux_cash_books_reference tidak partial — row yang sudah soft-deleted masih
// memblokir INSERT baru dengan reference yang sama (Error 1062).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *cashBookRepository) DeleteByReference(ref string, outletID ...uint) (int64, error) {
	tx := r.db.Unscoped().Where("reference = ?", ref)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	res := tx.Delete(&models.CashBook{})
	return res.RowsAffected, res.Error
}

// profitSharingRefPrefix adalah awalan reference Buku Kas satu periode.
func profitSharingRefPrefix(periodID uint) string {
	return fmt.Sprintf("profit-sharing:%d", periodID)
}

// profitSharingOwnerRef adalah reference pembayaran bagian owner. Dipisah agar
// jurnal pembayaran owner dapat di-void secara tepat (BUG-013).
func profitSharingOwnerRef(periodID uint) string {
	return fmt.Sprintf("profit-sharing-owner:%d", periodID)
}

// profitSharingRefFilter mencakup SEMUA baris Buku Kas satu periode:
//   - legacy:   profit-sharing:<id>                      (satu baris untuk semua orang)
//   - owner:    profit-sharing-owner:<id>
//   - per orang: profit-sharing:<id>:person:<personID>   (BUG-031)
//
// Prefix dipakai karena reference per orang wajib unik (unique index
// ux_cash_books_reference) sementara satu periode bisa punya banyak barista.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func profitSharingRefFilter(periodID uint) (string, []interface{}) {
	prefix := profitSharingRefPrefix(periodID)
	ownerPrefix := profitSharingOwnerRef(periodID)
	return "(reference = ? OR reference = ? OR reference LIKE ? OR reference LIKE ?)",
		[]interface{}{prefix, ownerPrefix, prefix + ":person:%", ownerPrefix + ":person:%"}
}

func (r *cashBookRepository) FindIDByReference(ref string, outletID ...uint) (uint, error) {
	var m models.CashBook
	tx := r.db.Where("reference = ?", ref)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	if err := tx.Order("id asc").First(&m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

func (r *cashBookRepository) FindIDsByReferencePrefix(prefix string, outletID ...uint) ([]uint, error) {
	var ids []uint
	tx := r.db.Model(&models.CashBook{}).Where("reference LIKE ?", prefix+"%")
	tx = scopeOutlet(tx, "cash_books", outletID...)
	err := tx.Order("id asc").Pluck("id", &ids).Error
	return ids, err
}

func (r *cashBookRepository) ExistsByProfitSharingPeriod(periodID uint, outletID ...uint) (bool, error) {
	where, args := profitSharingRefFilter(periodID)
	tx := r.db.Model(&models.CashBook{}).Where(where, args...)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var count int64
	if err := tx.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteByProfitSharingPeriod hard-deletes cash_book entries by profit-sharing reference.
// Sama seperti DeleteByReference: harus Unscoped agar unique index tidak terblokir.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *cashBookRepository) DeleteByProfitSharingPeriod(periodID uint, outletID ...uint) (int64, error) {
	where, args := profitSharingRefFilter(periodID)
	tx := r.db.Unscoped().Where(where, args...)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	res := tx.Delete(&models.CashBook{})
	return res.RowsAffected, res.Error
}

// GetOperationalTotalsRange returns income/expense totals excluding investor sub_types.
// Investor entries (investor_capital, investor_loan, loan_payment) bukan revenue operasional
// dan tidak boleh inflate CashBookIncome di P&L report.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (r *cashBookRepository) GetOperationalTotalsRange(start, end string, outletID ...uint) (income float64, expense float64, err error) {
	buildTx := func() *gorm.DB {
		tx := r.db.Model(&models.CashBook{}).
			Where("(sub_type = '' OR sub_type IS NULL)"). // hanya operasional biasa
			Where("(reference IS NULL OR (reference NOT LIKE 'cash_register_open:%' AND reference NOT LIKE 'exchange:%'))")
		if start != "" {
			tx = tx.Where("DATE(date) >= ?", start)
		}
		if end != "" {
			tx = tx.Where("DATE(date) <= ?", end)
		}
		return scopeOutlet(tx, "cash_books", outletID...)
	}
	if err = buildTx().Where("type = ?", "income").
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&income); err != nil {
		return 0, 0, err
	}
	if err = buildTx().Where("type = ?", "expense").
		Select("COALESCE(SUM(amount), 0)").Row().Scan(&expense); err != nil {
		return 0, 0, err
	}
	return income, expense, nil
}

// SumCashOutForShift menjumlahkan pengeluaran Cash selama shift kasir (ekspektasi laci).
func (r *cashBookRepository) SumCashOutForShift(cashierName string, openedAt, closedAt time.Time, outletID ...uint) (float64, error) {
	tx := r.db.Model(&models.CashBook{}).
		Where("type = ? AND method = ? AND date >= ? AND date <= ?", "expense", "Cash", openedAt, closedAt)
	tx = scopeOutlet(tx, "cash_books", outletID...)
	var total float64
	err := tx.Select("COALESCE(SUM(amount), 0)").Row().Scan(&total)
	return total, err
}

// SumBySource mengagregasi Buku Kas per (method, type, category, sales/other)
// sekaligus menghitung saldo awal (baris sebelum `start`). Satu query untuk
// menghindari N+1 di shared hosting.
//
// Catatan: SEMUA entri ikut dihitung (termasuk modal laci & tukar uang) agar
// saldo akhir konsisten dengan Buku Kas. Klasifikasi kategori hanya untuk
// tampilan, bukan untuk mengubah saldo.
func (r *cashBookRepository) SumBySource(start, end string, outletID ...uint) ([]entity.CashSourceRow, error) {
	selectQ := `COALESCE(NULLIF(TRIM(method), ''), 'Lainnya') AS method,
		type,
		CASE
			WHEN TRIM(category) != '' THEN category
			WHEN reference LIKE 'profit-sharing-owner:%' THEN 'Bagi Hasil Owner'
			WHEN reference LIKE 'profit-sharing:%' THEN 'Gaji & Upah'
			WHEN reference LIKE 'cashbon:%' THEN 'Kasbon'
			WHEN reference LIKE 'cash_register_open:%' THEN 'Modal Awal Laci'
			WHEN reference LIKE 'exchange:%' THEN 'Tukar Kas'
			ELSE 'Lainnya'
		END AS category,
		CASE WHEN reference LIKE 'order:%' THEN 1 ELSE 0 END AS is_sales,
		COALESCE(SUM(CASE WHEN DATE(date) >= ? AND DATE(date) <= ? THEN amount ELSE 0 END), 0) AS period_amount,
		COALESCE(SUM(CASE WHEN DATE(date) < DATE(?) THEN amount ELSE 0 END), 0) AS opening_amount`

	// Inisialisasi tx sebelum if-else
	tx := r.db.Table("cash_books").
		Select(selectQ, start, end, start).
		Where("deleted_at IS NULL").
		Where("DATE(date) <= ?", end).
		Group("1, 2, 3, 4")

	// Handling outletID = 0 (semua outlet): jangan filter outlet
	if len(outletID) == 0 || outletID[0] == 0 {
		// tidak melakukan scopeOutlet, tampilkan semua outlet
	} else {
		tx = scopeOutlet(tx, "cash_books", outletID...)
	}

	var rows []entity.CashSourceRow
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func toDomainCashBook(m *models.CashBook) *entity.CashBook {
	return &entity.CashBook{
		ID:           m.ID,
		OutletID:     m.OutletID,
		Date:         m.Date,
		Method:       m.Method,
		Type:         m.Type,
		SubType:      m.SubType,
		InvestorName: m.InvestorName,
		Amount:       m.Amount,
		Description:  m.Description,
		Category:     m.Category,
		Reference:    m.Reference,
		CreatedBy:    m.CreatedBy,
		CreatedAt:    m.CreatedAt,
	}
}
