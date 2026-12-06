import { Card, CardContent, CardHeader, CardTitle } from "../ui/card"
import { Loader2, Warehouse, Coffee, Wallet, AlertTriangle } from "lucide-react"
import { formatNumber } from "../../lib/utils"
import { useStockValuation } from "../../hooks/useIngredients"

// Kartu nilai persediaan (BUG-044): stok x harga per satuan terakhir.
// Label eksplisit "harga terakhir" agar tidak disalahartikan sebagai nilai
// akuntansi (saldo 1103 Persediaan dihitung terpisah di modul PSAK).
export function StockValuationCards() {
    const { data, isLoading, isError } = useStockValuation()

    if (isLoading) {
        return (
            <div className="flex items-center gap-2 text-sm text-gray-500">
                <Loader2 className="h-4 w-4 animate-spin" /> Menghitung nilai persediaan...
            </div>
        )
    }

    if (isError || !data) {
        return (
            <div className="text-xs text-rose-600 bg-rose-50 border border-rose-200 rounded-lg px-3 py-2">
                Nilai persediaan tidak dapat dihitung. Coba muat ulang halaman.
            </div>
        )
    }

    const cards = [
        { label: "Nilai di Gudang", value: data.warehouse_value, icon: Warehouse, color: "text-indigo-600" },
        { label: "Nilai di Kedai", value: data.kedai_value, icon: Coffee, color: "text-emerald-600" },
        { label: "Total Nilai Stok", value: data.total_value, icon: Wallet, color: "text-slate-800" },
    ]

    return (
        <div className="space-y-2">
            <div className="grid gap-3 sm:grid-cols-3">
                {cards.map(c => (
                    <Card key={c.label}>
                        <CardHeader className="flex flex-row items-center justify-between pb-1">
                            <CardTitle className="text-xs font-medium text-gray-500">{c.label}</CardTitle>
                            <c.icon className={`h-4 w-4 ${c.color}`} />
                        </CardHeader>
                        <CardContent>
                            <p className={`text-xl font-black ${c.color}`}>Rp {formatNumber(Math.round(c.value))}</p>
                        </CardContent>
                    </Card>
                ))}
            </div>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-gray-500">
                <span>
                    Dihitung dari <strong>stok × harga terakhir input</strong> (bukan nilai akuntansi 1103).
                </span>
                <span>Per {new Date(data.as_of).toLocaleString("id-ID")}</span>
                {data.missing_cost_count > 0 && (
                    <span className="inline-flex items-center gap-1 text-amber-700 font-semibold">
                        <AlertTriangle className="h-3.5 w-3.5" />
                        {data.missing_cost_count} bahan belum punya harga
                    </span>
                )}
                {data.negative_stock_count > 0 && (
                    <span className="text-rose-600 font-semibold">{data.negative_stock_count} bahan stoknya minus</span>
                )}
            </div>
        </div>
    )
}
