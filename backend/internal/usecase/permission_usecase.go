package usecase

import (
	"fmt"
	"log"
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
		// BUG-041: jangan telan error. Kegagalan memuat override membuat RBAC
		// diam-diam kembali ke default (mis. Error 1054 deleted_at) dan sangat
		// sulit didiagnosis dari UI.
		log.Printf("WARNING: gagal memuat role_permissions, memakai default: %v", err)
		uc.loadedAt = time.Now()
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

// SaveChanges menyimpan override hak akses tanpa nama pelaku (kompatibilitas).
func (uc *PermissionUsecase) SaveChanges(changes []PermissionChange, actorID uint) error {
	return uc.SaveChangesWithActor(changes, actorID, "")
}

// SaveChangesWithActor menyimpan override hak akses secara atomik.
//
// BUG-043: sebelumnya penulisan dilakukan baris per baris tanpa transaksi, jadi
// bila perubahan ke-N tidak valid, perubahan 1..N-1 sudah terlanjur tersimpan.
// Sekarang: validasi seluruh input dulu, lalu satu transaksi all-or-nothing.
// Setiap override yang berubah dicatat ke audit_logs (best-effort, di luar
// transaksi) agar perubahan hak akses dapat ditelusuri.
func (uc *PermissionUsecase) SaveChangesWithActor(changes []PermissionChange, actorID uint, actorName string) error {
	type planned struct {
		change   PermissionChange
		oldLevel int
		newLevel int
		isDelete bool
	}

	plannedChanges := make([]planned, 0, len(changes))
	seen := make(map[string]bool, len(changes))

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
		if role != "manager" && role != "cashier" {
			return fmt.Errorf("role %s tidak dapat diubah", role)
		}
		if c.Level < permission.None || c.Level > permission.Manage {
			return fmt.Errorf("level tidak valid untuk %s/%s", role, module)
		}
		m, ok := permission.ByKey(module)
		if !ok {
			return fmt.Errorf("modul %s tidak dikenal", module)
		}
		key := role + "|" + module
		if seen[key] {
			continue
		}
		seen[key] = true

		oldLevel := uc.Effective(role, module)
		def := m.Default[role]
		plannedChanges = append(plannedChanges, planned{
			change:   PermissionChange{Role: role, Module: module, Level: c.Level},
			oldLevel: oldLevel,
			newLevel: c.Level,
			isDelete: c.Level == def,
		})
	}

	if len(plannedChanges) == 0 {
		return nil
	}

	err := uc.db.Transaction(func(tx *gorm.DB) error {
		repo := postgres.NewRolePermissionRepository(tx)
		for _, p := range plannedChanges {
			if p.isDelete {
				// Kembali ke default = hapus baris override (hard delete).
				if err := repo.Delete(p.change.Role, p.change.Module); err != nil {
					return err
				}
				continue
			}
			rp := &models.RolePermission{
				Role:      p.change.Role,
				Module:    p.change.Module,
				Level:     p.change.Level,
				UpdatedBy: actorID,
			}
			if err := repo.Upsert(rp); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	uc.Invalidate()

	// Audit best-effort: kegagalan audit tidak boleh membatalkan perubahan yang
	// sudah tersimpan (caller tetap diberi tahu lewat log).
	w := NewAuditWriter(uc.db)
	for _, p := range plannedChanges {
		if p.oldLevel == p.newLevel {
			continue
		}
		if err := w.Write(0, actorID, actorName, "ubah_hak_akses", "permission", 0,
			map[string]interface{}{"role": p.change.Role, "module": p.change.Module, "level": p.oldLevel},
			map[string]interface{}{"role": p.change.Role, "module": p.change.Module, "level": p.newLevel},
			"", "applied"); err != nil {
			log.Printf("WARNING: gagal menulis audit hak akses %s/%s: %v", p.change.Role, p.change.Module, err)
		}
	}
	return nil
}

