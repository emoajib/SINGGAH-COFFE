package usecase

import (
	"encoding/json"
	"strings"
	"testing"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// BUG-049: kasbon owner dicocokkan lewat recipient_type, bukan nama/PersonID.
// Kasbon barista tidak boleh terpotong dari hak owner dan sebaliknya.
func TestMatchesBarista_OwnerRecipientTypeSeparation(t *testing.T) {
	ownerCashbon := entity.BaristaCashbon{BaristaName: "Owner", RecipientType: "owner", Amount: 100000}
	ownerRow := entity.ProfitSharingPerson{Name: "Owner", Role: "owner"}
	baristaRow := entity.ProfitSharingPerson{Name: "RIO", Role: "barista"}

	assert.True(t, matchesBarista(ownerCashbon, ownerRow), "kasbon owner harus cocok dengan baris owner")
	assert.False(t, matchesBarista(ownerCashbon, baristaRow), "kasbon owner tidak boleh menyentuh barista")

	baristaCashbon := entity.BaristaCashbon{BaristaName: "Owner", RecipientType: "barista", Amount: 100000}
	assert.False(t, matchesBarista(baristaCashbon, ownerRow), "kasbon barista tidak boleh menyentuh owner")
	assert.True(t, matchesBarista(baristaCashbon, entity.ProfitSharingPerson{Name: "OWNER", Role: "barista"}),
		"kasbon barista tetap cocok dengan baris barista bernama sama")
}

// BUG-049: default recipient_type = barista untuk data/klien lama.
func TestCashbonUsecase_CreateDefaultsRecipientTypeBarista(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	c, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Rio", Amount: 50000, PaymentMethod: "Cash",
	}, 1)
	require.NoError(t, err)
	assert.Equal(t, "barista", c.RecipientType)

	var payloadRecipient string
	var ob models.PSAKEventOutbox
	require.NoError(t, db.Where("event_type = ? AND reference_id = ?", "cashbon.created", c.ID).First(&ob).Error)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(ob.Payload), &payload))
	if v, ok := payload["recipient_type"].(string); ok {
		payloadRecipient = v
	}
	assert.Equal(t, "barista", payloadRecipient)
}

// BUG-049: recipient_type tidak valid harus ditolak.
func TestCashbonUsecase_CreateRejectsUnknownRecipientType(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	_, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Rio", RecipientType: "vendor", Amount: 50000, PaymentMethod: "Cash",
	}, 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "jenis penerima")
}

// BUG-049: kasbon owner tidak me-resolve PersonID (owner bukan barista) dan
// mengirim outbox recipient_type=owner + Buku Kas berlabel "Kasbon Pemilik".
func TestCashbonUsecase_CreateOwnerOutboxAndCashBook(t *testing.T) {
	db := setupCashbonTestDB(t)
	uc := NewCashbonUsecase(db)

	// Barista master bernama sama agar terlihat bahwa resolusi PersonID di-skip.
	require.NoError(t, db.Create(&models.Barista{OutletID: 1, Name: "Owner", Status: "active"}).Error)

	c, err := uc.Create(&entity.BaristaCashbon{
		BaristaName: "Owner", RecipientType: "owner", Amount: 300000, PaymentMethod: "Cash",
	}, 1)
	require.NoError(t, err)
	assert.Equal(t, uint(0), c.PersonID, "owner tidak terdaftar di tabel baristas")

	var ob models.PSAKEventOutbox
	require.NoError(t, db.Where("event_type = ? AND reference_id = ?", "cashbon.created", c.ID).First(&ob).Error)
	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(ob.Payload), &payload))
	assert.Equal(t, "owner", payload["recipient_type"])

	var cb models.CashBook
	require.NoError(t, db.Where("reference = ?", cashbonRef(c.ID)).First(&cb).Error)
	assert.True(t, strings.Contains(cb.Description, "Kasbon Pemilik"),
		"deskripsi Buku Kas harus menandai kasbon pemilik, got %q", cb.Description)
	assert.Equal(t, "expense", cb.Type)
	assert.Equal(t, 300000.0, cb.Amount)
}

// BUG-049: potongan kasbon owner TIDAK dibatasi 50% (kebijakan pemilik: tidak
// ada cap persentase untuk owner) dan nominalnya kembali ke kas (SisaKas),
// tidak menambah hak pihak lain. Konservasi tetap terjaga.
func TestCalcFinancials_OwnerCashbonNoCapReturnsToKas(t *testing.T) {
	// Net profit 2,000,000; owner 60% = 1,200,000; pool barista 800,000.
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60, CashbonReduction: 900000},
		{Name: "Barista A", Role: "barista", SharePct: 20},
		{Name: "Barista B", Role: "barista", SharePct: 20},
	}

	res := calcFinancials(5000000, 2000000, 1000000, 40, nil, 60, people, 0, 0, "net", 7)

	var owner entity.ProfitSharingPerson
	for _, p := range people {
		if p.Role == "owner" {
			owner = p
		}
	}

	assert.Equal(t, 900000.0, owner.CashbonReduction, "owner tanpa cap 50% (500% dari hak pun boleh)")
	assert.Equal(t, 300000.0, owner.Amount)
	assert.Equal(t, 300000.0, res.OwnerAmount, "OwnerAmount = payout net setelah potongan kasbon")
	assert.Equal(t, 900000.0, res.SisaKas, "potongan kasbon owner kembali ke kas")

	total := res.OwnerAmount
	for _, p := range people {
		if p.Role != "owner" {
			total += p.Amount
		}
	}
	total += res.SisaKas
	assert.InDelta(t, res.SharingBasis, total, 2, "konservasi owner + barista + sisa == basis")
}

// BUG-049: di mode multi-shift, kasbon owner juga tanpa cap dan kembali ke kas.
func TestMultiShift_OwnerCashbonNoCapReturnsToKas(t *testing.T) {
	db := setupRangeDB(t)
	uc := NewProfitSharingUsecase(db)
	people := []entity.ProfitSharingPerson{
		{Name: "Owner", Role: "owner", SharePct: 60, CashbonReduction: 500000},
		{Name: "RIO", Role: "barista", SharePct: 20, ShiftIDs: []uint{1, 2},
			Attendance: `{"2026-10-01":[1],"2026-10-14":[1]}`},
	}
	res, _, err := uc.calcSharing(2000000, 400000, 0, 40, nil, 60, people, 0, 0, "gross", 14,
		"2026-10-01 00:00:00", "2026-10-14 23:59:00", 1)
	require.NoError(t, err)

	var rio, owner entity.ProfitSharingPerson
	for _, p := range people {
		switch p.Name {
		case "RIO":
			rio = p
		case "Owner":
			owner = p
		}
	}

	assert.Equal(t, 500000.0, owner.CashbonReduction, "owner tanpa cap 50%")
	assert.Equal(t, 460000.0, owner.Amount)
	assert.Equal(t, 460000.0, res.OwnerAmount, "OwnerAmount = payout net setelah potongan kasbon")
	assert.Equal(t, 640000.0, rio.Amount, "hak barista tidak terpengaruh kasbon owner")
	assert.Equal(t, 500000.0, res.SisaKas, "kasbon owner kembali ke kas")
	assert.InDelta(t, 1600000.0, owner.Amount+rio.Amount+res.SisaKas, 2, "konservasi tetap utuh")
}
