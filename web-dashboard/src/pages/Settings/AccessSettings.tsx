import { useState, useEffect } from 'react'
import { Card, CardContent, CardHeader, CardTitle } from '../../components/ui/card'
import { Button } from '../../components/ui/button'
import { Loader2, Lock } from 'lucide-react'
import { usePermissionMatrix, useSavePermissions } from '../../hooks/usePermissions'
import { PermissionModule } from '../../services/permissionService'
import { useToast } from '../../hooks/use-toast'

const LEVELS = [
  { value: 0, label: 'Tidak' },
  { value: 1, label: 'Lihat' },
  { value: 2, label: 'Kelola' },
]

export default function AccessSettings() {
  const { data: modules, isLoading } = usePermissionMatrix()
  const save = useSavePermissions()
  const { toast } = useToast()
  const [draft, setDraft] = useState<Record<string, Record<string, number>>>({})
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    if (!modules) return
    const d: Record<string, Record<string, number>> = {}
    for (const m of modules) {
      d[m.key] = { ...m.effective }
    }
    setDraft(d)
    setDirty(false)
  }, [modules])

  const setLevel = (key: string, role: string, level: number) => {
    setDraft(prev => ({ ...prev, [key]: { ...prev[key], [role]: level } }))
    setDirty(true)
  }

  // BUG-042: tampilkan modul yang level-nya sudah menyimpang dari default,
  // supaya owner tahu mana yang override dan bisa mengembalikannya.
  const isOverridden = (m: PermissionModule) =>
    ['manager', 'cashier'].some(role => (m.effective[role] ?? 0) !== (m.defaults[role] ?? 0))

  const resetToDefault = (m: PermissionModule) => {
    setDraft(prev => ({
      ...prev,
      [m.key]: {
        ...prev[m.key],
        manager: m.defaults['manager'] ?? 0,
        cashier: m.defaults['cashier'] ?? 0,
      },
    }))
    setDirty(true)
  }

  const handleSave = async () => {
    if (!modules) return
    const changes: { role: string; module: string; level: number }[] = []
    for (const m of modules) {
      if (m.locked) continue
      for (const role of ['manager', 'cashier']) {
        const newLvl = draft[m.key]?.[role] ?? m.effective[role] ?? 0
        const oldLvl = m.effective[role] ?? 0
        if (newLvl !== oldLvl) {
          changes.push({ role, module: m.key, level: newLvl })
        }
      }
    }
    if (changes.length === 0) {
      toast({ title: 'Tidak ada perubahan', variant: 'default' as any })
      return
    }
    try {
      await save.mutateAsync(changes)
      toast({ title: 'Berhasil', description: 'Hak akses diperbarui', variant: 'success' as any })
      setDirty(false)
    } catch (e: any) {
      toast({ title: 'Gagal', description: e?.response?.data?.error || 'Gagal menyimpan', variant: 'error' as any })
    }
  }

  if (isLoading) return <div className="py-10 text-center text-gray-500"><Loader2 className="inline h-5 w-5 animate-spin" /> Memuat...</div>

  const groups = [...new Set((modules || []).map((m: PermissionModule) => m.group))]

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Hak Akses per Modul</CardTitle>
        <p className="text-xs text-gray-500 mt-1">Atur modul mana yang bisa dilihat/dikelola oleh Manajer dan Kasir. Pemilik selalu penuh. Modul 🔒 terkunci.</p>
        <p className="text-xs text-amber-700 mt-1">PSAK: "Kelola" untuk Manajer juga tunduk pada kill switch <strong>Akses Akuntansi Manajer</strong> di tab Staff. Bagi hasil: "Proses Bagi Hasil" mengatur hak Finalize/Mark as Paid.</p>
      </CardHeader>
      <CardContent>
        {groups.map(g => (
          <div key={g} className="mb-6">
            <h3 className="text-sm font-bold text-slate-700 mb-2">{g}</h3>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b text-xs uppercase text-gray-500">
                    <th className="py-2 text-left">Modul</th>
                    <th className="py-2 text-center">Manajer</th>
                    <th className="py-2 text-center">Kasir</th>
                  </tr>
                </thead>
                <tbody>
                  {(modules || []).filter((m: PermissionModule) => m.group === g).map((m: PermissionModule) => (
                    <tr key={m.key} className="border-b border-slate-100">
                      <td className="py-2 font-medium text-slate-800">
                        {m.label} {m.locked && <Lock className="inline h-3.5 w-3.5 text-gray-400 ml-1" />}
                        {!m.locked && isOverridden(m) && (
                          <button
                            type="button"
                            onClick={() => resetToDefault(m)}
                            className="ml-2 text-[10px] font-bold uppercase tracking-wide text-amber-700 bg-amber-50 border border-amber-300 rounded px-1.5 py-0.5 hover:bg-amber-100"
                            title="Kembalikan modul ini ke pengaturan default"
                          >
                            diubah ↺
                          </button>
                        )}
                      </td>
                      {['manager', 'cashier'].map(role => (
                        <td key={role} className="py-2 text-center">
                          {m.locked ? (
                            <span className="text-xs text-gray-400">—</span>
                          ) : (
                            <select
                              className="border rounded px-2 py-1 text-xs"
                              value={draft[m.key]?.[role] ?? m.effective[role] ?? 0}
                              onChange={e => setLevel(m.key, role, Number(e.target.value))}
                            >
                              {LEVELS.map(l => <option key={l.value} value={l.value}>{l.label}</option>)}
                            </select>
                          )}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ))}
        <div className="flex justify-end">
          <Button onClick={handleSave} disabled={!dirty || save.isPending}>
            {save.isPending ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : null}
            Simpan Hak Akses
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}
