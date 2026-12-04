package postgres

import (
	"singgah-pos-backend/internal/models"

	"gorm.io/gorm"
)

type rolePermissionRepository struct{ db *gorm.DB }

func NewRolePermissionRepository(db *gorm.DB) *rolePermissionRepository {
	return &rolePermissionRepository{db: db}
}

func (r *rolePermissionRepository) FindAll() ([]models.RolePermission, error) {
	var out []models.RolePermission
	if err := r.db.Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *rolePermissionRepository) FindByRole(role string) ([]models.RolePermission, error) {
	var out []models.RolePermission
	if err := r.db.Where("role = ?", role).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *rolePermissionRepository) Upsert(rp *models.RolePermission) error {
	var existing models.RolePermission
	err := r.db.Where("role = ? AND module = ?", rp.Role, rp.Module).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		return r.db.Create(rp).Error
	}
	if err != nil {
		return err
	}
	return r.db.Model(&existing).Updates(map[string]interface{}{
		"level":      rp.Level,
		"updated_by": rp.UpdatedBy,
	}).Error
}

func (r *rolePermissionRepository) Delete(role, module string) error {
	return r.db.Where("role = ? AND module = ?", role, module).Delete(&models.RolePermission{}).Error
}
