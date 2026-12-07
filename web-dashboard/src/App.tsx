import { useState } from "react"
import { useSelector, useDispatch } from "react-redux"
import { RootState } from "./store"
import { setCashFloatPending } from "./store/authSlice"
import { usePermissions } from "./hooks/usePermissions"
import Sidebar from "./components/layout/Sidebar"
import Header from "./components/layout/Header"
import DashboardHome from "./pages/DashboardHome"
import Sales from "./pages/Sales"
import Reports from "./pages/Reports"
import BepAnalysis from "./pages/BepAnalysis"
import Integration from "./pages/Integration"
import Settings from "./pages/Settings"
import PosTerminal from "./pages/PosTerminal"
import BaristaQueue from "./pages/BaristaQueue"
import ProductManagement from "./pages/ProductManagement"
import Expenses from "./pages/Expenses"
import BackupManagement from "./pages/BackupManagement"
import Outlets from "./pages/Outlets"
import KebutuhanStok from "./pages/KebutuhanStok"
import StockOpname from "./pages/StockOpname"
import CashRegister from "./pages/CashRegister"
import CashBookPage from "./pages/CashBook"
import ProfitSharing from "./pages/ProfitSharing"
import JadwalShift from "./pages/JadwalShift"
import PsakCoA from "./pages/PsakCoA"
import PsakJournal from "./pages/PsakJournal"
import PsakReports from "./pages/PsakReports"
import Login from "./pages/Login"
import LoyaltyPublicPage from "./pages/LoyaltyPublicPage"
import PublicOrderMenu from "./pages/PublicOrderMenu"
import PublicOrderStatus from "./pages/PublicOrderStatus"
import FeedbackManagement from "./pages/FeedbackManagement"
import GuideCenter from "./pages/GuideCenter"
import CashFloatModal from "./components/cash/CashFloatModal"
import PWAInstallBanner from "./components/pwa/PWAInstallBanner"
import { useLocation, Routes, Route } from "react-router-dom"
import { Download } from "lucide-react"
import { ToastProvider } from "./hooks/use-toast"
import { Toaster } from "./components/ui/toaster"
import { ErrorBoundary } from "./components/ui/error-boundary"

