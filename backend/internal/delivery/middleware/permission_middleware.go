package middleware

import (
	"strings"

	"singgah-pos-backend/internal/permission"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
)

var permUC *usecase.PermissionUsecase

func SetPermissionUsecase(uc *usecase.PermissionUsecase) { permUC = uc }

// routeModuleRule memetakan prefix path ke satu modul RBAC.
//
// writesOnly/readsOnly dipakai ketika prefix yang sama harus dinilai sebagai
// modul berbeda untuk baca vs tulis — mis. GET /api/profit-sharing (lihat) vs
// POST /api/profit-sharing/1/finalize (proses = uang berpindah).
type routeModuleRule struct {
	prefix     string
	module     string
	writesOnly bool
	readsOnly  bool
}

// routeModulePrefixes adalah daftar aturan pemetaan. Prefix terpanjang menang,
// sehingga aturan yang lebih spesifik harus tetap ditulis lengkap.
var routeModulePrefixes = []routeModuleRule{
	// Kebutuhan Stok
	{prefix: "/api/production-targets", module: "kebutuhan-stok"},
	{prefix: "/api/inventory/requirements", module: "kebutuhan-stok"},
	{prefix: "/api/reports/daily-target", module: "kebutuhan-stok"},

	// Bagi hasil: shift config milik Jadwal & Shift, bukan Bagi Hasil.
	{prefix: "/api/profit-sharing/shift-configs", module: "jadwal-shift"},
	{prefix: "/api/profit-sharing", module: "profit-sharing", readsOnly: true},
	{prefix: "/api/profit-sharing", module: "profit-sharing-process", writesOnly: true},

	{prefix: "/api/cashbons", module: "kasbon"},
	{prefix: "/api/baristas", module: "barista-master"},
	{prefix: "/api/schedules", module: "jadwal-shift"},
	{prefix: "/api/schedule-requests", module: "jadwal-shift"},
	{prefix: "/api/attendances", module: "absensi"},
	{prefix: "/api/shift-instances", module: "absensi"},
	{prefix: "/api/ops/tasks", module: "absensi"},
	{prefix: "/api/shift-configs", module: "jadwal-shift"},
	{prefix: "/api/inventory/opname", module: "stok-opname"},
	{prefix: "/api/reports/bep", module: "bep"},
	{prefix: "/api/reports", module: "reports"},

	// PSAK: prefix paling spesifik lebih dulu (longest-prefix tetap menang).
	{prefix: "/api/psak/accounts", module: "psak-coa"},
	{prefix: "/api/psak/journals", module: "psak-journal"},
	{prefix: "/api/psak", module: "psak-reports"},

	// Nilai persediaan & rekonsiliasi 1103 = bagian akuntansi (psak-reports).
	// Prefix spesifik harus lebih panjang dari /api/inventory agar menang.
	{prefix: "/api/inventory/valuation", module: "psak-reports"},

	{prefix: "/api/outlets", module: "outlets"},
	{prefix: "/api/backup", module: "backup"},
	{prefix: "/api/integrations", module: "integration"},
	{prefix: "/api/webhooks", module: "integration"},
	{prefix: "/api/settings", module: "settings"},
	{prefix: "/api/users", module: "staff"},
	{prefix: "/api/permissions", module: "akses"},
	{prefix: "/api/products", module: "products"},
	{prefix: "/api/orders", module: "pos"},
	{prefix: "/api/customers", module: "loyalty"},
	{prefix: "/api/loyalty", module: "loyalty"},
	{prefix: "/api/feedback", module: "loyalty"},
	{prefix: "/api/expenses", module: "expenses"},
	{prefix: "/api/cash-registers", module: "cash-registers"},
	{prefix: "/api/cash-book", module: "cash-book"},
	{prefix: "/api/dashboard", module: "dashboard"},
	{prefix: "/api/ingredients", module: "products"},
	{prefix: "/api/inventory", module: "products"},
}

// resolveModule mengembalikan modul RBAC untuk sebuah path+metode.
func resolveModule(path string, isWrite bool) (string, bool) {
	// Endpoint "izin saya" harus selalu bisa diakses semua role yang login.
	if path == "/api/permissions/me" {
		return "", false
	}
	best := ""
	bestLen := 0
	for _, r := range routeModulePrefixes {
		if !strings.HasPrefix(path, r.prefix) || len(r.prefix) <= bestLen {
			continue
		}
		if r.writesOnly && !isWrite {
			continue
		}
		if r.readsOnly && isWrite {
			continue
		}
		best = r.module
		bestLen = len(r.prefix)
	}
	if best == "" {
		return "", false
	}
	return best, true
}

func permissionIsLocked(module string) bool {
	return permission.IsLocked(module)
}

// PermissionMiddleware menegakkan level modul (minimal View untuk GET, Manage
// untuk mutasi). CATATAN: middleware ini TIDAK didaftarkan secara global karena
// banyak endpoint inti POS (GET /api/products, /api/orders, /api/customers)
// sengaja terbuka untuk kasir. Penegakan dilakukan lewat RoleMiddleware yang
// permission-aware.
func PermissionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if permUC == nil {
			c.Next()
			return
		}
		roleVal, _ := c.Get("user_role")
		roleStr, _ := roleVal.(string)
		if strings.ToLower(strings.TrimSpace(roleStr)) == "owner" {
			c.Next()
			return
		}
		isWrite := c.Request.Method != "GET" && c.Request.Method != "HEAD" && c.Request.Method != "OPTIONS"
		module, ok := resolveModule(c.Request.URL.Path, isWrite)
		if !ok {
			c.Next()
			return
		}
		if permissionIsLocked(module) {
			c.JSON(403, gin.H{"error": "Forbidden: modul terkunci"})
			c.Abort()
			return
		}
		reqLevel := 1
		if isWrite {
			reqLevel = 2
		}
		lvl := permUC.Effective(roleStr, module)
		if lvl < reqLevel {
			c.JSON(403, gin.H{"error": "Forbidden: izin tidak mencukupi"})
			c.Abort()
			return
		}
		c.Next()
	}
}
