package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupPreviewBug056DB(t *testing.T, suffix string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:bug056_"+suffix+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.ProfitSharingPeriod{},
		&models.ProfitSharingPerson{},
		&models.ShiftConfig{},
		&models.ShiftInstance{},
		&models.Attendance{},
		&models.Schedule{},
		&models.Barista{},
		&models.Order{},
		&models.OrderItem{},
		&models.Product{},
		&models.RecipeItem{},
		&models.Ingredient{},
		&models.Expense{},
		&models.Setting{},
		&models.BaristaCashbon{},
		&models.CashBook{},
	))
	return db
}

// BUG-056: endpoint Preview yang sama berperilaku berbeda per role.
// Owner -> Preview() mem.persist draft; manajer (read-only) -> simulasi
// PreviewReadOnly yang TIDAK membuat baris periode apa pun.
func TestBUG056_PreviewBranchByRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	q := url.Values{}
	q.Set("start", "2026-12-01T00:00:00+07:00")
	q.Set("end", "2026-12-31T23:59:00+07:00")
	q.Set("ratio", "50")
	q.Set("basis_type", "net")
	q.Set("owner_pct", "50")
	q.Set("people", `[{"name":"ADIL","role":"barista","share_pct":20}]`)

	run := func(t *testing.T, suffix, role string) (*gorm.DB, int) {
		db := setupPreviewBug056DB(t, suffix)
		h := NewProfitSharingHandler(usecase.NewProfitSharingUsecase(db))
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("user_role", role)
			c.Set("outlet_id", uint(1))
			c.Next()
		})
		r.GET("/api/profit-sharing/preview", h.Preview)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/profit-sharing/preview?"+q.Encode(), nil)
		r.ServeHTTP(w, req)
		return db, w.Code
	}

	dbManager, codeManager := run(t, "manager", "manager")
	assert.Equal(t, http.StatusOK, codeManager)
	var managerPeriods int64
	require.NoError(t, dbManager.Model(&models.ProfitSharingPeriod{}).Count(&managerPeriods).Error)
	assert.Equal(t, int64(0), managerPeriods, "preview manajer tidak boleh membuat/menimpa draft owner")

	dbOwner, codeOwner := run(t, "owner", "owner")
	assert.Equal(t, http.StatusOK, codeOwner)
	var ownerPeriods int64
	require.NoError(t, dbOwner.Model(&models.ProfitSharingPeriod{}).Count(&ownerPeriods).Error)
	assert.Equal(t, int64(1), ownerPeriods, "preview owner tetap mempersist draft")
}