function AppContent() {
    const location = useLocation()
    const [activeTab, setActiveTab] = useState("dashboard")
    const [sidebarOpen, setSidebarOpen] = useState(false)
    const dispatch = useDispatch()
    const auth = useSelector((state: RootState) => state.auth)
    const isAuthenticated = auth?.isAuthenticated || false
    const userRole = (auth?.user?.role || "").toLowerCase().trim()
    // isCashier/isManager hanya untuk aturan bisnis kas float & perpindahan
    // awal; gating fitur WAJIB lewat matriks RBAC (perms.modules).
    const isCashier = userRole === "cashier" // role-guard: aturan bisnis kas float
    const isManager = userRole === "manager" // role-guard: aturan bisnis kas float
    const cashFloatPending = auth?.cashFloatPending !== false && !(auth?.openCashRegister)
    const { data: perms } = usePermissions()

    // Public QR scan route for customer self-order & tracking (no login needed)
    if (location.pathname === "/order" || location.pathname.startsWith("/order/")) {
        return (
            <Routes>
                <Route path="/order" element={<PublicOrderMenu />} />
                <Route path="/order/status/:token" element={<PublicOrderStatus />} />
            </Routes>
        )
    }

    // Public QR scan route for customer self-check & feedback (no login needed)
    if (location.pathname.startsWith("/loyalty/")) {
        return (
            <Routes>
                <Route path="/loyalty/:token" element={<LoyaltyPublicPage />} />
            </Routes>
        )
    }

    // BUG-042: tab yang dulu hardcode owner-only kini mengikuti matriks RBAC.
    // Owner selalu Manage di semua modul (kecuali dikunci), jadi tidak perlu
    // shortcut `isOwner` — level modul sudah mewakili hak sebenarnya.
    const tabModules: Record<string, string> = {
        reports: "reports",
        bep: "bep",
        "psak-coa": "psak-coa",
        "psak-journal": "psak-journal",
        "psak-reports": "psak-reports",
        integration: "integration",
        backup: "backup",
        outlets: "outlets",
        "loyalty-feedback": "loyalty",
        "jadwal-shift": "jadwal-shift",
        "stok-opname": "stok-opname",
        "profit-sharing": "profit-sharing",
    }

    const canAccessTab = (tab: string): boolean => {
        const mod = tabModules[tab]
        if (!mod) return true
        const lvl = perms?.modules?.[mod]
        // RBAC belum termuat → izinkan sementara agar tidak berkedip "Akses
        // ditolak"; backend tetap menolak request tanpa izin.
        if (lvl === undefined) return true
        return lvl >= 1
    }

    if (!isAuthenticated) {
        return <Login />
    }

    // Kas float adalah aturan bisnis (kasir & manajer wajib buka kas), bukan
    // hak akses modul — jadi perbandingan role di sini sah.
    const needsCashFloatForPos = (isCashier || isManager) && cashFloatPending // role-guard: aturan bisnis kas float
    const needsGlobalCashFloat = isCashier && cashFloatPending // role-guard: aturan bisnis kas float

    if (activeTab === "pos") {
        return (
            <div className="bg-slate-100 h-screen overflow-hidden flex flex-col p-2 md:p-3">
                <div className="flex justify-between items-center px-2 py-1 mb-2 shrink-0">
                    <h1 className="text-lg font-black text-slate-800">Kasir</h1>
                    <div className="flex items-center gap-2">
                        <button
                            onClick={() => window.dispatchEvent(new CustomEvent("open-pwa-install"))}
                            className="text-xs px-3 py-1.5 bg-amber-50 border border-amber-300 rounded-lg shadow-sm hover:bg-amber-100 font-bold text-amber-900 transition-colors flex items-center gap-1.5"
                            title="Panduan Pasang Aplikasi di iPad / Android"
                        >
                            <Download className="w-3.5 h-3.5 text-amber-700" />
                            <span>Pasang di iPad</span>
                        </button>
                        <button
                            onClick={() => setActiveTab("dashboard")}
                            className="text-xs px-3 py-1.5 bg-white border border-slate-300 rounded-lg shadow-sm hover:bg-slate-50 font-bold text-slate-700 transition-colors"
                        >
                            Keluar Mode Kasir
                        </button>
                    </div>
                </div>
                <div className="flex-1 min-h-0 overflow-hidden">
                    {needsCashFloatForPos ? <CashFloatModal open={true} onSuccess={() => setActiveTab("pos")} onClose={() => dispatch(setCashFloatPending(false))} /> : <PosTerminal />}
                </div>
            </div>
        )
    }

    return (
        <div className="flex bg-gray-50 min-h-screen">
            <Sidebar activeTab={activeTab} setActiveTab={setActiveTab} sidebarOpen={sidebarOpen} setSidebarOpen={setSidebarOpen} />
            <div className="flex-1 flex flex-col min-h-screen overflow-hidden">
                {/* Vetted by AI - Manual Review Required by Senior Engineer/Manager */}
                <Header
                    onMenuClick={() => setSidebarOpen(true)}
                    onGuideClick={() => setActiveTab("guide")}
                    onNavigate={(tab) => setActiveTab(tab)}
                />
                <main className="p-4 md:p-6 flex-1 overflow-y-auto">
                    {!canAccessTab(activeTab) ? (
                        <div className="p-8 text-center text-gray-500">Akses ditolak: hubungi Pemilik untuk membuka modul ini di Hak Akses.</div>
                    ) : (
                        <>
                            {activeTab === "dashboard" && <DashboardHome setActiveTab={setActiveTab} />}
                            {activeTab === "queue" && <BaristaQueue />}
                            {activeTab === "products" && <ProductManagement />}
                            {activeTab === "expenses" && <Expenses />}
                            {activeTab === "sales" && <Sales />}
                            {activeTab === "reports" && <Reports />}
                            {activeTab === "cash-registers" && <CashRegister />}
                            {activeTab === "cash-book" && <CashBookPage />}
                            {activeTab === "bep" && <BepAnalysis />}
                            {activeTab === "kebutuhan-stok" && <KebutuhanStok />}
                            {activeTab === "stok-opname" && <StockOpname />}
                            {activeTab === "integration" && <Integration />}
                            {activeTab === "settings" && <Settings />}
                            {activeTab === "backup" && <BackupManagement />}
                            {activeTab === "outlets" && <Outlets />}
                            {activeTab === "profit-sharing" && <ProfitSharing />}
                            {activeTab === "jadwal-shift" && <JadwalShift />}
                            {activeTab === "psak-coa" && <PsakCoA />}
                            {activeTab === "psak-journal" && <PsakJournal />}
                            {activeTab === "psak-reports" && <PsakReports />}
                            {activeTab === "loyalty-feedback" && <FeedbackManagement />}
                            {activeTab === "guide" && <GuideCenter setActiveTab={setActiveTab} />}
                        </>
                    )}
                </main>
            </div>
            {needsGlobalCashFloat && <CashFloatModal open={true} onSuccess={() => {}} onClose={() => dispatch(setCashFloatPending(false))} />}
        </div>
    )
}

function App() {
    return (
        <ToastProvider>
            <ErrorBoundary>
                <AppContent />
                <PWAInstallBanner />
                <Toaster />
            </ErrorBoundary>
        </ToastProvider>
    )
}

export default App
