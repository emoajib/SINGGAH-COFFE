package usecase

import (
	"testing"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestSharingExcluded_NetOnlyHPP: basis net (Laba Bersih) hanya mengecualikan
// HPP/Bahan Baku/Persediaan (sudah masuk COGS), sedangkan Operasional,
// Marketing, Pemeliharaan, Peralatan, dan Lainnya ikut memotong dasar ala
// Laba Rugi sesuai Matching Principle.
// Basis "gross" tetap mengecualikan seluruh kategori beban operasional.
// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func TestSharingExcluded_NetOnlyHPP(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	uc := NewProfitSharingUsecase(db)

	// Tidak ada setting "sharing_excluded_categories" -> pakai default.
	net := uc.sharingExcluded("net")
	gross := uc.sharingExcluded("gross")

	// Untuk basis net, HPP harus ada, tetapi Operasional/Marketing/Pemeliharaan/Peralatan/Tidak boleh.
	hasHPP := false
	hasOperational := false
	hasMarketing := false
	hasMaintenance := false
	hasEquipment := false
	for _, cat := range net {
		switch cat {
		case "Bahan Baku", "Bahan Baku (HPP)", "Persediaan":
			hasHPP = true
		case "Operasional", "Operational":
			hasOperational = true
		case "Marketing", "Pemasaran", "Pemasaran / Marketing":
			hasMarketing = true
		case "Maintenance", "Pemeliharaan", "Pemeliharaan & Servis":
			hasMaintenance = true
		case "Peralatan", "Equipment":
			hasEquipment = true
		}
	}
	if !hasHPP {
		t.Errorf("basis net wajib mengecualikan HPP/Bahan Baku, got %v", net)
	}
	if hasOperational || hasMarketing || hasMaintenance || hasEquipment {
		t.Errorf("basis net tidak boleh mengecualikan kategori operasional, got %v", net)
	}

	// Untuk basis gross, seluruh kategori operasional harus ada.
	hasAllGross := map[string]bool{}
	for _, cat := range gross {
		hasAllGross[cat] = true
	}
	for _, cat := range []string{"Operasional", "Operational", "Marketing", "Pemasaran", "Pemasaran / Marketing", "Maintenance", "Pemeliharaan", "Pemeliharaan & Servis", "Peralatan", "Equipment"} {
		if !hasAllGross[cat] {
			t.Errorf("basis gross wajib mengecualikan kategori %q, got %v", cat, gross)
		}
	}
}

// TestCalcFinancials_BasisNet_DeductsOperational: klaim dasar "net" di-
// gabungkan langsung dengan kalkulasi. Kasbon cap tetap 100%, dan konservasi
// Owner + Barista + SisaKas == BasisDistributed harus tetap lulus.
// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func TestCalcFinancials_BasisNet_DeductsOperational(t *testing.T) {
	// Revenue 1jt, COGS 300rb -> Kotor 700rb. Beban operasional 200rb -> Net 500rb.
	res := calcFinancials(1000000, 300000, 200000, 40, nil, 60, nil, 0, 0, "net", 1)
	if res.SharingBasis != 500000 {
		t.Errorf("basis net harus 500000 (Laba Bersih), got %v", res.SharingBasis)
	}
	if res.OwnerAmount != 300000 || res.KeeperAmount != 200000 {
		t.Errorf("owner 300000 / barista 200000, got owner %v keeper %v", res.OwnerAmount, res.KeeperAmount)
	}
	if res.OwnerAmount+res.KeeperAmount+res.SisaKas != res.SharingBasis {
		t.Errorf("konservasi pecah: %v+%v+%v != %v",
			res.OwnerAmount, res.KeeperAmount, res.SisaKas, res.SharingBasis)
	}
}

// TestCalcFinancials_BasisGross_DeductsOnlyCOGS: basis "gross" memakai Laba
// Kotor (Revenue - COGS), beban operasional tidak memotong.
// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func TestCalcFinancials_BasisGross_DeductsOnlyCOGS(t *testing.T) {
	res := calcFinancials(1000000, 300000, 200000, 40, nil, 60, nil, 0, 0, "gross", 1)
	if res.SharingBasis != 700000 {
		t.Errorf("basis gross harus 700000 (Laba Kotor), got %v", res.SharingBasis)
	}
}

