// Vetted by AI - Manual Review Required by Senior Engineer/Manager
package usecase

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	domainErrors "singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type CashbonUsecase struct {
	db           *gorm.DB
	cashbonRepo  repository.BaristaCashbonRepository
	cashBookRepo repository.CashBookRepository
	periodRepo   repository.ProfitSharingPeriodRepository
	baristaRepo  repository.BaristaRepository
}

func NewCashbonUsecase(db *gorm.DB) *CashbonUsecase {
	return &CashbonUsecase{
		db:           db,
		cashbonRepo:  postgres.NewBaristaCashbonRepository(db),
		cashBookRepo: postgres.NewCashBookRepository(db),
		periodRepo:   postgres.NewProfitSharingPeriodRepository(db),
		baristaRepo:  postgres.NewBaristaRepository(db),
	}
}

func cashbonRef(cashbonID uint) string {
	return fmt.Sprintf("cashbon:%d", cashbonID)
}

// cashbonOutbox membuat event outbox PSAK untuk perubahan kasbon (BUG-013).
// Handler PSAK mencatat kasbon barista sebagai piutang karyawan
// (DR 1106 / CR Kas) dan kasbon owner sebagai prive langsung
// (DR 3103 / CR Kas) — lihat recipient_type di payload.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func cashbonOutbox(tx *gorm.DB, eventType string, c *entity.BaristaCashbon) error {
	date := c.CashbonDate
	if date.IsZero() {
		date = time.Now()
	}
	recipient := c.RecipientType
	if recipient == "" {
		recipient = "barista"
	}
	return postgres.NewOutboxRepository(tx).Create(&entity.EventOutbox{
		EventType:     eventType,
		ReferenceType: "cashbon",
		ReferenceID:   c.ID,
		Payload: mustMarshal(map[string]interface{}{
			"id":             c.ID,
			"barista_name":   c.BaristaName,
			"recipient_type": recipient,
			"amount":         c.Amount,
			"payment_method": c.PaymentMethod,
			"outlet_id":      c.OutletID,
			"date":           date.Format("2006-01-02"),
		}),
		Status: "pending",
	})
}

func parseCashbonLimit(v string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(v), 64)
}

// syncCashbonToCashBook menyinkronkan kasbon ke Buku Kas.
// D1: error dikembalikan agar bisa me-rollback transaksi pemanggil.
func syncCashbonToCashBook(cashBookRepo repository.CashBookRepository, c *entity.BaristaCashbon) error {
	if c.ID == 0 || c.Amount <= 0 {
		return nil
	}
	ref := cashbonRef(c.ID)
	// Hapus entri lama jika ada
	if _, err := cashBookRepo.DeleteByReference(ref, c.OutletID); err != nil {
		return err
	}

	// Jika metode Cash, catat kas keluar dari laci kasir
	if c.PaymentMethod == "Cash" {
		date := c.CashbonDate
		if date.IsZero() {
			date = time.Now()
		}
		label := "Kasbon Barista"
		if c.RecipientType == "owner" {
			label = "Kasbon Pemilik"
		}
		desc := fmt.Sprintf("%s: %s", label, c.BaristaName)
		if c.Reason != "" {
			desc += " (" + c.Reason + ")"
		}
		return cashBookRepo.Create(&entity.CashBook{
			OutletID:    c.OutletID,
			Date:        date,
			Method:      "Cash",
			Type:        "expense",
			Category:    "Kasbon",
			Amount:      c.Amount,
			Description: desc,
			Reference:   ref,
		})
	}
	return nil
}

func (uc *CashbonUsecase) Create(c *entity.BaristaCashbon, outletID uint) (*entity.BaristaCashbon, error) {
	if c.BaristaName == "" {
		return nil, domainErrors.NewInvalidInputError("nama barista tidak boleh kosong")
	}
	if c.Amount <= 0 {
		return nil, domainErrors.NewInvalidInputError("nominal kasbon harus lebih dari 0")
	}
	// Jenis penerima: barista (piutang karyawan, cap 100%) atau owner
	// (prive langsung, tanpa cap persentase — lihat BUG_REGISTRY BUG-049).
	if c.RecipientType == "" {
		c.RecipientType = "barista"
	}
	if c.RecipientType != "barista" && c.RecipientType != "owner" {
		return nil, domainErrors.NewInvalidInputError("jenis penerima kasbon tidak valid (barista/owner)")
	}
	// Plafon via setting (default: 500rb/request, 2jt outstanding).
	maxReq := 500000.0
	maxOut := 2000000.0
	if uc.db != nil {
		settingRepo := postgres.NewSettingRepository(uc.db)
		if s, err := settingRepo.FindByKey("cashbon_max_per_request"); err == nil && s != nil {
			if v, pe := parseCashbonLimit(s.Value); pe == nil && v > 0 {
				maxReq = v
			}
		}
		if s, err := settingRepo.FindByKey("cashbon_max_outstanding"); err == nil && s != nil {
			if v, pe := parseCashbonLimit(s.Value); pe == nil && v > 0 {
				maxOut = v
			}
		}
	}
	if c.Amount > maxReq {
		return nil, domainErrors.NewInvalidInputError(fmt.Sprintf("nominal kasbon melebihi plafon Rp %.0f per pengajuan", maxReq))
	}
	pendings, err := uc.cashbonRepo.FindOutstandingByOutlet(outletID)
	if err == nil {
		var outstanding float64
		for _, p := range pendings {
			if p.BaristaName == c.BaristaName {
				outstanding += cashbonOutstanding(p)
			}
		}
		if outstanding+c.Amount > maxOut {
			return nil, domainErrors.NewInvalidInputError(fmt.Sprintf("total kasbon pending %s (Rp %.0f) melebihi plafon Rp %.0f", c.BaristaName, outstanding+c.Amount, maxOut))
		}
	}
	if c.CashbonDate.IsZero() {
		c.CashbonDate = time.Now()
	}
	if c.PaymentMethod == "" {
		c.PaymentMethod = "Cash"
	}
	c.OutletID = outletID
	if c.Status == "" {
		c.Status = "pending"
	}
	// BUG-017: resolve PersonID dari nama barista agar tautan stabil
	// meski nama barista diubah nanti. Owner tidak terdaftar di tabel baristas,
	// jadi PersonID sengaja dibiarkan 0 dan pencocokan memakai recipient_type.
	if c.RecipientType != "owner" && c.PersonID == 0 {
		if b, err := uc.baristaRepo.FindByName(outletID, c.BaristaName); err == nil {
			c.PersonID = b.ID
		}
	}
	// Kasbon baru: seluruh nominal masih menjadi utang.
	c.RemainingBalance = c.Amount
	c.PeriodSettledAmount = 0

	// D1: kasbon + entri Buku Kas dibuat dalam satu transaksi agar tidak
	// ada kasbon tanpa catatan kas (atau sebaliknya).
	if err := uc.db.Transaction(func(tx *gorm.DB) error {
		cashbonRepo := postgres.NewBaristaCashbonRepository(tx)
		cashBookRepo := postgres.NewCashBookRepository(tx)
		if err := cashbonRepo.Create(c); err != nil {
			return err
		}
		if err := syncCashbonToCashBook(cashBookRepo, c); err != nil {
			return err
		}
		// BUG-013: kasbon = piutang karyawan (DR 1106 / CR Kas).
		return cashbonOutbox(tx, "cashbon.created", c)
	}); err != nil {
		return nil, err
	}

	return c, nil
}

