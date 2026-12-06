package usecase

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"singgah-pos-backend/internal/delivery/request"
	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type StockOpnameUsecase struct {
	db             *gorm.DB
	opnameRepo     repository.StockOpnameRepository
	ingredientRepo repository.IngredientRepository
	mutationRepo   repository.StockMutationRepository
	accountRepo    repository.AccountRepository
	journalRepo    repository.JournalRepository
}

func NewStockOpnameUsecase(db *gorm.DB) *StockOpnameUsecase {
	return &StockOpnameUsecase{
		db:             db,
		opnameRepo:     postgres.NewStockOpnameRepository(db),
		ingredientRepo: postgres.NewIngredientRepository(db),
		mutationRepo:   postgres.NewStockMutationRepository(db),
		accountRepo:    postgres.NewAccountRepository(db),
		journalRepo:    postgres.NewJournalRepository(db),
	}
}

// parseOpnameDate mengurai string tanggal baik "2006-01-02" maupun RFC3339.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func parseOpnameDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now(), nil
	}
	// Coba format YYYY-MM-DD
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	// Coba format RFC3339 (dengan waktu / T)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("format tanggal tidak valid: %s", s)
}

func (uc *StockOpnameUsecase) Create(req request.CreateStockOpnameRequest, outletID, userID uint) (*entity.StockOpname, error) {
	from, err := parseOpnameDate(req.PeriodFrom)
	if err != nil {
		return nil, err
	}
	to, err := parseOpnameDate(req.PeriodTo)
	if err != nil {
		return nil, err
	}
	if to.Before(from) {
		to = from
	}
	opname := &entity.StockOpname{
		OutletID:   outletID,
		PeriodFrom: from,
		PeriodTo:   to,
		Notes:      req.Notes,
		CreatedBy:  userID,
		Items:      make([]entity.StockOpnameItem, 0, len(req.Items)),
	}
	for _, it := range req.Items {
		ing, err := uc.ingredientRepo.FindByID(it.IngredientID)
		if err != nil {
			return nil, err
		}
		sys := ing.KedaiStock
		opname.Items = append(opname.Items, entity.StockOpnameItem{
			IngredientID:   it.IngredientID,
			IngredientName: ing.Name,
			Unit:           ing.Unit,
			SystemStock:    sys,
			PhysicalStock:  it.PhysicalStock,
			Difference:     it.PhysicalStock - sys,
			Note:           it.Note,
		})
	}
	if err := uc.opnameRepo.Create(opname); err != nil {
		return nil, err
	}

	// BUG-019: buat mutasi ADJ per item yang ada selisih, dan sesuaikan
	// KedaiStock bahan baku. Idempoten per (opname, ingredient) agar repeat
	// opname tidak menimpa atau men-duplicate mutasi.
	for i := range opname.Items {
		it := &opname.Items[i]
		if it.Difference == 0 {
			continue
		}
		mutationType := entity.MutationAdd
		if it.Difference < 0 {
			mutationType = entity.MutationSub
		}
		idemKey := fmt.Sprintf("opname:%d:ingredient%d", opname.ID, it.IngredientID)
		created, err := uc.mutationRepo.CreateIdempotent(&entity.StockMutation{
			IngredientID:   it.IngredientID,
			Type:           string(mutationType),
			Location:       "kedai",
			Quantity:       math.Abs(it.Difference),
			ReferenceID:    fmt.Sprintf("opname:%d", opname.ID),
			Notes:          fmt.Sprintf("Stock opname: selisih %.0f %s", it.Difference, it.Unit),
			Date:           opname.PeriodTo,
			OutletID:       outletID,
			IdempotencyKey: idemKey,
		})
		if err != nil {
			return nil, err
		}
		if !created {
			continue // sudah ada, lewati (idempoten)
		}
		// Sesuaikan KedaiStock bahan baku.
		operator := "add"
		if mutationType == entity.MutationSub {
			operator = "sub"
		}
		if err := uc.ingredientRepo.UpdateStockAtomicByLocationGuarded(it.IngredientID, math.Abs(it.Difference), operator, "kedai"); err != nil {
			return nil, err
		}
	}

	// BUG-045: nilai selisih opname wajib masuk jurnal agar saldo 1103
	// Persediaan bergerak bersama stok fisik. Dibuat DRAFT (bukan posted)
	// supaya owner dapat memeriksa nilainya lebih dulu.
	uc.recordShrinkageJournal(opname, userID)
	return opname, nil
}

