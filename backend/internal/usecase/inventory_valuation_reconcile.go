package usecase

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	domainErrors "singgah-pos-backend/internal/domain/errors"
)

// ValuationTolerance mengembalikan ambang selisih yang dianggap wajar.
// Aturan yang disetujui: Rp 1.000 atau 0,5% dari nilai fisik — mana yang lebih
// besar. Selisih di bawah ambang tidak perlu jurnal penyesuaian.
func ValuationTolerance(physical float64) float64 {
	tol := physical * 0.005
	if tol < 1000 {
		tol = 1000
	}
	return math.Round(tol)
}

// GetValuationReconciliation membandingkan saldo buku besar 1103 (jurnal
// posted) dengan nilai persediaan fisik.
func (uc *InventoryUsecase) GetValuationReconciliation(outletID uint) (*entity.ValuationReconciliation, error) {
	if outletID == 0 {
		return nil, domainErrors.NewInvalidInputError("outlet ID required")
	}
	valuation, err := uc.GetValuation(outletID)
	if err != nil {
		return nil, err
	}
	res := &entity.ValuationReconciliation{
		OutletID:      outletID,
		AsOf:          valuation.AsOf,
		AccountCode:   "1103",
		AccountName:   "Persediaan",
		PhysicalValue: math.Round(valuation.TotalValue),
		Tolerance:     ValuationTolerance(valuation.TotalValue),
	}

	acc, err := uc.accountRepo.FindByCode("1103", outletID)
	if err != nil || acc == nil {
		res.AccountFound = false
		res.Status = "account_missing"
		res.Note = "Akun 1103 Persediaan belum ada untuk outlet ini. Jalankan seed CoA."
		return res, nil
	}
	res.AccountFound = true
	res.AccountName = acc.Name

	debit, credit, err := uc.journalItemRepo.GetBalanceByAccount(acc.ID, "", "", outletID)
	if err != nil {
		return nil, err
	}
	res.BookValue = float64(debit - credit)
	res.Difference = math.Round(res.BookValue - res.PhysicalValue)
	res.NeedsAdjust = math.Abs(res.Difference) > res.Tolerance

	switch {
	case !res.NeedsAdjust:
		res.Status = "balanced"
		res.Note = "Saldo 1103 sesuai dengan nilai fisik (dalam ambang toleransi)."
	case res.BookValue > res.PhysicalValue:
		res.Status = "needs_adjustment"
		res.Note = "Saldo 1103 lebih besar dari nilai fisik. Kemungkinan susut belum dijurnal."
	default:
		res.Status = "needs_adjustment"
		res.Note = "Saldo 1103 lebih kecil dari nilai fisik. Kemungkinan penerimaan belum dijurnal."
	}
	return res, nil
}

// AdjustmentInput adalah parameter penyesuaian saldo 1103.
type AdjustmentInput struct {
	OutletID       uint
	TargetValue    *float64
	Reason         string
	IdempotencyKey string
}

