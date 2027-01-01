package usecase

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	domainErrors "singgah-pos-backend/internal/domain/errors"
	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

// wib adalah zona waktu WIB (UTC+7) yang digunakan sebagai referensi lokal.
// loc=Local di DSN MySQL mengikuti timezone sistem server, yang di production
// kemungkinan UTC. Untuk konsistensi, semua datetime di-parse/format ke UTC
// agar cocok dengan nilai yang tersimpan di kolom TIMESTAMP MySQL (selalu UTC).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
var wib = time.FixedZone("WIB", 7*60*60)

// alwaysExcludedFromSharing adalah DEFAULT kategori yang tidak memotong bagi
// hasil. Owner dapat menimpanya via setting "sharing_excluded_categories"
// (JSON array) — lihat sharingExcluded. Perubahan setting tercatat di audit
// oleh settings usecase dan hanya berlaku untuk perhitungan BERIKUTNYA
// (periode terkunci memakai snapshot-nya sendiri dan tidak berubah).
var alwaysExcludedFromSharing = []string{
	"Bahan Baku", "Bahan Baku (HPP)", "Persediaan", // Sudah dipotong di baris COGS via resep
	"Operasional", "Operational",
	"Marketing", "Pemasaran", "Pemasaran / Marketing",
	"Maintenance", "Pemeliharaan", "Pemeliharaan & Servis",
	"Peralatan", "Equipment", // CapEx — tidak memotong bagi hasil barista
	"Misc", "Lainnya", "Other",
}

type ProfitSharingUsecase struct {
	db                      *gorm.DB
	periodRepo              repository.ProfitSharingPeriodRepository
	orderItemRepo           repository.OrderItemRepository
	expenseRepo             repository.ExpenseRepository
	cashBookRepo            repository.CashBookRepository
	profitSharingPersonRepo repository.ProfitSharingPersonRepository
	settingRepo             repository.SettingRepository
	cashbonRepo             repository.BaristaCashbonRepository
	shiftConfigRepo         repository.ShiftConfigRepository
	attendanceRepo          repository.AttendanceRepository
	scheduleRepo            repository.ScheduleRepository
	baristaRepo             repository.BaristaRepository
}

func NewProfitSharingUsecase(db *gorm.DB) *ProfitSharingUsecase {
	return &ProfitSharingUsecase{
		db:                      db,
		periodRepo:              postgres.NewProfitSharingPeriodRepository(db),
		orderItemRepo:           postgres.NewOrderItemRepository(db),
		expenseRepo:             postgres.NewExpenseRepository(db),
		cashBookRepo:            postgres.NewCashBookRepository(db),
		profitSharingPersonRepo: postgres.NewProfitSharingPeopleRepository(db),
		settingRepo:             postgres.NewSettingRepository(db),
		cashbonRepo:             postgres.NewBaristaCashbonRepository(db),
		shiftConfigRepo:         postgres.NewShiftConfigRepository(db),
		attendanceRepo:          postgres.NewAttendanceRepository(db),
		scheduleRepo:            postgres.NewScheduleRepository(db),
		baristaRepo:             postgres.NewBaristaRepository(db),
	}
}

// resolvePeriodOutlet memvalidasi akses ke satu periode bagi hasil dan
// mengembalikan outlet efektif untuk perhitungan/penulisan.
//
// BUG-032: periode yang dibuat sebelum scope outlet berlaku tersimpan dengan
// outlet_id = 0. Dulu setiap aksi (hapus/proses) menolaknya sebagai
// "tidak punya akses ke periode ini", sehingga periode itu mustahil
// dibersihkan. Sekarang periode legacy diadopsi ke outlet yang sedang aktif
// begitu ada aksi, sehingga data lama ikut terhitung di laporan outlet.
//
// Aturan:
//   - requested = 0 (owner global multi-outlet) → pakai outlet milik periode.
//   - outlet periode = requested → boleh.
//   - outlet periode = 0 (legacy) → adopsi ke requested.
//   - selain itu → unauthorized.
//
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) resolvePeriodOutlet(period *entity.ProfitSharingPeriod, requested uint, tx *gorm.DB) (uint, error) {
	if requested == 0 {
		if period.OutletID == 0 {
			return 0, domainErrors.NewInvalidInputError("outlet ID required")
		}
		return period.OutletID, nil
	}
	if period.OutletID == requested {
		return requested, nil
	}
	if period.OutletID == 0 {
		if err := tx.Model(&models.ProfitSharingPeriod{}).
			Where("id = ? AND (outlet_id = 0 OR outlet_id IS NULL)", period.ID).
			Update("outlet_id", requested).Error; err != nil {
			return 0, err
		}
		period.OutletID = requested
		return requested, nil
	}
	return 0, domainErrors.NewUnauthorizedError("tidak punya akses ke periode ini")
}

// periodReadableBy: owner global (requested = 0) boleh membaca semua periode,
// dan periode legacy (outlet_id = 0) boleh dibaca dari outlet mana pun karena
// belum punya pemilik. Dipakai untuk operasi baca yang tidak boleh mengubah data.
func periodReadableBy(periodOutlet, requested uint) bool {
	return requested == 0 || periodOutlet == requested || periodOutlet == 0
}

// sharingExcluded mengembalikan daftar kategori biaya yang dikecualikan dari
// dasar bagi hasil, disesuaikan dengan basis perhitungan.
//
// Untuk basis "net" (Laba Bersih): hanya HPP/Bahan Baku (sudah terakumulasi di
// COGS) yang dikecualikan. Semua beban operasional ala Laba Rugi (Operasional,
// Marketing, Pemeliharaan, Peralatan, Lainnya, dll.) ikut memotong dasar bagi
// hasil sesuai Matching Principle (PSAK 1). Prioritas setting owner
// "sharing_excluded_categories" diabaikan untuk basis net agar definisi akuntansi
// tetap konsisten.
//
// Untuk basis "gross" (Laba Kotor): semua kategori dalam
// alwaysExcludedFromSharing dikecualikan, karena beban operasional ditanggung
// sepenuhnya oleh owner (kebijakan manajerial, bukan standar akuntansi murni).
func (uc *ProfitSharingUsecase) sharingExcluded(basisType string) []string {
	if basisType == "net" {
		// Hanya HPP/Bahan Baku yang sudah masuk COGS; biaya operasional ala P&L
		// ikut mengurangi basis bagi hasil.
		return []string{"Bahan Baku", "Bahan Baku (HPP)", "Persediaan"}
	}
	return sharingExcludedCategories(uc.settingRepo)
}

// sharingExcludedCategories mengembalikan kategori beban yang TIDAK memotong
// dasar bagi hasil. Dipakai bersama oleh perhitungan bagi hasil dan penutupan
// shift agar keduanya memakai definisi beban yang sama (BUG-016).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func sharingExcludedCategories(settingRepo repository.SettingRepository) []string {
	if settingRepo != nil {
		if s, err := settingRepo.FindByKey("sharing_excluded_categories"); err == nil && s.Value != "" {
			var cats []string
			if err := json.Unmarshal([]byte(s.Value), &cats); err == nil && len(cats) > 0 {
				return cats
			}
		}
	}
	return alwaysExcludedFromSharing
}

// validateRatio menegakkan keputusan #4: porsi Owner + pool barista wajib 100%.
// Pool diturunkan sebagai 100-ownerPct; ownerPct di luar (0,100] ditolak.
func validateRatio(ownerPct float64) (float64, error) {
	if ownerPct <= 0 {
		ownerPct = 60
	}
	if ownerPct <= 0 || ownerPct > 100 {
		return 0, domainErrors.NewInvalidInputError("porsi owner harus antara 0 sampai 100")
	}
	poolPct := 100 - ownerPct
	if poolPct < 0 || poolPct > 100 {
		return 0, domainErrors.NewInvalidInputError("total rasio owner + pool barista harus tepat 100%")
	}
	return poolPct, nil
}

// maxCashbonDeductionPct adalah batas maksimal potongan kasbon terhadap bagi
// hasil barista dalam satu periode. Default 1.00 = 100% (total jatah barista
// dapat digunakan untuk melunasi kasbon). Sisa yang belum terpotong diangsur
// ke periode berikutnya via RemainingBalance. Total Bersih tidak boleh minus
// (clamp ke Rp 0).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
const maxCashbonDeductionPct = 1.00

// roundIDR membulatkan ke rupiah penuh (keputusan terkunci #2).
// Aturan lama Rp250 dihapus: sisa yang tak habis dibagi dicatat sebagai
// sisa kas, bukan dibulatkan ke barista/owner tertentu.
func roundIDR(x float64) float64 { return math.Round(x) }

// marshalShiftBreakdown serializes shift breakdown to JSON string (empty if nil).
func marshalShiftBreakdown(sb []entity.ShiftBreakdown) string {
	if len(sb) == 0 {
		return ""
	}
	b, err := json.Marshal(sb)
	if err != nil {
		return ""
	}
	return string(b)
}

// splitEqualShare membagi pool sama rata ke n pembagi dalam rupiah penuh.
// Mengembalikan bagian per orang dan sisa yang kembali ke kas toko.
// n <= 0 → share 0 dan seluruh pool menjadi sisa (plus warning di caller).
func splitEqualShare(pool float64, n int) (share, remainder float64) {
	if n <= 0 || pool <= 0 {
		return 0, pool
	}
	share = math.Floor(pool / float64(n))
	return share, pool - share*float64(n)
}

// calcResult holds the result of a shared calculation used by Preview, Finalize, and Recalculate.
type calcResult struct {
	Basis             float64
	Tax               float64
	ServiceFee        float64
	NetRevenue        float64
	Cogs              float64
	Expenses          float64
	GrossMargin       float64
	NetProfit         float64
	SharingBasis      float64
	KeeperAmount      float64
	OwnerAmount       float64
	SisaKas           float64 // B3: total sisa rupiah yang kembali ke kas
	SelisihPendapatan float64 // revenue tak terpetakan ke jendela shift mana pun
	SelisihCogs       float64 // COGS tak terpetakan ke jendela shift mana pun
	// BasisDistributed: Σ basis shift yang benar-benar dibagi (mode multi-shift).
	// BasisUnmapped: SharingBasis − BasisDistributed (basis dari order di luar
	// jendela shift). Single-shift: Distributed = SharingBasis, Unmapped = 0.
	BasisDistributed float64
	BasisUnmapped    float64
	Products         []entity.ProductSalesVolume
	PerProduct       []entity.ProductSharingDetail
	PerProductJSON   string
}

// calcFinancials computes profit-sharing amounts from raw financial data.
// C1: rounds to nearest 250 IDR (integer).
// C2: clamps negative sharingBasis to 0 (no one pays when there's a loss).
// ownerPct: owner percentage (default 60). Owner gets ownerPct% of sharingBasis.
// If people provided, remaining pool is split among baristas by their sharePct.
// OwnerPct cannot be 0 for the function to work, defaults to 60.
// calcFinancials computes profit-sharing amounts from raw financial data.
// taxPct/servicePct: percentages from owner settings (e.g., 10 = 10%).
// basisType: "gross" (Gross Margin / Pendapatan Bersih - COGS) or "net" (Net Profit / Gross Margin - Beban Operasional)
// totalPeriodDays: total calendar days in the period (inclusive)
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// resolveSharingBasisAmount menentukan dasar bagi hasil ("gross" = Laba Kotor,
// "net" = Laba Bersih). Saat usaha rugi (< 0), hasilnya di-clamp ke 0 sesuai
// aturan C2 dan perjanjian (tidak ada bagi hasil saat rugi, tidak fallback ke grossMargin).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func resolveSharingBasisAmount(basisType string, grossMargin, netProfit float64) float64 {
	basis := netProfit
	if basisType == "gross" {
		basis = grossMargin
	}
	if basis < 0 {
		return 0
	}
	return basis
}

