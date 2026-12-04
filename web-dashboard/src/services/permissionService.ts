import api from '../lib/api'

export interface PermissionMeResponse {
  role: string
  modules: Record<string, number>
}

export interface PermissionModule {
  key: string
  label: string
  group: string
  locked: boolean
  defaults: Record<string, number>
  effective: Record<string, number>
}

export const PermissionService = {
  getMine: async (): Promise<PermissionMeResponse> => {
    const r = await api.get<PermissionMeResponse>('/permissions/me')
    return r.data
  },
  getMatrix: async (): Promise<PermissionModule[]> => {
    const r = await api.get<{ modules: PermissionModule[] }>('/permissions')
    return r.data.modules ?? []
  },
  save: async (changes: { role: string; module: string; level: number }[]) => {
    await api.put('/permissions', { changes })
  },
}
