package usecase

import (
	"reflect"
	"testing"

	"singgah-pos-backend/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newPermissionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:perm_uc_"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.RolePermission{}, &models.AuditLog{}))
	return db
}

// BUG-041: tabel role_permissions dibuat oleh SQL migration yang tidak punya
// kolom deleted_at. Kalau model memakai soft delete, setiap query GORM
// menambahkan `deleted_at IS NULL` → Error 1054 di produksi.
func TestBUG041_RolePermissionHasNoSoftDelete(t *testing.T) {
	typ := reflect.TypeOf(models.RolePermission{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		assert.NotEqual(t, "gorm.DeletedAt", f.Type.String(),
			"field %s memakai soft delete; role_permissions tidak punya kolom deleted_at", f.Name)
	}
}

// BUG-041: simpan → kembalikan ke default → simpan lagi tidak boleh gagal
// karena unique key (role, module) ditempati baris yang hanya di-soft-delete.
func TestBUG041_SaveResetSaveNoDuplicate(t *testing.T) {
	db := newPermissionTestDB(t)
	uc := NewPermissionUsecase(db)

	// dashboard default manajer = View (1); 2 = override.
	require.NoError(t, uc.SaveChanges([]PermissionChange{
		{Role: "manager", Module: "dashboard", Level: 2},
	}, 7))
	require.NoError(t, uc.SaveChanges([]PermissionChange{
		{Role: "manager", Module: "dashboard", Level: 1},
	}, 7))
	require.NoError(t, uc.SaveChanges([]PermissionChange{
		{Role: "manager", Module: "dashboard", Level: 2},
	}, 7))

	var count int64
	require.NoError(t, db.Model(&models.RolePermission{}).
		Where("role = ? AND module = ?", "manager", "dashboard").Count(&count).Error)
	assert.EqualValues(t, 1, count)
	assert.Equal(t, 2, uc.Effective("manager", "dashboard"))
}

// BUG-043: satu perubahan tidak valid membatalkan seluruh perubahan lain.
func TestBUG043_SaveIsAtomic(t *testing.T) {
	db := newPermissionTestDB(t)
	uc := NewPermissionUsecase(db)

	err := uc.SaveChanges([]PermissionChange{
		{Role: "manager", Module: "dashboard", Level: 2},
		{Role: "manager", Module: "expenses", Level: 0},
		{Role: "manager", Module: "modul-tidak-ada", Level: 1},
	}, 7)
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&models.RolePermission{}).Count(&count).Error)
	assert.EqualValues(t, 0, count)
	assert.Equal(t, 1, uc.Effective("manager", "dashboard"))
}

// BUG-043: role di luar manajer/kasir tidak boleh dibuatkan override.
func TestBUG043_RejectsUnknownRole(t *testing.T) {
	db := newPermissionTestDB(t)
	uc := NewPermissionUsecase(db)
	assert.Error(t, uc.SaveChanges([]PermissionChange{
		{Role: "barista", Module: "dashboard", Level: 2},
	}, 7))
}

// BUG-041: perubahan hak akses wajib tercatat di audit_logs.
func TestBUG041_PermissionChangeIsAudited(t *testing.T) {
	db := newPermissionTestDB(t)
	uc := NewPermissionUsecase(db)

	require.NoError(t, uc.SaveChangesWithActor([]PermissionChange{
		{Role: "manager", Module: "dashboard", Level: 2},
	}, 7, "Owner Test"))

	var logs []models.AuditLog
	require.NoError(t, db.Where("aksi = ?", "ubah_hak_akses").Find(&logs).Error)
	require.Len(t, logs, 1)
	assert.Equal(t, "Owner Test", logs[0].PenggunaNama)
	assert.EqualValues(t, 7, logs[0].PenggunaID)
	assert.Contains(t, logs[0].NilaiBaru, "dashboard")
}