func calcFinancials(basis, cogs, expenses, ratio float64, products []entity.ProductSalesVolume, ownerPct float64, people []entity.ProfitSharingPerson, taxPct, servicePct float64, basisType string, totalPeriodDays int) calcResult {
	// Potong pajak dan biaya layanan dari pendapatan kotor sesuai pengaturan owner
	taxRate := taxPct / 100.0
	serviceRate := servicePct / 100.0
	tax := roundIDR(basis * taxRate)
	serviceFee := roundIDR(basis * serviceRate)
	// B1: pajak & service hanya INFO — tidak memotong dasar bagi hasil.
	// Laba kotor = revenue murni menu - COGS.
	netRevenue := basis - tax - serviceFee

	grossMargin := basis - cogs
	netProfit := grossMargin - expenses

	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	// Tentukan sharingBasis berdasarkan pilihan basisType (C2: clamp < 0 → 0).
	sharingBasis := resolveSharingBasisAmount(basisType, grossMargin, netProfit)

	// C1: Bulatkan ke rupiah penuh (keputusan #2).
	keeperAmount := roundIDR(sharingBasis * ratio / 100)
	ownerAmount := sharingBasis - keeperAmount

	perProduct := make([]entity.ProductSharingDetail, len(products))
	for i, p := range products {
		perProduct[i] = entity.ProductSharingDetail{
			ProductID:   p.ProductID,
			ProductName: p.Name,
			Revenue:     p.Revenue,
			Cogs:        p.TotalCogs,
			GrossMargin: p.Revenue - p.TotalCogs,
		}
	}
	perProductJSON, _ := json.Marshal(perProduct)

	result := calcResult{
		Basis:          basis,
		Tax:            tax,
		ServiceFee:     serviceFee,
		NetRevenue:     netRevenue,
		Cogs:           cogs,
		Expenses:       expenses,
		GrossMargin:    grossMargin,
		NetProfit:      netProfit,
		SharingBasis:   sharingBasis,
		KeeperAmount:   keeperAmount,
		OwnerAmount:    ownerAmount,
		Products:       products,
		PerProduct:     perProduct,
		PerProductJSON: string(perProductJSON),
	}

	// Multi-person split: owner gets ownerPct% of sharingBasis, baristas split remaining pool
	if ownerPct > 0 && len(people) > 0 {
		multiOwnerShare := roundIDR(sharingBasis * ownerPct / 100)
		baristaPool := sharingBasis - multiOwnerShare
		result.OwnerAmount = multiOwnerShare
		result.KeeperAmount = 0 // di-akumulasi dari jumlah amount semua barista di bawah

		// Calculate each person's share from barista pool
		totalBaristaPct := 0.0
		for _, p := range people {
			if p.Role != "owner" {
				totalBaristaPct += p.SharePct
			}
		}
		if totalBaristaPct == 0 {
			totalBaristaPct = 100
		}

		// Tahap 1: hitung share & potongan cuti per barista.
		// Potongan cuti TIDAK dialihkan ke owner lagi (kebijakan pemilik):
		// jatah barista cuti dialihkan ke barista yang masuk pada periode ini.
		totalLeave := 0.0
		for i := range people {
			if people[i].Role == "owner" {
				continue
			}
			share := roundIDR(baristaPool * people[i].SharePct / totalBaristaPct)
			people[i].GrossAmount = share
			var reduction float64
			if people[i].IsOnLeave {
				// Cuti penuh: seluruh jatah dialihkan ke barista yang masuk.
				reduction = share
			} else if people[i].LeaveDays > 0 {
				// Libur sebagian hari: proporsional hari libur terhadap total hari periode
				leaveDays := people[i].LeaveDays
				if leaveDays > totalPeriodDays {
					leaveDays = totalPeriodDays
				}
				reduction = roundIDR(share * float64(leaveDays) / float64(totalPeriodDays))
				if reduction > share {
					reduction = share
				}
			}
			people[i].LeaveReduction = reduction
			totalLeave += reduction
		}

		// Tahap 2: redistribusi potongan cuti ke barista yang HADIR PENUH
		// (proporsional SharePct). Barista yang sendiri cuti/libur tidak ikut
		// menerima redistribusi — kalau ikut, potongan cutinya kembali ke dirinya
		// sendiri sehingga potongan cuti tidak berfungsi. Bila tidak ada barista
		// hadir penuh, dana cuti dikembalikan ke kas (SisaKas).
		remainingLeave := totalLeave
		if totalLeave > 0 {
			presentPct := 0.0
			presentIdx := make([]int, 0, len(people))
			for i := range people {
				if people[i].Role == "owner" {
					continue
				}
				if people[i].GrossAmount > 0 && people[i].LeaveReduction <= 0 {
					presentIdx = append(presentIdx, i)
					presentPct += people[i].SharePct
				}
			}
			if presentPct <= 0 && len(presentIdx) > 0 {
				presentPct = float64(len(presentIdx))
			}
			for k, idx := range presentIdx {
				var extra float64
				if k == len(presentIdx)-1 {
					// Barista masuk terakhir menyerap sisa pembulatan agar total tepat.
					extra = remainingLeave
				} else {
					denom := presentPct
					num := people[idx].SharePct
					if people[idx].SharePct <= 0 {
						num = 1
					}
					extra = roundIDR(totalLeave * num / denom)
					if extra > remainingLeave {
						extra = remainingLeave
					}
				}
				if extra < 0 {
					extra = 0
				}
				people[idx].GrossAmount += extra
				remainingLeave -= extra
			}
		}

		// Tahap 3: potongan kasbon barista (maks 100% dari hak setelah cuti).
		totalBaristaAmount := 0.0
		totalCashbonBarista := 0.0
		for i := range people {
			if people[i].Role == "owner" {
				continue
			}
			subtotal := people[i].GrossAmount - people[i].LeaveReduction
			if subtotal < 0 {
				subtotal = 0
			}
			cashbon := people[i].CashbonReduction
			maxDeduction := roundIDR(subtotal * maxCashbonDeductionPct)
			if cashbon > maxDeduction {
				cashbon = maxDeduction
			}
			if cashbon > subtotal {
				cashbon = subtotal
			}
			if subtotal <= 0 {
				cashbon = 0
			}
			people[i].CashbonReduction = cashbon
			people[i].Amount = subtotal - cashbon
			totalBaristaAmount += people[i].Amount
			totalCashbonBarista += cashbon
		}
		result.KeeperAmount = totalBaristaAmount // total jatah barista setelah reduksi

		// Tahap 4: owner — tanpa cap (kebijakan pemilik), hanya dibatasi hak tersedia.
		// Potongan kasbon owner tidak menambah/mengurangi pihak lain; nominal
		// yang tidak dibayarkan kembali ke kas (SisaKas), bukan ke owner.
		ownerCashbon := 0.0
		for i := range people {
			if people[i].Role != "owner" {
				continue
			}
			cashbon := people[i].CashbonReduction
			if cashbon < 0 {
				cashbon = 0
			}
			if multiOwnerShare <= 0 {
				cashbon = 0
			} else if cashbon > multiOwnerShare {
				cashbon = multiOwnerShare
			}
			people[i].GrossAmount = multiOwnerShare
			people[i].LeaveReduction = 0
			people[i].CashbonReduction = cashbon
			people[i].Amount = multiOwnerShare - cashbon
			ownerCashbon += cashbon
		}
		// OwnerAmount = hak owner setelah potongan kasbon (payout net). Nominal
		// potongan sudah dikembalikan ke kas lewat SisaKas, sehingga
		// owner + barista + sisa == basis tetap konservatif.
		result.OwnerAmount = multiOwnerShare - ownerCashbon

		// Konservasi: potongan kasbon (barista + owner) dan dana cuti yang tak
		// tersalurkan kembali ke kas sebagai SisaKas, sehingga
		// owner + barista + sisa == basis tetap terpenuhi (validateDistribution).
		result.SisaKas += totalCashbonBarista + ownerCashbon + remainingLeave
	}

	return result
}

// hasShiftAssignedBarista returns true if at least one barista has an explicit
// shift assignment (ShiftIDs not empty).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func hasShiftAssignedBarista(people []entity.ProfitSharingPerson) bool {
	for _, p := range people {
		if p.Role == "owner" {
			continue
		}
		// Barista yang di-assign ke shift tertentu.
		if len(p.ShiftIDs) > 0 {
			return true
		}
		// Staf all-day (tanpa shift default) tetap mengaktifkan mode multi-shift
		// agar ikut pool di semua shift sesuai catatan UI — hanya jika ada data
		// kehadiran (attendance) yang tercatat, agar periode tanpa attendance
		// tetap fallback ke single-pool mode (kompatibel dengan test/legacy).
		if len(p.ShiftIDs) == 0 && p.Attendance != "" && p.Attendance != "{}" {
			return true
		}
	}
	return false
}

// resolveMultiShift returns the active shift configs when multi-shift mode
// applies (>= 2 active shifts AND at least one barista assigned to a shift).
// Returns nil for legacy single-period mode (backward compatible: all people
// with shift_id = NULL use the standard 100% single-pool calculation).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) resolveMultiShift(outletID uint, people []entity.ProfitSharingPerson) []entity.ShiftConfig {
	shifts, err := uc.shiftConfigRepo.FindByOutletID(outletID, true)
	if err != nil || len(shifts) < 2 {
		return nil
	}
	if !hasShiftAssignedBarista(people) {
		return nil
	}
	return shifts
}

// sumBaristaAmounts menjumlahkan jatah bersih seluruh barista (tanpa owner).
// Dipakai sebagai keeper_amount pada mode multi-shift agar kolom ringkasan
// konsisten dengan rincian per orang (BUG-038).
func sumBaristaAmounts(people []entity.ProfitSharingPerson) float64 {
	total := 0.0
	for _, p := range people {
		if p.Role != "owner" {
			total += p.Amount
		}
	}
	return total
}

// calcSharing computes the overall financials and the per-person distribution.
// In multi-shift mode it uses the per-shift equal-split calculation
// (see calcMultiShift); otherwise it falls back to the standard
// single-pool calculation (calcFinancials).
func (uc *ProfitSharingUsecase) calcSharing(basis, cogs, expenses, ratio float64, products []entity.ProductSalesVolume, ownerPct float64, people []entity.ProfitSharingPerson, taxPct, servicePct float64, basisType string, totalPeriodDays int, startNorm, endNorm string, outletID uint) (calcResult, []entity.ShiftBreakdown, error) {
	shifts := uc.resolveMultiShift(outletID, people)
	if len(shifts) > 0 {
		ms, err := uc.calcMultiShift(shifts, startNorm, endNorm, outletID, basisType, taxPct, servicePct, totalPeriodDays, expenses, basis, cogs, people)
		if err != nil {
			return calcResult{}, nil, err
		}
		// Overall financials without per-person split (people amounts are set
		// by calcMultiShift to avoid double-assignment).
		result := calcFinancials(basis, cogs, expenses, ratio, products, ownerPct, nil, taxPct, servicePct, basisType, totalPeriodDays)
		result.OwnerAmount = ms.Owner - ms.OwnerCashbon
		// BUG-038: pada mode multi-shift, jatah barista hanya dihitung per orang
		// oleh calcMultiShift. Sebelumnya kolom keeper_amount selalu 0 sehingga
		// daftar periode menampilkan "Jatah Barista Rp 0" walau people punya nilai.
		result.KeeperAmount = sumBaristaAmounts(people)
		result.SisaKas = ms.SisaKas
		result.SelisihPendapatan = ms.SelisihRevenue
		result.SelisihCogs = ms.SelisihCogs
		// Basis yang benar-benar didistribusikan = Σ SharingBasis tiap shift.
		// Selisihnya (order di luar jendela shift) tidak ikut dibagi dan wajib
		// tampil eksplisit agar header tidak menampilkan basis penuh yang menyesatkan.
		result.BasisDistributed = 0
		for _, b := range ms.Breakdown {
			result.BasisDistributed += b.SharingBasis
		}
		result.BasisUnmapped = result.SharingBasis - result.BasisDistributed
		return result, ms.Breakdown, nil
	}
	result := calcFinancials(basis, cogs, expenses, ratio, products, ownerPct, people, taxPct, servicePct, basisType, totalPeriodDays)
	result.BasisDistributed = result.SharingBasis
	result.BasisUnmapped = 0
	return result, nil, nil
}

