/**
 * Garbage Fee Management Service
 * Balangoda Urban Council (USPB)
 *
 * Connects frontend views directly to the Go Fiber backend at:
 * /api/v1/garbage-fees/*
 *
 * Strictly fail-loud: never fabricates records, receipts, or success states
 * when the backend returns an error or is unreachable.
 */

import { api } from "@/lib/api";
import type {
  ApiResponse,
  Business,
  PaymentRecord,
  DashboardResponse,
  AnnualRecordsResponse,
} from "@/types";
import { extractApiError, getColomboYear } from "@/lib/garbageFeeUtils";

function ensureData<T>(res: ApiResponse<T>, fallbackMsg: string): T {
  if (!res.success || res.data === undefined || res.data === null) {
    throw new Error(res.error || res.message || fallbackMsg);
  }
  return res.data;
}

// =============================================================================
// Dashboard API
// =============================================================================

export async function fetchDashboard(
  year: number = getColomboYear(),
  filters?: { search?: string; status?: string; type?: string; page?: number; limit?: number }
): Promise<DashboardResponse> {
  try {
    const params = new URLSearchParams();
    params.set("year", String(year));
    if (filters?.search) params.set("search", filters.search);
    if (filters?.status && filters.status !== "all") params.set("status", filters.status);
    if (filters?.type && filters.type !== "all") params.set("type", filters.type);
    if (filters?.page) params.set("page", String(filters.page));
    if (filters?.limit) params.set("limit", String(filters.limit));

    const res = await api.get<ApiResponse<DashboardResponse>>(`/garbage-fees/dashboard?${params.toString()}`);
    const data = ensureData(res.data, "Unable to load garbage fee dashboard.");
    return {
      ...data,
      availableYears: data.availableYears ?? [getColomboYear()],
      records: data.records ?? [],
      businessTypes: data.businessTypes ?? [],
    };
  } catch (err) {
    throw new Error(extractApiError(err, "Unable to load garbage fee dashboard."));
  }
}

export async function fetchNextRegistrationNumber(year: number = getColomboYear()): Promise<string> {
  try {
    const res = await api.get<ApiResponse<{ registrationNumber: string }>>(
      `/garbage-fees/next-reg-no?year=${encodeURIComponent(String(year))}`
    );
    return ensureData(res.data, "Unable to preview next registration number.").registrationNumber;
  } catch (err) {
    throw new Error(extractApiError(err, "Unable to preview next registration number."));
  }
}

// =============================================================================
// Business Management APIs
// =============================================================================

export async function fetchBusinesses(params?: {
  search?: string;
  status?: string;
  type?: string;
  page?: number;
  limit?: number;
}): Promise<{ businesses: Business[]; total: number; page?: number; limit?: number }> {
  try {
    const query = new URLSearchParams();
    if (params?.search) query.set("search", params.search);
    if (params?.status && params.status !== "all") query.set("status", params.status);
    if (params?.type && params.type !== "all") query.set("type", params.type);
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));

    const res = await api.get<ApiResponse<{ businesses: Business[]; total: number; page?: number; limit?: number }>>(
      `/garbage-fees/businesses?${query.toString()}`
    );
    const data = ensureData(res.data, "Unable to load registered businesses.");
    return {
      businesses: data.businesses ?? [],
      total: data.total ?? 0,
      page: data.page,
      limit: data.limit,
    };
  } catch (err) {
    throw new Error(extractApiError(err, "Unable to load registered businesses."));
  }
}

export async function createBusiness(
  data: Partial<Business> & { feeYear?: number; feeOverrideReason?: string }
): Promise<Business> {
  try {
    const res = await api.post<ApiResponse<Business>>("/garbage-fees/businesses", data);
    return ensureData(res.data, "Could not register business.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not register business."));
  }
}

export async function updateBusiness(
  id: string,
  data: Partial<Business> & { feeOverrideReason?: string }
): Promise<Business> {
  try {
    const res = await api.put<ApiResponse<Business>>(
      `/garbage-fees/businesses/${encodeURIComponent(id)}`,
      data
    );
    return ensureData(res.data, "Could not update business.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not update business."));
  }
}

export async function toggleBusinessStatus(id: string): Promise<Business> {
  try {
    const res = await api.patch<ApiResponse<Business>>(
      `/garbage-fees/businesses/${encodeURIComponent(id)}/status`
    );
    return ensureData(res.data, "Could not update business status.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not update business status."));
  }
}

