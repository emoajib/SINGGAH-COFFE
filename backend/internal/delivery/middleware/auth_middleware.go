package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/permission"
	"singgah-pos-backend/internal/pkg/jwt"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func AuthMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := ""
		authHeader := c.GetHeader("Authorization")
		if authHeader != "" {
			tokenString = strings.Replace(authHeader, "Bearer ", "", 1)
		}
		if tokenString == "" {
			if ck, err := c.Cookie("token"); err == nil {
				tokenString = ck
			}
		}
		if tokenString == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
			c.Abort()
			return
		}
		claims, err := jwt.ValidateToken(tokenString)
		if err != nil {
			if err.Error() == "token has been revoked" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Token has been revoked"})
			} else if err.Error() == "unable to verify token" {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to verify token"})
			} else {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			}
			c.Abort()
			return
		}

		// Re-validasi role/outlet ke DB agar demote/mutasi/pecat berlaku segera
		// (klaim JWT 24 jam bersifat stale).
		var dbUser models.User
		if err := db.Select("id, role, outlet_id").First(&dbUser, claims.UserID).Error; err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User not found"})
			c.Abort()
			return
		}

		outletID := dbUser.OutletID
		role := dbUser.Role

		if role == "owner" {
			headerOutlet := c.GetHeader("X-Outlet-ID")
			if headerOutlet != "" {
				parsedID, err := strconv.ParseUint(strings.TrimSpace(headerOutlet), 10, 64)
				if err != nil || parsedID == 0 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid X-Outlet-ID header"})
					c.Abort()
					return
				}
				var exists int64
				if err := db.Model(&models.Outlet{}).Where("id = ?", parsedID).Count(&exists).Error; err != nil || exists == 0 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "Outlet not found"})
					c.Abort()
					return
				}
				// A2: validasi membership. Owner hanya boleh berpindah ke outlet
				// miliknya sendiri. Owner dengan outlet_id = 0 adalah owner global
				// (multi-outlet) sehingga boleh memilih outlet mana pun.
				if dbUser.OutletID != 0 && uint(parsedID) != dbUser.OutletID {
					c.JSON(http.StatusForbidden, gin.H{"error": "Anda tidak memiliki akses ke outlet ini"})
					c.Abort()
					return
				}
				outletID = uint(parsedID)
			}
			// BUG-029: owner global (outlet_id = 0) tanpa header X-Outlet-ID dulu
			// menghasilkan outlet_id = 0, sehingga transaksi tercatat tanpa outlet
			// dan hilang dari laporan/BCG per outlet. Untuk instalasi satu outlet,
			// pakai outlet yang ada — bukan 0.
			if outletID == 0 {
				var ids []uint
				if err := db.Model(&models.Outlet{}).Order("id ASC").Limit(2).Pluck("id", &ids).Error; err == nil && len(ids) == 1 {
					outletID = ids[0]
				}
			}
		} else if outletID == 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "No outlet assigned to your account. Hubungi owner."})
			c.Abort()
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("user_name", claims.Name)
		c.Set("user_email", claims.Email)
		c.Set("user_role", role)
		c.Set("outlet_id", outletID)
		c.Next()
	}
}

func RoleMiddleware(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			c.Abort()
			return
		}

		roleStr, ok := userRole.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid role type"})
			c.Abort()
			return
		}

		userRoleClean := strings.ToLower(strings.TrimSpace(roleStr))
		staticAllowed := false
		for _, role := range allowedRoles {
			if userRoleClean == strings.ToLower(strings.TrimSpace(role)) {
				staticAllowed = true
				break
			}
		}

		// Permission-aware: for mapped modules the effective level is authoritative.
		isWrite := c.Request.Method != "GET" && c.Request.Method != "HEAD" && c.Request.Method != "OPTIONS"
		module, mapped := resolveModule(c.Request.URL.Path, isWrite)
		if mapped && module == "settings" && isWrite {
			// Menulis pengaturan tetap modul terkunci (owner saja).
			module = "settings-admin"
		}
		if mapped && permUC != nil && userRoleClean != "owner" {
			reqLevel := 1
			if isWrite {
				reqLevel = 2
			}
			// Modul terkunci tidak pernah bisa diberikan lewat override.
			if permission.IsLocked(module) {
				if staticAllowed {
					c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: modul terkunci"})
					c.Abort()
					return
				}
			} else {
				eff := permUC.Effective(userRoleClean, module)
				if eff >= reqLevel {
					// permission grants access even if static list denies
					c.Next()
					return
				}
				// permission denies -> deny even if static list allowed
				if staticAllowed {
					c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: izin tidak mencukupi"})
					c.Abort()
					return
				}
			}
		}

		if staticAllowed {
			c.Next()
			return
		}
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: Insufficient permissions"})
		c.Abort()
	}
}

// AccountingAccessMiddleware enforces strict RBAC for PSAK Accounting modules:
// - Cashier: Denied immediately (Hard Block)
// - Owner: Always Allowed (Full Access)
// - Manager: Conditional Access requiring Owner approval via 'manager_accounting_access' setting
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func AccountingAccessMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
			c.Abort()
			return
		}

		roleStr, ok := userRole.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Invalid role type"})
			c.Abort()
			return
		}

		role := strings.ToLower(strings.TrimSpace(roleStr))

		// 1. Kasir / Barista: Blokir mutlak
		if role == "cashier" || role == "barista" {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Akses ditolak: Kasir tidak memiliki wewenang mengakses pembukuan akuntansi",
			})
			c.Abort()
			return
		}

		// 2. Owner: Izin penuh
		if role == "owner" {
			c.Next()
			return
		}

		// 3. Manager: RBAC modul menjadi penentu, dengan kill switch owner.
		if role == "manager" {
			outletID, _ := c.Get("outlet_id")
			var setting models.Setting
			err := db.Where("`key` = ? AND (outlet_id = ? OR outlet_id = 0)", "manager_accounting_access", outletID).
				Order("outlet_id DESC").First(&setting).Error

			// Kill switch: owner bisa mematikan akses akuntansi manajer walau
			// level modul psak-* = Kelola.
			if err == nil && strings.EqualFold(strings.TrimSpace(setting.Value), "false") {
				c.JSON(http.StatusForbidden, gin.H{
					"error": "Akses ditolak: akses akuntansi manajer dimatikan oleh Owner",
				})
				c.Abort()
				return
			}

			// RBAC modul adalah sumber kebenaran (GET = View, mutasi = Manage).
			// Ini juga menutup celah route PSAK yang tidak memakai RoleMiddleware.
			if permUC != nil {
				isWrite := c.Request.Method != "GET" && c.Request.Method != "HEAD" && c.Request.Method != "OPTIONS"
				if module, mapped := resolveModule(c.Request.URL.Path, isWrite); mapped {
					reqLevel := 1
					if isWrite {
						reqLevel = 2
					}
					if permUC.Effective("manager", module) >= reqLevel {
						c.Next()
						return
					}
					c.JSON(http.StatusForbidden, gin.H{
						"error": "Akses ditolak: izin modul akuntansi manajer tidak mencukupi",
					})
					c.Abort()
					return
				}
			}

			// Fallback kompatibilitas: tanpa matriks RBAC, butuh izin eksplisit.
			if err == nil && strings.EqualFold(strings.TrimSpace(setting.Value), "true") {
				c.Next()
				return
			}

			c.JSON(http.StatusForbidden, gin.H{
				"error": "Akses ditolak: Akses akuntansi untuk Manajer memerlukan persetujuan dari Owner",
			})
			c.Abort()
			return
		}

		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden: Insufficient permissions"})
		c.Abort()
	}
}
