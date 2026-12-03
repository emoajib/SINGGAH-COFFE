package postgres

import (
	"strings"
	"testing"
)

// TestOutletWhere_MatchesScopeOutlet menahan BUG-029: klausa scope outlet untuk
// query RAW SQL harus sama dengan scopeOutlet() (GORM). Kalau salah satunya
// hanya memakai "outlet_id = ?", kartu ringkasan dan rincian menu memakai
// populasi data berbeda sehingga angkanya tidak pernah cocok.
func TestOutletWhere_MatchesScopeOutlet(t *testing.T) {
	ow, args := outletWhere("o", 1)
	if len(args) != 1 || args[0] != uint(1) {
		t.Fatalf("outletWhere harus mengikat tepat satu argumen outlet, dapat %#v", args)
	}
	for _, wajib := range []string{"o.outlet_id = ?", "o.outlet_id = 0", "o.outlet_id IS NULL"} {
		if !strings.Contains(ow, wajib) {
			t.Errorf("klausa outletWhere kehilangan %q: %s", wajib, ow)
		}
	}

	// Tanpa filter outlet, tidak boleh ada klausa apa pun.
	if owEmpty, argsEmpty := outletWhere("o"); owEmpty != "" || len(argsEmpty) != 0 {
		t.Errorf("outletWhere tanpa outlet harus kosong, dapat %q %#v", owEmpty, argsEmpty)
	}
}

// TestMenuQueries_UseSameDateFilter menahan BUG-030: rincian menu (kategori,
// produk terlaris, volume penjualan) wajib memakai filter tanggal yang sama
// dengan GetTotalSalesRange, yaitu DATE(COALESCE(order_time, created_at)).
func TestMenuQueries_UseSameDateFilter(t *testing.T) {
	const dateFilter = "DATE(COALESCE(o.order_time, o.created_at)) BETWEEN DATE(?) AND DATE(?)"
	queries := map[string]string{
		"categoryBreakdown":  categoryBreakdownBaseQuery,
		"topProducts":        topProductsBaseQuery,
		"productSalesVolume": productSalesVolumeBaseQuery,
	}
	for name, q := range queries {
		if !strings.Contains(q, dateFilter) {
			t.Errorf("%s tidak memakai filter tanggal yang sama dengan kartu total penjualan", name)
		}
		if !strings.Contains(q, "o.status = 'Completed'") {
			t.Errorf("%s kehilangan filter status Completed", name)
		}
	}
}