// =============================================================================
// Payment Management APIs
// =============================================================================

export async function fetchPayments(params?: {
  year?: number;
  search?: string;
  status?: string;
  type?: string;
  businessId?: string;
  includeReversed?: boolean;
  page?: number;
  limit?: number;
}): Promise<{ payments: PaymentRecord[]; total: number; page?: number; limit?: number }> {
  try {
    const query = new URLSearchParams();
    if (params?.year) query.set("year", String(params.year));
    if (params?.search) query.set("search", params.search);
    if (params?.status && params.status !== "all") query.set("status", params.status);
    if (params?.type && params.type !== "all") query.set("type", params.type);
    if (params?.businessId) query.set("businessId", params.businessId);
    if (params?.includeReversed) query.set("includeReversed", "true");
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));

    const res = await api.get<ApiResponse<{ payments: PaymentRecord[]; total: number; page?: number; limit?: number }>>(
      `/garbage-fees/payments?${query.toString()}`
    );
    const data = ensureData(res.data, "Unable to load payment records.");
    return {
      payments: data.payments ?? [],
      total: data.total ?? 0,
      page: data.page,
      limit: data.limit,
    };
  } catch (err) {
    throw new Error(extractApiError(err, "Unable to load payment records."));
  }
}

export async function recordPayment(data: {
  businessId: string;
  feeYear: number;
  amount: number;
  status: "paid" | "unpaid";
  paymentDate?: string;
  receiptNumber?: string;
  notes?: string;
  feeOverrideReason?: string;
  idempotencyKey?: string;
}): Promise<PaymentRecord> {
  const idempotencyKey =
    data.idempotencyKey ||
    (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
      ? `gf-pay-${crypto.randomUUID()}`
      : `gf-pay-${Date.now()}`);

  try {
    const res = await api.post<ApiResponse<PaymentRecord>>(
      "/garbage-fees/payments",
      { ...data, idempotencyKey },
      { headers: { "Idempotency-Key": idempotencyKey } }
    );
    return ensureData(res.data, "Could not record payment.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not record payment."));
  }
}

export async function updatePayment(
  id: string,
  data: {
    amount?: number;
    status?: "paid" | "unpaid";
    paymentDate?: string;
    receiptNumber?: string;
    notes?: string;
    feeOverrideReason?: string;
  }
): Promise<PaymentRecord> {
  try {
    const res = await api.put<ApiResponse<PaymentRecord>>(
      `/garbage-fees/payments/${encodeURIComponent(id)}`,
      data
    );
    return ensureData(res.data, "Could not update payment record.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not update payment record."));
  }
}

export async function reversePayment(id: string, reason: string): Promise<PaymentRecord> {
  try {
    const res = await api.post<ApiResponse<PaymentRecord>>(
      `/garbage-fees/payments/${encodeURIComponent(id)}/reverse`,
      { reason }
    );
    return ensureData(res.data, "Could not reverse payment.");
  } catch (err) {
    throw new Error(extractApiError(err, "Could not reverse payment."));
  }
}

// =============================================================================
// Annual Records API
// =============================================================================

export async function fetchAnnualRecords(
  year: number = getColomboYear(),
  filters?: { search?: string; status?: string; type?: string; page?: number; limit?: number }
): Promise<AnnualRecordsResponse> {
  try {
    const params = new URLSearchParams();
    params.set("year", String(year));
    if (filters?.search) params.set("search", filters.search);
    if (filters?.status && filters.status !== "all") params.set("status", filters.status);
    if (filters?.type && filters.type !== "all") params.set("type", filters.type);
    if (filters?.page) params.set("page", String(filters.page));
    if (filters?.limit) params.set("limit", String(filters.limit));

    const res = await api.get<ApiResponse<AnnualRecordsResponse>>(`/garbage-fees/annual?${params.toString()}`);
    const data = ensureData(res.data, "Unable to load annual payment records.");
    return {
      ...data,
      availableYears: data.availableYears ?? [getColomboYear()],
      records: data.records ?? [],
      total: data.total ?? 0,
    };
  } catch (err) {
    throw new Error(extractApiError(err, "Unable to load annual payment records."));
  }
}
