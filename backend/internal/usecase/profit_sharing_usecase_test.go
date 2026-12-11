package usecase

import (
	"math"
	"testing"

	"singgah-pos-backend/internal/domain/entity"
)

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestParseDatePS(t *testing.T) {
	tests := []struct {
		input    string
		expected string // formatted in WIB "2006-01-02 15:04:05"
	}{
		{
			input:    "2026-08-23T16:00:00+07:00",
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23T16:00:00 07:00", // query param with + decoded as space
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23T09:00:00Z", // UTC ISO string
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23T16:00:00",
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23T16:00",
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23 16:00:00",
			expected: "2026-08-23 16:00:00",
		},
		{
			input:    "2026-08-23",
			expected: "2026-08-23 23:59:59", // H1: date-only → end of day
		},
	}

	for _, tt := range tests {
		res := parseDatePS(tt.input)
		if res.IsZero() {
			t.Errorf("parseDatePS(%q) returned zero time, expected %s", tt.input, tt.expected)
			continue
		}
		formatted := res.In(wib).Format("2006-01-02 15:04:05")
		if formatted != tt.expected {
			t.Errorf("parseDatePS(%q) = %s; want %s", tt.input, formatted, tt.expected)
		}
	}
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestCalcFinancialsBasisTypeAndLeaveReduction(t *testing.T) {
	// Sample data from user:
	// Basis (Gross Revenue) = 4,598,000
	// COGS = 2,395,589 -> Gross Margin = 2,202,411
	// Expenses = 397,500 -> Net Profit = 1,804,911
	basis := 4598000.0
	cogs := 2395589.0
	expenses := 397500.0
	ratio := 40.0
	ownerPct := 60.0

	// Test 1: Basis Type Net vs Gross
	resNet := calcFinancials(basis, cogs, expenses, ratio, nil, ownerPct, nil, 0, 0, "net", 14)
	if resNet.SharingBasis != 1804911.0 {
		t.Errorf("expected Net SharingBasis to be 1804911, got %v", resNet.SharingBasis)
	}

	resGross := calcFinancials(basis, cogs, expenses, ratio, nil, ownerPct, nil, 0, 0, "gross", 14)
	if resGross.SharingBasis != 2202411.0 {
		t.Errorf("expected Gross SharingBasis to be 2202411, got %v", resGross.SharingBasis)
	}

	// Test 2: Multi-person with Barista Leave Days
	// 14 day period. RIO leaves 2 days (12 days attendance), SALMAN 0 days leave (14 days attendance)
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "RIO", Role: "barista", SharePct: 20, LeaveDays: 2},
		{Name: "SALMAN", Role: "barista", SharePct: 20, LeaveDays: 0},
	}

	resMulti := calcFinancials(basis, cogs, expenses, ratio, nil, ownerPct, people, 0, 0, "net", 14)

	// B7: angka rupiah-penuh (roundIDR, tanpa /250).
	// Owner base = Round(1804911 * 0.60) = 1082947
	// Barista pool = 1804911 - 1082947 = 721964
	// Normal share per barista (20% dari 40% = 50% pool) = Round(721964 * 0.5) = 360982
	// RIO leave reduction (2 / 14) = Round(360982 * 2 / 14) = 51569
	// RIO final amount = 360982 - 51569 = 309413
	// Potongan cuti RIO dialihkan ke barista yang masuk (SALMAN):
	// SALMAN final amount = 360982 + 51569 = 412551
	// Owner final amount = 1082947 (tanpa serapan cuti/kasbon)

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	var rio, salman, owner entity.ProfitSharingPerson
	for _, p := range people {
		switch p.Name {
		case "RIO":
			rio = p
		case "SALMAN":
			salman = p
		case "Owner":
			owner = p
		}
	}

	if rio.LeaveReduction != 51569 {
		t.Errorf("expected RIO LeaveReduction to be 51569, got %v", rio.LeaveReduction)
	}
	if rio.Amount != 309413 {
		t.Errorf("expected RIO Amount to be 309413, got %v", rio.Amount)
	}
	if salman.Amount != 412551 {
		t.Errorf("expected SALMAN Amount to be 412551 (360982 + 51569 cuti), got %v", salman.Amount)
	}
	if owner.Amount != 1082947 {
		t.Errorf("expected Owner Amount to be 1082947 (tanpa serapan cuti), got %v", owner.Amount)
	}
	if resMulti.OwnerAmount != 1082947 {
		t.Errorf("expected resMulti.OwnerAmount to be 1082947, got %v", resMulti.OwnerAmount)
	}
	// Konservasi: owner + barista + sisa kas == basis yang dibagi.
	conservation := resMulti.OwnerAmount + rio.Amount + salman.Amount + resMulti.SisaKas
	if math.Abs(conservation-resMulti.SharingBasis) > 2 {
		t.Errorf("konservasi rusak: total %v, basis %v", conservation, resMulti.SharingBasis)
	}
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestCalcFinancialsWithCashbonReduction(t *testing.T) {
	basis := 5000000.0
	cogs := 2000000.0
	expenses := 1000000.0
	ratio := 40.0
	ownerPct := 60.0
	// Net profit = 5,000,000 - 2,000,000 - 1,000,000 = 2,000,000
	// Owner base = 2,000,000 * 60% = 1,200,000
	// Barista pool = 800,000
	// Barista 1 (50% of barista pool) = 400,000. Has cashbon of 150,000 -> net = 250,000
	// Barista 2 (50% of barista pool) = 400,000. Has 0 cashbon -> net = 400,000
	// Owner = 1,200,000 (potongan kasbon TIDAK menambah owner)
	// SisaKas = 150,000 (potongan kasbon kembali ke kas)
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60},
		{Name: "Barista A", Role: "barista", SharePct: 20, CashbonReduction: 150000},
		{Name: "Barista B", Role: "barista", SharePct: 20, CashbonReduction: 0},
	}

	res := calcFinancials(basis, cogs, expenses, ratio, nil, ownerPct, people, 0, 0, "net", 7)

	// Vetted by AI - Manual Review Required by Senior Engineer/Manager
	var baristaA, baristaB, owner entity.ProfitSharingPerson
	for _, p := range people {
		switch p.Name {
		case "Barista A":
			baristaA = p
		case "Barista B":
			baristaB = p
		case "Owner":
			owner = p
		}
	}

	if baristaA.GrossAmount != 400000 {
		t.Errorf("expected Barista A GrossAmount to be 400000, got %v", baristaA.GrossAmount)
	}
	if baristaA.CashbonReduction != 150000 {
		t.Errorf("expected Barista A CashbonReduction to be 150000, got %v", baristaA.CashbonReduction)
	}
	if baristaA.Amount != 250000 {
		t.Errorf("expected Barista A Amount to be 250000, got %v", baristaA.Amount)
	}
	if baristaB.Amount != 400000 {
		t.Errorf("expected Barista B Amount to be 400000, got %v", baristaB.Amount)
	}
	if owner.Amount != 1200000 {
		t.Errorf("expected Owner Amount to be 1200000 (tanpa serapan kasbon), got %v", owner.Amount)
	}
	if res.OwnerAmount != 1200000 {
		t.Errorf("expected res.OwnerAmount to be 1200000, got %v", res.OwnerAmount)
	}
	if res.SisaKas != 150000 {
		t.Errorf("expected SisaKas to be 150000 (kasbon kembali ke kas), got %v", res.SisaKas)
	}
	// Check exact balance: Owner + Baristas + SisaKas = Net profit (2,000,000)
	totalDistributed := owner.Amount + baristaA.Amount + baristaB.Amount + res.SisaKas
	if totalDistributed != 2000000 {
		t.Errorf("expected total distributed + sisa = 2000000, got %v", totalDistributed)
	}
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestMatchesBarista(t *testing.T) {
	// Case 1: PersonID == 0 and cb.PersonID == 0 but DIFFERENT names -> MUST NOT MATCH (Bug 0 == 0 fix)
	cbRio := entity.BaristaCashbon{ID: 1, BaristaName: "RIO", PersonID: 0, Amount: 100000}
	pSalman := entity.ProfitSharingPerson{ID: 0, Name: "SALMAN", Role: "barista"}
	if matchesBarista(cbRio, pSalman) {
		t.Errorf("expected matchesBarista to return false for different names when ID=0, but got true (0==0 bug reproduced)")
	}

	// Case 2: Matching by name with case & whitespace variation -> MUST MATCH
	cbSalman := entity.BaristaCashbon{ID: 2, BaristaName: "  SALMAN  ", PersonID: 0, Amount: 100000}
	pSalman2 := entity.ProfitSharingPerson{ID: 0, Name: "salman", Role: "barista"}
	if !matchesBarista(cbSalman, pSalman2) {
		t.Errorf("expected matchesBarista to return true for name match with different cases/spaces")
	}

	// Case 3: Matching by PersonID > 0 -> MUST MATCH
	cbWithID := entity.BaristaCashbon{ID: 3, BaristaName: "Rio", PersonID: 10, Amount: 100000}
	pWithID := entity.ProfitSharingPerson{ID: 99, PersonID: 10, Name: "Rio B", Role: "barista"}
	if !matchesBarista(cbWithID, pWithID) {
		t.Errorf("expected matchesBarista to return true when PersonID matches and > 0")
	}

	// Case 4: Different PersonID > 0 -> MUST NOT MATCH
	pOtherID := entity.ProfitSharingPerson{ID: 11, Name: "Other", Role: "barista"}
	if matchesBarista(cbWithID, pOtherID) {
		t.Errorf("expected matchesBarista to return false when PersonID is different")
	}
}