func (uc *CashbonUsecase) Update(c *entity.BaristaCashbon, outletID uint) (*entity.BaristaCashbon, error) {
	if c.ID == 0 {
		return nil, domainErrors.NewInvalidInputError("ID kasbon tidak valid")
	}
	existing, err := uc.cashbonRepo.FindByID(c.ID, outletID)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("data kasbon")
	}

	// Jika kasbon sudah terpotong pada periode yang sudah final (sebagian/seluruhnya),
	// tidak boleh diedit agar RemainingBalance tidak desinkron dengan periode.
	if existing.Status == "settled" || existing.Status == "partial" || existing.PeriodSettledAmount > 0 {
		return nil, domainErrors.NewInvalidInputError("kasbon yang sudah terpotong pada periode final tidak dapat diedit")
	}

	if c.BaristaName != "" {
		existing.BaristaName = c.BaristaName
	}
	if c.Amount > 0 {
		existing.Amount = c.Amount
		// Kasbon pending belum terpotong: seluruh nominal menjadi utang.
		existing.RemainingBalance = c.Amount
	}
	if !c.CashbonDate.IsZero() {
		existing.CashbonDate = c.CashbonDate
	}
	if c.PaymentMethod != "" {
		existing.PaymentMethod = c.PaymentMethod
	}
	existing.Reason = c.Reason
	if c.PersonID > 0 {
		existing.PersonID = c.PersonID
	}

	// D1: update kasbon + Buku Kas atomik.
	if err := uc.db.Transaction(func(tx *gorm.DB) error {
		cashbonRepo := postgres.NewBaristaCashbonRepository(tx)
		cashBookRepo := postgres.NewCashBookRepository(tx)
		if err := cashbonRepo.Update(existing); err != nil {
			return err
		}
		if err := syncCashbonToCashBook(cashBookRepo, existing); err != nil {
			return err
		}
		return cashbonOutbox(tx, "cashbon.updated", existing)
	}); err != nil {
		return nil, err
	}
	return existing, nil
}

func (uc *CashbonUsecase) Delete(id uint, outletID uint) error {
	existing, err := uc.cashbonRepo.FindByID(id, outletID)
	if err != nil {
		return domainErrors.NewNotFoundError("data kasbon")
	}
	if existing.Status == "settled" || existing.Status == "partial" || existing.PeriodSettledAmount > 0 {
		return domainErrors.NewInvalidInputError("kasbon yang sudah terpotong pada periode final tidak dapat dihapus")
	}

	// D1: hapus kasbon + entri Buku Kas atomik.
	return uc.db.Transaction(func(tx *gorm.DB) error {
		cashbonRepo := postgres.NewBaristaCashbonRepository(tx)
		cashBookRepo := postgres.NewCashBookRepository(tx)
		// Emit void sebelum baris dihapus (payload memakai data existing).
		if err := cashbonOutbox(tx, "cashbon.deleted", existing); err != nil {
			return err
		}
		if err := cashbonRepo.Delete(id, outletID); err != nil {
			return err
		}
		if _, err := cashBookRepo.DeleteByReference(cashbonRef(id), outletID); err != nil {
			return err
		}
		return nil
	})
}

func (uc *CashbonUsecase) GetByID(id uint, outletID uint) (*entity.BaristaCashbon, error) {
	return uc.cashbonRepo.FindByID(id, outletID)
}

func (uc *CashbonUsecase) GetByOutlet(outletID uint, status string) ([]entity.BaristaCashbon, error) {
	return uc.cashbonRepo.FindByOutlet(outletID, status)
}

func (uc *CashbonUsecase) GetByPeriod(periodID uint, outletID uint) ([]entity.BaristaCashbon, error) {
	return uc.cashbonRepo.FindByPeriodID(periodID, outletID)
}