// TestCalcFinancials_BasisNet_NegativeClampsToZero: rugi bersih -> basis 0,
// tidak fallback ke gross (BUG-050).
// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func TestCalcFinancials_BasisNet_NegativeClampsToZero(t *testing.T) {
	// Kotor 300rb, beban 800rb -> rugi bersih -500rb.
	res := calcFinancials(1000000, 700000, 800000, 40, nil, 60, nil, 0, 0, "net", 1)
	if res.SharingBasis != 0 {
		t.Errorf("basis net saat rugi harus clamp ke 0, got %v", res.SharingBasis)
	}
}

// TestCalcMultiShift_NetBasis_DeductsOperational: pada mode multi-shift, basis
// "net" harus memakai beban operasional yang memotong (setelah dibagi ke shift
// proporsi revenue), dan distribusi masih sama rata per kehadiran shift.
// ⚠️ Vetted by SOSIOMEN - Manual Review Required by Senior Engineer/Manager
func TestCalcMultiShift_NetBasis_DeductsOperational(t *testing.T) {
	// Kasbon hanya dipakai pada single-shift path; multi-shift memakai
	// grossAccum. Kita hanya verifikasi bahwa basis per shift = net profit shift
	// dan pool dibagi rata ke pembagi hadir.
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Order{}, &models.OrderItem{}, &models.ShiftConfig{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Satu order di hari 1, di shift PAGI (07:00-19:00).
	o := models.Order{OrderNumber: "ORD-1", Status: "Completed", OutletID: 1, OrderTime: time2026(1, 1, 10)}
	if err := db.Create(&o).Error; err != nil {
		t.Fatalf("order: %v", err)
	}
	db.Create(&models.OrderItem{OrderID: o.ID, Price: 1000000, Quantity: 1, Cost: 300000})
	// Beban operasional 200rb (Operasional) — harus ikut memotong basis net.
	db.Create(&models.Expense{Title: "Sewa", Amount: 200000, Category: "Operasional", Date: time2026(1, 1, 1), OutletID: 1})

	db.Create(&models.ShiftConfig{OutletID: 1, Name: "PAGI", StartTime: "07:00", EndTime: "19:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true})
	db.Create(&models.ShiftConfig{OutletID: 1, Name: "MALAM", StartTime: "19:01", EndTime: "03:00", OwnerPct: 60, BaristaPoolPct: 40, IsActive: true})

	uc := NewProfitSharingUsecase(db)
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "RIO", Role: "barista", SharePct: 20, ShiftIDs: []uint{1, 2},
			// Hadir di kedua shift agar tak bergantung pemetaan order ke shift
			// pada driver SQLite (di produksi MySQL order 10:00 masuk PAGI).
			Attendance: `{"2026-12-01":[1,2]}`},
	}
	res, _, err := uc.calcSharing(1000000, 300000, 200000, 40, nil, 60, people, 0, 0, "net", 1,
		"2026-12-01 00:00:00", "2026-12-01 23:59:00", 1)
	if err != nil {
		t.Fatalf("calcSharing: %v", err)
	}
	// Shift PAGI: net profit = 1jt - 300rb - 200rb = 500rb (expenses dibagi proporsi revenue
	// tapi seluruh operasional ada di tanggal yang sama sehingga tetap 200rb).
	// Basis per shift = 500000; owner 60% = 300000; pool 40% = 200000 dibagi 1 pembagi = 200000.
	if res.SharingBasis != 500000 {
		t.Errorf("basis net multi-shift harus 500000, got %v", res.SharingBasis)
	}
	if res.OwnerAmount != 300000 || res.KeeperAmount != 200000 {
		t.Errorf("owner 300000 / barista 200000, got owner %v keeper %v", res.OwnerAmount, res.KeeperAmount)
	}
	if res.OwnerAmount+res.KeeperAmount+res.SisaKas != res.SharingBasis {
		t.Errorf("konservasi pecah: %v+%v+%v != %v",
			res.OwnerAmount, res.KeeperAmount, res.SisaKas, res.SharingBasis)
	}
}

// time2026 helper agar test bisa dipakai lintas file.
func time2026(day, hour, min int) (t time.Time) {
	return time.Date(2026, 12, day, hour, min, 0, 0, time.UTC)
}
