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
