package main

import (
	"strings"
	"testing"
	"time"
)

// TestPeopleByPeriodQuery_HasNoOutletFilter adalah regression test BUG-013b:
// tabel profit_sharing_people tidak punya kolom outlet_id, sehingga query
// dengan "AND outlet_id = ?" gagal dengan Error 1054 dan backfill menghasilkan
// 0 periode. Query juga harus punya tepat satu placeholder (period_id).
func TestPeopleByPeriodQuery_HasNoOutletFilter(t *testing.T) {
	if strings.Contains(peopleByPeriodQuery, "outlet_id") {
		t.Fatalf("query people tidak boleh memfilter outlet_id (kolom tidak ada): %s", peopleByPeriodQuery)
	}
	if got := strings.Count(peopleByPeriodQuery, "?"); got != 1 {
		t.Fatalf("query people harus punya tepat 1 placeholder (period_id), dapat %d: %s", got, peopleByPeriodQuery)
	}
	if !strings.Contains(peopleByPeriodQuery, "period_id = ?") {
		t.Fatalf("query people harus memfilter period_id: %s", peopleByPeriodQuery)
	}
}

// TestBackfillQueries_ExcludeSoftDeleted melindungi BUG-025: tabel memakai
// soft delete (deleted_at), jadi setiap query backfill wajib memfilter
// deleted_at IS NULL agar tidak membuat jurnal untuk data yang sudah dihapus.
func TestBackfillQueries_ExcludeSoftDeleted(t *testing.T) {
	queries := map[string]string{
		"peopleByPeriodQuery":          peopleByPeriodQuery,
		"ordersCompletedByOutletQuery": ordersCompletedByOutletQuery,
		"ordersVoidByOutletQuery":      ordersVoidByOutletQuery,
		"expensesByOutletQuery":        expensesByOutletQuery,
		"paidPeriodsByOutletQuery":     paidPeriodsByOutletQuery,
		"syncOrderTotalBaseQuery":      syncOrderTotalBaseQuery,
	}
	for name, q := range queries {
		if !strings.Contains(q, "deleted_at IS NULL") {
			t.Errorf("%s wajib memfilter deleted_at IS NULL: %s", name, q)
		}
	}
}

// TestIsValidPeriodEnd memastikan periode dengan tanggal nol/rusak (0000-00-00)
// tidak pernah dibuatkan jurnal.
func TestIsValidPeriodEnd(t *testing.T) {
	cases := []struct {
		name string
		in   time.Time
		want bool
	}{
		{"zero value", time.Time{}, false},
		{"year 0001", time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), false},
		{"0000-00-00 dari MySQL", time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), false},
		{"tahun 1999", time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC), false},
		{"periode valid", time.Date(2026, 9, 30, 23, 59, 0, 0, time.UTC), true},
	}
	for _, tc := range cases {
		if got := isValidPeriodEnd(tc.in); got != tc.want {
			t.Errorf("%s: isValidPeriodEnd(%s) = %v, want %v", tc.name, tc.in, got, tc.want)
		}
	}
}