// calcMultiShift computes profit sharing in multi-shift mode: Two-Tier split
// per shift (Owner % vs Barista Pool %) lalu pool dibagi SAMA RATA ke barista
// yang HADIR pada shift itu. Sisa rupiah yang tak habis dibagi kembali ke kas.
//
// Rules:
//   - Per-shift revenue/COGS come from GetShiftRevenue/GetShiftProductSales
//     (segmented by shift start/end time, supports overnight shifts).
//     Revenue = SUM(order_items.price * qty), pre-tax/service (B1).
//   - Expenses are not time-segmented in the DB, so total expenses are
//     allocated to each shift proportionally to its revenue share.
//   - Pembagi pool = barista dengan kehadiran tercatat pada shift itu dalam
//     periode berjalan dan tidak cuti penuh. Absen/libur = tidak masuk pembagi.
//   - Attendance is tracked per-date per-shift: each barista can work different
//     shifts on different dates; hak diakumulasi lintas shift yang diikuti.
//   - All amounts are rounded to rupiah penuh; remainder goes to kas (B2/B3).
//
// multiShiftResult adalah hasil kalkulasi multi-shift: total owner, total sisa
// kas, rincian per tipe shift, plus selisih rekonsiliasi terhadap angka periode.
type multiShiftResult struct {
	Owner          float64
	SisaKas        float64
	// OwnerCashbon adalah potongan kasbon pemilik yang tidak dibayarkan pada
	// periode ini (kembali ke kas). OwnerAmount akhir = Owner - OwnerCashbon.
	OwnerCashbon   float64
	Breakdown      []entity.ShiftBreakdown
	SelisihRevenue float64
	SelisihCogs    float64
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// calcMultiShift membagi pool tiap shift SAMA RATA per KEJADIAN HARIAN ke
// barista yang hadir (equal-split, B2). Sisa rupiah yang tak habis dibagi
// kembali ke kas (B3).
func (uc *ProfitSharingUsecase) calcMultiShift(shifts []entity.ShiftConfig, startNorm, endNorm string, outletID uint, basisType string, taxPct, servicePct float64, totalPeriodDays int, totalExpenses, totalRevenue, totalCogs float64, people []entity.ProfitSharingPerson) (multiShiftResult, error) {
	var out multiShiftResult
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}
	// B1: taxPct/servicePct hanya info tampilan, tidak memotong angka shift.
	_ = taxPct
	_ = servicePct

	type shiftCell struct {
		revenue, cogs, expenses, grossMargin, netProfit, sharingBasis, ownerShare, pool float64
		present                                                                         []int
	}
	// Angka harian per tipe shift dalam SATU query per shift (GROUP BY tanggal).
	cells := make([]map[string]*shiftCell, len(shifts))
	totalShiftRevenue := 0.0
	totalShiftCogs := 0.0
	for i, s := range shifts {
		rows, err := uc.periodRepo.GetDailyShiftFigures(startNorm, endNorm, s.StartTime, s.EndTime, outletID)
		if err != nil {
			return out, err
		}
		cells[i] = make(map[string]*shiftCell)
		for _, r := range rows {
			cells[i][r.Tanggal] = &shiftCell{revenue: r.Revenue, cogs: r.Cogs}
			totalShiftRevenue += r.Revenue
			totalShiftCogs += r.Cogs
		}
	}

	// Rekonsiliasi: angka tak terpetakan ke jendela jam mana pun wajib tampil
	// eksplisit (jangan disembunyikan). Penyebab: order ber-TIME di luar gabungan
	// [start,end) seluruh shift (mis. jam operasional di luar jam shift terkonfigurasi).
	out.SelisihRevenue = totalRevenue - totalShiftRevenue
	if out.SelisihRevenue < 0 && out.SelisihRevenue > -1 {
		out.SelisihRevenue = 0
	}
	out.SelisihCogs = totalCogs - totalShiftCogs
	if out.SelisihCogs < 0 && out.SelisihCogs > -1 {
		out.SelisihCogs = 0
	}

	// Parse attendance data for each person: map[date][]shiftID
	// Attendance JSON format: {"2026-10-01":[1,2],"2026-10-02":[1]}
	personAttendance := make(map[int]map[string][]uint)
	for idx, p := range people {
		if p.Attendance != "" && p.Attendance != "{}" {
			var attendanceMap map[string][]uint
			if err := json.Unmarshal([]byte(p.Attendance), &attendanceMap); err == nil {
				personAttendance[idx] = attendanceMap
			}
		}
	}

	// Parse period start/end for date comparison. Normalisasi ke tengah malam
	// agar iterasi mencakup SEMUA tanggal kalender DATE(startNorm)..DATE(endNorm)
	// — sama persis dengan filter DATE(col) BETWEEN DATE(?) AND DATE(?) di repo.
	// Tanpa normalisasi, komponen jam pada batas rentang membuat hari terakhir
	// terlewat sehingga Σ kartu shift < totalShiftRevenue (rekonsiliasi).
	sd := parseDatePS(startNorm)
	ed := parseDatePS(endNorm)
	startDate := time.Date(sd.Year(), sd.Month(), sd.Day(), 0, 0, 0, 0, wib)
	endDate := time.Date(ed.Year(), ed.Month(), ed.Day(), 0, 0, 0, 0, wib)

	// Daftar tanggal periode (batas kehadiran yang dihitung).
	var periodDates []string
	for d := startDate; !d.After(endDate); d = d.AddDate(0, 0, 1) {
		periodDates = append(periodDates, d.Format("2006-01-02"))
	}

	// Helper: barista yang hadir pada tanggal + shift tertentu.
	presentOn := func(dateStr string, shiftID uint) []int {
		var present []int
		for j := range people {
			if people[j].Role == "owner" || people[j].IsOnLeave {
				continue
			}
			for _, sid := range personAttendance[j][dateStr] {
				// Staf all-day (shift id 0) dianggap hadir di semua shift aktif.
				if sid == shiftID || sid == 0 {
					present = append(present, j)
					break
				}
			}
		}
		return present
	}

	// B2 EQUAL-SPLIT PER KEJADIAN HARIAN: pool satu tanggal dalam satu tipe
	// shift dibagi rata di antara yang hadir TANGGAL ITU. Barista yang libur
	// tanggal itu tidak masuk pembagi dan tidak mendapat bagian tanggal itu
	// (tanpa potongan proporsional ganda). Hak = akumulasi lintas tanggal.
	// Sisa rupiah -> kas toko (B3). Clamp kasbon setelah loop (B6).
	type shiftAgg struct {
		revenue, cogs, expenses, grossMargin, netProfit, sharingBasis, ownerShare, pool, dibagikan, sisa float64
		hari                                                                                             int
		names                                                                                            map[string]bool
		dailies                                                                                          []entity.ShiftDailyDetail
	}
	aggs := make([]*shiftAgg, len(shifts))
	for i := range aggs {
		aggs[i] = &shiftAgg{names: make(map[string]bool)}
	}
	grossAccum := make(map[int]float64)
	for i, s := range shifts {
		ownerPct := s.OwnerPct
		if ownerPct <= 0 {
			ownerPct = 60
		}
		for _, dateStr := range periodDates {
			cell := cells[i][dateStr]
			if cell == nil {
				cell = &shiftCell{}
				cells[i][dateStr] = cell
			}
			if totalShiftRevenue > 0 {
				cell.expenses = totalExpenses * cell.revenue / totalShiftRevenue
			}
			// B1: laba kotor = revenue murni - COGS (tanpa potongan pajak/service).
			cell.grossMargin = cell.revenue - cell.cogs
			cell.netProfit = cell.grossMargin - cell.expenses
			basis := resolveSharingBasisAmount(basisType, cell.grossMargin, cell.netProfit)
			cell.sharingBasis = basis
			cell.ownerShare = roundIDR(basis * ownerPct / 100)
			cell.pool = basis - cell.ownerShare
			cell.present = presentOn(dateStr, s.ID)

			share, remainder := splitEqualShare(cell.pool, len(cell.present))
			out.SisaKas += remainder
			for _, j := range cell.present {
				grossAccum[j] += share
				aggs[i].names[people[j].Name] = true
			}
			out.Owner += cell.ownerShare
			a := aggs[i]
			a.revenue += cell.revenue
			a.cogs += cell.cogs
			a.expenses += cell.expenses
			a.grossMargin += cell.grossMargin
			a.netProfit += cell.netProfit
			a.sharingBasis += basis
			a.ownerShare += cell.ownerShare
			a.pool += cell.pool
			a.dibagikan += share * float64(len(cell.present))
			a.sisa += remainder
			if cell.revenue > 0 || len(cell.present) > 0 {
				a.hari++
				names := make([]string, 0, len(cell.present))
				for _, j := range cell.present {
					names = append(names, people[j].Name)
				}
				a.dailies = append(a.dailies, entity.ShiftDailyDetail{
					Tanggal: dateStr, Revenue: cell.revenue, Cogs: cell.cogs,
					GrossMargin: cell.grossMargin, Expenses: cell.expenses,
					SharingBasis: cell.sharingBasis, OwnerPct: ownerPct,
					OwnerShare: cell.ownerShare, Pool: cell.pool,
					JumlahPembagi: len(cell.present), DaftarPembagi: names,
					JumlahDibagikan: share * float64(len(cell.present)), SisaKas: remainder,
				})
			}
		}
	}

	for j := range people {
		if people[j].Role == "owner" {
			continue
		}
		people[j].GrossAmount = grossAccum[j]
		people[j].LeaveReduction = 0
		// B6: potongan kasbon dibatasi pada hak yang tersedia; sisa saldo
		// dibawa ke periode berikut (RemainingBalance diisi caller).
		// Potongan kasbon maks 100% dari bagi hasil.
		subtotal := grossAccum[j]
		cashbon := people[j].CashbonReduction
		maxDeduction := roundIDR(subtotal * maxCashbonDeductionPct)
		if cashbon > maxDeduction {
			cashbon = maxDeduction
		}
		if cashbon > subtotal {
			cashbon = subtotal
		}
		if subtotal <= 0 {
			cashbon = 0
		}
		people[j].CashbonReduction = cashbon
		people[j].Amount = subtotal - cashbon
		people[j].RemainingBalance = 0 // dihitung caller dari total kasbon vs dipotong
	}

	// Konservasi: potongan kasbon barista TIDAK lagi dialihkan ke owner.
	// Nominal yang tidak dibayarkan kembali ke kas lewat SisaKas, sehingga
	// owner + barista + sisa == basis tetap terpenuhi (validateDistribution).
	totalCashbonBarista := 0.0
	for j := range people {
		if people[j].Role != "owner" {
			totalCashbonBarista += people[j].CashbonReduction
		}
	}

	// Owner: tanpa cap (kebijakan pemilik), hanya dibatasi hak tersedia.
	// Sisa kasbon owner yang tidak terpotong dibawa sebagai RemainingBalance.
	ownerCashbon := 0.0
	for i := range people {
		if people[i].Role != "owner" {
			continue
		}
		cashbon := people[i].CashbonReduction
		if cashbon < 0 {
			cashbon = 0
		}
		if out.Owner <= 0 {
			cashbon = 0
		} else if cashbon > out.Owner {
			cashbon = out.Owner
		}
		people[i].GrossAmount = out.Owner
		people[i].LeaveReduction = 0
		people[i].CashbonReduction = cashbon
		people[i].Amount = out.Owner - cashbon
		people[i].RemainingBalance = 0
		ownerCashbon += cashbon
	}
	out.SisaKas += totalCashbonBarista + ownerCashbon
	out.OwnerCashbon = ownerCashbon

	breakdown := make([]entity.ShiftBreakdown, len(shifts))
	for i, s := range shifts {
		a := aggs[i]
		names := make([]string, 0, len(a.names))
		for n := range a.names {
			names = append(names, n)
		}
		sort.Strings(names)
		breakdown[i] = entity.ShiftBreakdown{
			ShiftID:         s.ID,
			ShiftName:       s.Name,
			StartTime:       s.StartTime,
			EndTime:         s.EndTime,
			Revenue:         a.revenue,
			Cogs:            a.cogs,
			Expenses:        a.expenses,
			GrossMargin:     a.grossMargin,
			NetProfit:       a.netProfit,
			SharingBasis:    a.sharingBasis,
			OwnerPct:        s.OwnerPct,
			OwnerShare:      a.ownerShare,
			BaristaPool:     a.pool,
			JumlahPembagi:   len(names),
			DaftarPembagi:   names,
			JumlahDibagikan: a.dibagikan,
			SisaKas:         a.sisa,
			TotalHari:       a.hari,
			RincianHarian:   a.dailies,
		}
		if breakdown[i].DaftarPembagi == nil {
			breakdown[i].DaftarPembagi = []string{}
		}
	}
	out.Breakdown = breakdown
	return out, nil
}

// settlePeriodCashbons menerapkan potongan kasbon secara FIFO (tanggal terlama
// dahulu) untuk satu periode. Hanya sebesar yang benar-benar dipotong; bila
// kasbon lebih besar dari potongan, statusnya 'partial' dan sisanya
// (RemainingBalance) dibawa ke periode berikutnya. Amount asli tidak diubah.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func settlePeriodCashbons(tx *gorm.DB, periodID uint, people []entity.ProfitSharingPerson, cashbons []entity.BaristaCashbon) error {
	for i := range people {
		p := &people[i]
		if p.CashbonReduction <= 0 {
			continue
		}
		remaining := p.CashbonReduction
		for _, cb := range cashbons {
			if remaining <= 0 {
				break
			}
			if !matchesBarista(cb, *p) {
				continue
			}
			outstanding := cashbonOutstanding(cb)
			if outstanding <= 0 {
				continue
			}
			applied := math.Min(remaining, outstanding)
			newBalance := roundIDR(outstanding - applied)
			status := "partial"
			if newBalance <= 0 {
				newBalance = 0
				status = "settled"
			}
			updates := map[string]interface{}{
				"status":                status,
				"period_id":             periodID,
				"remaining_balance":     newBalance,
				"period_settled_amount": applied,
				"updated_at":            time.Now(),
			}
			// PersonID hanya diisi untuk barista (PK tabel baristas). Kasbon
			// owner tidak punya baris baristas, jadi jangan ditimpa dengan ID
			// baris profit_sharing_people (BUG-049).
			if cb.RecipientType != "owner" {
				updates["person_id"] = p.ID
			}
			if err := tx.Model(&models.BaristaCashbon{}).Where("id = ?", cb.ID).Updates(updates).Error; err != nil {
				return err
			}
			remaining -= applied
		}
		// Sisa kasbon yang belum tertutup dibawa ke periode berikutnya.
		p.RemainingBalance = remaining
	}
	return nil
}

// emitOwnerPayout membuat event outbox PSAK untuk pembayaran bagian owner
// (DR Prive / CR Kas). reference_id memakai ID Buku Kas agar unik per siklus
// pembayaran, sehingga periode yang dibayar ulang tetap menghasilkan jurnal.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func emitOwnerPayout(tx *gorm.DB, periodID uint, cb *models.CashBook) error {
	if cb == nil || cb.Amount <= 0 {
		return nil
	}
	return postgres.NewOutboxRepository(tx).Create(&entity.EventOutbox{
		EventType:     "profit_sharing.owner_paid",
		ReferenceType: "profit_sharing_owner",
		ReferenceID:   cb.ID,
		Payload: mustMarshal(map[string]interface{}{
			"cash_book_id": cb.ID,
			"period_id":    periodID,
			"amount":       cb.Amount,
			"outlet_id":    cb.OutletID,
			"date":         cb.Date.Format("2006-01-02"),
		}),
		Status: "pending",
	})
}

