import {
    LayoutDashboard,
    CreditCard,
    BarChart3,
    Settings,
    Store,
    Puzzle,
    Monitor,
    Coffee,
    Wallet,
    TrendingUp,
    X,
    Banknote,
    ShoppingCart,
    HardDrive,
    BookOpen,
    Users,
    Landmark,
    FileText,
    PieChart,
    ChefHat,
    HeartHandshake,
    Download,
    HelpCircle,
    CalendarDays,
} from "lucide-react"
import { useSelector } from "react-redux"
import { RootState } from "../../store"
import { useSettings } from "../../hooks/useSettings"
import { usePermissions } from "../../hooks/usePermissions"
import { getImageUrl } from "../../lib/utils"

interface SidebarProps {
    activeTab: string
    setActiveTab: (tab: string) => void
    sidebarOpen: boolean
    setSidebarOpen: (open: boolean) => void
}

export default function Sidebar({ activeTab, setActiveTab, sidebarOpen, setSidebarOpen }: SidebarProps) {
    const { user } = useSelector((state: RootState) => state.auth)
    const role = (user?.role || 'cashier').toLowerCase().trim()

    const { data: settings } = useSettings()
    const { data: perms } = usePermissions()

    const logoUrl = settings?.outlet_logo_url || ""
    const outletName = settings?.outlet_name || "Singgah Coffee"

    const menuItems = [
        { id: "dashboard", label: "Dashboard", icon: LayoutDashboard, module: "dashboard", roles: ["owner", "manager", "cashier"] },
        { id: "pos", label: "Terminal Kasir", icon: Monitor, module: "pos", roles: ["owner", "manager", "cashier"] },
        { id: "queue", label: "Antrian Barista", icon: ChefHat, module: "queue", roles: ["owner", "manager", "cashier"] },
        { id: "products", label: "Bahan & Resep", icon: Coffee, module: "products", roles: ["owner", "manager"] },
        { id: "expenses", label: "Pengeluaran", icon: Wallet, module: "expenses", roles: ["owner", "manager"] },
        { id: "sales", label: "Penjualan", icon: CreditCard, module: "sales", roles: ["owner", "manager"] },
        { id: "loyalty-feedback", label: "Loyalitas & Masukan", icon: HeartHandshake, module: "loyalty", roles: ["owner", "manager"] },
        { id: "reports", label: "Laporan", icon: BarChart3, module: "reports", roles: ["owner"] },
        { id: "cash-registers", label: "Kas", icon: Banknote, module: "cash-registers", roles: ["owner", "manager", "cashier"] },
        { id: "cash-book", label: "Buku Kas", icon: BookOpen, module: "cash-book", roles: ["owner", "manager", "cashier"] },
{ id: "profit-sharing", label: "Bagi Hasil", icon: Users, module: "profit-sharing", roles: ["owner", "manager"] },
        { id: "jadwal-shift", label: "Jadwal & Shift", icon: CalendarDays, module: "jadwal-shift", roles: ["owner", "manager"] },
{ id: "psak-coa", label: "Buku Besar (CoA)", icon: Landmark, module: "psak-coa", roles: ["owner"] },
{ id: "psak-journal", label: "Jurnal Umum", icon: FileText, module: "psak-journal", roles: ["owner"] },
{ id: "psak-reports", label: "Laporan PSAK", icon: PieChart, module: "psak-reports", roles: ["owner"] },
{ id: "bep", label: "Analisis BEP", icon: TrendingUp, module: "bep", roles: ["owner"] },
        { id: "kebutuhan-stok", label: "Kebutuhan Stok", icon: ShoppingCart, module: "kebutuhan-stok", roles: ["owner", "manager"] },
        { id: "integration", label: "Integrasi", icon: Puzzle, module: "integration", roles: ["owner"] },
        { id: "backup", label: "Backup", icon: HardDrive, module: "backup", roles: ["owner"] },
        { id: "outlets", label: "Outlet", icon: Store, module: "outlets", roles: ["owner"] },
        { id: "guide", label: "Panduan & SOP", icon: HelpCircle, module: "guide", roles: ["owner", "manager", "cashier"] },
        { id: "settings", label: "Pengaturan", icon: Settings, module: "settings", roles: ["owner", "manager", "cashier"] },
    ]

    const filteredMenu = menuItems.filter(item => {
        // PSAK Accounting mengikuti matriks RBAC (psak-coa/psak-journal/
        // psak-reports). `manager_accounting_access` adalah kill-switch lama
        // yang HANYA membatasi manajer — bukan pengganti matriks.
        if (item.id === "psak-coa" || item.id === "psak-journal" || item.id === "psak-reports") {
            const lvl = perms?.modules?.[item.id]
            const killedBySetting = settings?.manager_accounting_access === "false" || (settings as any)?.manager_accounting_access === false
            if (lvl === undefined) return item.roles.includes(role)
            if (killedBySetting && perms?.role === "manager") return false // role-guard: kill switch setting manager_accounting_access
            return lvl >= 1
        }
        const mod = (item as any).module || item.id
        if (perms && perms.modules && perms.modules[mod] !== undefined) {
            return (perms.modules[mod] || 0) >= 1
        }
        return item.roles.includes(role)
    })

    const getInitials = (name: string) => {
        return name.split(' ').map(n => n[0]).join('').toUpperCase().substring(0, 2)
    }

    const handleNav = (tab: string) => {
        setActiveTab(tab)
        setSidebarOpen(false)
    }

    const sidebarContent = (
        <>
            <div className="p-4 md:p-6 border-b border-gray-100 flex items-center gap-3">
                <div className="flex-1 flex items-center gap-3">
                    {logoUrl ? (
                        <div className="w-10 h-10 rounded-lg overflow-hidden border border-gray-100 shrink-0">
                            <img
                                src={getImageUrl(logoUrl)}
                                alt="Logo"
                                className="w-full h-full object-cover"
                            />
                        </div>
                    ) : (
                        <div className="w-10 h-10 bg-primary rounded-lg flex items-center justify-center text-white font-bold text-lg shrink-0">
                            {outletName.charAt(0)}
                        </div>
                    )}
                    <div className="overflow-hidden">
                        <h1 className="font-bold text-sm text-gray-900 truncate">{outletName}</h1>
                        <p className="text-[10px] text-gray-500">Moka POS System</p>
                    </div>
                </div>
                <button onClick={() => setSidebarOpen(false)} className="lg:hidden p-1 hover:bg-gray-100 rounded-md">
                    <X className="w-5 h-5 text-gray-500" />
                </button>
            </div>

            <nav className="flex-1 p-4 space-y-1 overflow-y-auto">
                {filteredMenu.map((item) => {
                    const Icon = item.icon
                    const isActive = activeTab === item.id

                    return (
                        <button
                            key={item.id}
                            onClick={() => handleNav(item.id)}
                            className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${isActive
                                ? "bg-primary text-primary-foreground shadow-sm"
                                : "text-gray-600 hover:bg-gray-50 hover:text-gray-900"
                                }`}
                        >
                            <Icon className={`w-5 h-5 ${isActive ? "text-white" : "text-gray-400"}`} />
                            {item.label}
                        </button>
                    )
                })}
            </nav>

            {/* Tombol Download / Pasang Aplikasi PWA */}
            <div className="px-3 py-2 border-t border-gray-100">
                <button
                    onClick={() => {
                        window.dispatchEvent(new CustomEvent("open-pwa-install"))
                        setSidebarOpen(false)
                    }}
                    className="w-full flex items-center justify-center gap-2 py-2 px-3 rounded-xl bg-amber-50 hover:bg-amber-100 text-[#4B3621] border border-amber-200/80 font-bold text-xs transition-colors shadow-xs"
                >
                    <Download className="w-4 h-4 text-amber-700" />
                    <span>Download Aplikasi</span>
                </button>
            </div>

            <div className="p-4 border-t border-gray-100">
                
                <div className="flex items-center gap-3 px-2">
                    <div className="w-8 h-8 rounded-full bg-primary/10 flex items-center justify-center text-xs font-bold text-primary border border-primary/20">
                        {user ? getInitials(user.name) : "U"}
                    </div>
                    <div className="overflow-hidden">
                        <p className="text-sm font-medium text-gray-900 truncate">{user?.name || "User"}</p>
                        <p className="text-xs text-gray-500 capitalize">{user?.role || "staff"}</p>
                    </div>
                </div>
            </div>
        </>
    )

    return (
        <>
            {/* Mobile backdrop */}
            {sidebarOpen && (
                <div
                    className="fixed inset-0 bg-black/50 z-40 lg:hidden"
                    onClick={() => setSidebarOpen(false)}
                />
            )}

            {/* Mobile drawer */}
            <div className={`fixed inset-y-0 left-0 z-50 w-64 bg-white shadow-xl transform transition-transform duration-200 ease-in-out lg:hidden ${sidebarOpen ? "translate-x-0" : "-translate-x-full"}`}>
                {sidebarContent}
            </div>

            {/* Desktop sidebar */}
            <div className="hidden lg:flex w-64 bg-white border-r border-gray-200 flex-col h-screen">
                {sidebarContent}
            </div>
        </>
    )
}
