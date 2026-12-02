package usecase

import (
	domainErrors "singgah-pos-backend/internal/domain/errors"
)

// Close menutup shift aktif: hitung revenue/HPP/biaya/laba/dasar/owner/pool.
// Mengembalikan daftar warning bila data belum lengkap (tidak memblokir,
// kecuali status tidak memungkinkan tutup). Status -> ditutup.
func (uc *ShiftInstanceUsecase) Close(id, outletID uint, basisType string, ownerPct float64, userID uint, userName string) ([]string, error) {
	s, err := uc.repo.FindByID(id, outletID)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("shift")
	}
	if s.Status != "aktif" {
		return nil, domainErrors.NewInvalidInputError("hanya shift aktif yang bisa ditutup")
	}
	if basisType == "" {
		basisType = "net"
	}
	cfg, err := uc.configs.FindByID(s.ShiftConfigID, outletID)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("konfigurasi shift")
	}
	// OwnerPct default mengikuti template shift; handler boleh override eksplisit.
	if ownerPct <= 0 {
		ownerPct = cfg.OwnerPct
	}
	if ownerPct <= 0 {
		ownerPct = 60
	}
	tgl := s.Tanggal.Format("2006-01-02")
	rev, _ := uc.period.GetShiftRevenue(tgl, tgl, cfg.StartTime, cfg.EndTime, outletID)
	prods, _ := uc.period.GetShiftProductSales(tgl, tgl, cfg.StartTime, cfg.EndTime, outletID)
	var cogs float64
	for _, p := range prods {
		cogs += p.TotalCogs
	}
	langsung, _ := uc.expenses.SumByShiftInstance(s.ID, outletID)

	// BUG-016: selaraskan beban shift dengan alokasi bagi hasil.
	// Profit sharing mengalokasikan TOTAL beban (yang memotong bagi hasil) ke
	// tiap shift proporsional terhadap revenue shift — bukan hanya biaya yang
	// bertanda shift_instance_id. Tanpa ini, angka owner/pool di penutupan
	// shift berbeda dengan angka final di Bagi Hasil untuk periode yang sama.
	// Beban periode yang dikecualikan (Operasional, Marketing, dst.) tidak
	// dihitung, memakai daftar yang sama dengan profit sharing.
	dayRevenue, _ := uc.period.GetTotalRevenue(tgl, tgl, outletID)
	dayExpenses, _ := uc.period.GetTotalExpensesExcluding(tgl, tgl, sharingExcludedCategories(uc.settings), outletID)
	biayaAlokasi := 0.0
	if dayRevenue > 0 && dayExpenses > 0 {
		biayaAlokasi = roundIDR(dayExpenses * rev / dayRevenue)
	}
	biayaDasar := biayaAlokasi
	if biayaDasar <= 0 {
		// Fallback: bila revenue shift 0 (mis. shift sepi) tetap pakai biaya
		// langsung yang benar-benar tercatat pada shift ini.
		biayaDasar = langsung
	}

	labaKotor := rev - cogs
	dasar := labaKotor
	if basisType == "net" {
		dasar = labaKotor - biayaDasar
		if dasar < 0 {
			dasar = labaKotor
		}
	}
	if dasar < 0 {
		dasar = 0
	}
	s.Revenue = rev
	s.HPP = cogs
	s.BiayaLangsung = langsung
	s.BiayaAlokasi = biayaAlokasi
	s.DasarBagiHasil = dasar
	s.OwnerShare = roundIDR(dasar * ownerPct / 100)
	s.PoolBarista = dasar - s.OwnerShare
	s.Status = "ditutup"
	warnings := uc.closeWarnings(outletID, s)
	// Update atomik: hanya berhasil jika masih aktif (anti double-close konkuren).
	if err := uc.repo.UpdateStatusIfActive(s.ID, outletID, s); err != nil {
		return nil, domainErrors.NewInvalidInputError("shift sudah ditutup (double-close ditolak)")
	}
	_ = uc.audit.Write(outletID, userID, userName, "close", "shift_instance", id, "aktif", s, "", "disetujui")
	return warnings, nil
}
