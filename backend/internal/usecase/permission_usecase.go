package usecase

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"singgah-pos-backend/internal/models"
	"singgah-pos-backend/internal/permission"
	"singgah-pos-backend/internal/repository"
	"singgah-pos-backend/internal/repository/postgres"

	"gorm.io/gorm"
)

type PermissionChange struct {
	Role   string `json:"role"`
	Module string `json:"module"`
	Level  int    `json:"level"`
}

type ModuleDTO struct {
	Key       string         `json:"key"`
	Label     string         `json:"label"`
	Group     string         `json:"group"`
	Locked    bool           `json:"locked"`
	Defaults  map[string]int `json:"defaults"`
	Effective map[string]int `json:"effective"`
}

type PermissionUsecase struct {
	db   *gorm.DB
	repo repository.RolePermissionRepository

	mu        sync.RWMutex
	overrides map[string]map[string]int
	loadedAt  time.Time
	ttl       time.Duration
}

func NewPermissionUsecase(db *gorm.DB) *PermissionUsecase {
	uc := &PermissionUsecase{
		db:        db,
		repo:      postgres.NewRolePermissionRepository(db),
		overrides: map[string]map[string]int{},
		ttl:       60 * time.Second,
	}
	uc.load()
	return uc
}

func (uc *PermissionUsecase) load() {
	uc.mu.Lock()
	defer uc.mu.Unlock()
	rows, err := uc.repo.FindAll()
	if err != nil {
		return
	}
	uc.overrides = map[string]map[string]int{}
	for _, r := range rows {
		role := strings.ToLower(strings.TrimSpace(r.Role))
		if uc.overrides[role] == nil {
			uc.overrides[role] = map[string]int{}
		}
		uc.overrides[role][r.Module] = r.Level
	}
	uc.loadedAt = time.Now()
}

func (uc *PermissionUsecase) ensureFresh() {
	uc.mu.RLock()
	stale := time.Since(uc.loadedAt) > uc.ttl
	uc.mu.RUnlock()
	if stale {
		uc.load()
	}
}

func (uc *PermissionUsecase) Effective(role, module string) int {
	role = strings.ToLower(strings.TrimSpace(role))
	uc.ensureFresh()
	uc.mu.RLock()
	defer uc.mu.RUnlock()
	if m, ok := uc.overrides[role]; ok {
		if v, ok2 := m[module]; ok2 {
			return v
		}
	}
	return permission.DefaultLevel(module, role)
}

func (uc *PermissionUsecase) EffectiveMap(role string) map[string]int {
	role = strings.ToLower(strings.TrimSpace(role))
	out := map[string]int{}
	for _, m := range permission.Modules {
		out[m.Key] = uc.Effective(role, m.Key)
	}
	return out
}

func (uc *PermissionUsecase) ModuleMatrix() []ModuleDTO {
	uc.ensureFresh()
	out := make([]ModuleDTO, 0, len(permission.Modules))
	for _, m := range permission.Modules {
		eff := map[string]int{}
		for role := range m.Default {
			eff[role] = uc.Effective(role, m.Key)
		}
		out = append(out, ModuleDTO{
			Key:       m.Key,
			Label:     m.Label,
			Group:     m.Group,
			Locked:    m.Locked,
			Defaults:  m.Default,
			Effective: eff,
		})
	}
	return out
}

func (uc *PermissionUsecase) Invalidate() { uc.load() }

func (uc *PermissionUsecase) SaveChanges(changes []PermissionChange, actorID uint) error {
	for _, c := range changes {
		role := strings.ToLower(strings.TrimSpace(c.Role))
		module := strings.TrimSpace(c.Module)
		if role == "" || module == "" {
			continue
		}
		if permission.IsLocked(module) {
			return fmt.Errorf("modul %s terkunci dan tidak bisa diubah", module)
		}
		if role == "owner" {
			return fmt.Errorf("hak akses owner tidak boleh diubah")
		}
		if c.Level < permission.None || c.Level > permission.Manage {
			return fmt.Errorf("level tidak valid untuk %s/%s", role, module)
		}
		m, ok := permission.ByKey(module)
		if !ok {
			return fmt.Errorf("modul %s tidak dikenal", module)
		}
		def := m.Default[role]
		if c.Level == def {
			if err := uc.repo.Delete(role, module); err != nil {
				return err
			}
			continue
		}
		rp := &models.RolePermission{
			Role:      role,
			Module:    module,
			Level:     c.Level,
			UpdatedBy: actorID,
		}
		if err := uc.repo.Upsert(rp); err != nil {
			return err
		}
	}
	uc.Invalidate()
	return nil
}
