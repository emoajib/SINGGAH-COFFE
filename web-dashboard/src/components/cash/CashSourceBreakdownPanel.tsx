import { useEffect, useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import * as XLSX from "xlsx"
import {
    Banknote,
    CreditCard,
    Wallet,
    Loader2,
    FileSpreadsheet,
    FileText,
    Package,
    TrendingUp,
    ArrowDownRight,
    ArrowUpRight,
    CalendarRange,
} from "lucide-react"
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "../ui/card"
import { Button } from "../ui/button"
import { Input } from "../ui/input"
import { formatNumber } from "../../lib/utils"
import { CashBookService } from "../../services/cashBookService"
import { useCan } from "../../hooks/usePermissions"
import type { CashSourceCategory } from "../../types"

interface Props {
    /** Tanggal mulai (YYYY-MM-DD). Bila diisi, filter internal disembunyikan. */
    startDate?: string
    endDate?: string
    /** Sembunyikan kontrol periode (dipakai di halaman Laporan yang punya filter sendiri). */
    hidePeriodControls?: boolean
}

const rp = (v: number) => `Rp ${formatNumber(Math.round(v || 0))}`

/** Awal & akhir bulan dari nilai <input type="month"> (YYYY-MM). */
function monthRange(month: string): { start: string; end: string } {
    const [y, m] = month.split("-").map(Number)
    if (!y || !m) {
        const now = new Date()
        return monthRange(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`)
    }
    const start = `${month}-01`
    const lastDay = new Date(y, m, 0).getDate()
    return { start, end: `${month}-${String(lastDay).padStart(2, "0")}` }
}

function currentMonth(): string {
    const now = new Date()
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`
}

export default function CashSourceBreakdownPanel({ startDate, endDate, hidePeriodControls }: Props) {
    const initial = useMemo(() => {
        if (startDate && endDate) return { start: startDate, end: endDate }
        return monthRange(currentMonth())
    }, [startDate, endDate])

    const [month, setMonth] = useState(currentMonth())
    const [range, setRange] = useState(initial)

    // Sinkron bila halaman induk mengubah periode (halaman Laporan).
    useEffect(() => {
        if (startDate && endDate) setRange({ start: startDate, end: endDate })
    }, [startDate, endDate])

    const { data, isLoading, isError, error, refetch, isFetching } = useQuery({
        queryKey: ["cash-source-breakdown", range.start, range.end],
        queryFn: () => CashBookService.getSourceBreakdown({ start: range.start, end: range.end }),
        enabled: Boolean(range.start && range.end),
        staleTime: 30_000,
    })

    // Ekspor PDF berisi margin & aset → ikut modul "reports" (API juga begitu).
    const canExportPdf = useCan("reports", 1)

    const handleMonth = (value: string) => {
        setMonth(value)
        const r = monthRange(value)
        setRange(r)
    }

    const handleDownloadExcel = () => {
        if (!data) return
        const wb = XLSX.utils.book_new()

        const rows: (string | number)[][] = [
            ["SINGGAH COFFEE — SUMBER DANA CASH & QRIS"],
            [`Periode: ${data.start_date} s/d ${data.end_date}`],
            [],
            ["Keterangan", "Cash", "QRIS", "Lainnya", "Total"],
            ["SALDO AWAL", data.opening_cash, data.opening_qris, data.opening_other,
                data.opening_total ?? data.opening_cash + data.opening_qris + data.opening_other],
            [],
            ["PEMASUKAN", "", "", "", ""],
            ["Penjualan", data.sales_cash, data.sales_qris, data.sales_other,
                data.sales_total ?? data.sales_cash + data.sales_qris + data.sales_other],
            ["Pemasukan lain", data.other_income_cash, data.other_income_qris, data.other_income_other,
                data.other_income_total ?? data.other_income_cash + data.other_income_qris + data.other_income_other],
            ["Total pemasukan", data.income_cash, data.income_qris, data.income_other,
                data.income_total ?? data.income_cash + data.income_qris + data.income_other],
            [],
            ["PENGELUARAN PER KATEGORI", "", "", "", ""],
            ...data.expense_categories.map((c) => [c.category, c.cash, c.qris, c.other, c.total]),
            ["Total pengeluaran", data.expense_cash, data.expense_qris, data.expense_other,
                data.expense_total ?? data.expense_cash + data.expense_qris + data.expense_other],
            [],
            ["SALDO AKHIR", data.closing_cash, data.closing_qris, data.closing_other,
                data.closing_total ?? data.closing_cash + data.closing_qris + data.closing_other],
            [],
            ["RINGKASAN MARGIN (LAPORAN LABA RUGI)", "Jumlah (IDR)"],
            ["Penjualan (omzet)", data.revenue],
            ["HPP (COGS)", data.cogs],
            ["Laba Kotor", data.gross_profit],
            ["Total Beban Operasional", data.total_expenses],
            ["Laba Bersih", data.net_profit],
            [],
            ["REFERENSI ASET (BUKAN KAS)", "Nilai (IDR)"],
            ["Nilai persediaan gudang", data.inventory_warehouse],
            ["Nilai persediaan kedai", data.inventory_kedai],
            ["Total nilai persediaan", data.inventory_total],
            ["Catatan", "Persediaan adalah aset (uang tertanam di bahan), bukan saldo kas."],
        ]

        const ws = XLSX.utils.aoa_to_sheet(rows)
        ws["!cols"] = [{ wch: 34 }, { wch: 16 }, { wch: 16 }, { wch: 16 }, { wch: 16 }]
        XLSX.utils.book_append_sheet(wb, ws, "Sumber_Dana")

        if (data.expense_categories.length > 0) {
            const wsCat = XLSX.utils.aoa_to_sheet([
                ["Kategori Pengeluaran", "Cash", "QRIS", "Lainnya", "Total"],
                ...data.expense_categories.map((c) => [c.category, c.cash, c.qris, c.other, c.total]),
            ])
            wsCat["!cols"] = [{ wch: 28 }, { wch: 16 }, { wch: 16 }, { wch: 16 }, { wch: 16 }]
            XLSX.utils.book_append_sheet(wb, wsCat, "Pengeluaran")
        }

        XLSX.writeFile(wb, `Sumber_Dana_Cash_QRIS_${data.start_date}_sd_${data.end_date}.xlsx`)
    }

    const handleDownloadPdf = async () => {
        const token = localStorage.getItem("token")
        const baseURL = import.meta.env.VITE_API_BASE_URL || "/api"
        const params = new URLSearchParams({ start: range.start, end: range.end })
        const res = await fetch(`${baseURL}/reports/cash-source/export/pdf?${params.toString()}`, {
            headers: token ? { Authorization: `Bearer ${token}` } : {},
        })
        if (res.status === 401) {
            localStorage.removeItem("token")
            window.location.href = "/login"
            return
        }
        if (!res.ok) {
            alert("Gagal mengunduh PDF: HTTP " + res.status)
            return
        }
        const blob = await res.blob()
        const url = URL.createObjectURL(blob)
        const link = document.createElement("a")
        link.href = url
        link.download = `Sumber_Dana_Cash_QRIS_${range.start}_sd_${range.end}.pdf`
        link.click()
        URL.revokeObjectURL(url)
    }

    const renderCategoryRows = (rows: CashSourceCategory[]) =>
        rows.map((c) => (
            <tr key={c.category} className="border-b last:border-0 hover:bg-amber-50/40">
                <td className="py-2 pr-3 text-slate-700">{c.category}</td>
                <td className="py-2 px-2 text-right tabular-nums">{rp(c.cash)}</td>
                <td className="py-2 px-2 text-right tabular-nums">{rp(c.qris)}</td>
                <td className="py-2 px-2 text-right tabular-nums text-slate-500">{rp(c.other)}</td>
                <td className="py-2 pl-2 text-right font-semibold tabular-nums">{rp(c.total)}</td>
            </tr>
        ))

    const tableHead = (
        <thead>
            <tr className="text-[11px] uppercase tracking-wide text-slate-500 border-b bg-slate-50/80">
                <th className="py-2 pr-3 text-left font-semibold">Keterangan</th>
                <th className="py-2 px-2 text-right font-semibold">Cash</th>
                <th className="py-2 px-2 text-right font-semibold">QRIS</th>
                <th className="py-2 px-2 text-right font-semibold">Lainnya</th>
                <th className="py-2 pl-2 text-right font-semibold">Total</th>
            </tr>
        </thead>
    )

    return (
        <div className="space-y-4">
            {/* Kontrol periode + ekspor */}
            <div className="flex flex-col lg:flex-row lg:items-end justify-between gap-3">
                {!hidePeriodControls ? (
                    <div className="flex flex-wrap items-end gap-3">
                        <div className="space-y-1">
                            <label className="text-xs font-medium text-slate-500 flex items-center gap-1">
                                <CalendarRange className="w-3.5 h-3.5" /> Bulan
                            </label>
                            <Input
                                type="month"
                                value={month}
                                onChange={(e) => handleMonth(e.target.value)}
                                className="w-44"
                                aria-label="Pilih bulan laporan"
                            />
                        </div>
                        <div className="space-y-1">
                            <label className="text-xs font-medium text-slate-500">Dari</label>
                            <Input
                                type="date"
                                value={range.start}
                                onChange={(e) => setRange((r) => ({ ...r, start: e.target.value }))}
                                className="w-44"
                                aria-label="Tanggal mulai"
                            />
                        </div>
                        <div className="space-y-1">
                            <label className="text-xs font-medium text-slate-500">Sampai</label>
                            <Input
                                type="date"
                                value={range.end}
                                onChange={(e) => setRange((r) => ({ ...r, end: e.target.value }))}
                                className="w-44"
                                aria-label="Tanggal selesai"
                            />
                        </div>
                    </div>
                ) : (
                    <div className="text-sm text-slate-500">
                        Periode: <span className="font-semibold text-slate-700">{range.start}</span> s/d{" "}
                        <span className="font-semibold text-slate-700">{range.end}</span>
                    </div>
                )}

                <div className="flex flex-wrap gap-2">
                    <Button variant="outline" size="sm" onClick={() => refetch()} disabled={isFetching} className="gap-1.5">
                        {isFetching ? <Loader2 className="w-4 h-4 animate-spin" /> : <TrendingUp className="w-4 h-4" />}
                        Muat Ulang
                    </Button>
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={handleDownloadExcel}
                        disabled={!data || isLoading}
                        className="gap-1.5"
                    >
                        <FileSpreadsheet className="w-4 h-4" /> Export XLSX
                    </Button>
                    {canExportPdf && (
                        <Button size="sm" onClick={handleDownloadPdf} disabled={!data || isLoading} className="gap-1.5">
                            <FileText className="w-4 h-4" /> Export PDF
                        </Button>
                    )}
                </div>
            </div>

            {isLoading && (
                <div className="flex items-center justify-center py-12 text-slate-500 gap-2">
                    <Loader2 className="w-5 h-5 animate-spin" /> Menyusun laporan sumber dana…
                </div>
            )}

            {isError && (
                <Card className="border-red-200 bg-red-50">
                    <CardContent className="py-4 text-sm text-red-700">
                        Gagal memuat laporan: {(error as any)?.response?.data?.error || (error as Error)?.message || "kesalahan jaringan"}
                    </CardContent>
                </Card>
            )}

            {data && !isLoading && (
                <>
                    {/* Ringkasan saldo per metode */}
                    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
                        <Card className="border-none shadow-sm bg-gradient-to-br from-slate-50 to-gray-100 border-l-4 border-slate-400">
                            <CardHeader className="flex flex-row items-center justify-between pb-1">
                                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-slate-700">Saldo Awal</CardTitle>
                                <Wallet className="w-4 h-4 text-slate-600" />
                            </CardHeader>
                            <CardContent>
                                <div className="text-lg font-bold text-slate-900 tabular-nums">
                                    {rp(data.opening_total ?? data.opening_cash + data.opening_qris + data.opening_other)}
                                </div>
                                <div className="text-[11px] text-slate-600 mt-1">Cash {rp(data.opening_cash)} · QRIS {rp(data.opening_qris)}</div>
                            </CardContent>
                        </Card>

                        <Card className="border-none shadow-sm bg-gradient-to-br from-emerald-50 to-teal-50 border-l-4 border-emerald-500">
                            <CardHeader className="flex flex-row items-center justify-between pb-1">
                                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-emerald-800">Pemasukan</CardTitle>
                                <ArrowUpRight className="w-4 h-4 text-emerald-600" />
                            </CardHeader>
                            <CardContent>
                                <div className="text-lg font-bold text-emerald-900 tabular-nums">
                                    {rp(data.income_total ?? data.income_cash + data.income_qris + data.income_other)}
                                </div>
                                <div className="text-[11px] text-emerald-700 mt-1">Cash {rp(data.income_cash)} · QRIS {rp(data.income_qris)}</div>
                            </CardContent>
                        </Card>

                        <Card className="border-none shadow-sm bg-gradient-to-br from-rose-50 to-pink-50 border-l-4 border-rose-500">
                            <CardHeader className="flex flex-row items-center justify-between pb-1">
                                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-rose-800">Pengeluaran</CardTitle>
                                <ArrowDownRight className="w-4 h-4 text-rose-600" />
                            </CardHeader>
                            <CardContent>
                                <div className="text-lg font-bold text-rose-900 tabular-nums">
                                    {rp(data.expense_total ?? data.expense_cash + data.expense_qris + data.expense_other)}
                                </div>
                                <div className="text-[11px] text-rose-700 mt-1">Cash {rp(data.expense_cash)} · QRIS {rp(data.expense_qris)}</div>
                            </CardContent>
                        </Card>

                        <Card className="border-none shadow-sm bg-gradient-to-br from-blue-50 to-sky-50 border-l-4 border-blue-500">
                            <CardHeader className="flex flex-row items-center justify-between pb-1">
                                <CardTitle className="text-xs font-semibold uppercase tracking-wider text-blue-800">Saldo Akhir</CardTitle>
                                <Banknote className="w-4 h-4 text-blue-600" />
                            </CardHeader>
                            <CardContent>
                                <div className={`text-lg font-bold tabular-nums ${data.closing_cash + data.closing_qris >= 0 ? "text-blue-900" : "text-red-700"}`}>
                                    {rp(data.closing_total ?? data.closing_cash + data.closing_qris + data.closing_other)}
                                </div>
                                <div className="text-[11px] text-blue-700 mt-1 flex flex-col gap-0.5">
                                    <span className="flex items-center gap-1"><Banknote className="w-3 h-3" /> Cash {rp(data.closing_cash)}</span>
                                    <span className="flex items-center gap-1"><CreditCard className="w-3 h-3" /> QRIS {rp(data.closing_qris)}</span>
                                </div>
                            </CardContent>
                        </Card>
                    </div>

                    {/* Tabel sumber dana */}
                    <Card className="border-none shadow-sm">
                        <CardHeader className="pb-2">
                            <CardTitle className="text-sm font-bold text-slate-800">Dari Mana Uang Cash & QRIS Berasal</CardTitle>
                            <CardDescription className="text-xs">
                                Saldo akhir = saldo awal + pemasukan − pengeluaran, dihitung terpisah per metode.
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="overflow-x-auto">
                                <table className="w-full text-sm">
                                    {tableHead}
                                    <tbody>
                                        <tr className="border-b bg-slate-50/60">
                                            <td className="py-2 pr-3 font-semibold text-slate-700" colSpan={5}>Saldo Awal</td>
                                        </tr>
                                        <tr className="border-b hover:bg-amber-50/40">
                                            <td className="py-2 pr-3 text-slate-700">Saldo sebelum periode</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.opening_cash)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.opening_qris)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums text-slate-500">{rp(data.opening_other)}</td>
                                            <td className="py-2 pl-2 text-right font-semibold tabular-nums">
                                                {rp(data.opening_total ?? data.opening_cash + data.opening_qris + data.opening_other)}
                                            </td>
                                        </tr>

                                        <tr className="border-b bg-slate-50/60">
                                            <td className="py-2 pr-3 font-semibold text-slate-700" colSpan={5}>Pemasukan</td>
                                        </tr>
                                        <tr className="border-b hover:bg-amber-50/40">
                                            <td className="py-2 pr-3 text-slate-700">Penjualan (order tersinkron)</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.sales_cash)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.sales_qris)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums text-slate-500">{rp(data.sales_other)}</td>
                                            <td className="py-2 pl-2 text-right font-semibold tabular-nums">
                                                {rp(data.sales_total ?? data.sales_cash + data.sales_qris + data.sales_other)}
                                            </td>
                                        </tr>
                                        <tr className="border-b hover:bg-amber-50/40">
                                            <td className="py-2 pr-3 text-slate-700">Pemasukan lain (modal, dll.)</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.other_income_cash)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums">{rp(data.other_income_qris)}</td>
                                            <td className="py-2 px-2 text-right tabular-nums text-slate-500">{rp(data.other_income_other)}</td>
                                            <td className="py-2 pl-2 text-right font-semibold tabular-nums">
                                                {rp(data.other_income_total ?? data.other_income_cash + data.other_income_qris + data.other_income_other)}
                                            </td>
                                        </tr>
                                        <tr className="border-b bg-emerald-50/50">
                                            <td className="py-2 pr-3 font-semibold text-emerald-800">Total Pemasukan</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-emerald-800">{rp(data.income_cash)}</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-emerald-800">{rp(data.income_qris)}</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-emerald-700">{rp(data.income_other)}</td>
                                            <td className="py-2 pl-2 text-right font-bold tabular-nums text-emerald-900">
                                                {rp(data.income_total ?? data.income_cash + data.income_qris + data.income_other)}
                                            </td>
                                        </tr>

                                        <tr className="border-b bg-slate-50/60">
                                            <td className="py-2 pr-3 font-semibold text-slate-700" colSpan={5}>Pengeluaran per Kategori</td>
                                        </tr>
                                        {data.expense_categories.length === 0 ? (
                                            <tr>
                                                <td className="py-3 pr-3 text-slate-400 italic" colSpan={5}>Belum ada pengeluaran pada periode ini.</td>
                                            </tr>
                                        ) : (
                                            renderCategoryRows(data.expense_categories)
                                        )}
                                        <tr className="border-b bg-rose-50/50">
                                            <td className="py-2 pr-3 font-semibold text-rose-800">Total Pengeluaran</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-rose-800">{rp(data.expense_cash)}</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-rose-800">{rp(data.expense_qris)}</td>
                                            <td className="py-2 px-2 text-right font-semibold tabular-nums text-rose-700">{rp(data.expense_other)}</td>
                                            <td className="py-2 pl-2 text-right font-bold tabular-nums text-rose-900">
                                                {rp(data.expense_total ?? data.expense_cash + data.expense_qris + data.expense_other)}
                                            </td>
                                        </tr>

                                        <tr className="bg-blue-50/60">
                                            <td className="py-3 pr-3 font-bold text-blue-900">Saldo Akhir</td>
                                            <td className="py-3 px-2 text-right font-bold tabular-nums text-blue-900">{rp(data.closing_cash)}</td>
                                            <td className="py-3 px-2 text-right font-bold tabular-nums text-blue-900">{rp(data.closing_qris)}</td>
                                            <td className="py-3 px-2 text-right font-bold tabular-nums text-blue-800">{rp(data.closing_other)}</td>
                                            <td className="py-3 pl-2 text-right font-bold tabular-nums text-blue-950">
                                                {rp(data.closing_total ?? data.closing_cash + data.closing_qris + data.closing_other)}
                                            </td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                        </CardContent>
                    </Card>

                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
                        {/* Margin */}
                        <Card className="border-none shadow-sm">
                            <CardHeader className="pb-2">
                                <CardTitle className="text-sm font-bold text-slate-800">Margin Keuntungan</CardTitle>
                                <CardDescription className="text-xs">Sumber: Laporan Laba Rugi periode yang sama.</CardDescription>
                            </CardHeader>
                            <CardContent>
                                {data.financials_hidden ? (
                                    <p className="text-sm text-slate-500">
                                        Data margin tidak ditampilkan untuk peran Anda. Hubungi Pemilik bila membutuhkan.
                                    </p>
                                ) : (
                                    <dl className="divide-y text-sm">
                                        <div className="flex justify-between py-2">
                                            <dt className="text-slate-600">Penjualan (omzet)</dt>
                                            <dd className="font-semibold tabular-nums">{rp(data.revenue)}</dd>
                                        </div>
                                        <div className="flex justify-between py-2">
                                            <dt className="text-slate-600">HPP (COGS)</dt>
                                            <dd className="font-semibold tabular-nums text-rose-700">− {rp(data.cogs)}</dd>
                                        </div>
                                        <div className="flex justify-between py-2 bg-emerald-50/50">
                                            <dt className="font-semibold text-emerald-800">Laba Kotor</dt>
                                            <dd className="font-bold tabular-nums text-emerald-900">{rp(data.gross_profit)}</dd>
                                        </div>
                                        <div className="flex justify-between py-2">
                                            <dt className="text-slate-600">Total beban operasional</dt>
                                            <dd className="font-semibold tabular-nums text-rose-700">− {rp(data.total_expenses)}</dd>
                                        </div>
                                        <div className="flex justify-between py-2 bg-blue-50/50">
                                            <dt className="font-semibold text-blue-800">Laba Bersih</dt>
                                            <dd className="font-bold tabular-nums text-blue-900">{rp(data.net_profit)}</dd>
                                        </div>
                                    </dl>
                                )}
                            </CardContent>
                        </Card>

                        {/* Aset persediaan (referensi) */}
                        <Card className="border-none shadow-sm bg-gradient-to-br from-amber-50 to-orange-50">
                            <CardHeader className="pb-2">
                                <CardTitle className="text-sm font-bold text-amber-900 flex items-center gap-2">
                                    <Package className="w-4 h-4" /> Aset Bahan Baku (Referensi)
                                </CardTitle>
                                <CardDescription className="text-xs text-amber-800">
                                    Uang yang tertanam di bahan baku — <strong>bukan</strong> saldo kas.
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                <div className="text-2xl font-bold text-amber-900 tabular-nums">{rp(data.inventory_total)}</div>
                                <div className="text-xs text-amber-800 mt-1 flex flex-col gap-0.5">
                                    <span>Gudang: {rp(data.inventory_warehouse)}</span>
                                    <span>Kedai: {rp(data.inventory_kedai)}</span>
                                    <span className="text-[11px] text-amber-700">Dasar harga: {data.price_basis === "last_input_cost" ? "harga terakhir input" : data.price_basis}</span>
                                </div>
                                <p className="text-[11px] text-amber-700 mt-2">
                                    Nilai ini tidak dijumlahkan ke saldo kas. Bahan menjadi beban (HPP) saat terjual, bukan saat dibeli.
                                </p>
                            </CardContent>
                        </Card>
                    </div>
                </>
            )}
        </div>
    )
}
