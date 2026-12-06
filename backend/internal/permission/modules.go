package permission

// Level constants.
const (
	None   = 0
	View   = 1
	Manage = 2
)

// Module describes one controllable module.
type Module struct {
	Key     string
	Label   string
	Group   string
	Locked  bool
	Default map[string]int // role -> level
}

// Modules is the single source of truth for controllable modules.
var Modules = []Module{
	{Key: "dashboard", Label: "Dashboard", Group: "Operasional", Default: map[string]int{"owner": View, "manager": View, "cashier": View}},
	{Key: "pos", Label: "Terminal Kasir", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": Manage}},
	{Key: "queue", Label: "Antrian Barista", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": Manage}},
	{Key: "products", Label: "Bahan & Resep", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "expenses", Label: "Pengeluaran", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "sales", Label: "Penjualan", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "loyalty", Label: "Loyalitas & Masukan", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "cash-registers", Label: "Kas", Group: "Keuangan", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": Manage}},
	{Key: "cash-book", Label: "Buku Kas", Group: "Keuangan", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": Manage}},
	{Key: "profit-sharing", Label: "Bagi Hasil (lihat)", Group: "Keuangan", Default: map[string]int{"owner": View, "manager": Manage, "cashier": None}},
	{Key: "profit-sharing-process", Label: "Proses Bagi Hasil", Group: "Keuangan", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "kasbon", Label: "Kasbon Barista", Group: "Keuangan", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "barista-master", Label: "Data Barista", Group: "Keuangan", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "jadwal-shift", Label: "Jadwal & Shift", Group: "SDM", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "absensi", Label: "Kehadiran", Group: "SDM", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "stok-opname", Label: "Stok Opname", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "reports", Label: "Laporan", Group: "Laporan", Default: map[string]int{"owner": View, "manager": Manage, "cashier": None}},
	{Key: "psak-coa", Label: "Buku Besar (CoA)", Group: "Akuntansi", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "psak-journal", Label: "Jurnal Umum", Group: "Akuntansi", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "psak-reports", Label: "Laporan PSAK", Group: "Akuntansi", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "bep", Label: "Analisis BEP", Group: "Laporan", Default: map[string]int{"owner": View, "manager": Manage, "cashier": None}},
	{Key: "kebutuhan-stok", Label: "Kebutuhan Stok", Group: "Operasional", Default: map[string]int{"owner": Manage, "manager": Manage, "cashier": None}},
	{Key: "integration", Label: "Integrasi", Group: "Sistem", Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
	{Key: "backup", Label: "Backup", Group: "Sistem", Locked: true, Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
	{Key: "outlets", Label: "Outlet", Group: "Sistem", Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
	{Key: "guide", Label: "Panduan & SOP", Group: "Sistem", Default: map[string]int{"owner": View, "manager": View, "cashier": View}},
	{Key: "settings", Label: "Pengaturan (lihat)", Group: "Sistem", Default: map[string]int{"owner": View, "manager": View, "cashier": View}},
	{Key: "settings-admin", Label: "Pengaturan (ubah)", Group: "Sistem", Locked: true, Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
	{Key: "staff", Label: "Kelola Staff", Group: "Sistem", Locked: true, Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
	{Key: "akses", Label: "Hak Akses (RBAC)", Group: "Sistem", Locked: true, Default: map[string]int{"owner": Manage, "manager": None, "cashier": None}},
}

// ByKey returns a module by key.
func ByKey(key string) (Module, bool) {
	for _, m := range Modules {
		if m.Key == key {
			return m, true
		}
	}
	return Module{}, false
}

// DefaultLevel returns the default level for a role/module.
func DefaultLevel(module, role string) int {
	m, ok := ByKey(module)
	if !ok {
		return None
	}
	return m.Default[role]
}

// IsLocked reports whether a module is locked (not configurable).
func IsLocked(module string) bool {
	m, ok := ByKey(module)
	return ok && m.Locked
}
