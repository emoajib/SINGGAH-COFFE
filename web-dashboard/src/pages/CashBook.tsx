import { useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import type { CashBook } from "../types"
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Dialog } from "../components/ui/dialog"
import { Search, Plus, Loader2, Trash2, Pencil, Wallet, TrendingUp, Filter, RefreshCw, Banknote, CreditCard, ArrowLeftRight, Package } from "lucide-react"
import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer } from "recharts"
import { useCashBook } from "../hooks/useCashBook"
import { useStockValuation } from "../hooks/useIngredients"
import { useCan } from "../hooks/usePermissions"
import { useToast } from "../hooks/use-toast"
import { formatNumber } from "../lib/utils"
import { CashBookService } from "../services/cashBookService"
import ExchangeCashModal from "../components/cash/ExchangeCashModal"
import CashSourceBreakdownPanel from "../components/cash/CashSourceBreakdownPanel"

export default function CashBookPage() {
  const [search, setSearch] = useState("")
  const [startDate, setStartDate] = useState("")
  const [endDate, setEndDate] = useState("")
  const [methodFilter, setMethodFilter] = useState("")
  const [typeFilter, setTypeFilter] = useState("")
  const [categoryFilter, setCategoryFilter] = useState("")
  // Tab: riwayat entri kas vs laporan sumber dana Cash & QRIS.
  const [view, setView] = useState<"history" | "source">("history")

  const queryClient = useQueryClient()
  const { data: stockValuation } = useStockValuation()
  const { items, isLoading, refetch, createMut, updateMut, deleteMut, syncMut } = useCashBook({
    start: startDate || undefined,
    end: endDate || undefined,
    method: methodFilter || undefined,
    type: typeFilter || undefined,
    category: categoryFilter || undefined,
  })
  // Fase 5 (BUG-059): kartu saldo & ringkasan Buku Kas bersifat display-only
  // dari endpoint otoritatif backend (/cash-book/source-breakdown), termasuk
  // saldo awal (opening) sehingga konsisten dengan tab Sumber Dana.
  const { data: sourceSummary, refetch: refetchSummary } = useQuery({
    queryKey: ["cash-source-breakdown", startDate || "", endDate || ""],
    queryFn: () => CashBookService.getSourceBreakdown({
      start: startDate || undefined,
      end: endDate || undefined,
    }),
    staleTime: 30_000,
  })

  // Vetted by AI - Manual Review Required by Senior Engineer/Manager
  const [isExchangeOpen, setIsExchangeOpen] = useState(false)

  const [isModalOpen, setIsModalOpen] = useState(false)
  const [editing, setEditing] = useState<CashBook | null>(null)
  const [formData, setFormData] = useState({
    date: new Date().toISOString().split('T')[0],
    method: 'Cash' as 'Cash' | 'QRIS' | 'Lainnya' | 'Transfer',
    type: 'income' as 'income' | 'expense',
    sub_type: '' as '' | 'investor_capital' | 'investor_loan' | 'loan_payment',
    investor_name: '',
    amount: 0,
    description: '',
    reference: '',
    proof_url: '',
  })

  const { toast } = useToast()

  const filtered = items.filter((it) =>
    it.description.toLowerCase().includes(search.toLowerCase()) ||
    it.method.toLowerCase().includes(search.toLowerCase()) ||
    (it.investor_name && it.investor_name.toLowerCase().includes(search.toLowerCase()))
  )

  // Fase 5 (BUG-059): seluruh angka kartu berasal dari DTO backend,
  // dilarang menjumlahkan ulang dari items terfilter.
  const totalIncome = sourceSummary?.income_total ?? 0
  const totalExpense = sourceSummary?.expense_total ?? 0

  const incomeCash = sourceSummary?.income_cash ?? 0
  const expenseCash = sourceSummary?.expense_cash ?? 0
  const saldoCash = sourceSummary?.closing_cash ?? 0

  const incomeQris = sourceSummary?.income_qris ?? 0
  const expenseQris = sourceSummary?.expense_qris ?? 0
  const saldoQris = sourceSummary?.closing_qris ?? 0

  const incomeLainnya = sourceSummary?.income_other ?? 0
  const expenseLainnya = sourceSummary?.expense_other ?? 0
  const saldoLainnya = sourceSummary?.closing_other ?? 0

  const totalSaldo = sourceSummary?.closing_total ?? 0

  // Ringkasan per kategori dari backend (R5 / Fase 5)
  const bahanExpense = sourceSummary?.expense_categories?.find(
    (c) => c.category.toLowerCase().includes("bahan")
  )?.total ?? 0
  const totalExpenseAll = totalExpense
  const totalIncomeAll = totalIncome

  // Tren pengeluaran bahan baku per bahan (parse "Pembelian: <nama>")
  const perBahanMap = new Map<string, number>()
  items.filter(i => i.type === "expense" && (i.category || "").toLowerCase().includes("bahan")).forEach(i => {
    const m = i.description.match(/Pembelian:\s*(.+)/i)
    const name = m ? m[1].trim() : (i.description || "Bahan")
    perBahanMap.set(name, (perBahanMap.get(name) || 0) + i.amount)
  })
  const perBahanData = Array.from(perBahanMap.entries()).map(([name, amount]) => ({ name, amount })).sort((a, b) => b.amount - a.amount)

  const openAdd = () => {
    setEditing(null)
    setFormData({
      date: new Date().toISOString().split('T')[0],
      method: 'Cash',
      type: 'income',
      sub_type: '',
      investor_name: '',
      amount: 0,
      description: '',
      reference: '',
      proof_url: '',
    })
    setIsModalOpen(true)
  }

  const openEdit = (it: CashBook) => {
    setEditing(it)
    setFormData({
      date: it.date.split('T')[0],
      method: it.method,
      type: it.type,
      sub_type: (it.sub_type as any) || '',
      investor_name: it.investor_name || '',
      amount: it.amount,
      description: it.description,
      reference: it.reference,
      proof_url: (it as any).proof_url || '',
    })
    setIsModalOpen(true)
  }

  const handleSave = async () => {
    try {
      if (editing) {
        await updateMut.mutateAsync({ id: editing.id, d: formData })
        toast({ title: "Berhasil", description: "Entri Buku Kas diperbarui", variant: "success" })
      } else {
        await createMut.mutateAsync(formData)
        toast({ title: "Berhasil", description: "Entri Buku Kas ditambahkan", variant: "success" })
      }
      queryClient.invalidateQueries({ queryKey: ["cash-source-breakdown"] })
      setIsModalOpen(false)
    } catch (e: any) {
      toast({ title: "Gagal", description: e.response?.data?.error || "Gagal menyimpan", variant: "error" })
    }
  }

  const handleDelete = async (id: number) => {
    if (!window.confirm("Hapus entri Buku Kas ini?")) return
    try {
      await deleteMut.mutateAsync(id)
      queryClient.invalidateQueries({ queryKey: ["cash-source-breakdown"] })
      toast({ title: "Berhasil", description: "Entri dihapus", variant: "success" })
    } catch (e: any) {
      toast({ title: "Gagal", description: e.response?.data?.error || "Gagal menghapus", variant: "error" })
    }
  }

  const handleSync = async () => {
    try {
      const res = await syncMut.mutateAsync()
      queryClient.invalidateQueries({ queryKey: ["cash-source-breakdown"] })
      toast({ title: "Sinkron selesai", description: res.message, variant: "success" })
    } catch (e: any) {
      toast({ title: "Gagal", description: e.response?.data?.error || "Gagal sinkronisasi", variant: "error" })
    }
  }

  // BUG-042: sinkron & hapus entri kas mengikuti modul "cash-book" (Manage),
  // bukan role hardcode — agar perubahan matriks Hak Akses benar-benar berlaku.
  // Sinkron & hapus entri kas mengikuti modul "cash-book" (Manage). Backend
  // (RoleMiddleware) juga permission-aware, jadi UI dan API memakai sumber
  // kebenaran yang sama: matriks Hak Akses.
  const canSync = useCan("cash-book", 2)
  const canDelete = useCan("cash-book", 2)

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row justify-between items-start sm:items-center gap-4">
        <div>
          <h1 className="text-xl md:text-3xl font-bold text-gray-900">Buku Kas</h1>
          <p className="text-gray-500">Catat arus kas masuk & keluar serta pantau saldo Cash dan QRIS secara real-time.</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <div className="inline-flex rounded-lg border bg-slate-50 p-0.5 mr-1" role="tablist" aria-label="Tampilan Buku Kas">
            <button
              role="tab"
              aria-selected={view === "history"}
              onClick={() => setView("history")}
              className={`px-3 py-1.5 text-xs font-semibold rounded-md transition ${view === "history" ? "bg-white shadow-sm text-slate-900" : "text-slate-500 hover:text-slate-700"}`}
            >
              Riwayat Kas
            </button>
            <button
              role="tab"
              aria-selected={view === "source"}
              onClick={() => setView("source")}
              className={`px-3 py-1.5 text-xs font-semibold rounded-md transition ${view === "source" ? "bg-white shadow-sm text-slate-900" : "text-slate-500 hover:text-slate-700"}`}
            >
              Sumber Dana Cash &amp; QRIS
            </button>
          </div>
          <Button variant="outline" size="sm" onClick={() => { refetch(); refetchSummary() }} disabled={isLoading}>
            {isLoading ? <Loader2 className="w-4 h-4 animate-spin" /> : "Segarkan"}
          </Button>
          {canSync && (
            <>
              <Button variant="outline" size="sm" onClick={handleSync} disabled={syncMut.isPending} className="gap-1">
                {syncMut.isPending ? <Loader2 className="w-4 h-4 animate-spin" /> : <RefreshCw className="w-4 h-4" />}
                Sinkron Transaksi
              </Button>
              <Button variant="outline" size="sm" onClick={() => setIsExchangeOpen(true)} className="gap-1">
                <ArrowLeftRight className="w-4 h-4" /> Tukar Kas
              </Button>
            </>
          )}
          <Button size="sm" className="gap-1 sm:gap-2" onClick={openAdd}>
            <Plus className="w-4 h-4" /> Tambah Entri
          </Button>
        </div>
      </div>

      {view === "source" ? (
        <CashSourceBreakdownPanel />
      ) : (
        <>
      {/* R5: Panel nilai persediaan (aset) + ringkasan bahan baku */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <Card className="border-none shadow-sm bg-gradient-to-br from-amber-50 to-orange-50 border-l-4 border-amber-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-amber-800">Nilai Persediaan (Aset)</CardTitle>
            <Package className="w-4 h-4 text-amber-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-amber-900">Rp {formatNumber(Math.round(stockValuation?.total_value || 0))}</div>
            <div className="text-[11px] text-amber-700 mt-1 flex flex-col gap-0.5">
              <span>Gudang: Rp {formatNumber(Math.round(stockValuation?.warehouse_value || 0))}</span>
              <span>Kedai: Rp {formatNumber(Math.round(stockValuation?.kedai_value || 0))}</span>
            </div>
            <p className="text-[10px] text-amber-600 mt-1">Aset, bukan kas. Lihat tab Bahan untuk detail.</p>
          </CardContent>
        </Card>

        <Card className="border-none shadow-sm bg-gradient-to-br from-rose-50 to-pink-50 border-l-4 border-rose-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-rose-800">Pengeluaran Bahan Baku</CardTitle>
            <Wallet className="w-4 h-4 text-rose-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-rose-900">Rp {formatNumber(Math.round(bahanExpense))}</div>
            <p className="text-[11px] text-rose-700 mt-1">Dari entri Buku Kas kategori Bahan Baku</p>
          </CardContent>
        </Card>

        <Card className="border-none shadow-sm bg-gradient-to-br from-slate-50 to-gray-100 border-l-4 border-slate-400">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-slate-700">Total Pengeluaran</CardTitle>
            <TrendingUp className="w-4 h-4 text-slate-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-slate-900">Rp {formatNumber(Math.round(totalExpenseAll))}</div>
            <p className="text-[11px] text-slate-600 mt-1">Semua kategori</p>
          </CardContent>
        </Card>

        <Card className="border-none shadow-sm bg-gradient-to-br from-emerald-50 to-teal-50 border-l-4 border-emerald-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-emerald-800">Total Pemasukan</CardTitle>
            <Banknote className="w-4 h-4 text-emerald-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-emerald-900">Rp {formatNumber(Math.round(totalIncomeAll))}</div>
            <p className="text-[11px] text-emerald-700 mt-1">Penjualan & lainnya</p>
          </CardContent>
        </Card>
      </div>

      {perBahanData.length > 0 && (
        <Card className="border-none shadow-sm bg-gradient-to-br from-rose-50 to-pink-50 border-l-4 border-rose-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-rose-800">Pengeluaran Bahan Baku per Bahan</CardTitle>
            <ResponsiveContainer width="200" height={40}>
              <BarChart data={perBahanData} layout="vertical" margin={{ left: 20, right: 20, top: 10, bottom: 0 }}>
                <XAxis type="number" tickFormatter={(v) => formatNumber(v)} />
                <YAxis type="category" dataKey="name" width={120} tick={{ fontSize: 10 }} />
                <Tooltip wrapperStyle={{ padding: 8 }} formatter={(v: number) => 'Rp ' + formatNumber(Math.round(v))} />
                <Bar dataKey="amount" fill="#f43f5e" radius={[0, 4, 4, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </CardHeader>
          <CardContent>
            <ResponsiveContainer width="100%" height="100%">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-end', padding: 4 }}>
                {perBahanData.map((d, i) => (
                  <div key={i} style={{ display: 'flex', flexDirection: 'column', alignItems: 'flex-end', width: '33.33%' }}>
                    <div style={{ fontSize: 10, color: 'text-slate-600', marginBottom: 2 }}>{d.name}</div>
                    <div style={{ fontSize: 12, fontWeight: 600 }}>{'Rp ' + formatNumber(d.amount)}</div>
                  </div>
                ))}
              </div>
            </ResponsiveContainer>
          </CardContent>
        </Card>
      )}

      {/* Filter Bar */}
      <Card className="border-none shadow-sm">
        <CardContent className="pt-0 pb-4">
          <div className="flex flex-wrap gap-4 items-end">
            <div className="space-y-1">
              <label className="text-xs font-medium text-gray-500">Tanggal Mulai</label>
              <Input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} className="w-48" />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-gray-500">Tanggal Selesai</label>
              <Input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} className="w-48" />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-gray-500">Metode</label>
              <select value={methodFilter} onChange={(e) => setMethodFilter(e.target.value)}
                className="flex h-10 w-40 rounded-md border border-input bg-background px-3 py-2 text-sm">
                <option value="">Semua</option>
                <option value="Cash">Cash (Tunai)</option>
                <option value="QRIS">QRIS</option>
                <option value="Transfer">Transfer / Bank</option>
                <option value="Lainnya">Lainnya</option>
              </select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-gray-500">Tipe</label>
              <select value={typeFilter} onChange={(e) => setTypeFilter(e.target.value)}
                className="flex h-10 w-40 rounded-md border border-input bg-background px-3 py-2 text-sm">
                <option value="">Semua</option>
                <option value="income">Pemasukan</option>
                <option value="expense">Pengeluaran</option>
              </select>
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-gray-500">Kategori</label>
              <select value={categoryFilter} onChange={(e) => setCategoryFilter(e.target.value)}
                className="flex h-10 w-40 rounded-md border border-input bg-background px-3 py-2 text-sm">
                <option value="">Semua</option>
                <option value="Bahan Baku">Bahan Baku</option>
                <option value="Gaji & Upah">Gaji & Upah</option>
                <option value="Operasional">Operasional</option>
                <option value="Bagi Hasil Owner">Bagi Hasil Owner</option>
              </select>
            </div>
            <Button variant="outline" size="sm" onClick={() => { setStartDate(""); setEndDate(""); setMethodFilter(""); setTypeFilter(""); setCategoryFilter("") }}>
              <Filter className="w-4 h-4 mr-1" /> Hapus Filter
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Saldo & Stats Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5 gap-4">
        {/* Saldo Tunai (Cash) */}
        <Card className="border-none shadow-sm bg-gradient-to-br from-emerald-50 to-teal-50 border-l-4 border-emerald-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-emerald-800">Saldo Tunai (Cash)</CardTitle>
            <Banknote className="w-4 h-4 text-emerald-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-emerald-900">Rp {formatNumber(saldoCash)}</div>
            <div className="text-[11px] text-emerald-700 mt-1 flex flex-col gap-0.5">
              <span>Masuk: Rp {formatNumber(incomeCash)}</span>
              <span>Keluar: Rp {formatNumber(expenseCash)}</span>
            </div>
          </CardContent>
        </Card>

        {/* Saldo QRIS */}
        <Card className="border-none shadow-sm bg-gradient-to-br from-purple-50 to-indigo-50 border-l-4 border-purple-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-purple-800">Saldo QRIS / Bank</CardTitle>
            <CreditCard className="w-4 h-4 text-purple-600" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-purple-900">Rp {formatNumber(saldoQris)}</div>
            <div className="text-[11px] text-purple-700 mt-1 flex flex-col gap-0.5">
              <span>Masuk: Rp {formatNumber(incomeQris)}</span>
              <span>Keluar: Rp {formatNumber(expenseQris)}</span>
            </div>
          </CardContent>
        </Card>

        {/* Saldo Lainnya (metode selain Cash/QRIS/Transfer) */}
        <Card className="border-none shadow-sm bg-gradient-to-br from-slate-50 to-slate-100 border-l-4 border-slate-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-slate-700">Saldo Lainnya</CardTitle>
            <ArrowLeftRight className="w-4 h-4 text-slate-600" />
          </CardHeader>
          <CardContent>
            <div className={`text-2xl font-bold tabular-nums ${saldoLainnya >= 0 ? 'text-slate-900' : 'text-red-700'}`}>
              Rp {formatNumber(saldoLainnya)}
            </div>
            <div className="text-[11px] text-slate-600 mt-1 flex flex-col gap-0.5">
              <span>Masuk: Rp {formatNumber(incomeLainnya)}</span>
              <span>Keluar: Rp {formatNumber(expenseLainnya)}</span>
            </div>
            <p className="text-[10px] text-slate-500 mt-1">Metode selain Cash / QRIS–Bank</p>
          </CardContent>
        </Card>

        {/* Arus Kas Masuk & Keluar Total */}
        <Card className="border-none shadow-sm bg-gradient-to-br from-slate-50 to-gray-100 border-l-4 border-slate-400">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-slate-700">Total Arus Kas</CardTitle>
            <TrendingUp className="w-4 h-4 text-slate-600" />
          </CardHeader>
          <CardContent>
            <div className="text-sm font-semibold text-emerald-700 flex items-center justify-between">
              <span>Pemasukan:</span>
              <span>+ Rp {formatNumber(totalIncome)}</span>
            </div>
            <div className="text-sm font-semibold text-red-600 flex items-center justify-between mt-1">
              <span>Pengeluaran:</span>
              <span>- Rp {formatNumber(totalExpense)}</span>
            </div>
          </CardContent>
        </Card>

        {/* Total Saldo Kas Keseluruhan */}
        <Card className="border-none shadow-sm bg-gradient-to-br from-blue-50 to-sky-50 border-l-4 border-blue-500">
          <CardHeader className="flex flex-row items-center justify-between pb-1">
            <CardTitle className="text-xs font-semibold uppercase tracking-wider text-blue-800">Total Saldo Kas</CardTitle>
            <Wallet className="w-4 h-4 text-blue-600" />
          </CardHeader>
          <CardContent>
            <div className={`text-2xl font-bold ${totalSaldo >= 0 ? 'text-blue-900' : 'text-red-700'}`}>
              Rp {formatNumber(totalSaldo)}
            </div>
            <p className="text-[11px] text-blue-600 mt-1">
              Saldo akhir backend (termasuk saldo awal)
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Table */}
      <Card>
        <CardHeader className="pb-2">
          <div className="flex items-center justify-between">
            <CardTitle>Riwayat Buku Kas</CardTitle>
            <div className="relative w-full sm:w-64">
              <Search className="absolute left-3 top-2.5 w-4 h-4 text-gray-400" />
              <Input placeholder="Cari..." className="pl-9 h-9" value={search} onChange={(e) => setSearch(e.target.value)} />
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <div className="overflow-x-auto">
            <table className="w-full text-sm text-left text-gray-500">
              <thead className="text-xs text-gray-700 uppercase bg-gray-50 border-b">
                <tr>
                  <th className="px-6 py-3">Tanggal</th>
                  <th className="px-6 py-3">Metode</th>
                  <th className="px-6 py-3">Tipe</th>
                  <th className="px-6 py-3">Deskripsi</th>
                  <th className="px-6 py-3">Jumlah</th>
                  <th className="px-6 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((it) => (
                  <tr key={it.id} className="bg-white border-b hover:bg-gray-50">
                    <td className="px-6 py-4 font-medium text-gray-900">{new Date(it.date).toLocaleDateString('id-ID')}</td>
                    <td className="px-6 py-4">
                      <span className={`px-2 py-1 rounded-full text-xs font-medium ${
                        it.method === 'Transfer' ? 'bg-blue-100 text-blue-700' :
                        it.method === 'QRIS' ? 'bg-purple-100 text-purple-700' :
                        'bg-gray-100 text-gray-600'
                      }`}>
                        {it.method}
                      </span>
                    </td>
                    <td className="px-6 py-4">
                      <div className="flex flex-col gap-1">
                        <span className={`inline-flex items-center w-max px-2 py-0.5 rounded-full text-xs font-medium ${
                          it.type === 'income' ? 'bg-emerald-100 text-emerald-700' : 'bg-red-100 text-red-700'
                        }`}>
                          {it.type === 'income' ? 'Pemasukan' : 'Pengeluaran'}
                        </span>
                        {it.sub_type === 'investor_capital' && (
                          <span className="inline-flex items-center w-max px-1.5 py-0.5 rounded text-[10px] font-semibold bg-indigo-50 text-indigo-700 border border-indigo-200">
                            Modal: {it.investor_name || 'Investor'}
                          </span>
                        )}
                        {it.sub_type === 'investor_loan' && (
                          <span className="inline-flex items-center w-max px-1.5 py-0.5 rounded text-[10px] font-semibold bg-amber-50 text-amber-700 border border-amber-200">
                            Pinjaman: {it.investor_name || 'Investor'}
                          </span>
                        )}
                        {it.sub_type === 'loan_payment' && (
                          <span className="inline-flex items-center w-max px-1.5 py-0.5 rounded text-[10px] font-semibold bg-purple-50 text-purple-700 border border-purple-200">
                            Bayar Hutang: {it.investor_name || 'Investor'}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="px-6 py-4">{it.description}</td>
                    <td className={`px-6 py-4 font-bold ${it.type === 'income' ? 'text-emerald-600' : 'text-red-600'}`}>
                      Rp {formatNumber(it.amount)}
                    </td>
                    <td className="px-6 py-4 text-right">
                      <div className="flex justify-end gap-2">
                        <Button size="sm" variant="ghost" onClick={() => openEdit(it)} className="text-primary hover:bg-primary/5">
                          <Pencil className="w-4 h-4" />
                        </Button>
                        {canDelete && (
                          <Button size="sm" variant="ghost" onClick={() => handleDelete(it.id)} className="text-red-600 hover:text-red-700 hover:bg-red-50">
                            <Trash2 className="w-4 h-4" />
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {filtered.length === 0 && !isLoading && (
              <div className="text-center py-8 text-gray-500">
                Belum ada entri Buku Kas.
                <div className="text-xs text-gray-400 mt-1 mb-3">
                  Klik "Sinkron Transaksi" untuk menarik otomatis seluruh penjualan lunas &amp; pengeluaran, atau tambah entri manual.
                </div>
                {canSync && (
                  <Button size="sm" variant="outline" onClick={handleSync} disabled={syncMut.isPending} className="gap-1.5">
                    {syncMut.isPending ? <Loader2 className="w-4 h-4 animate-spin" /> : <RefreshCw className="w-4 h-4" />}
                    Sinkron Transaksi Sekarang
                  </Button>
                )}
              </div>
            )}
          </div>
        </CardContent>
      </Card>

        </>
      )}

      {/* Modal */}
      <Dialog
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        title={editing ? "Edit Entri Buku Kas" : "Tambah Entri Buku Kas"}
        footer={
          <>
            <Button variant="outline" onClick={() => setIsModalOpen(false)}>Batal</Button>
            <Button onClick={handleSave}>{editing ? "Simpan Perubahan" : "Simpan"}</Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <label className="text-sm font-medium">Tanggal</label>
              <Input type="date" value={formData.date} onChange={(e) => setFormData({ ...formData, date: e.target.value })} />
            </div>
            <div className="space-y-2">
              <label className="text-sm font-medium">Jumlah</label>
              <Input type="number" value={formData.amount} onChange={(e) => setFormData({ ...formData, amount: parseFloat(e.target.value) || 0 })} />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <label className="text-sm font-medium">Metode Pembayaran</label>
              <select value={formData.method} onChange={(e) => setFormData({ ...formData, method: e.target.value as any })}
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm">
                <option value="Cash">Cash (Tunai)</option>
                <option value="QRIS">QRIS</option>
                <option value="Transfer">Transfer / Bank</option>
                <option value="Lainnya">Lainnya</option>
              </select>
            </div>
            <div className="space-y-2">
              <label className="text-sm font-medium">Arus Kas (Tipe)</label>
              <select 
                value={formData.type} 
                onChange={(e) => {
                  const newType = e.target.value as 'income' | 'expense'
                  setFormData({ 
                    ...formData, 
                    type: newType,
                    sub_type: '', // reset sub_type saat tipe kas berubah
                  })
                }}
                className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm">
                <option value="income">Pemasukan (+)</option>
                <option value="expense">Pengeluaran (-)</option>
              </select>
            </div>
          </div>

          {/* Vetted by AI - Manual Review Required by Senior Engineer/Manager */}
          {/* Sub Tipe Transaksi (Investor vs Operasional) */}
          <div className="space-y-2">
            <label className="text-sm font-medium">Klasifikasi Transaksi</label>
            <select
              value={formData.sub_type}
              onChange={(e) => setFormData({ ...formData, sub_type: e.target.value as any })}
              className="flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 text-sm font-medium"
            >
              {formData.type === 'income' ? (
                <>
                  <option value="">Operasional Kedai (Penjualan / Kas Masuk Rutin)</option>
                  <option value="investor_capital">Setoran Modal Investor (Equity — Tidak masuk Omzet)</option>
                  <option value="investor_loan">Pinjaman Dana Investor (Hutang — Tidak masuk Omzet)</option>
                </>
              ) : (
                <>
                  <option value="">Operasional Kedai (Beban Toko Biasa)</option>
                  <option value="loan_payment">Pembayaran Hutang / Cicilan Pinjaman Investor</option>
                </>
              )}
            </select>
            {formData.sub_type !== '' && (
              <p className="text-[11px] text-amber-700 bg-amber-50 p-2 rounded border border-amber-200">
                ℹ️ Transaksi investor dicatat khusus di Buku Kas &amp; PSAK, dan secara otomatis dikecualikan dari perhitungan Omzet/Laba Rugi operasional barista.
              </p>
            )}
          </div>

          {formData.sub_type !== '' && (
            <div className="space-y-2">
              <label className="text-sm font-medium">Nama Investor / Pihak Terkait</label>
              <Input
                value={formData.investor_name}
                onChange={(e) => setFormData({ ...formData, investor_name: e.target.value })}
                placeholder="cth. Salman, Bpk. Hendra, Investor Utama"
              />
            </div>
          )}

          <div className="space-y-2">
            <label className="text-sm font-medium">Deskripsi</label>
            <Input value={formData.description} onChange={(e) => setFormData({ ...formData, description: e.target.value })} placeholder="cth. Setoran modal outlet, Biaya operasional" />
          </div>
          <div className="space-y-2">
            <label className="text-sm font-medium">Referensi (opsional)</label>
            <Input value={formData.reference} onChange={(e) => setFormData({ ...formData, reference: e.target.value })} placeholder="cth. order_id, exp_123, trx_inv" />
          </div>
          <div className="space-y-2">
            <label className="text-sm font-medium">Bukti (URL, opsional)</label>
            <Input value={formData.proof_url || ''} onChange={(e) => setFormData({ ...formData, proof_url: e.target.value })} placeholder="https://... (opsional)" />
          </div>
        </div>
      </Dialog>

      {/* Vetted by AI - Manual Review Required by Senior Engineer/Manager */}
      {/* Modal Tukar Kas (Cash ↔ QRIS / Bank) */}
      <ExchangeCashModal
        isOpen={isExchangeOpen}
        onClose={() => setIsExchangeOpen(false)}
        onSuccess={() => refetch()}
      />
    </div>
  )
}
