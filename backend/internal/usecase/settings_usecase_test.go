package usecase

import (
	"testing"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// TestSettingsUsecase_AllowsBEPAndSharingKeys verifies BUG-010:
// initial_capital, initial_capital_amortization_months, and sharing_excluded_categories
// must pass SettingsUsecase validation, persist to DB, and reject malformed values.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestSettingsUsecase_AllowsBEPAndSharingKeys(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, db.AutoMigrate(&models.Setting{}))
	uc := NewSettingsUsecase(db)

	require.NoError(t, uc.Update(entity.SettingMap{
		"initial_capital":                     "25000000",
		"initial_capital_amortization_months": "18",
		"sharing_excluded_categories":         `["Bahan Baku (HPP)","Lainnya"]`,
	}))

	bepSettings, err := uc.GetAll("bep")
	require.NoError(t, err)
	assert.Len(t, bepSettings, 2)

	sharingSettings, err := uc.GetAll("profit_sharing")
	require.NoError(t, err)
	require.Len(t, sharingSettings, 1)
	assert.Equal(t, `["Bahan Baku (HPP)","Lainnya"]`, sharingSettings[0].Value)

	// Nilai tidak valid harus tetap ditolak
	assert.Error(t, uc.Update(entity.SettingMap{"initial_capital": "-100"}))
	assert.Error(t, uc.Update(entity.SettingMap{"initial_capital_amortization_months": "0"}))
	assert.Error(t, uc.Update(entity.SettingMap{"sharing_excluded_categories": "bukan-json"}))
	assert.Error(t, uc.Update(entity.SettingMap{"unknown_key": "abc"}))
}