// voidProfitSharingJournals membatalkan jurnal pembayaran bagi hasil periode
// yang sudah dibayar: beban gaji barista, potongan kasbon, dan pembayaran owner.
// Dipanggil sebelum Buku Kas/Expense periode dihapus saat Recalculate/Delete.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) voidProfitSharingJournals(tx *gorm.DB, periodID, outletID uint) error {
	outboxRepo := postgres.NewOutboxRepository(tx)

	var expenses []models.Expense
	if err := tx.Where("outlet_id = ? AND notes = ?", outletID, fmt.Sprintf("profit_sharing_period_%d", periodID)).
		Find(&expenses).Error; err != nil {
		return err
	}
	for _, e := range expenses {
		// Void jurnal beban gaji (DR 5202 / CR Kas).
		if err := outboxRepo.Create(&entity.EventOutbox{
			EventType:     "expense.deleted",
			ReferenceType: "expense",
			ReferenceID:   e.ID,
			Payload: mustMarshal(map[string]interface{}{
				"id":    e.ID,
				"title": e.Title,
			}),
			Status: "pending",
		}); err != nil {
			return err
		}
		// Void jurnal potongan kasbon (bila baris ini punya potongan).
		if err := outboxRepo.Create(&entity.EventOutbox{
			EventType:     "cashbon.settlement_voided",
			ReferenceType: "cashbon_settlement",
			ReferenceID:   e.ID,
			Payload: mustMarshal(map[string]interface{}{
				"expense_id":   e.ID,
				"barista_name": e.Title,
			}),
			Status: "pending",
		}); err != nil {
			return err
		}
	}

	// Void pembayaran owner (reference terpisah, bisa lebih dari satu bila
	// terdapat beberapa penerima non-barista — suffix :person:<id>).
	ownerRef := fmt.Sprintf("profit-sharing-owner:%d", periodID)
	if ownerIDs, err := uc.cashBookRepo.FindIDsByReferencePrefix(ownerRef, outletID); err == nil {
		for _, id := range ownerIDs {
			if err := outboxRepo.Create(&entity.EventOutbox{
				EventType:     "profit_sharing.owner_void",
				ReferenceType: "profit_sharing_owner",
				ReferenceID:   id,
				Payload: mustMarshal(map[string]interface{}{
					"cash_book_id": id,
					"period_id":    periodID,
				}),
				Status: "pending",
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// restorePeriodCashbons mengembalikan kasbon yang dipotong oleh periode tertentu
// ke status belum lunas sebelum periode dihitung ulang atau dihapus. Nominal
// asli (Amount) tidak diubah; hanya RemainingBalance yang dikembalikan sebesar
// potongan periode ini (PeriodSettledAmount).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func restorePeriodCashbons(tx *gorm.DB, periodID, outletID uint) error {
	var linked []models.BaristaCashbon
	if err := tx.Where("period_id = ? AND outlet_id = ?", periodID, outletID).Find(&linked).Error; err != nil {
		return err
	}
	for _, m := range linked {
		restored := m.RemainingBalance + m.PeriodSettledAmount
		if restored < 0 {
			restored = 0
		}
		if restored > m.Amount {
			restored = m.Amount
		}
		status := "pending"
		switch {
		case m.Amount <= 0 || restored <= 0:
			status = "settled"
			restored = 0
		case restored < m.Amount:
			status = "partial"
		}
		if err := tx.Model(&models.BaristaCashbon{}).Where("id = ?", m.ID).Updates(map[string]interface{}{
			"status":                status,
			"remaining_balance":     restored,
			"period_settled_amount": 0,
			"period_id":             0,
			"person_id":             0,
			"updated_at":            time.Now(),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// cashbonOutstanding mengembalikan sisa utang kasbon yang belum terpotong.
// Amount selalu nominal asli (tidak pernah diubah) agar cocok dengan entri
// Buku Kas `cashbon:{id}`. RemainingBalance hanya bermakna bila lebih kecil
// dari Amount (hasil potongan sebagian).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func cashbonOutstanding(cb entity.BaristaCashbon) float64 {
	if cb.Status == "settled" {
		return 0
	}
	if cb.RemainingBalance > 0 && cb.RemainingBalance < cb.Amount {
		return cb.RemainingBalance
	}
	return cb.Amount
}

// matchesBarista mencocokkan catatan kasbon dengan barista terkait secara aman.
// Menghindari bug 0 == 0 saat person ID masih 0 (preview/draft), serta mendukung
// pencocokan nama secara case-insensitive dan whitespace-trimmed.
// Kasbon bertipe owner hanya cocok dengan baris owner (dan sebaliknya) agar
// potongan tidak tertukar antar peran.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func matchesBarista(cb entity.BaristaCashbon, person entity.ProfitSharingPerson) bool {
	if cb.RecipientType == "owner" {
		return person.Role == "owner"
	}
	if person.Role == "owner" {
		return false
	}
	// BUG-017: PersonID (PK baristas) adalah tautan stabil, nama hanya fallback.
	// Jeda nama yang diubah tidak memutus tautan kasbon historis.
	if cb.PersonID > 0 && person.PersonID > 0 && cb.PersonID == person.PersonID {
		return true
	}
	cbName := strings.TrimSpace(cb.BaristaName)
	pName := strings.TrimSpace(person.Name)
	if cbName != "" && pName != "" && strings.EqualFold(cbName, pName) {
		return true
	}
	return false
}

// periodCalc adalah hasil kalkulasi murni TANPA tulis DB (K4).
// Dipakai bersama oleh computeAndPersistDraft (owner, persist) dan
// CalculateOnly (manajer, read-only) agar manajer bisa meninjau pratinjau
// tanpa menimpa draft owner.
type periodCalc struct {
	startDate       time.Time
	endDate         time.Time
	result          calcResult
	expenseList     []entity.ExpenseBreakdown
	expenseListJSON string
	shiftBreakdown  []entity.ShiftBreakdown
	taxNote         string
	poolPct         float64
	basisType       string
	ownerPct        float64
	ratio           float64
}

// calculatePeriod menghitung bagi hasil periode tanpa menyentuh database.
// K4: satu-satunya jalur kalkulasi; persist dipisah di computeAndPersistDraft.
func (uc *ProfitSharingUsecase) calculatePeriod(start, end string, outletID uint, ratio float64, basisType string, ownerPct float64, people []entity.ProfitSharingPerson) (*periodCalc, error) {
	startDate := parseDatePS(start)
	endDate := parseDatePS(end)
	if startDate.IsZero() || endDate.IsZero() {
		return nil, domainErrors.NewInvalidInputError("format tanggal mulai atau akhir tidak valid")
	}

	// Normalisasi datetime string dari frontend ke format DB yang konsisten.
	// parseDatePS meng-interpret string lokal sebagai WIB lalu formatForDB
	// mengkonversinya ke UTC untuk query BETWEEN pada kolom TIMESTAMP MySQL.
	startNorm := formatForDB(startDate)
	endNorm := formatForDB(endDate)

	basis, err := uc.periodRepo.GetTotalRevenue(startNorm, endNorm, outletID)
	if err != nil {
		return nil, err
	}
	cogs, err := uc.orderItemRepo.GetTotalCogsRange(startNorm, endNorm, outletID)
	if err != nil {
		return nil, err
	}
	expenses, err := uc.periodRepo.GetTotalExpensesExcluding(startNorm, endNorm, uc.sharingExcluded(basisType), outletID)
	if err != nil {
		return nil, err
	}

	// M2: Handle error dari GetProductSalesVolume
	products, err := uc.orderItemRepo.GetProductSalesVolume(startNorm, endNorm, outletID)
	if err != nil {
		products = nil
	}

	// Defaults
	if basisType == "" {
		basisType = "net"
	}
	// B4: validasi rasio total 100% sebelum menghitung apa pun.
	poolPct, err := validateRatio(ownerPct)
	if err != nil {
		return nil, err
	}
	if ownerPct <= 0 {
		ownerPct = 60
	}

	// Ambil rincian pengeluaran itemized untuk transparansi nota beban (misal 150 Cup, Susu UHT, dll.)
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	expenseList, _ := uc.periodRepo.GetExpensesList(startNorm, endNorm, uc.sharingExcluded(basisType), outletID)
	isDeducted := (basisType != "gross")
	for i := range expenseList {
		expenseList[i].IsDeducted = isDeducted
	}
	expenseListJSON, _ := json.Marshal(expenseList)

	// Read tax & service fee from owner settings
	taxPct := 0.0
	servicePct := 0.0
	if taxSetting, err := uc.settingRepo.FindByKey("tax_percentage"); err == nil {
		taxPct, _ = strconv.ParseFloat(taxSetting.Value, 64)
	}
	if serviceSetting, err := uc.settingRepo.FindByKey("service_charge"); err == nil {
		servicePct, _ = strconv.ParseFloat(serviceSetting.Value, 64)
	}

	startCal := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, startDate.Location())
	endCal := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, endDate.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	// Cari kasbon pending barista pada outlet ini untuk dikaitkan ke draft
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Semua kasbon berstatus 'pending' milik barista di outlet bersangkutan wajib
	// diperhitungkan sebagai potongan kasbon aktif, tanpa terpotong oleh filter tanggal,
	// agar pinjaman kasbon yang belum lunas otomatis terpotong saat bagi hasil dihitung.
	cashbonTotals := make(map[int]float64)
	if len(people) > 0 {
		pendingCashbons, _ := uc.cashbonRepo.FindOutstandingByOutlet(outletID)
		for i := range people {
			if people[i].Role == "barista" || people[i].Role == "owner" {
				var personCashbons []entity.BaristaCashbon
				var totalCashbon float64
				for _, cb := range pendingCashbons {
					if matchesBarista(cb, people[i]) {
						outstanding := cashbonOutstanding(cb)
						if outstanding <= 0 {
							continue
						}
						personCashbons = append(personCashbons, cb)
						totalCashbon += outstanding
					}
				}
				// Backend adalah sumber kebenaran untuk kasbon pending barista — selalu hitung
				// ulang dari data DB. Jika di DB tidak ada kasbon pending tapi request sudah
				// membawa CashbonReduction (misal unit test), pertahankan nilai tersebut.
				if len(personCashbons) > 0 {
					people[i].CashbonReduction = totalCashbon
					people[i].Cashbons = personCashbons
				}
				if people[i].CashbonReduction > 0 {
					cashbonTotals[i] = people[i].CashbonReduction
				}
			}
		}
	}

	result, shiftBreakdown, err := uc.calcSharing(basis, cogs, expenses, ratio, products, ownerPct, people, taxPct, servicePct, basisType, totalPeriodDays, startNorm, endNorm, outletID)
	if err != nil {
		return nil, err
	}

	// B6: sisa kasbon yang tak tertutup hak periode dibawa ke periode berikut.
	for i, total := range cashbonTotals {
		rest := total - people[i].CashbonReduction
		if rest < 0 {
			rest = 0
		}
		people[i].RemainingBalance = rest
	}

	taxNote := fmt.Sprintf("Pajak (%.0f%%) & biaya layanan (%.0f%%) hanya info, tidak memotong dasar bagi hasil", taxPct, servicePct)

	return &periodCalc{
		startDate: startDate, endDate: endDate,
		result: result, expenseList: expenseList, expenseListJSON: string(expenseListJSON),
		shiftBreakdown: shiftBreakdown, taxNote: taxNote,
		poolPct: poolPct, basisType: basisType, ownerPct: ownerPct, ratio: ratio,
	}, nil
}

// computeAndPersistDraft calculates profit sharing for a period and persists
// a draft record. NOTE: This method writes to the database to create/update a
// draft period that can later be finalized or recalculated. The draft is
// overwritten on each call (idempotent per overlapping period). It never
// touches the cash book or PSAK journals — those are only recorded when the
// period is finalized/paid.
// ownerPct defaults to 60 if <= 0. people slice can be nil for legacy 2-person mode.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) computeAndPersistDraft(start, end string, outletID uint, ratio float64, basisType string, ownerPct float64, people []entity.ProfitSharingPerson) (*entity.ProfitSharingPeriod, *calcResult, []entity.ExpenseBreakdown, []entity.ShiftBreakdown, error) {
	pc, err := uc.calculatePeriod(start, end, outletID, ratio, basisType, ownerPct, people)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	result := pc.result
	shiftBreakdown := pc.shiftBreakdown
	expenseList := pc.expenseList
	expenseListJSON := pc.expenseListJSON
	startDate := pc.startDate
	endDate := pc.endDate
	taxNote := pc.taxNote
	poolPct := pc.poolPct
	basisType = pc.basisType
	ownerPct = pc.ownerPct
	ratio = pc.ratio

	period := entity.ProfitSharingPeriod{
		OutletID:           outletID,
		PeriodStart:        startDate, // disimpan ke DB; GORM akan gunakan loc=Local dari DSN
		PeriodEnd:          endDate,
		BasisAmount:        result.Basis,
		TotalCogs:          result.Cogs,
		TotalExpenses:      result.Expenses,
		NetProfit:          result.NetProfit,
		Ratio:              ratio,
		KeeperAmount:       result.KeeperAmount,
		OwnerAmount:        result.OwnerAmount,
		Status:             "draft",
		PerProduct:         result.PerProductJSON,
		ExpensesBreakdown:  string(expenseListJSON),
		TaxNote:            taxNote,
		BasisType:          basisType,
		OwnerPct:           ownerPct,
		PoolPct:            poolPct,
		RatioEffectiveDate: &startDate,
		RoundingRemainder:  result.SisaKas,
		BasisDistributed:   result.BasisDistributed,
		ShiftsBreakdown:    marshalShiftBreakdown(shiftBreakdown),
		People:             people,
	}

	// M3: Handle error dari FindOverlappingPeriod
	overlapping, err := uc.periodRepo.FindOverlappingPeriod(outletID, startDate, endDate, 0)
	if err != nil && err != gorm.ErrRecordNotFound {
		// DB error — bukan "record not found", return error
		return nil, nil, nil, nil, err
	}

	if overlapping != nil {
		period.ID = overlapping.ID
		if err := uc.periodRepo.Update(&period); err != nil {
			return nil, nil, nil, nil, err
		}
	} else {
		if err := uc.periodRepo.Create(&period); err != nil {
			return nil, nil, nil, nil, err
		}
	}

	// Save people — wrapped in transaction to prevent race conditions
	// when multiple Preview calls target the same period.
	if len(people) > 0 {
		for i := range people {
			people[i].PeriodID = period.ID
		}
		tx := uc.db.Begin()
		if tx.Error != nil {
			return nil, nil, nil, nil, tx.Error
		}
		// Lock the period row to serialize concurrent previews
		var lockedPeriod models.ProfitSharingPeriod
		if err := tx.First(&lockedPeriod, period.ID).Error; err != nil {
			tx.Rollback()
			return nil, nil, nil, nil, err
		}
		// Delete existing people and upsert new ones atomically
		if err := tx.Where("period_id = ?", period.ID).Delete(&models.ProfitSharingPerson{}).Error; err != nil {
			tx.Rollback()
			return nil, nil, nil, nil, err
		}
		for i := range people {
			// BUG-017: resolve PersonID dari nama barista agar tautan stabil
			// meski nama barista diubah nanti.
			if people[i].Role == "barista" && people[i].PersonID == 0 {
				if b, err := uc.baristaRepo.FindByName(outletID, people[i].Name); err == nil {
					people[i].PersonID = b.ID
				}
			}
			shiftIDsJSON, _ := json.Marshal(people[i].ShiftIDs)
			shiftNamesJSON, _ := json.Marshal(people[i].ShiftNames)
			shiftPoolPctsJSON, _ := json.Marshal(people[i].ShiftPoolPcts)

			m := models.ProfitSharingPerson{
				PeriodID:         people[i].PeriodID,
				PersonID:         people[i].PersonID,
				Name:             people[i].Name,
				Role:             people[i].Role,
				SharePct:         people[i].SharePct,
				GrossAmount:      people[i].GrossAmount,
				LeaveReduction:   people[i].LeaveReduction,
				CashbonReduction: people[i].CashbonReduction,
				Amount:           people[i].Amount,
				IsOnLeave:        people[i].IsOnLeave,
				LeaveDays:        people[i].LeaveDays,
				LeaveDates:       people[i].LeaveDates,
				Attendance:       people[i].Attendance,
				ShiftIDs:         string(shiftIDsJSON),
				ShiftNames:       string(shiftNamesJSON),
				ShiftPoolPcts:    string(shiftPoolPctsJSON),
			}
			if err := tx.Create(&m).Error; err != nil {
				tx.Rollback()
				return nil, nil, nil, nil, err
			}
		}
		if err := tx.Commit().Error; err != nil {
			return nil, nil, nil, nil, err
		}
	}

	return &period, &result, expenseList, shiftBreakdown, nil
}

// Preview calculates profit sharing for a period and persists a draft record.
// It is a thin wrapper over computeAndPersistDraft that returns the full
// calculation payload for the UI.
func (uc *ProfitSharingUsecase) Preview(start, end string, outletID uint, ratio float64, basisType string, ownerPct float64, people []entity.ProfitSharingPerson) (*entity.ProfitSharingPreview, error) {
	period, result, expenseList, shiftBreakdown, err := uc.computeAndPersistDraft(start, end, outletID, ratio, basisType, ownerPct, people)
	if err != nil {
		return nil, err
	}
	return &entity.ProfitSharingPreview{
		Period: *period,
		Calculation: entity.Calculation{
			BasisAmount:       result.Basis,
			Tax:               result.Tax,
			ServiceFee:        result.ServiceFee,
			NetRevenue:        result.NetRevenue,
			TotalCogs:         result.Cogs,
			GrossProfit:       result.GrossMargin,
			TotalExpenses:     result.Expenses,
			NetProfit:         result.NetProfit,
			Ratio:             ratio,
			KeeperShare:       result.KeeperAmount,
			OwnerShare:        result.OwnerAmount,
			Breakdown:         expenseList,
			PerProduct:        result.PerProduct,
			Status:            "draft",
			Note:              period.TaxNote,
			SisaKas:           result.SisaKas,
			SelisihPendapatan: result.SelisihPendapatan,
			SelisihCogs:       result.SelisihCogs,
			BasisDistributed:  result.BasisDistributed,
			BasisUnmapped:     result.BasisUnmapped,
			DihitungPada:      time.Now().Format("2006-01-02 15:04:05"),
			BasisType:         period.BasisType,
			OwnerPct:          period.OwnerPct,
			PoolPct:           period.PoolPct,
			People:            people,
			Shifts:            shiftBreakdown,
		},
	}, nil
}

// PreviewReadOnly menghitung pratinjau TANPA menyimpan draft (K4).
// Untuk role manajer: meninjau angka tanpa menimpa draft owner.
func (uc *ProfitSharingUsecase) PreviewReadOnly(start, end string, outletID uint, ratio float64, basisType string, ownerPct float64, people []entity.ProfitSharingPerson) (*entity.ProfitSharingPreview, error) {
	pc, err := uc.calculatePeriod(start, end, outletID, ratio, basisType, ownerPct, people)
	if err != nil {
		return nil, err
	}
	result := pc.result
	return &entity.ProfitSharingPreview{
		Period: entity.ProfitSharingPeriod{
			OutletID: outletID, PeriodStart: pc.startDate, PeriodEnd: pc.endDate,
			BasisAmount: result.Basis, TotalCogs: result.Cogs, TotalExpenses: result.Expenses,
			NetProfit: result.NetProfit, Ratio: pc.ratio,
			KeeperAmount: result.KeeperAmount, OwnerAmount: result.OwnerAmount,
			Status: "draft", PerProduct: result.PerProductJSON,
			ExpensesBreakdown: pc.expenseListJSON, TaxNote: pc.taxNote,
			BasisType: pc.basisType, OwnerPct: pc.ownerPct, PoolPct: pc.poolPct,
			RoundingRemainder: result.SisaKas, BasisDistributed: result.BasisDistributed,
			People: people,
		},
		Calculation: entity.Calculation{
			BasisAmount: result.Basis, Tax: result.Tax, ServiceFee: result.ServiceFee,
			NetRevenue: result.NetRevenue, TotalCogs: result.Cogs, GrossProfit: result.GrossMargin,
			TotalExpenses: result.Expenses, NetProfit: result.NetProfit, Ratio: pc.ratio,
			KeeperShare: result.KeeperAmount, OwnerShare: result.OwnerAmount,
			Breakdown: pc.expenseList, PerProduct: result.PerProduct,
			Status: "draft", Note: pc.taxNote, SisaKas: result.SisaKas,
			SelisihPendapatan: result.SelisihPendapatan, SelisihCogs: result.SelisihCogs,
			BasisDistributed: result.BasisDistributed, BasisUnmapped: result.BasisUnmapped,
			DihitungPada: time.Now().Format("2006-01-02 15:04:05"),
			BasisType:    pc.basisType, OwnerPct: pc.ownerPct, PoolPct: pc.poolPct,
			People: people, Shifts: pc.shiftBreakdown,
		},
	}, nil
}

// SaveDraft persists a profit sharing draft explicitly (idempotent, tanpa
// harus finalize). Perhitungan keuangan dihitung ulang dari transaksi terbaru
// lalu di-upsert (update jika periode overlapping sudah ada, create jika belum)
// sehingga tidak ada duplikasi data draft. Draft tidak pernah menyentuh Buku
// Kas atau Jurnal PSAK.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) SaveDraft(start, end string, outletID uint, ratio float64, basisType string, ownerPct float64, people []entity.ProfitSharingPerson) (*entity.ProfitSharingPeriod, error) {
	period, _, _, _, err := uc.computeAndPersistDraft(start, end, outletID, ratio, basisType, ownerPct, people)
	if err != nil {
		return nil, err
	}
	return period, nil
}

// M1: fetchFinancialsWithTx runs the 3 financial queries inside a transaction for read consistency.
// basisType menentukan daftar kategori beban yang dikecualikan (net: hanya HPP; gross: semua operasional).
func (uc *ProfitSharingUsecase) fetchFinancialsWithTx(tx *gorm.DB, start, end string, outletID uint, basisType string) (basis, cogs, expenses float64, err error) {
	txPeriodRepo := postgres.NewProfitSharingPeriodRepository(tx)
	txOrderItemRepo := postgres.NewOrderItemRepository(tx)

	basis, err = txPeriodRepo.GetTotalRevenue(start, end, outletID)
	if err != nil {
		return
	}
	cogs, err = txOrderItemRepo.GetTotalCogsRange(start, end, outletID)
	if err != nil {
		return
	}
	expenses, err = txPeriodRepo.GetTotalExpensesExcluding(start, end, uc.sharingExcluded(basisType), outletID)
	return
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// AuditActor adalah pelaku operasi finansial yang wajib tercatat di audit_logs.
type AuditActor struct {
	ID   uint
	Name string
}

// writeProfitSharingAudit mencatat aksi berdampak uang pada periode bagi hasil.
// Best-effort: kegagalan audit tidak membatalkan operasi yang sudah committed,
// tetapi dilaporkan ke log agar tidak hilang diam-diam.
func (uc *ProfitSharingUsecase) writeProfitSharingAudit(actor AuditActor, aksi string, periodID, outletID uint, lama, baru interface{}) {
	if actor.ID == 0 && actor.Name == "" {
		return
	}
	w := NewAuditWriter(uc.db)
	if err := w.Write(outletID, actor.ID, actor.Name, aksi, "profit_sharing_period", periodID, lama, baru, "", "applied"); err != nil {
		log.Printf("WARNING: gagal menulis audit %s periode %d: %v", aksi, periodID, err)
	}
}

func (uc *ProfitSharingUsecase) periodStatus(id uint) string {
	period, err := uc.periodRepo.FindByID(id)
	if err != nil || period == nil {
		return ""
	}
	return period.Status
}

func firstOutletID(outletID []uint) uint {
	if len(outletID) == 0 {
		return 0
	}
	return outletID[0]
}

// FinalizeWithActor menjalankan Finalize lalu mencatat audit pelakunya.
func (uc *ProfitSharingUsecase) FinalizeWithActor(id uint, ratio float64, actor AuditActor, outletID ...uint) error {
	oldStatus := uc.periodStatus(id)
	if err := uc.Finalize(id, ratio, outletID...); err != nil {
		return err
	}
	uc.writeProfitSharingAudit(actor, "finalize", id, firstOutletID(outletID),
		map[string]interface{}{"status": oldStatus},
		map[string]interface{}{"status": "finalized", "ratio": ratio})
	return nil
}

// MarkAsPaidWithActor menjalankan MarkAsPaid lalu mencatat audit pelakunya.
func (uc *ProfitSharingUsecase) MarkAsPaidWithActor(id uint, actor AuditActor, outletID ...uint) error {
	oldStatus := uc.periodStatus(id)
	if err := uc.MarkAsPaid(id, outletID...); err != nil {
		return err
	}
	uc.writeProfitSharingAudit(actor, "mark_paid", id, firstOutletID(outletID),
		map[string]interface{}{"status": oldStatus},
		map[string]interface{}{"status": "paid"})
	return nil
}

// RecalculateWithActor menjalankan Recalculate lalu mencatat audit pelakunya.
func (uc *ProfitSharingUsecase) RecalculateWithActor(id uint, ratio float64, actor AuditActor, outletID ...uint) error {
	if err := uc.Recalculate(id, ratio, outletID...); err != nil {
		return err
	}
	uc.writeProfitSharingAudit(actor, "recalculate", id, firstOutletID(outletID),
		nil, map[string]interface{}{"ratio": ratio})
	return nil
}

func (uc *ProfitSharingUsecase) Finalize(id uint, ratio float64, outletID ...uint) error {
	if len(outletID) == 0 {
		return domainErrors.NewInvalidInputError("outlet ID required")
	}
	tx := uc.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	period, err := uc.periodRepo.FindByIDForUpdate(id, tx)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	effectiveOutlet, err := uc.resolvePeriodOutlet(period, outletID[0], tx)
	if err != nil {
		return err
	}
	if period.Status != "draft" {
		return domainErrors.NewInvalidInputError("hanya periode draft yang bisa di-finalize")
	}
	// Gunakan formatForDB (UTC) agar BETWEEN query cocok dengan data yang
	// disimpan MySQL sebagai TIMESTAMP (selalu UTC di server).
	start := formatForDB(period.PeriodStart)
	end := formatForDB(period.PeriodEnd)

	// M1: Jalankan query keuangan di dalam transaction untuk konsistensi baca
	basis, cogs, expenses, err := uc.fetchFinancialsWithTx(tx, start, end, effectiveOutlet, period.BasisType)
	if err != nil {
		return err
	}

	// M2: Handle error dari GetProductSalesVolume
	products, err := uc.orderItemRepo.GetProductSalesVolume(start, end, effectiveOutlet)
	if err != nil {
		products = nil
	}

	// Load people for this period
	people, _ := uc.profitSharingPersonRepo.GetByPeriodID(period.ID)

	ownerPct := period.OwnerPct
	if ownerPct <= 0 {
		ownerPct = 60
	}
	// B4: rasio snapshot periode terkunci; tolak nilai korup yang totalnya != 100%.
	if _, err := validateRatio(ownerPct); err != nil {
		return err
	}

	// Read tax & service fee from owner settings
	taxPct := 0.0
	servicePct := 0.0
	if taxSetting, err := uc.settingRepo.FindByKey("tax_percentage"); err == nil {
		taxPct, _ = strconv.ParseFloat(taxSetting.Value, 64)
	}
	if serviceSetting, err := uc.settingRepo.FindByKey("service_charge"); err == nil {
		servicePct, _ = strconv.ParseFloat(serviceSetting.Value, 64)
	}

	startCal := time.Date(period.PeriodStart.Year(), period.PeriodStart.Month(), period.PeriodStart.Day(), 0, 0, 0, 0, period.PeriodStart.Location())
	endCal := time.Date(period.PeriodEnd.Year(), period.PeriodEnd.Month(), period.PeriodEnd.Day(), 0, 0, 0, 0, period.PeriodEnd.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	result, shiftBreakdown, err := uc.calcSharing(basis, cogs, expenses, ratio, products, ownerPct, people, taxPct, servicePct, period.BasisType, totalPeriodDays, start, end, effectiveOutlet)
	if err != nil {
		return err
	}
	// BUG-039: tolak finalisasi bila total pembagian tidak konservatif
	// (owner + barista + sisa kas ≠ basis yang dibagi).
	if err := validateDistribution(result, people); err != nil {
		return err
	}
	taxNote := fmt.Sprintf("Pajak (%.0f%%) & biaya layanan (%.0f%%) hanya info, tidak memotong dasar bagi hasil", taxPct, servicePct)

	// Terapkan potongan kasbon secara FIFO (tanggal terlama dahulu).
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	outstandingCashbons, _ := uc.cashbonRepo.FindOutstandingByOutlet(effectiveOutlet)
	if err := settlePeriodCashbons(tx, period.ID, people, outstandingCashbons); err != nil {
		return err
	}

	// Update people amounts in DB
	if len(people) > 0 {
		// BUG-039: ikutkan transaksi agar rincian orang tidak tersimpan saat
		// header periode gagal diperbarui (atomicitas finalisasi).
		if err := uc.profitSharingPersonRepo.WithTx(tx).BulkUpsert(people); err != nil {
			return err
		}
	}

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	// Samakan filter dengan perhitungan (sharingExcluded) agar rincian yang
	// ditampilkan benar-benar mencerminkan beban yang memotong dasar bagi hasil.
	expensesList, _ := uc.periodRepo.GetExpensesList(start, end, uc.sharingExcluded(period.BasisType), effectiveOutlet)
	for idx := range expensesList {
		expensesList[idx].IsDeducted = (period.BasisType != "gross")
	}
	expensesBreakdownJSON, _ := json.Marshal(expensesList)

	if err := tx.Model(&models.ProfitSharingPeriod{}).Where("id = ?", period.ID).Updates(map[string]interface{}{
		"period_start":       period.PeriodStart,
		"period_end":         period.PeriodEnd,
		"basis_amount":       result.Basis,
		"total_expenses":     result.Expenses,
		"total_cogs":         result.Cogs,
		"net_profit":         result.NetProfit,
		"ratio":              ratio,
		"keeper_amount":      result.KeeperAmount,
		"owner_amount":       result.OwnerAmount,
		"status":             "finalized",
		"per_product":        result.PerProductJSON,
		"expenses_breakdown": string(expensesBreakdownJSON),
		"payment_note":       period.PaymentNote,
		"tax_note":           taxNote,
		"basis_type":         period.BasisType,
		"owner_pct":          ownerPct,
		"pool_pct":           100 - ownerPct,
		"ratio_locked_at":    time.Now(),
		"rounding_remainder": result.SisaKas,
		"basis_distributed":  result.BasisDistributed,
		"shifts_breakdown":   marshalShiftBreakdown(shiftBreakdown),
	}).Error; err != nil {
		return err
	}
	if err := tx.Commit().Error; err != nil {
		return err
	}
	committed = true
	return nil
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// M6: MarkAsPaid dijalankan dalam satu transaction untuk atomicitas.
// Creates one cashbook entry per person (owner + baristas).
func (uc *ProfitSharingUsecase) MarkAsPaid(id uint, outletID ...uint) error {
	if len(outletID) == 0 {
		return domainErrors.NewInvalidInputError("outlet ID required")
	}

	tx := uc.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	existing, err := uc.periodRepo.FindByID(id)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	effectiveOutlet, err := uc.resolvePeriodOutlet(existing, outletID[0], tx)
	if err != nil {
		return err
	}
	if existing.Status != "finalized" {
		return domainErrors.NewInvalidInputError("hanya periode finalized yang bisa ditandai sebagai dibayar")
	}

	ref := fmt.Sprintf("profit-sharing:%d", existing.ID)
	exists, _ := uc.cashBookRepo.ExistsByProfitSharingPeriod(existing.ID, effectiveOutlet)
	if exists {
		committed = true
		return nil
	}

	existing.Status = "paid"
	if err := tx.Model(&models.ProfitSharingPeriod{}).Where("id = ?", existing.ID).Updates(map[string]interface{}{
		"status": "paid",
	}).Error; err != nil {
		return err
	}

	// Load people for this period
	people, _ := uc.profitSharingPersonRepo.GetByPeriodID(existing.ID)

	outboxRepo := postgres.NewOutboxRepository(tx)
	ownerRef := fmt.Sprintf("profit-sharing-owner:%d", existing.ID)

	// If no people saved, create legacy single entry
	if len(people) == 0 {
		ownerCashBook := &entity.CashBook{
			OutletID:    effectiveOutlet,
			Date:        time.Now(),
			Method:      "Lainnya",
			Type:        "expense",
			Category:    "Bagi Hasil Owner",
			Amount:      existing.KeeperAmount,
			Description: fmt.Sprintf("Bagi hasil periode %s - %s", existing.PeriodStart.Format("02 Jan 2006"), existing.PeriodEnd.Format("02 Jan 2006")),
			Reference:   ownerRef,
		}
		created, err := uc.cashBookRepo.CreateIfAbsentTx(tx, ownerCashBook)
		if err != nil {
			return err
		}
		if created {
			ownerCashBookModel := &models.CashBook{
				OutletID:    ownerCashBook.OutletID,
				Date:        ownerCashBook.Date,
				Method:      ownerCashBook.Method,
				Type:        ownerCashBook.Type,
				Amount:      ownerCashBook.Amount,
				Description: ownerCashBook.Description,
				Reference:   ownerCashBook.Reference,
			}
			if err := emitOwnerPayout(tx, existing.ID, ownerCashBookModel); err != nil {
				return err
			}
		}
	} else {
		// Bersihkan entri expense lama untuk periode ini jika ada (idempotensi)
		// Vetted by AI - Manual Review Required by Senior Engineer/Manager
		_ = tx.Where("outlet_id = ? AND notes = ?", effectiveOutlet, fmt.Sprintf("profit_sharing_period_%d", existing.ID)).Delete(&models.Expense{}).Error

		// Create one cashbook entry and expense entry per person.
		// Amount == 0 tapi CashbonReduction > 0 masih diproses (emit cashbon.settled)
		// tanpa membuat entri kas keluar fiktif.
		for i, p := range people {
			if p.Amount <= 0 && p.CashbonReduction <= 0 {
				continue
			}
			roleLabel := "Pemilik"
			if p.Role == "barista" {
				roleLabel = p.Name
			}
			desc := fmt.Sprintf("Bagi hasil %s periode %s - %s", roleLabel, existing.PeriodStart.Format("02 Jan 2006"), existing.PeriodEnd.Format("02 Jan 2006"))
			if p.IsOnLeave {
				desc += fmt.Sprintf(" (Cuti, pengurangan Rp %.0f)", p.LeaveReduction)
			}
			if p.CashbonReduction > 0 {
				desc += fmt.Sprintf(" (Potong kasbon: Rp %.0f)", p.CashbonReduction)
			}
			personRef := ref
			if p.Role != "barista" {
				// Pembayaran owner memakai reference sendiri agar jurnalnya bisa
				// di-void tepat saat periode dihitung ulang (BUG-013).
				// Suffix :person: menjaga keunikan bila ada lebih dari satu
				// penerima non-barista (unique index ux_cash_books_reference
				// menolak reference duplikat).
				personSuffix := p.PersonID
				if personSuffix == 0 {
					personSuffix = uint(i + 1)
				}
				personRef = fmt.Sprintf("%s:person:%d", ownerRef, personSuffix)
			} else {
				// BUG-031: setiap barista pakai reference unik agar unique index
				// ux_cash_books_reference tidak menolak entri ke-2 dan seterusnya
				// (Error 1062 Duplicate entry 'profit-sharing:<id>').
				personSuffix := p.PersonID
				if personSuffix == 0 {
					personSuffix = uint(i + 1)
				}
				personRef = fmt.Sprintf("%s:person:%d", ref, personSuffix)
			}
			category := "Gaji & Upah"
			if p.Role != "barista" {
				category = "Bagi Hasil Owner"
			}
			cashBookEntry := &entity.CashBook{
				OutletID:    effectiveOutlet,
				Date:        time.Now(),
				// Fase 3: seragamkan metode pembayaran bagi hasil (barista & owner)
				// ke "Cash" agar selaras dengan Expense & jurnal kredit 1101 Kas.
				Method:      "Cash",
				Type:        "expense",
				Category:    category,
				Amount:      p.Amount,
				Description: desc,
				Reference:   personRef,
			}
			created, err := uc.cashBookRepo.CreateIfAbsentTx(tx, cashBookEntry)
			if err != nil {
				return err
			}
			if !created {
				// Entri dengan reference ini sudah ada (idempotensi), lewati person ini.
				continue
			}

			// Masukkan bagi hasil barista/pegawai langsung ke Data Pengeluaran (kategori 'Gaji & Upah')
			// Vetted by AI - Manual Review Required by Senior Engineer/Manager
			if p.Role == "barista" {
				expenseTitle := fmt.Sprintf("Bagi Hasil: %s", p.Name)
				expenseRecord := models.Expense{
					Title:         expenseTitle,
					Amount:        p.Amount,
					Category:      "Gaji & Upah",
					CostType:      "variable",
					PaymentMethod: cashBookEntry.Method,
					Date:          time.Now(),
					Description:   desc,
					Notes:         fmt.Sprintf("profit_sharing_period_%d", existing.ID),
					OutletID:      effectiveOutlet,
				}
				if err := tx.Create(&expenseRecord).Error; err != nil {
					return err
				}
				// BUG-013: jurnal beban gaji (DR 5202 / CR Kas) lewat outbox.
				if err := outboxRepo.Create(&entity.EventOutbox{
					EventType:     "expense.created",
					ReferenceType: "expense",
					ReferenceID:   expenseRecord.ID,
					Payload: mustMarshal(map[string]interface{}{
						"id":             expenseRecord.ID,
						"title":          expenseRecord.Title,
						"amount":         expenseRecord.Amount,
						"category":       expenseRecord.Category,
						"payment_method": expenseRecord.PaymentMethod,
						"outlet_id":      expenseRecord.OutletID,
						"date":           expenseRecord.Date.Format("2006-01-02"),
					}),
					Status: "pending",
				}); err != nil {
					return err
				}
				// BUG-013: potongan kasbon → DR Beban Gaji / CR Piutang Karyawan.
				if p.CashbonReduction > 0 {
					if err := outboxRepo.Create(&entity.EventOutbox{
						EventType:     "cashbon.settled",
						ReferenceType: "cashbon_settlement",
						ReferenceID:   expenseRecord.ID,
						Payload: mustMarshal(map[string]interface{}{
							"expense_id":   expenseRecord.ID,
							"barista_name": p.Name,
							"amount":       p.CashbonReduction,
							"outlet_id":    effectiveOutlet,
							"date":         expenseRecord.Date.Format("2006-01-02"),
						}),
						Status: "pending",
					}); err != nil {
						return err
					}
				}
			} else {
				// R5: jatah owner juga dicatat di Data Pengeluaran (kategori
				// "Bagi Hasil Owner") agar nominalnya terlihat di menu
				// Pengeluaran. Baris ini dikecualikan dari dasar bagi hasil
				// lewat filter notes "profit_sharing_period_<id>" (BUG-012).
				// Jurnal tetap DR 3103 Prive / CR Kas (emitOwnerPayout) —
				// TIDAK emit expense.created agar tidak ada jurnal ganda.
				ownerExpense := models.Expense{
					Title:         fmt.Sprintf("Bagi Hasil: Pemilik"),
					Amount:        p.Amount,
					Category:      "Bagi Hasil Owner",
					CostType:      "variable",
					PaymentMethod: cashBookEntry.Method,
					Date:          time.Now(),
					Description:   desc,
					Notes:         fmt.Sprintf("profit_sharing_period_%d", existing.ID),
					OutletID:      effectiveOutlet,
				}
				if ownerExpense.PaymentMethod == "" {
					ownerExpense.PaymentMethod = "Cash"
				}
				if err := tx.Create(&ownerExpense).Error; err != nil {
					return err
				}

				// BUG-013: pembayaran owner = prive (DR 3103 / CR Kas).
				ownerCashBookModel := &models.CashBook{
					OutletID:    cashBookEntry.OutletID,
					Date:        cashBookEntry.Date,
					Method:      cashBookEntry.Method,
					Type:        cashBookEntry.Type,
					Amount:      cashBookEntry.Amount,
					Description: cashBookEntry.Description,
					Reference:   cashBookEntry.Reference,
				}
				ownerCashBookModel.ID = cashBookEntry.ID
				if err := emitOwnerPayout(tx, existing.ID, ownerCashBookModel); err != nil {
					return err
				}
			}
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}
	committed = true
	return nil
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// M5: Recalculate dijalankan dalam transaction untuk atomicitas.
func (uc *ProfitSharingUsecase) Recalculate(id uint, ratio float64, outletID ...uint) error {
	if len(outletID) == 0 {
		return domainErrors.NewInvalidInputError("outlet ID required")
	}

	tx := uc.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	existing, err := uc.periodRepo.FindByID(id)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	effectiveOutlet, err := uc.resolvePeriodOutlet(existing, outletID[0], tx)
	if err != nil {
		return err
	}

	// Reverse cashbook entry jika periode sudah dibayar
	if existing.Status == "paid" {
		// BUG-013: batalkan jurnal pembayaran sebelum Buku Kas dihapus.
		if err := uc.voidProfitSharingJournals(tx, existing.ID, effectiveOutlet); err != nil {
			return err
		}
		if _, err := uc.cashBookRepo.DeleteByProfitSharingPeriod(existing.ID, []uint{effectiveOutlet}...); err != nil {
			return err
		}
	}

	// BUG-012: hapus expense bagi hasil periode ini agar tidak ikut terhitung
	// sebagai beban saat periode dihitung ulang.
	if err := tx.Where("outlet_id = ? AND notes = ?", effectiveOutlet, fmt.Sprintf("profit_sharing_period_%d", existing.ID)).
		Delete(&models.Expense{}).Error; err != nil {
		return err
	}

	// Gunakan formatForDB (UTC) agar BETWEEN query konsisten dengan Finalize.
	start := formatForDB(existing.PeriodStart)
	end := formatForDB(existing.PeriodEnd)

	// M1: Jalankan query keuangan di dalam transaction
	basis, cogs, expenses, err := uc.fetchFinancialsWithTx(tx, start, end, effectiveOutlet, existing.BasisType)
	if err != nil {
		return err
	}

	// M2: Handle error dari GetProductSalesVolume
	products, err := uc.orderItemRepo.GetProductSalesVolume(start, end, effectiveOutlet)
	if err != nil {
		products = nil
	}

	// Load people for this period
	people, _ := uc.profitSharingPersonRepo.GetByPeriodID(existing.ID)

	// BUG-039: tarik kehadiran terbaru dari Jadwal & Shift sebelum menghitung,
	// sehingga satu klik "Update Data" selalu memakai absensi terkini. Tanpa ini
	// periode baru tampil Rp 0 sampai user menekan "Sinkron Kehadiran" manual.
	if byName, err := uc.attendanceFromOps(existing); err == nil {
		applyOpsAttendance(existing, people, byName)
	}

	ownerPct := existing.OwnerPct
	if ownerPct <= 0 {
		ownerPct = 60
	}
	if _, err := validateRatio(ownerPct); err != nil {
		return err
	}

	// Read tax & service fee from owner settings
	taxPct := 0.0
	servicePct := 0.0
	if taxSetting, err := uc.settingRepo.FindByKey("tax_percentage"); err == nil {
		taxPct, _ = strconv.ParseFloat(taxSetting.Value, 64)
	}
	if serviceSetting, err := uc.settingRepo.FindByKey("service_charge"); err == nil {
		servicePct, _ = strconv.ParseFloat(serviceSetting.Value, 64)
	}

	startCal := time.Date(existing.PeriodStart.Year(), existing.PeriodStart.Month(), existing.PeriodStart.Day(), 0, 0, 0, 0, existing.PeriodStart.Location())
	endCal := time.Date(existing.PeriodEnd.Year(), existing.PeriodEnd.Month(), existing.PeriodEnd.Day(), 0, 0, 0, 0, existing.PeriodEnd.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	// Kembalikan dulu kasbon yang sebelumnya dipotong oleh periode ini, lalu
	// hitung ulang dari sisa utang terkini (pending + partial).
	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	if err := restorePeriodCashbons(tx, existing.ID, effectiveOutlet); err != nil {
		return err
	}
	outstandingCashbons, _ := uc.cashbonRepo.FindOutstandingByOutlet(effectiveOutlet)
	for i := range people {
		if people[i].Role == "barista" || people[i].Role == "owner" {
			var totalCashbon float64
			for _, cb := range outstandingCashbons {
				if matchesBarista(cb, people[i]) {
					totalCashbon += cashbonOutstanding(cb)
				}
			}
			people[i].CashbonReduction = totalCashbon
		}
	}

	result, shiftBreakdown, err := uc.calcSharing(basis, cogs, expenses, ratio, products, ownerPct, people, taxPct, servicePct, existing.BasisType, totalPeriodDays, start, end, effectiveOutlet)
	if err != nil {
		return err
	}

	// Update people amounts in DB
	if len(people) > 0 {
		// BUG-039: ikutkan transaksi agar penulisan rincian orang atomik dengan
		// header periode (sebelumnya memakai koneksi luar transaksi).
		if err := uc.profitSharingPersonRepo.WithTx(tx).BulkUpsert(people); err != nil {
			return err
		}
	}

	if err := tx.Model(&models.ProfitSharingPeriod{}).Where("id = ?", existing.ID).Updates(map[string]interface{}{
		"basis_amount":       result.Basis,
		"total_cogs":         result.Cogs,
		"total_expenses":     result.Expenses,
		"net_profit":         result.NetProfit,
		"ratio":              ratio,
		"keeper_amount":      result.KeeperAmount,
		"owner_amount":       result.OwnerAmount,
		"status":             "draft",
		"per_product":        result.PerProductJSON,
		"basis_type":         existing.BasisType,
		"owner_pct":          ownerPct,
		"pool_pct":           100 - ownerPct,
		"rounding_remainder": result.SisaKas,
		"basis_distributed":  result.BasisDistributed,
		"shifts_breakdown":   marshalShiftBreakdown(shiftBreakdown),
	}).Error; err != nil {
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}
	committed = true
	return nil
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// M6: Delete dijalankan dalam transaction untuk atomicitas (seperti Recalculate).
// Menghindari korupsi data bila satu langkah gagal setengah jalan.
func (uc *ProfitSharingUsecase) Delete(id uint, outletID ...uint) error {
	if len(outletID) == 0 {
		return domainErrors.NewInvalidInputError("outlet ID required")
	}

	tx := uc.db.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	existing, err := uc.periodRepo.FindByID(id)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	effectiveOutlet, err := uc.resolvePeriodOutlet(existing, outletID[0], tx)
	if err != nil {
		return err
	}

	// Reverse cashbook entry jika periode sudah dibayar
	if existing.Status == "paid" {
		// BUG-013: batalkan jurnal pembayaran sebelum Buku Kas dihapus.
		if err := uc.voidProfitSharingJournals(tx, existing.ID, effectiveOutlet); err != nil {
			return err
		}
		if _, err := uc.cashBookRepo.DeleteByProfitSharingPeriod(existing.ID, []uint{effectiveOutlet}...); err != nil {
			return err
		}
	}

	// Kembalikan kasbon yang dipotong periode ini agar tidak hilang saat periode dihapus.
	if err := restorePeriodCashbons(tx, existing.ID, effectiveOutlet); err != nil {
		return err
	}

	// BUG-012: hapus expense bagi hasil periode ini agar tidak menjadi beban periode lain.
	if err := tx.Where("outlet_id = ? AND notes = ?", effectiveOutlet, fmt.Sprintf("profit_sharing_period_%d", existing.ID)).
		Delete(&models.Expense{}).Error; err != nil {
		return err
	}

	// Delete people
	if err := uc.profitSharingPersonRepo.DeleteByPeriodID(existing.ID); err != nil {
		return err
	}

	if err := uc.periodRepo.Delete(id); err != nil {
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}
	committed = true
	return nil
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) GetAll(outletID ...uint) ([]entity.ProfitSharingPeriod, error) {
	periods, err := uc.periodRepo.FindAll(outletID...)
	if err != nil {
		return nil, err
	}
	// Fallback untuk periode historis yang belum memiliki snapshot rincian beban operasional atau people
	for i := range periods {
		if len(periods[i].People) == 0 {
			if people, err := uc.profitSharingPersonRepo.GetByPeriodID(periods[i].ID); err == nil && len(people) > 0 {
				periods[i].People = people
			}
		}
		// BUG-039: keeper_amount diturunkan dari rincian orang saat dibaca.
		// Kolom DB hanya cache; jika ada jalur hitung yang lupa mengisinya
		// (mis. mode multi-shift sebelum BUG-038) daftar periode tetap benar.
		if len(periods[i].People) > 0 {
			periods[i].KeeperAmount = sumBaristaAmounts(periods[i].People)
		}
		if periods[i].ExpensesBreakdown == "" && periods[i].TotalExpenses > 0 {
			start := formatForDB(periods[i].PeriodStart)
			end := formatForDB(periods[i].PeriodEnd)
			oID := periods[i].OutletID
			if len(outletID) > 0 && outletID[0] > 0 {
				oID = outletID[0]
			}
			expList, err := uc.periodRepo.GetExpensesList(start, end, uc.sharingExcluded(periods[i].BasisType), oID)
			if err == nil && len(expList) > 0 {
				for idx := range expList {
					expList[idx].IsDeducted = (periods[i].BasisType != "gross")
				}
				if b, err := json.Marshal(expList); err == nil {
					periods[i].ExpensesBreakdown = string(b)
				}
			}
		}
	}
	return periods, nil
}

// GetPeople returns the list of people for a given period.
func (uc *ProfitSharingUsecase) GetPeople(periodID uint, outletID ...uint) ([]entity.ProfitSharingPerson, error) {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("periode")
	}
	requested := uint(0)
	if len(outletID) > 0 {
		requested = outletID[0]
	}
	if !periodReadableBy(period.OutletID, requested) {
		return nil, domainErrors.NewNotFoundError("periode")
	}
	return uc.profitSharingPersonRepo.GetByPeriodID(periodID)
}

// SetLeave marks a person as on leave and sets their reduction amount, leave days, and leave dates.
// The reduction amount is the share that goes back to the owner (or redistributed).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) SetLeave(periodID uint, personID uint, isOnLeave bool, leaveDays int, leaveDates string, reduction float64) error {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	if period.Status != "draft" {
		return domainErrors.NewInvalidInputError("hanya periode draft yang bisa diatur cutinya")
	}
	person, err := uc.profitSharingPersonRepo.GetByID(personID)
	if err != nil {
		return domainErrors.NewNotFoundError("orang")
	}
	if person.PeriodID != periodID {
		return domainErrors.NewInvalidInputError("orang tidak termasuk dalam periode ini")
	}
	if person.Role == "owner" {
		return domainErrors.NewInvalidInputError("pemilik tidak bisa ditandai cuti")
	}

	startCal := time.Date(period.PeriodStart.Year(), period.PeriodStart.Month(), period.PeriodStart.Day(), 0, 0, 0, 0, period.PeriodStart.Location())
	endCal := time.Date(period.PeriodEnd.Year(), period.PeriodEnd.Month(), period.PeriodEnd.Day(), 0, 0, 0, 0, period.PeriodEnd.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	// Validate and normalize leaveDates: parse, filter invalid/out-of-range,
	// deduplicate, sort, and re-serialize as canonical JSON array.
	if leaveDates != "" {
		normalizedDates, err := normalizeLeaveDates(leaveDates, startCal, endCal)
		if err != nil {
			return domainErrors.NewInvalidInputError("format leave_dates tidak valid: " + err.Error())
		}
		leaveDates = normalizedDates
		// Recompute leaveDays from normalized dates if leaveDays is inconsistent
		if leaveDays <= 0 || leaveDays != len(normalizedDates) {
			leaveDays = len(normalizedDates)
		}
	} else if isOnLeave && leaveDays <= 0 {
		// Full leave without explicit dates: generate all dates in period
		allDates := generateDateRange(startCal, endCal)
		leaveDates = datesToJSON(allDates)
		leaveDays = len(allDates)
	}

	// Calculate reduction if not provided or 0
	if reduction <= 0 && person.GrossAmount > 0 {
		if isOnLeave {
			reduction = person.GrossAmount
		} else if leaveDays > 0 {
			if leaveDays > totalPeriodDays {
				leaveDays = totalPeriodDays
			}
			reduction = math.Round(person.GrossAmount*float64(leaveDays)/float64(totalPeriodDays)/250) * 250
			if reduction > person.GrossAmount {
				reduction = person.GrossAmount
			}
		}
	}

	// Also compute attendance from leave dates for backward compatibility
	// Leave dates = dates NOT attended; attendance = all other dates in period with default shifts
	if leaveDates != "" {
		var leaveDateList []string
		_ = json.Unmarshal([]byte(leaveDates), &leaveDateList)
		leaveDateSet := make(map[string]bool)
		for _, d := range leaveDateList {
			leaveDateSet[d] = true
		}

		// Build attendance map: for each date in period not in leave dates, assign default shifts
		attendanceMap := make(map[string][]uint)
		curr := startCal
		for !curr.After(endCal) {
			dateStr := curr.Format("2006-01-02")
			if !leaveDateSet[dateStr] {
				// Attend default shifts (person.ShiftIDs)
				if len(person.ShiftIDs) > 0 {
					attendanceMap[dateStr] = person.ShiftIDs
				}
			}
			curr = curr.AddDate(0, 0, 1)
		}

		attendanceJSON, _ := json.Marshal(attendanceMap)
		person.Attendance = string(attendanceJSON)
		_ = uc.profitSharingPersonRepo.UpdateAttendance(personID, string(attendanceJSON))
	}

	return uc.profitSharingPersonRepo.UpdateLeaveStatus(personID, isOnLeave, leaveDays, leaveDates, reduction)
}

// SyncAttendanceResult merangkum hasil sinkronisasi kehadiran dari modul
// Jadwal & Shift ke data Bagi Hasil.
type SyncAttendanceResult struct {
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	People  []string `json:"people"`
	Message string   `json:"message"`
}

// SyncAttendanceFromOps menarik data kehadiran aktual (status hadir /
// hadir_luar_jadwal) dari modul Jadwal & Shift untuk periode draft, lalu
// menulisnya ke Attendance JSON milik orang yang namanya cocok.
// Modul Jadwal tetap tidak menulis langsung ke Bagi Hasil; sinkronisasi ini
// eksplisit dipicu owner agar pemisahan modul tetap terjaga.
func (uc *ProfitSharingUsecase) SyncAttendanceFromOps(periodID, outletID uint) (*SyncAttendanceResult, error) {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return nil, domainErrors.NewNotFoundError("periode")
	}
	// BUG-040: periode legacy (outlet_id = 0) diadopsi ke outlet aktif seperti
	// pada Recalculate/Finalize (BUG-032). Tanpa ini sinkron mencari kehadiran
	// di outlet 0 dan selalu berakhir "tidak ada kehadiran yang cocok".
	if _, err := uc.resolvePeriodOutlet(period, outletID, uc.db); err != nil {
		return nil, err
	}
	if period.Status != "draft" {
		return nil, domainErrors.NewInvalidInputError("hanya periode draft yang bisa disinkronkan kehadirannya")
	}

	people, err := uc.profitSharingPersonRepo.GetByPeriodID(periodID)
	if err != nil {
		return nil, err
	}

	byName, err := uc.attendanceFromOps(period)
	if err != nil {
		return nil, err
	}

	result := &SyncAttendanceResult{People: []string{}}
	for _, person := range people {
		if person.Role == "owner" {
			continue
		}
		att := byName[strings.ToLower(strings.TrimSpace(person.Name))]
		if len(att) == 0 {
			result.Skipped++
			continue
		}
		attJSON, err := json.Marshal(att)
		if err != nil {
			return nil, err
		}
		if err := uc.SetAttendance(periodID, person.ID, string(attJSON)); err != nil {
			return nil, err
		}
		result.Updated++
		result.People = append(result.People, person.Name)
	}

	if result.Updated == 0 {
		result.Message = "Tidak ada kehadiran yang cocok. Pastikan nama barista di Bagi Hasil sama dengan nama di Jadwal & Shift."
	} else {
		result.Message = fmt.Sprintf("Kehadiran %d barista berhasil disinkronkan dari Jadwal & Shift.", result.Updated)
	}
	return result, nil
}

// attendanceFromOps memetakan kehadiran aktual dari modul Jadwal & Shift
// menjadi map nama barista (lowercase) -> tanggal -> daftar shift config ID.
// Dipakai bersama oleh SyncAttendanceFromOps dan Recalculate (BUG-039) agar
// aturan sumber kehadiran hanya ada di satu tempat.
func (uc *ProfitSharingUsecase) attendanceFromOps(period *entity.ProfitSharingPeriod) (map[string]map[string][]uint, error) {
	start := period.PeriodStart.Format("2006-01-02")
	end := period.PeriodEnd.Format("2006-01-02")
	attendances, err := uc.attendanceRepo.FindByOutletRange(period.OutletID, start, end)
	if err != nil {
		return nil, err
	}

	byName := make(map[string]map[string][]uint)

	addAttendance := func(name, date string, shiftID uint) {
		if name == "" || date == "" || shiftID == 0 {
			return
		}
		if byName[name] == nil {
			byName[name] = make(map[string][]uint)
		}
		// Hindari duplikasi shift yang sama pada tanggal yang sama.
		for _, sid := range byName[name][date] {
			if sid == shiftID {
				return
			}
		}
		byName[name][date] = append(byName[name][date], shiftID)
	}

	for _, a := range attendances {
		if a.Status != "hadir" && a.Status != "hadir_luar_jadwal" {
			continue
		}
		addAttendance(strings.ToLower(strings.TrimSpace(a.BaristaName)), a.Tanggal, a.ShiftConfigID)
	}

	// Juga masukkan jadwal yang statusnya "dijadwalkan" sebagai kehadiran terencana.
	// Attendance (clock-in) baru terbentuk setelah shift ditutup; tanpa ini,
	// periode yang baru saja dijadwalkan akan tampil "Libur" meski barista
	// sudah punya jadwal di Jadwal & Shift.
	schedules, err := uc.scheduleRepo.FindByRange(start, end, period.OutletID)
	if err != nil {
		return nil, err
	}
	for _, s := range schedules {
		if s.Status != "dijadwalkan" {
			continue
		}
		addAttendance(strings.ToLower(strings.TrimSpace(s.BaristaName)), s.Tanggal.Format("2006-01-02"), s.ShiftConfigID)
	}

	return byName, nil
}

// applyOpsAttendance menyalin kehadiran dari Jadwal & Shift ke people yang
// punya catatan pada periode ini. Barista tanpa catatan tidak diubah agar
// input manual tetap dihormati. Hari libur (leave_days) ikut dihitung ulang
// supaya mode single-pool tetap konsisten (BUG-039).
func applyOpsAttendance(period *entity.ProfitSharingPeriod, people []entity.ProfitSharingPerson, byName map[string]map[string][]uint) {
	if len(byName) == 0 {
		return
	}
	startCal := time.Date(period.PeriodStart.Year(), period.PeriodStart.Month(), period.PeriodStart.Day(), 0, 0, 0, 0, period.PeriodStart.Location())
	endCal := time.Date(period.PeriodEnd.Year(), period.PeriodEnd.Month(), period.PeriodEnd.Day(), 0, 0, 0, 0, period.PeriodEnd.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	for i := range people {
		if people[i].Role == "owner" {
			continue
		}
		att := byName[strings.ToLower(strings.TrimSpace(people[i].Name))]
		if len(att) == 0 {
			continue
		}
		b, err := json.Marshal(att)
		if err != nil {
			continue
		}
		people[i].Attendance = string(b)

		leaveDates := make([]string, 0, totalPeriodDays)
		for curr := startCal; !curr.After(endCal); curr = curr.AddDate(0, 0, 1) {
			dateStr := curr.Format("2006-01-02")
			if _, attended := att[dateStr]; !attended {
				leaveDates = append(leaveDates, dateStr)
			}
		}
		leaveDatesJSON, _ := json.Marshal(leaveDates)
		people[i].LeaveDates = string(leaveDatesJSON)
		people[i].LeaveDays = len(leaveDates)
		people[i].IsOnLeave = len(leaveDates) == totalPeriodDays
	}
}

// validateDistribution memastikan pembagian konservatif: jatah owner +
// jatah seluruh barista + sisa kas harus sama dengan basis yang benar-benar
// dibagikan (Σ basis per shift pada mode multi-shift). Selisih > Rp 2
// dianggap cacat perhitungan dan wajib ditolak sebelum status dikunci.
func validateDistribution(result calcResult, people []entity.ProfitSharingPerson) error {
	expected := result.BasisDistributed
	if expected <= 0 {
		expected = result.SharingBasis
	}
	keeper := result.KeeperAmount
	if len(people) > 0 {
		keeper = sumBaristaAmounts(people)
	}
	total := result.OwnerAmount + keeper + result.SisaKas
	if diff := math.Abs(total - expected); diff > 2 {
		return domainErrors.NewInvalidInputError(fmt.Sprintf(
			"pembagian tidak konservatif: owner %.0f + barista %.0f + sisa kas %.0f = %.0f, seharusnya %.0f (selisih %.0f). Periksa kehadiran shift dan pengaturan bagi hasil sebelum finalisasi.",
			result.OwnerAmount, keeper, result.SisaKas, total, expected, diff))
	}
	return nil
}

// SetAttendance updates a barista's per-date per-shift attendance.
// attendanceJSON: JSON map of date -> shift IDs, e.g., {"2026-10-01":[1,2],"2026-10-02":[1]}
// This is the new preferred way to track attendance, replacing leave_dates.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func (uc *ProfitSharingUsecase) SetAttendance(periodID uint, personID uint, attendanceJSON string) error {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	if period.Status != "draft" {
		return domainErrors.NewInvalidInputError("hanya periode draft yang bisa diatur kehadirannya")
	}
	person, err := uc.profitSharingPersonRepo.GetByID(personID)
	if err != nil {
		return domainErrors.NewNotFoundError("orang")
	}
	if person.PeriodID != periodID {
		return domainErrors.NewInvalidInputError("orang tidak termasuk dalam periode ini")
	}
	if person.Role == "owner" {
		return domainErrors.NewInvalidInputError("pemilik tidak bisa diatur kehadirannya")
	}

	// Validate attendance JSON
	var attendanceMap map[string][]uint
	if attendanceJSON != "" && attendanceJSON != "{}" {
		if err := json.Unmarshal([]byte(attendanceJSON), &attendanceMap); err != nil {
			return domainErrors.NewInvalidInputError("format attendance tidak valid: " + err.Error())
		}
	}

	// Also compute leave dates from attendance for backward compatibility
	// Leave dates = dates in period NOT in attendance
	startCal := time.Date(period.PeriodStart.Year(), period.PeriodStart.Month(), period.PeriodStart.Day(), 0, 0, 0, 0, period.PeriodStart.Location())
	endCal := time.Date(period.PeriodEnd.Year(), period.PeriodEnd.Month(), period.PeriodEnd.Day(), 0, 0, 0, 0, period.PeriodEnd.Location())
	totalPeriodDays := int(math.Round(endCal.Sub(startCal).Hours()/24)) + 1
	if totalPeriodDays < 1 {
		totalPeriodDays = 1
	}

	var leaveDates []string
	curr := startCal
	for !curr.After(endCal) {
		dateStr := curr.Format("2006-01-02")
		if _, attended := attendanceMap[dateStr]; !attended {
			leaveDates = append(leaveDates, dateStr)
		}
		curr = curr.AddDate(0, 0, 1)
	}

	leaveDatesJSON, _ := json.Marshal(leaveDates)
	isOnLeave := len(leaveDates) == totalPeriodDays
	leaveDays := len(leaveDates)

	// Calculate reduction based on missed days
	reduction := 0.0
	if person.GrossAmount > 0 && leaveDays > 0 {
		reduction = math.Round(person.GrossAmount*float64(leaveDays)/float64(totalPeriodDays)/250) * 250
		if reduction > person.GrossAmount {
			reduction = person.GrossAmount
		}
	}

	// Update both attendance and leave fields
	person.Attendance = attendanceJSON
	person.LeaveDates = string(leaveDatesJSON)
	person.LeaveDays = leaveDays
	person.IsOnLeave = isOnLeave
	person.LeaveReduction = reduction
	person.Amount = person.GrossAmount - reduction - person.CashbonReduction
	if person.Amount < 0 {
		person.Amount = 0
	}

	// Save attendance
	if err := uc.profitSharingPersonRepo.UpdateAttendance(personID, attendanceJSON); err != nil {
		return err
	}

	// Also update leave fields for backward compatibility
	return uc.profitSharingPersonRepo.UpdateLeaveStatus(personID, isOnLeave, leaveDays, string(leaveDatesJSON), reduction)
}

// AddPerson adds a new person to a period.
func (uc *ProfitSharingUsecase) AddPerson(periodID uint, person entity.ProfitSharingPerson) error {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	if period.Status != "draft" {
		return domainErrors.NewInvalidInputError("hanya periode draft yang bisa diubah orangnya")
	}
	person.PeriodID = periodID
	return uc.profitSharingPersonRepo.BulkUpsert([]entity.ProfitSharingPerson{person})
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
// RemovePerson removes a person from a period.
func (uc *ProfitSharingUsecase) RemovePerson(periodID uint, personID uint) error {
	period, err := uc.periodRepo.FindByID(periodID)
	if err != nil {
		return domainErrors.NewNotFoundError("periode")
	}
	if period.Status != "draft" {
		return domainErrors.NewInvalidInputError("hanya periode draft yang bisa diubah orangnya")
	}
	person, err := uc.profitSharingPersonRepo.GetByID(personID)
	if err != nil {
		return domainErrors.NewNotFoundError("orang")
	}
	if person.PeriodID != periodID {
		return domainErrors.NewInvalidInputError("orang tidak termasuk dalam periode ini")
	}
	return uc.profitSharingPersonRepo.DeleteByID(personID)
}

// parseDatePS mem-parse string datetime dari frontend dengan toleransi berbagai format.
// Menangani kasus URL decode di mana karakter '+' pada timezone offset berubah menjadi spasi ' '.
// H1: Date-only strings (e.g. "2026-09-10") diinterpretasi sebagai akhir hari (23:59:59 WIB).
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func parseDatePS(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}

	// Normalisasi URL-decoded '+' yang berubah menjadi space pada timezone offset:
	// misal "2026-08-23T16:00:00 07:00" -> "2026-08-23T16:00:00+07:00"
	// misal "2026-08-23 16:00:00 07:00" -> "2026-08-23T16:00:00+07:00"
	if idx := strings.LastIndex(s, " "); idx != -1 && idx+6 == len(s) {
		offsetPart := s[idx+1:]
		if len(offsetPart) == 5 && offsetPart[2] == ':' {
			s = s[:idx] + "+" + offsetPart
		}
	}

	formatsWithZone := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04Z07:00",
		"2006-01-02T15:04Z07:00",
	}
	for _, f := range formatsWithZone {
		if t, err := time.Parse(f, s); err == nil {
			return t.In(wib)
		}
	}

	formatsNoZone := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, f := range formatsNoZone {
		if t, err := time.Parse(f, s); err == nil {
			result := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, wib)
			// H1: Date-only → set ke 23:59:59 WIB (akhir hari)
			if f == "2006-01-02" && result.Hour() == 0 && result.Minute() == 0 && result.Second() == 0 {
				result = time.Date(result.Year(), result.Month(), result.Day(), 23, 59, 59, 0, wib)
			}
			return result
		}
	}

	return time.Time{}
}

// formatForDB memformat time.Time ke string "2006-01-02 15:04:05" TANPA
// konversi zona waktu. Kolom orders.order_time / orders.created_at bertipe
// DATETIME (bukan TIMESTAMP) dan menyimpan wall-clock WIB; server pun ber-TZ
// WIB. Konversi ke UTC membuat filter DATE() bergeser satu hari ke belakang
// (mis. 01 Okt 00:00 WIB menjadi 30 Sep 17:00) sehingga periode ikut menarik
// hari di luar rentang yang dipilih.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func formatForDB(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// normalizeLeaveDates parses, validates, deduplicates, and sorts leave dates.
// Returns canonical JSON array string of dates within [start, end] range.
func normalizeLeaveDates(raw string, start, end time.Time) (string, error) {
	dates := parseLeaveDates(raw)
	if len(dates) == 0 {
		return "[]", nil
	}

	seen := make(map[string]bool)
	var result []string
	for _, d := range dates {
		// Normalize to date-only for comparison
		dDate := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		sDate := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		eDate := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)

		if dDate.Before(sDate) || dDate.After(eDate) {
			continue // skip out-of-range dates
		}

		key := dDate.Format("2006-01-02")
		if !seen[key] {
			seen[key] = true
			result = append(result, key)
		}
	}

	// Sort ascending
	for i := 0; i < len(result)-1; i++ {
		for j := i + 1; j < len(result); j++ {
			if result[i] > result[j] {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	// Serialize as JSON array
	if len(result) == 0 {
		return "[]", nil
	}
	out := "["
	for i, d := range result {
		if i > 0 {
			out += ","
		}
		out += `"` + d + `"`
	}
	out += "]"
	return out, nil
}

// parseLeaveDates parses a comma-separated or JSON array string of dates.
func parseLeaveDates(raw string) []time.Time {
	var dates []time.Time
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return dates
	}

	// Try JSON array first
	if strings.HasPrefix(raw, "[") {
		// Simple JSON array parsing: strip brackets and split by comma
		inner := strings.TrimPrefix(raw, "[")
		inner = strings.TrimSuffix(inner, "]")
		for _, p := range strings.Split(inner, ",") {
			p = strings.TrimSpace(p)
			p = strings.Trim(p, `"`)
			if p == "" {
				continue
			}
			if t, err := time.Parse("2006-01-02", p); err == nil {
				dates = append(dates, t)
			}
		}
		return dates
	}

	// Comma-separated
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if t, err := time.Parse("2006-01-02", p); err == nil {
			dates = append(dates, t)
		}
	}
	return dates
}

// generateDateRange returns all dates from start to end inclusive.
func generateDateRange(start, end time.Time) []time.Time {
	var dates []time.Time
	s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	e := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	for !s.After(e) {
		dates = append(dates, s)
		s = s.AddDate(0, 0, 1)
	}
	return dates
}

// datesToJSON serializes a slice of dates as a JSON array string.
func datesToJSON(dates []time.Time) string {
	if len(dates) == 0 {
		return "[]"
	}
	out := "["
	for i, d := range dates {
		if i > 0 {
			out += ","
		}
		out += `"` + d.Format("2006-01-02") + `"`
	}
	out += "]"
	return out
}
