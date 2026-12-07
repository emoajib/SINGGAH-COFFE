import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { PermissionService } from '../services/permissionService'

export function usePermissions() {
  return useQuery({
    queryKey: ['permissions', 'me'],
    queryFn: () => PermissionService.getMine(),
    staleTime: 60 * 1000,
  })
}

export function usePermissionMatrix() {
  return useQuery({
    queryKey: ['permissions', 'matrix'],
    queryFn: () => PermissionService.getMatrix(),
    staleTime: 30 * 1000,
  })
}

export function useSavePermissions() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (changes: { role: string; module: string; level: number }[]) =>
      PermissionService.save(changes),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['permissions'] })
    },
  })
}

/**
 * Level RBAC efektif untuk satu modul (0=none, 1=view, 2=manage).
 * Sumber tunggal hak akses UI — jangan membandingkan `user.role` langsung
 * untuk gating fitur (lihat scripts/check-rbac-hardcode.sh).
 */
export function useModuleLevel(module: string): number {
  const { data } = usePermissions()
  return data?.modules?.[module] ?? 0
}

/** true bila pengguna punya minimal `minLevel` pada modul. */
export function useCan(module: string, minLevel = 1): boolean {
  return useModuleLevel(module) >= minLevel
}