// recordShrinkageJournal membuat jurnal penyesuaian selisih opname:
//
//	selisih kurang (susut): DR 5107 Beban Susut Persediaan / CR 1103 Persediaan
//	selisih lebih          : DR 1103 Persediaan / CR 5107 Beban Susut Persediaan
//
// Status draft + idempotency key "opname:<id>" sehingga aman bila opname
// diproses ulang. Best-effort: kegagalan jurnal TIDAK membatalkan opname yang
// stoknya sudah disesuaikan, tetapi dicatat di log dan akan terlihat di
// rekonsiliasi nilai persediaan.
func (uc *StockOpnameUsecase) recordShrinkageJournal(opname *entity.StockOpname, userID uint) {
	if opname == nil {
		return
	}
	var netValue float64
	for _, it := range opname.Items {
		if it.Difference == 0 {
			continue
		}
		ing, err := uc.ingredientRepo.FindByID(it.IngredientID)
		if err != nil {
			log.Printf("WARNING: opname %d: bahan %d tidak ditemukan saat hitung nilai selisih: %v", opname.ID, it.IngredientID, err)
			continue
		}
		netValue += it.Difference * ing.CostPerUnit
	}
	value := int64(math.Round(netValue))
	if value == 0 {
		return
	}

	invAcc, err := uc.accountRepo.FindByCode("1103", opname.OutletID)
	if err != nil || invAcc == nil {
		log.Printf("WARNING: opname %d: akun 1103 tidak ditemukan, jurnal susut dilewati: %v", opname.ID, err)
		return
	}
	susutAcc, err := uc.accountRepo.FindByCode("5107", opname.OutletID)
	if err != nil || susutAcc == nil {
		log.Printf("WARNING: opname %d: akun 5107 tidak ditemukan, jurnal susut dilewati (jalankan migrasi seed 5107): %v", opname.ID, err)
		return
	}

	entryNumber, err := uc.journalRepo.GetNextEntryNumber(opname.OutletID)
	if err != nil {
		log.Printf("WARNING: opname %d: gagal membuat nomor jurnal: %v", opname.ID, err)
		return
	}

	abs := value
	if abs < 0 {
		abs = -abs
	}
	inv := entity.JournalEntryItem{AccountID: invAcc.ID, AccountCode: invAcc.Code, AccountName: invAcc.Name, OutletID: opname.OutletID}
	susut := entity.JournalEntryItem{AccountID: susutAcc.ID, AccountCode: susutAcc.Code, AccountName: susutAcc.Name, OutletID: opname.OutletID}
	if value < 0 {
		// Susut: beban bertambah, persediaan berkurang.
		susut.Debit = abs
		susut.Description = "Selisih kurang persediaan (susut)"
		inv.Credit = abs
		inv.Description = "Penyesuaian persediaan dari stock opname"
	} else {
		inv.Debit = abs
		inv.Description = "Selisih lebih persediaan"
		susut.Credit = abs
		susut.Description = "Koreksi beban susut persediaan"
	}

	sourceID := opname.ID
	entry := &entity.JournalEntry{
		EntryNumber:    entryNumber,
		Date:           opname.PeriodTo,
		Description:    fmt.Sprintf("Penyesuaian nilai selisih stock opname #%d", opname.ID),
		SourceType:     "stock_opname",
		SourceID:       &sourceID,
		Status:         "draft",
		OutletID:       opname.OutletID,
		CreatedBy:      userID,
		IdempotencyKey: fmt.Sprintf("opname:%d", opname.ID),
	}
	if _, err := uc.journalRepo.CreateIdempotent(entry, []entity.JournalEntryItem{inv, susut}); err != nil {
		log.Printf("WARNING: opname %d: gagal membuat jurnal susut: %v", opname.ID, err)
	}
}

func (uc *StockOpnameUsecase) Update(id uint, req request.CreateStockOpnameRequest) (*entity.StockOpname, error) {
	from, err := parseOpnameDate(req.PeriodFrom)
	if err != nil {
		return nil, err
	}
	to, err := parseOpnameDate(req.PeriodTo)
	if err != nil {
		return nil, err
	}
	if to.Before(from) {
		to = from
	}
	existing, err := uc.opnameRepo.FindByID(id)
	if err != nil {
		return nil, err
	}
	existing.PeriodFrom = from
	existing.PeriodTo = to
	existing.Notes = req.Notes
	existing.Items = make([]entity.StockOpnameItem, 0, len(req.Items))
	for _, it := range req.Items {
		ing, err := uc.ingredientRepo.FindByID(it.IngredientID)
		if err != nil {
			return nil, err
		}
		sys := ing.KedaiStock
		existing.Items = append(existing.Items, entity.StockOpnameItem{
			OpnameID:       id,
			IngredientID:   it.IngredientID,
			IngredientName: ing.Name,
			Unit:           ing.Unit,
			SystemStock:    sys,
			PhysicalStock:  it.PhysicalStock,
			Difference:     it.PhysicalStock - sys,
			Note:           it.Note,
		})
	}
	if err := uc.opnameRepo.Update(existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (uc *StockOpnameUsecase) Delete(id uint) error {
	return uc.opnameRepo.Delete(id)
}

func (uc *StockOpnameUsecase) List(outletID uint) ([]entity.StockOpname, error) {
	return uc.opnameRepo.FindAll(outletID)
}

func (uc *StockOpnameUsecase) Get(id uint) (*entity.StockOpname, error) {
	return uc.opnameRepo.FindByID(id)
}