// AdjustValuation membuat jurnal penyesuaian agar saldo 1103 sama dengan nilai
// fisik persediaan.
//
// Aturan:
//   - hanya owner (ditegakkan di handler + route),
//   - wajib alasan (minimal 5 karakter) untuk audit,
//   - selisih <= toleransi → tidak membuat jurnal (no-op),
//   - idempoten: kunci default per outlet + tanggal + nominal sehingga klik
//     ganda tidak menghasilkan jurnal ganda,
//   - jurnal langsung berstatus posted karena owner menekan tombol secara sadar.
func (uc *InventoryUsecase) AdjustValuation(actor AuditActor, in AdjustmentInput) (*entity.ValuationAdjustmentResult, error) {
	if in.OutletID == 0 {
		return nil, domainErrors.NewInvalidInputError("outlet ID required")
	}
	reason := strings.TrimSpace(in.Reason)
	if len(reason) < 5 {
		return nil, domainErrors.NewInvalidInputError("alasan penyesuaian wajib diisi (minimal 5 karakter)")
	}

	recon, err := uc.GetValuationReconciliation(in.OutletID)
	if err != nil {
		return nil, err
	}
	if !recon.AccountFound {
		return nil, domainErrors.NewInvalidInputError("akun 1103 Persediaan belum ada untuk outlet ini; lengkapi CoA terlebih dahulu")
	}

	target := recon.PhysicalValue
	if in.TargetValue != nil {
		target = math.Round(*in.TargetValue)
	}
	if target < 0 {
		return nil, domainErrors.NewInvalidInputError("nilai target tidak boleh negatif")
	}

	result := &entity.ValuationAdjustmentResult{
		OutletID:        in.OutletID,
		BookValueBefore: recon.BookValue,
		TargetValue:     target,
	}

	diff := math.Round(target - recon.BookValue)
	if math.Abs(diff) <= recon.Tolerance {
		result.Adjustment = 0
		result.BookValueAfter = recon.BookValue
		result.Created = false
		result.Message = fmt.Sprintf("Selisih Rp %.0f masih dalam toleransi Rp %.0f; tidak perlu penyesuaian.", math.Abs(diff), recon.Tolerance)
		return result, nil
	}
	result.Adjustment = diff

	invAcc, err := uc.accountRepo.FindByCode("1103", in.OutletID)
	if err != nil || invAcc == nil {
		return nil, domainErrors.NewInvalidInputError("akun 1103 Persediaan tidak ditemukan")
	}
	susutAcc, err := uc.accountRepo.FindByCode("5107", in.OutletID)
	if err != nil || susutAcc == nil {
		return nil, domainErrors.NewInvalidInputError("akun 5107 Beban Susut Persediaan tidak ditemukan; jalankan migrasi seed 5107")
	}

	entryNumber, err := uc.journalRepo.GetNextEntryNumber(in.OutletID)
	if err != nil {
		return nil, err
	}

	abs := math.Abs(diff)
	invItem := entity.JournalEntryItem{
		AccountID: invAcc.ID, AccountCode: invAcc.Code, AccountName: invAcc.Name,
		OutletID: in.OutletID, Description: "Penyesuaian nilai persediaan ke nilai fisik",
	}
	susutItem := entity.JournalEntryItem{
		AccountID: susutAcc.ID, AccountCode: susutAcc.Code, AccountName: susutAcc.Name,
		OutletID: in.OutletID, Description: "Penyesuaian selisih nilai persediaan",
	}
	if diff > 0 {
		// Nilai fisik > buku: persediaan bertambah, beban susut dikoreksi.
		invItem.Debit = int64(abs)
		susutItem.Credit = int64(abs)
	} else {
		// Buku > nilai fisik: susut diakui sebagai beban.
		susutItem.Debit = int64(abs)
		invItem.Credit = int64(abs)
	}

	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = fmt.Sprintf("%d:%s:%d", in.OutletID, time.Now().Format("2006-01-02"), int64(diff))
	}
	entry := &entity.JournalEntry{
		EntryNumber:    entryNumber,
		Date:           time.Now(),
		Description:    fmt.Sprintf("Penyesuaian nilai persediaan: %s", reason),
		SourceType:     "valuation_adjustment",
		Status:         "posted",
		OutletID:       in.OutletID,
		CreatedBy:      actor.ID,
		IdempotencyKey: "valuation-adjust:" + idemKey,
	}

	created, err := uc.journalRepo.CreateIdempotent(entry, []entity.JournalEntryItem{invItem, susutItem})
	if err != nil {
		return nil, err
	}
	if !created {
		result.BookValueAfter = recon.BookValue
		result.Created = false
		result.Message = "Penyesuaian dengan kunci yang sama sudah pernah dibuat; tidak ada jurnal baru."
		return result, nil
	}

	result.EntryNumber = entryNumber
	result.BookValueAfter = recon.BookValue + diff
	result.Created = true
	result.Message = fmt.Sprintf("Jurnal penyesuaian %s dibuat dan sudah diposting.", entryNumber)

	// Audit best-effort: kegagalan audit tidak membatalkan jurnal.
	w := NewAuditWriter(uc.db)
	if err := w.Write(in.OutletID, actor.ID, actor.Name, "sesuaikan_persediaan", "psak_account", invAcc.ID,
		map[string]interface{}{"book_value": recon.BookValue, "physical_value": recon.PhysicalValue},
		map[string]interface{}{"book_value": result.BookValueAfter, "adjustment": diff, "entry_number": entryNumber},
		reason, "posted"); err != nil {
		log.Printf("WARNING: gagal menulis audit sesuaikan_persediaan outlet %d: %v", in.OutletID, err)
	}
	return result, nil
}
