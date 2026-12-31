package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupPermRouter membangun router yang meniru route produksi untuk menguji
// RoleMiddleware yang permission-aware.
func setupPermRouter(t *testing.T, role string) (*gin.Engine, *usecase.PermissionUsecase) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:perm_mw_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.RolePermission{}))
	uc := usecase.NewPermissionUsecase(db)
	SetPermissionUsecase(uc)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_role", role)
		c.Next()
	})
	ok := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

	// Route tanpa RoleMiddleware (dipakai kasir di POS) — tidak boleh ikut diblokir.
	r.GET("/api/products", ok)
	r.GET("/api/customers", ok)
	r.GET("/api/orders", ok)
	// Endpoint "izin saya" harus terbuka untuk semua role.
	r.GET("/api/permissions/me", ok)
	// Route dengan batasan statis.
	r.GET("/api/reports/sales-summary", RoleMiddleware("owner"), ok)
	r.GET("/api/users", RoleMiddleware("owner"), ok)
	r.POST("/api/settings", RoleMiddleware("owner"), ok)
	r.PUT("/api/production-targets", RoleMiddleware("owner", "manager"), ok)
	// BUG-056: bagi hasil — manajer read-only (lihat draft owner, tidak memproses).
	r.GET("/api/profit-sharing", RoleMiddleware("owner", "manager"), ok)
	r.GET("/api/profit-sharing/:id/people", RoleMiddleware("owner", "manager"), ok)
	r.POST("/api/profit-sharing/draft", RoleMiddleware("owner"), ok)
	r.POST("/api/profit-sharing/:id/finalize", RoleMiddleware("owner"), ok)
	r.POST("/api/profit-sharing/:id/mark-paid", RoleMiddleware("owner"), ok)
	return r, uc
}

func do(r *gin.Engine, method, path string) int {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	r.ServeHTTP(w, req)
	return w.Code
}

// BUG-037: middleware permission global sempat memblokir kasir di /products,
// /customers, dan /permissions/me. Route tanpa batasan statis harus tetap
// mengikuti perilaku lama.
func TestBUG037_UnmappedRoutesKeepLegacyAccess(t *testing.T) {
	r, _ := setupPermRouter(t, "cashier")
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/products"))
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/customers"))
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/orders"))

	r2, _ := setupPermRouter(t, "manager")
	assert.Equal(t, http.StatusOK, do(r2, http.MethodGet, "/api/permissions/me"))
}

// Default matrix sesuai tabel Hak Akses yang disetujui owner (2026-12-06):
// Manajer: Laporan & BEP = Kelola, tetapi modul terkunci tetap owner-only.
// BUG-056 (2026-12-31): manajer read-only untuk bagi hasil — boleh melihat
// daftar & rincian draft owner, tidak boleh memproses (draft/finalize/paid).
func TestPermissionDefaultsMatchApprovedMatrix(t *testing.T) {
	r, _ := setupPermRouter(t, "manager")
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/reports/sales-summary"))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodGet, "/api/users"))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPost, "/api/settings"))
	assert.Equal(t, http.StatusOK, do(r, http.MethodPut, "/api/production-targets"))
	// BUG-056: lihat draft owner boleh, memproses tidak.
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/profit-sharing"))
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/profit-sharing/57/people"))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPost, "/api/profit-sharing/draft"))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPost, "/api/profit-sharing/57/finalize"))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPost, "/api/profit-sharing/57/mark-paid"))
}

// BUG-042: pemetaan path → modul harus benar, kalau tidak nilai di UI bohong.
func TestBUG042_ResolveModuleMapping(t *testing.T) {
	cases := []struct {
		path     string
		isWrite  bool
		module   string
		mappedOK bool
	}{
		{"/api/profit-sharing", false, "profit-sharing", true},
		{"/api/profit-sharing", true, "profit-sharing-process", true},
		{"/api/profit-sharing/57/finalize", true, "profit-sharing-process", true},
		{"/api/profit-sharing/57/mark-paid", true, "profit-sharing-process", true},
		{"/api/profit-sharing/shift-configs", false, "jadwal-shift", true},
		{"/api/profit-sharing/shift-configs", true, "jadwal-shift", true},
		{"/api/psak/accounts", false, "psak-coa", true},
		{"/api/psak/accounts", true, "psak-coa", true},
		{"/api/psak/journals", true, "psak-journal", true},
		{"/api/psak/journals/9/post", true, "psak-journal", true},
		{"/api/psak/reports/trial-balance", false, "psak-reports", true},
		{"/api/schedule-requests", true, "jadwal-shift", true},
		{"/api/inventory/opname", true, "stok-opname", true},
		{"/api/inventory/valuation", false, "psak-reports", true},
		{"/api/inventory/valuation/reconciliation", false, "psak-reports", true},
		{"/api/inventory/valuation/adjust", true, "psak-reports", true},
		{"/api/attendances", true, "absensi", true},
		{"/api/reports/bep", false, "bep", true},
		{"/api/permissions/me", false, "", false},
	}
	for _, tc := range cases {
		module, ok := resolveModule(tc.path, tc.isWrite)
		assert.Equal(t, tc.mappedOK, ok, "mapped %s write=%v", tc.path, tc.isWrite)
		if tc.mappedOK {
			assert.Equal(t, tc.module, module, "module %s write=%v", tc.path, tc.isWrite)
		}
	}
}

// Owner bisa memberi manajer akses modul yang sebelumnya owner-only.
func TestPermissionGrantReportsToManager(t *testing.T) {
	r, uc := setupPermRouter(t, "manager")
	require.NoError(t, uc.SaveChanges([]usecase.PermissionChange{
		{Role: "manager", Module: "reports", Level: 1},
	}, 1))
	assert.Equal(t, http.StatusOK, do(r, http.MethodGet, "/api/reports/sales-summary"))
}

// Mencabut izin modul harus menolak walau daftar role statis mengizinkan.
func TestPermissionRevokeManagerProductionTargets(t *testing.T) {
	r, uc := setupPermRouter(t, "manager")
	require.NoError(t, uc.SaveChanges([]usecase.PermissionChange{
		{Role: "manager", Module: "kebutuhan-stok", Level: 0},
	}, 1))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPut, "/api/production-targets"))
}

// Modul terkunci tidak bisa di-override, dan menulis pengaturan tetap owner-only.
func TestPermissionLockedModules(t *testing.T) {
	_, uc := setupPermRouter(t, "manager")
	assert.Error(t, uc.SaveChanges([]usecase.PermissionChange{
		{Role: "manager", Module: "staff", Level: 2},
	}, 1))
	assert.Error(t, uc.SaveChanges([]usecase.PermissionChange{
		{Role: "owner", Module: "reports", Level: 0},
	}, 1))

	r, _ := setupPermRouter(t, "manager")
	// settings manage untuk manajer tidak boleh membuka POST /api/settings
	require.NoError(t, uc.SaveChanges([]usecase.PermissionChange{
		{Role: "manager", Module: "settings", Level: 2},
	}, 1))
	assert.Equal(t, http.StatusForbidden, do(r, http.MethodPost, "/api/settings"))
}
