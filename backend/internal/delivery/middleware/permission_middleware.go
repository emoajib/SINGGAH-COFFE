package middleware

import (
	"strings"

	"singgah-pos-backend/internal/permission"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
)

var permUC *usecase.PermissionUsecase

func SetPermissionUsecase(uc *usecase.PermissionUsecase) { permUC = uc }

var routeModulePrefixes = []struct {
	prefix string
	module string
}{
	{"/api/production-targets", "kebutuhan-stok"},
	{"/api/inventory/requirements", "kebutuhan-stok"},
	{"/api/reports/daily-target", "kebutuhan-stok"},
	{"/api/profit-sharing", "profit-sharing"},
	{"/api/cashbons", "kasbon"},
	{"/api/baristas", "barista-master"},
	{"/api/schedules", "jadwal-shift"},
	{"/api/attendance", "absensi"},
	{"/api/shift-instances", "absensi"},
	{"/api/shift-configs", "jadwal-shift"},
	{"/api/inventory/opname", "stok-opname"},
	{"/api/reports/bep", "bep"},
	{"/api/reports", "reports"},
	{"/api/psak", "psak-reports"},
	{"/api/outlets", "outlets"},
	{"/api/backup", "backup"},
	{"/api/integrations", "integration"},
	{"/api/webhooks", "integration"},
	{"/api/settings", "settings"},
	{"/api/users", "staff"},
	{"/api/permissions", "akses"},
	{"/api/products", "products"},
	{"/api/orders", "pos"},
	{"/api/customers", "loyalty"},
	{"/api/loyalty", "loyalty"},
	{"/api/feedback", "loyalty"},
	{"/api/expenses", "expenses"},
	{"/api/cash-registers", "cash-registers"},
	{"/api/cash-book", "cash-book"},
	{"/api/dashboard", "dashboard"},
	{"/api/ingredients", "products"},
	{"/api/inventory", "products"},
}

func resolveModule(path string) (string, bool) {
	// Endpoint "izin saya" harus selalu bisa diakses semua role yang login.
	if path == "/api/permissions/me" {
		return "", false
	}
	best := ""
	bestLen := 0
	for _, r := range routeModulePrefixes {
		if strings.HasPrefix(path, r.prefix) && len(r.prefix) > bestLen {
			best = r.module
			bestLen = len(r.prefix)
		}
	}
	if best == "" {
		return "", false
	}
	return best, true
}

func permissionIsLocked(module string) bool {
	return permission.IsLocked(module)
}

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
		module, ok := resolveModule(c.Request.URL.Path)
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
		if c.Request.Method != "GET" && c.Request.Method != "HEAD" && c.Request.Method != "OPTIONS" {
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
