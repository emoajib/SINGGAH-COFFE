import api from '../lib/api'
import type { CashBook, CashBookRequest } from '../types'

export const CashBookService = {
  getCashBooks: async (params?: {
    start?: string
    end?: string
    method?: string
    type?: string
    category?: string
  }): Promise<CashBook[]> => {
    const response = await api.get<CashBook[]>('/cash-book', { params })
    return response.data
  },

  getCashBook: async (id: number): Promise<CashBook> => {
    const response = await api.get<CashBook>(`/cash-book/${id}`)
    return response.data
  },

  createCashBook: async (req: CashBookRequest): Promise<CashBook> => {
    const response = await api.post<CashBook>('/cash-book', req)
    return response.data
  },

  updateCashBook: async (id: number, req: CashBookRequest): Promise<CashBook> => {
    const response = await api.put<CashBook>(`/cash-book/${id}`, req)
    return response.data
  },

  deleteCashBook: async (id: number): Promise<void> => {
    await api.delete(`/cash-book/${id}`)
  },

  syncFromTransactions: async (): Promise<{ message: string; result: { orders_synced: number; expenses_synced: number; registers_synced: number } }> => {
    const response = await api.post('/cash-book/sync')
    return response.data
  },

  // Vetted by AI - Manual Review Required by Senior Engineer/Manager
  exchangeCash: async (req: ExchangeCashRequest): Promise<ExchangeCashResult> => {
    const response = await api.post<ExchangeCashResult>('/cash-book/exchange', req)
    return response.data
  },
}

// Vetted by AI - Manual Review Required by Senior Engineer/Manager
export interface ExchangeCashRequest {
  from_method: string
  to_method: string
  amount: number
  date?: string
  description?: string
}

export interface ExchangeCashResult {
  debit_entry: CashBook
  credit_entry: CashBook
  message: string
}
