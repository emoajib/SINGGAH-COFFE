import { useState } from "react"
import { useSelector } from "react-redux"
import { RootState } from "../../store"
import { Card, CardContent } from "../ui/card"
import { Button } from "../ui/button"
import { Loader2, Scale, CheckCircle2, AlertTriangle, RefreshCw } from "lucide-react"
import { formatNumber } from "../../lib/utils"
import { useValuationReconciliation, useAdjustValuation } from "../../hooks/useIngredients"

// Panel rekonsiliasi 1103 (BUG-045): membandingkan saldo buku besar Persediaan
// dengan nilai fisik. Tombol penyesuaian hanya untuk owner karena mengubah
// buku besar. Alasan wajib diisi agar jejak audit jelas.
export function StockReconciliationPanel() {
    const role = (useSelector((state: RootState) => state.auth.user?.role) || "").toLowerCase()
    // R3: koreksi saldo 1103 sengaja khusus owner (kebijakan akuntansi),
    // bukan pengaturan modul — lihat docs/BUG_REGISTRY.md BUG-045.
    const isOwner = role === "owner" // role-guard: koreksi 1103 hanya owner (kebijakan akuntansi)
    const { data, isLoading, isError, refetch, isFetching } = useValuationReconciliation()
    const adjust = useAdjustValuation()
    const [reason, setReason] = useState("")
    const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null)

    if (isLoading) {
        return (
            <div className="flex items-center gap-2 text-sm text-gray-500">
                <Loader2 className="h-4 w-4 animate-spin" /> Memeriksa saldo 1103 vs nilai fisik...
            </div>
        )
    }

    if (isError || !data) {
        return (
            <div className="text-xs text-rose-600 bg-rose-50 border border-rose-200 rounded-lg px-3 py-2">
                Rekonsiliasi persediaan tidak dapat dimuat. Coba muat ulang halaman.
            </div>
        )
    }

    const submit = async () => {
        setMessage(null)
        try {
            const res = await adjust.mutateAsync(reason)
            setMessage({ text: res.message, ok: res.created })
            setReason("")
            await refetch()
        } catch (err: any) {
            setMessage({ text: err?.response?.data?.error || "Gagal menyesuaikan persediaan", ok: false })
        }
    }

    const balanced = data.status === "balanced"

    return (
        <Card>
            <CardContent className="p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                        <Scale className="h-4 w-4 text-slate-600" />
                        <h4 className="text-sm font-bold text-slate-800">Rekonsiliasi Persediaan (akun {data.account_code})</h4>
                        {balanced ? (
                            <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-emerald-700 bg-emerald-50 border border-emerald-200 rounded px-2 py-0.5">
                                <CheckCircle2 className="h-3 w-3" /> Sesuai
                            </span>
                        ) : (
                            <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-amber-700 bg-amber-50 border border-amber-200 rounded px-2 py-0.5">
                                <AlertTriangle className="h-3 w-3" /> Perlu penyesuaian
                            </span>
                        )}
                    </div>
                    <Button variant="ghost" size="sm" onClick={() => refetch()} disabled={isFetching}>
                        {isFetching ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <RefreshCw className="h-3.5 w-3.5" />}
                        <span className="ml-1 text-xs">Muat ulang</span>
                    </Button>
                </div>

                <div className="grid gap-3 sm:grid-cols-3">
                    <div>
                        <p className="text-[11px] text-gray-500">Saldo buku besar 1103</p>
                        <p className="text-lg font-black text-slate-800">Rp {formatNumber(Math.round(data.book_value))}</p>
                    </div>
                    <div>
                        <p className="text-[11px] text-gray-500">Nilai fisik (stok × harga terakhir)</p>
                        <p className="text-lg font-black text-indigo-700">Rp {formatNumber(Math.round(data.physical_value))}</p>
                    </div>
                    <div>
                        <p className="text-[11px] text-gray-500">Selisih (buku − fisik)</p>
                        <p className={`text-lg font-black ${Math.abs(data.difference) > data.tolerance ? "text-rose-600" : "text-emerald-700"}`}>
                            Rp {formatNumber(Math.round(data.difference))}
                        </p>
                        <p className="text-[10px] text-gray-400">Toleransi Rp {formatNumber(Math.round(data.tolerance))}</p>
                    </div>
                </div>

                <p className="text-[11px] text-gray-500">{data.note}</p>

                {isOwner && data.account_found && !balanced && (
                    <div className="border-t pt-3 space-y-2">
                        <label className="text-[11px] font-semibold text-slate-700">
                            Alasan penyesuaian (wajib, tercatat di audit)
                        </label>
                        <div className="flex flex-col sm:flex-row gap-2">
                            <input
                                value={reason}
                                onChange={(e) => setReason(e.target.value)}
                                placeholder="Contoh: susut opname Desember belum dijurnal"
                                className="flex-1 border rounded-lg px-3 py-2 text-sm"
                            />
                            <Button
                                onClick={submit}
                                disabled={adjust.isPending || reason.trim().length < 5}
                                className="bg-primary hover:bg-primary/90"
                            >
                                {adjust.isPending ? <Loader2 className="h-4 w-4 animate-spin" /> : "Sesuaikan ke Nilai Fisik"}
                            </Button>
                        </div>
                        <p className="text-[10px] text-gray-400">
                            Penyesuaian membuat jurnal posted: DR/CR 1103 Persediaan lawan 5107 Beban Susut Persediaan.
                        </p>
                    </div>
                )}

                {!isOwner && data.needs_adjustment && (
                    <p className="text-[11px] text-amber-700">
                        Penyesuaian hanya dapat dilakukan Pemilik. Laporkan selisih ini ke owner.
                    </p>
                )}

                {message && (
                    <p className={`text-xs font-semibold ${message.ok ? "text-emerald-700" : "text-amber-700"}`}>
                        {message.text}
                    </p>
                )}
            </CardContent>
        </Card>
    )
}
