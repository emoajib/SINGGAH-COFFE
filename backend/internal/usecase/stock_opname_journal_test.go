package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/delivery/request"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// BUG-045: selisih stock opname WAJIB menghasilkan jurnal draft (5107/1103),
// kalau tidak saldo 1103 tidak pernah mengikuti stok fisik.
func TestBUG045_OpnameCreatesDraftShrinkageJournal(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:opname_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Ingredient{},
		&models.StockOpname{},
		&models.StockOpnameItem{},
		&models.StockMutation{},
		&models.PSAKAccount{},
		&models.PSAKJournalEntry{},
		&models.PSAKJournalEntryItem{},
		&models.AuditLog{},
	))

	ing := &models.Ingredient{Name: "Susu", Unit: "gram", KedaiStock: 100, WarehouseStock: 0, CostPerUnit: 50, OutletID: 1}
	require.NoError(t, db.Create(ing).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "1103", Name: "Persediaan", Type: "asset", Level: 3, OutletID: 1}).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "5107", Name: "Beban Susut Persediaan", Type: "expense", Level: 3, OutletID: 1}).Error)

	uc := NewStockOpnameUsecase(db)
	opname, err := uc.Create(request.CreateStockOpnameRequest{
		PeriodFrom: "2026-12-01",
		PeriodTo:   "2026-12-06",
		Notes:      "opname mingguan",
		Items: []request.StockOpnameItemInput{
			{IngredientID: ing.ID, PhysicalStock: 90},
		},
	}, 1, 9)
	require.NoError(t, err)
	require.NotNil(t, opname)

	// Stok kedai turun 10.
	var after models.Ingredient
	require.NoError(t, db.First(&after, ing.ID).Error)
	assert.Equal(t, 90.0, after.KedaiStock)

	var entry models.PSAKJournalEntry
	require.NoError(t, db.Where("source_type = ? AND source_id = ?", "stock_opname", opname.ID).First(&entry).Error)
	assert.Equal(t, "draft", entry.Status)

	var items []models.PSAKJournalEntryItem
	require.NoError(t, db.Where("journal_entry_id = ?", entry.ID).Find(&items).Error)
	require.Len(t, items, 2)
	var debit, credit int64
	for _, it := range items {
		debit += it.Debit
		credit += it.Credit
	}
	// 10 gram x Rp 50 = Rp 500.
	assert.EqualValues(t, 500, debit)
	assert.EqualValues(t, 500, credit)
}

// Opname tanpa selisih tidak boleh membuat jurnal kosong.
func TestBUG045_OpnameWithoutDifferenceNoJournal(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:opname2_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.Ingredient{}, &models.StockOpname{}, &models.StockOpnameItem{},
		&models.StockMutation{}, &models.PSAKAccount{}, &models.PSAKJournalEntry{},
		&models.PSAKJournalEntryItem{}, &models.AuditLog{},
	))
	ing := &models.Ingredient{Name: "Gula", Unit: "gram", KedaiStock: 50, CostPerUnit: 15, OutletID: 1}
	require.NoError(t, db.Create(ing).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "1103", Name: "Persediaan", Type: "asset", Level: 3, OutletID: 1}).Error)
	require.NoError(t, db.Create(&models.PSAKAccount{Code: "5107", Name: "Beban Susut Persediaan", Type: "expense", Level: 3, OutletID: 1}).Error)

	uc := NewStockOpnameUsecase(db)
	_, err = uc.Create(request.CreateStockOpnameRequest{
		PeriodFrom: "2026-12-01", PeriodTo: "2026-12-06",
		Items: []request.StockOpnameItemInput{{IngredientID: ing.ID, PhysicalStock: 50}},
	}, 1, 9)
	require.NoError(t, err)

	var count int64
	require.NoError(t, db.Model(&models.PSAKJournalEntry{}).Where("source_type = ?", "stock_opname").Count(&count).Error)
	assert.EqualValues(t, 0, count)
	assert.WithinDuration(t, time.Now(), time.Now(), time.Second)
}
