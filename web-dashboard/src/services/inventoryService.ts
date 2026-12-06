import api from '../lib/api';
import type { Ingredient, LowStockAlert, CreateIngredientRequest, CreateStockMutationRequest, StockMutation } from '../types';

export type { Ingredient };
export type MutationType = 'IN' | 'OUT' | 'ADJ_ADD' | 'ADJ_SUB' | 'TRANSFER';

// Nilai persediaan: stok x harga per satuan terakhir yang diinput.
export interface StockValuationItem {
    ingredient_id: number;
    name: string;
    unit: string;
    warehouse_stock: number;
    kedai_stock: number;
    cost_per_unit: number;
    cost_updated_at: string | null;
    warehouse_value: number;
    kedai_value: number;
    total_value: number;
    missing_cost: boolean;
    negative_stock: boolean;
}

export interface StockValuationResponse {
    as_of: string;
    price_basis: string;
    currency: string;
    warehouse_value: number;
    kedai_value: number;
    total_value: number;
    missing_cost_count: number;
    negative_stock_count: number;
    items: StockValuationItem[];
}

export interface ValuationReconciliation {
    outlet_id: number;
    as_of: string;
    account_code: string;
    account_name: string;
    account_found: boolean;
    book_value: number;
    physical_value: number;
    difference: number;
    tolerance: number;
    needs_adjustment: boolean;
    status: 'balanced' | 'needs_adjustment' | 'account_missing';
    note: string;
}

export interface ValuationAdjustmentResult {
    outlet_id: number;
    book_value_before: number;
    target_value: number;
    adjustment: number;
    book_value_after: number;
    entry_number?: string;
    created: boolean;
    message: string;
}

export const InventoryService = {
    // Get all ingredients
    getAll: async (): Promise<Ingredient[]> => {
        const response = await api.get('/ingredients');
        return response.data;
    },

    // Nilai persediaan (gudang & kedai)
    getValuation: async (): Promise<StockValuationResponse> => {
        const response = await api.get('/inventory/valuation');
        return response.data;
    },

    // Bandingkan saldo buku besar 1103 dengan nilai fisik persediaan.
    getValuationReconciliation: async (): Promise<ValuationReconciliation> => {
        const response = await api.get('/inventory/valuation/reconciliation');
        return response.data;
    },

    // Sesuaikan saldo 1103 ke nilai fisik (owner). Wajib menyertakan alasan.
    adjustValuation: async (reason: string): Promise<ValuationAdjustmentResult> => {
        const response = await api.post('/inventory/valuation/adjust', { reason });
        return response.data;
    },

    // Get low stock alerts
    getLowStockAlerts: async (): Promise<LowStockAlert> => {
        const response = await api.get('/inventory/low-stock');
        return response.data;
    },

    // Create new ingredient
    create: async (item: CreateIngredientRequest): Promise<Ingredient> => {
        const response = await api.post('/ingredients', item);
        return response.data;
    },

    // Update ingredient
    // Vetted by AI - Manual Review Required by Senior Engineer/Manager
    update: async (id: number, item: Partial<CreateIngredientRequest>): Promise<Ingredient> => {
        const response = await api.put(`/ingredients/${id}`, item);
        return response.data;
    },

    // Delete ingredient
    // Vetted by AI - Manual Review Required by Senior Engineer/Manager
    delete: async (id: number): Promise<void> => {
        await api.delete(`/ingredients/${id}`);
    },

    // Update stock (Mutation)
    mutateStock: async (mutation: CreateStockMutationRequest): Promise<void> => {
        await api.post('/inventory/mutation', mutation);
    },

    // Transfer stok antar lokasi (gudang ↔ kedai)
    // Vetted by AI - Manual Review Required by Senior Engineer/Manager
    transferStock: async (
        ingredientId: number,
        quantity: number,
        fromLocation: string,
        toLocation: string,
        notes?: string
    ): Promise<void> => {
        await api.post('/inventory/transfer', {
            ingredient_id: ingredientId,
            quantity,
            from_location: fromLocation,
            to_location: toLocation,
            notes: notes || '',
        });
    },

    // Get Stock History
    getHistory: async (id: number): Promise<StockMutation[]> => {
        const response = await api.get(`/ingredients/${id}/history`);
        return response.data;
    }
};
