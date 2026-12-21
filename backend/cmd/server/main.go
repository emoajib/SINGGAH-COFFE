package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"singgah-pos-backend/internal/config"
	"singgah-pos-backend/internal/database"
	"singgah-pos-backend/internal/delivery/handler"
	"singgah-pos-backend/internal/delivery/middleware"
	"singgah-pos-backend/internal/pkg/jwt"
	"singgah-pos-backend/internal/psak"
	"singgah-pos-backend/internal/repository/postgres"
	"singgah-pos-backend/internal/routes"
	"singgah-pos-backend/internal/usecase"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func main() {
	port := flag.String("port", "8080", "Port to run the server on")
	staticDir := flag.String("static-dir", "./web", "Directory containing static frontend files")
	flag.Parse()

	os.MkdirAll("uploads/logo", 0755)
	os.MkdirAll("uploads/products", 0755)
	handler.EnsureDefaultPWAIcon(filepath.Join("uploads/logo", "pwa-icon.png"))

	cfg := config.LoadConfig()
	if *port != "8080" {
		cfg.Port = *port
	}

	db := database.Connect(cfg)
	jwt.Init(cfg.JWTSecret, db)

	authUsecase := usecase.NewAuthUsecase(db)
	productUsecase := usecase.NewProductUsecase(db)
	orderUsecase := usecase.NewOrderUsecase(db)
	inventoryUsecase := usecase.NewInventoryUsecase(db)
	reportUsecase := usecase.NewReportUsecase(db)
	expenseUsecase := usecase.NewExpenseUsecase(db)
	settingsUsecase := usecase.NewSettingsUsecase(db)
	webhookUsecase := usecase.NewWebhookUsecase(db)
	bepUsecase := usecase.NewBEPUsecase(db)
	outletUsecase := usecase.NewOutletUsecase(db)
	cashRegisterUsecase := usecase.NewCashRegisterUsecase(db)
	cashBookUsecase := usecase.NewCashBookUsecase(db)
	productionTargetUsecase := usecase.NewProductionTargetUsecase(db)
	permissionUsecase := usecase.NewPermissionUsecase(db)
	stockOpnameUsecase := usecase.NewStockOpnameUsecase(db)
	profitSharingUsecase := usecase.NewProfitSharingUsecase(db)
	accountUsecase := usecase.NewAccountUsecase(db)
	journalUsecase := usecase.NewJournalUsecase(db)
	loyaltyUsecase := usecase.NewLoyaltyUsecase(db)
	cashbonUsecase := usecase.NewCashbonUsecase(db)
	baristaUsecase := usecase.NewBaristaUsecase(db)
	shiftConfigUsecase := usecase.NewShiftConfigUsecase(db)
	scheduleUsecase := usecase.NewScheduleUsecase(db)
	attendanceUsecase := usecase.NewAttendanceUsecase(db)
	shiftInstanceUsecase := usecase.NewShiftInstanceUsecase(db)

	// Context for graceful background worker shutdowns
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()

	// Start background cleanup of expired tokens every hour
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[TokenCleanup] PANIC recovered: %v", r)
			}
		}()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-bgCtx.Done():
				return
			case <-ticker.C:
				if err := authUsecase.CleanupExpiredTokens(); err != nil {
					log.Printf("Error cleaning up expired tokens: %v", err)
				} else {
					log.Println("Expired tokens cleaned up successfully")
				}
			}
		}
	}()

	// PSAK Event Bus + Worker
	eventHandler := psak.NewJournalEventHandler(db)
	eventBus := psak.NewEventBus(eventHandler, 100)
	psakWorker := psak.NewWorker(db, eventBus, postgres.NewOutboxRepository(db))
	eventBus.Start(bgCtx)
	psakWorker.Start(bgCtx)
	defer func() {
		psakWorker.Stop()
		eventBus.Stop()
	}()

	handlers := &routes.Handlers{
		Auth:             handler.NewAuthHandler(authUsecase),
		Product:          handler.NewProductHandler(productUsecase),
		Order:            handler.NewOrderHandler(orderUsecase),
		Inventory:        handler.NewInventoryHandler(inventoryUsecase),
		Report:           handler.NewReportHandler(reportUsecase),
		Expense:          handler.NewExpenseHandler(expenseUsecase),
		Settings:         handler.NewSettingsHandler(settingsUsecase),
		Webhook:          handler.NewWebhookHandler(webhookUsecase),
		BEP:              handler.NewBEPHandler(bepUsecase),
		Outlet:           handler.NewOutletHandler(outletUsecase),
		CashRegister:     handler.NewCashRegisterHandler(cashRegisterUsecase),
		CashBook:         handler.NewCashBookHandler(cashBookUsecase),
		CashSource:       handler.NewCashSourceHandler(reportUsecase),
		Backup:           handler.NewBackupHandler(db, &cfg),
		Sync:             handler.NewSyncHandler(&cfg),
		ProductionTarget: handler.NewProductionTargetHandler(productionTargetUsecase),
		Permission:       handler.NewPermissionHandler(permissionUsecase),
		StockOpname:      handler.NewStockOpnameHandler(stockOpnameUsecase),
		ProfitSharing:    handler.NewProfitSharingHandler(profitSharingUsecase),
		Account:          handler.NewAccountHandler(accountUsecase),
		Journal:          handler.NewJournalHandler(journalUsecase),
		Loyalty:          handler.NewLoyaltyHandler(loyaltyUsecase),
		Cashbon:          handler.NewCashbonHandler(cashbonUsecase),
		Barista:          handler.NewBaristaHandler(baristaUsecase),
		PublicOrder:      handler.NewPublicOrderHandler(productUsecase, orderUsecase),
		ShiftConfig:      handler.NewShiftConfigHandler(shiftConfigUsecase),
		Schedule:         handler.NewScheduleHandler(scheduleUsecase),
		Attendance:       handler.NewAttendanceHandler(attendanceUsecase),
		ShiftInstance:    handler.NewShiftInstanceHandler(shiftInstanceUsecase),
	}

	middleware.SetPermissionUsecase(permissionUsecase)

	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())
	// Hanya percaya proxy yang dikonfigurasi (anti spoof X-Forwarded-For untuk rate limiter).
	_ = r.SetTrustedProxies(nil)

	// Build allowed origins set
	allowedOrigins := make(map[string]bool)
	for _, o := range strings.Split(cfg.CORSOrigins, ",") {
		allowedOrigins[strings.TrimSpace(o)] = true
	}

	// CORS + Security Headers Middleware
	r.Use(func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")
		if origin != "" && allowedOrigins[origin] {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Vary", "Origin")
			c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With, X-Outlet-ID, Idempotency-Key")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		// Security headers
		c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
		c.Writer.Header().Set("X-Frame-Options", "DENY")
		c.Writer.Header().Set("X-XSS-Protection", "0")
		c.Writer.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; img-src 'self' data: blob: https://images.unsplash.com; font-src 'self' https://fonts.gstatic.com")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	routes.SetupRoutes(r, handlers, db)

	// Serve static frontend files for SPA — all non-API routes serve static file or index.html
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		staticFile := *staticDir + path

		// For manifest.webmanifest: inject dynamic PWA colors from settings
		// and version-bust the icon URL so the browser always fetches the latest logo.
		if strings.HasSuffix(path, "/manifest.webmanifest") || path == "manifest.webmanifest" {
			if data, err := os.ReadFile(staticFile); err == nil {
				iconPath := filepath.Join("uploads", "logo", "pwa-icon.png")
				if info, err := os.Stat(iconPath); err == nil {
					v := fmt.Sprintf("%d", info.ModTime().Unix())
					data = []byte(strings.ReplaceAll(string(data), "/uploads/logo/pwa-icon.png", "/uploads/logo/pwa-icon.png?v="+v))
				}

				// Inject owner's PWA colors from settings
				var manifest map[string]interface{}
				if json.Unmarshal(data, &manifest) == nil {
					if bgColor := getSettingValue(db, "pwa_background_color"); bgColor != "" {
						manifest["background_color"] = bgColor
					}
					if themeColor := getSettingValue(db, "pwa_theme_color"); themeColor != "" {
						manifest["theme_color"] = themeColor
					}
					if data, err = json.Marshal(manifest); err == nil {
						c.Data(http.StatusOK, "application/manifest+json", data)
						return
					}
				}

				c.Data(http.StatusOK, "application/manifest+json", data)
				return
			}
		}

		if info, err := os.Stat(staticFile); err == nil && !info.IsDir() {
			c.File(staticFile)
			return
		}
		c.File(*staticDir + "/index.html")
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		log.Printf("Server starting on port %s, static dir: %s", cfg.Port, *staticDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.Close()
	}

	log.Println("Server exited gracefully")
}

// getSettingValue reads a single setting value by key from the database.
// Returns empty string on error so callers can fall back to defaults.
func getSettingValue(db *gorm.DB, key string) string {
	var value string
	if err := db.Model(&struct{}{}).Table("settings").Select("value").Where("`key` = ?", key).Scan(&value).Error; err != nil {
		return ""
	}
	return value
}
