import api from '../lib/api'
import type { ProfitSharingPeriod, ProfitSharingPreview, ProfitSharingPerson, ShiftConfig } from '../types'

export const ProfitSharingService = {
  getAll: async (): Promise<ProfitSharingPeriod[]> => {
    const response = await api.get<ProfitSharingPeriod[]>('/profit-sharing')
    return response.data
  },

  preview: async (start: string, end: string, ratio: number, basisType: string = 'net', ownerPct: number = 60, people?: ProfitSharingPerson[]): Promise<ProfitSharingPreview> => {
    const params: Record<string, string | number> = { start, end, ratio, basis_type: basisType, owner_pct: ownerPct }
    if (people && people.length > 0) {
      params.people = JSON.stringify(people)
    }
    const response = await api.get<ProfitSharingPreview>('/profit-sharing/preview', { params })
    return response.data
  },

  // Pratinjau read-only untuk manajer: tidak membuat/menimpa draft.
  previewReadOnly: async (start: string, end: string, ratio: number, basisType: string = 'net', ownerPct: number = 60, people?: ProfitSharingPerson[]): Promise<ProfitSharingPreview> => {
    const params: Record<string, string | number> = { start, end, ratio, basis_type: basisType, owner_pct: ownerPct }
    if (people && people.length > 0) {
      params.people = JSON.stringify(people)
    }
    const response = await api.get<ProfitSharingPreview>('/profit-sharing/preview-readonly', { params })
    return response.data
  },

  saveDraft: async (start: string, end: string, ratio: number, basisType: string = 'net', ownerPct: number = 60, people?: ProfitSharingPerson[]): Promise<ProfitSharingPeriod> => {
    const response = await api.post<ProfitSharingPeriod>('/profit-sharing/draft', {
      start,
      end,
      ratio,
      basis_type: basisType,
      owner_pct: ownerPct,
      people,
    })
    return response.data
  },

  finalize: async (id: number, ratio: number): Promise<{ message: string }> => {
    const response = await api.post(`/profit-sharing/${id}/finalize`, null, {
      params: { ratio },
    })
    return response.data
  },

  markAsPaid: async (id: number): Promise<{ message: string }> => {
    const response = await api.post(`/profit-sharing/${id}/mark-paid`)
    return response.data
  },

  recalculate: async (id: number, ratio: number): Promise<{ message: string }> => {
    const response = await api.post(`/profit-sharing/${id}/recalculate`, null, {
      params: { ratio },
    })
    return response.data
  },

  delete: async (id: number): Promise<{ message: string }> => {
    const response = await api.delete(`/profit-sharing/${id}`)
    return response.data
  },

  getPeople: async (periodId: number): Promise<ProfitSharingPerson[]> => {
    const response = await api.get<ProfitSharingPerson[]>(`/profit-sharing/${periodId}/people`)
    return response.data
  },

  addPerson: async (periodId: number, person: { name: string; role: string; share_pct: number }): Promise<{ message: string }> => {
    const response = await api.post(`/profit-sharing/${periodId}/people`, person)
    return response.data
  },

  removePerson: async (periodId: number, personId: number): Promise<{ message: string }> => {
    const response = await api.delete(`/profit-sharing/${periodId}/people/${personId}`)
    return response.data
  },

  setLeave: async (
    periodId: number,
    personId: number,
    isOnLeave: boolean,
    reduction: number,
    leaveDays?: number,
    leaveDates?: string
  ): Promise<{ message: string }> => {
    const response = await api.put(`/profit-sharing/${periodId}/leave`, {
      person_id: personId,
      is_on_leave: isOnLeave,
      leave_days: leaveDays || 0,
      leave_dates: leaveDates || '',
      reduction,
    })
    return response.data
  },

  updateLeave: async (
    periodId: number,
    personId: number,
    isOnLeave: boolean,
    reduction: number,
    leaveDays?: number,
    leaveDates?: string
  ): Promise<{ message: string }> => {
    return ProfitSharingService.setLeave(periodId, personId, isOnLeave, reduction, leaveDays, leaveDates)
  },

  setAttendance: async (
    periodId: number,
    personId: number,
    attendance: Record<string, number[]>
  ): Promise<{ message: string }> => {
    const response = await api.put(`/profit-sharing/${periodId}/attendance`, {
      person_id: personId,
      attendance: JSON.stringify(attendance),
    })
    return response.data
  },

  syncAttendance: async (periodId: number): Promise<{ updated: number; skipped: number; people: string[]; message: string }> => {
    const response = await api.post(`/profit-sharing/${periodId}/sync-attendance`)
    return response.data
  },

  getShiftConfigs: async (): Promise<ShiftConfig[]> => {
    const response = await api.get<ShiftConfig[]>('/profit-sharing/shift-configs')
    return response.data
  },

  createShiftConfig: async (shift: Omit<ShiftConfig, 'id' | 'created_at' | 'updated_at'>): Promise<ShiftConfig> => {
    const response = await api.post<ShiftConfig>('/profit-sharing/shift-configs', shift)
    return response.data
  },

  updateShiftConfig: async (id: number, shift: Partial<ShiftConfig>): Promise<ShiftConfig> => {
    const response = await api.put<ShiftConfig>(`/profit-sharing/shift-configs/${id}`, shift)
    return response.data
  },

  deleteShiftConfig: async (id: number): Promise<{ message: string }> => {
    const response = await api.delete(`/profit-sharing/shift-configs/${id}`)
    return response.data
  },
}
