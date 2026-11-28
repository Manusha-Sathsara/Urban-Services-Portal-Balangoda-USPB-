/**
 * Garbage Fee Management Service
 * Balangoda Urban Council (USPB)
 *
 * Connects frontend views directly to the Go Fiber backend at:
 * /api/v1/garbage-fees/*
 *
 * Provides transparent fallback to local cached/mock data if the backend
 * server is currently offline or unreachable during standalone UI development.
 */

import { api } from "@/lib/api";
import type {
  ApiResponse,
  Business,
  PaymentRecord,
  DashboardResponse,
  AnnualRecordsResponse,
} from "@/types";

import {
  MOCK_BUSINESS_RECORDS,
  AVAILABLE_YEARS,
  computeDashboardStats,
  type BusinessFeeRecord,
} from "@/app/(dashboard)/garbage-fees/dashboard/mockData";

import {
  MOCK_BUSINESSES,
  type Business as MockBusiness,
} from "@/app/(dashboard)/garbage-fees/business/mockData";

import {
  INITIAL_PAYMENT_RECORDS,
  getEstablishedFee,
  type PaymentRecord as MockPayment,
} from "@/app/(dashboard)/garbage-fees/payment/mockData";

// Local in-memory caches to persist operations during frontend-only sessions
let localBusinesses: Business[] = [...MOCK_BUSINESSES];
let localPayments: PaymentRecord[] = [...INITIAL_PAYMENT_RECORDS];

// =============================================================================
// Dashboard API
// =============================================================================

export async function fetchDashboard(
  year: number = 2026,
  filters?: { search?: string; status?: string; type?: string }
): Promise<DashboardResponse> {
  try {
    const params = new URLSearchParams();
    params.set("year", String(year));
    if (filters?.search) params.set("search", filters.search);
    if (filters?.status && filters.status !== "all") params.set("status", filters.status);
    if (filters?.type && filters.type !== "all") params.set("type", filters.type);

    const res = await api.get<ApiResponse<DashboardResponse>>(`/garbage-fees/dashboard?${params.toString()}`);
    if (res.data.success && res.data.data) {
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend /garbage-fees/dashboard unreachable, using local fallback state", err);
  }

  // Fallback computation
  const stats = computeDashboardStats(MOCK_BUSINESS_RECORDS, year);
  const q = filters?.search?.toLowerCase().trim() || "";
  const records = MOCK_BUSINESS_RECORDS.filter((r) => {
    if (r.feeYear !== year) return false;
    if (q && !r.businessName.toLowerCase().includes(q) && !r.id.toLowerCase().includes(q)) return false;
    if (filters?.status && filters.status !== "all" && r.status !== filters.status) return false;
    if (filters?.type && filters.type !== "all" && r.businessType !== filters.type) return false;
    return true;
  });

  return {
    year,
    availableYears: AVAILABLE_YEARS,
    stats,
    records,
    businessTypes: Array.from(new Set(MOCK_BUSINESS_RECORDS.map((r) => r.businessType || ""))).filter(Boolean),
  };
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
}): Promise<{ businesses: Business[]; total: number }> {
  try {
    const query = new URLSearchParams();
    if (params?.search) query.set("search", params.search);
    if (params?.status && params.status !== "all") query.set("status", params.status);
    if (params?.type && params.type !== "all") query.set("type", params.type);
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));

    const res = await api.get<ApiResponse<{ businesses: Business[]; total: number }>>(
      `/garbage-fees/businesses?${query.toString()}`
    );
    if (res.data.success && res.data.data) {
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend /garbage-fees/businesses unreachable, using local fallback state", err);
  }

  // Local fallback
  let filtered = [...localBusinesses];
  const q = params?.search?.toLowerCase().trim();
  if (q) {
    filtered = filtered.filter(
      (b) =>
        b.businessName.toLowerCase().includes(q) ||
        b.ownerName.toLowerCase().includes(q) ||
        b.registrationNumber.toLowerCase().includes(q)
    );
  }
  if (params?.status && params.status !== "all") {
    filtered = filtered.filter((b) => b.status === params.status);
  }
  if (params?.type && params.type !== "all") {
    filtered = filtered.filter((b) => b.businessType === params.type);
  }

  return { businesses: filtered, total: filtered.length };
}

export async function createBusiness(data: Partial<Business> & { feeYear?: number }): Promise<Business> {
  try {
    const res = await api.post<ApiResponse<Business>>("/garbage-fees/businesses", data);
    if (res.data.success && res.data.data) {
      localBusinesses.unshift(res.data.data);
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend POST /garbage-fees/businesses error, falling back locally", err);
  }

  const fallback: Business = {
    id: data.id || `biz-${Date.now()}`,
    registrationNumber: data.registrationNumber || `BAL-BUS-2026-${String(localBusinesses.length + 1).padStart(3, "0")}`,
    businessName: data.businessName || "New Business",
    ownerName: data.ownerName || "",
    ownerIdNumber: data.ownerIdNumber || "",
    businessType: data.businessType || "General Trade / Retail",
    categorySinhalaName: data.categorySinhalaName,
    categoryId: data.categoryId,
    price: data.price || 2000,
    ward: data.ward || "Ward 01",
    address: data.address || "",
    contactNumber: data.contactNumber || "",
    status: data.status || "active",
    createdAt: new Date().toISOString(),
  };

  localBusinesses.unshift(fallback);
  return fallback;
}

export async function updateBusiness(id: string, data: Partial<Business>): Promise<Business> {
  try {
    const res = await api.put<ApiResponse<Business>>(`/garbage-fees/businesses/${id}`, data);
    if (res.data.success && res.data.data) {
      localBusinesses = localBusinesses.map((b) => (b.id === id ? res.data.data! : b));
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend PUT /garbage-fees/businesses error, falling back locally", err);
  }

  const index = localBusinesses.findIndex((b) => b.id === id);
  if (index !== -1) {
    localBusinesses[index] = { ...localBusinesses[index], ...data };
    return localBusinesses[index];
  }
  throw new Error("Business not found");
}

export async function toggleBusinessStatus(id: string): Promise<Business> {
  try {
    const res = await api.patch<ApiResponse<Business>>(`/garbage-fees/businesses/${id}/status`);
    if (res.data.success && res.data.data) {
      localBusinesses = localBusinesses.map((b) => (b.id === id ? res.data.data! : b));
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend PATCH status error, falling back locally", err);
  }

  const index = localBusinesses.findIndex((b) => b.id === id);
  if (index !== -1) {
    const newStatus = localBusinesses[index].status === "active" ? "inactive" : "active";
    localBusinesses[index] = { ...localBusinesses[index], status: newStatus };
    return localBusinesses[index];
  }
  throw new Error("Business not found");
}

export async function deleteBusiness(id: string): Promise<void> {
  try {
    await api.delete(`/garbage-fees/businesses/${id}`);
  } catch (err) {
    console.warn("[USPB] Backend DELETE business error, falling back locally", err);
  }
  localBusinesses = localBusinesses.filter((b) => b.id !== id);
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
  page?: number;
  limit?: number;
}): Promise<{ payments: PaymentRecord[]; total: number }> {
  try {
    const query = new URLSearchParams();
    if (params?.year) query.set("year", String(params.year));
    if (params?.search) query.set("search", params.search);
    if (params?.status && params.status !== "all") query.set("status", params.status);
    if (params?.type && params.type !== "all") query.set("type", params.type);
    if (params?.businessId) query.set("businessId", params.businessId);
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));

    const res = await api.get<ApiResponse<{ payments: PaymentRecord[]; total: number }>>(
      `/garbage-fees/payments?${query.toString()}`
    );
    if (res.data.success && res.data.data) {
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend /garbage-fees/payments unreachable, using local fallback state", err);
  }

  let filtered = [...localPayments];
  if (params?.year) {
    filtered = filtered.filter((p) => p.feeYear === params.year);
  }
  if (params?.search) {
    const q = params.search.toLowerCase().trim();
    filtered = filtered.filter(
      (p) =>
        p.businessName.toLowerCase().includes(q) ||
        p.registrationNumber.toLowerCase().includes(q) ||
        (p.receiptNumber && p.receiptNumber.toLowerCase().includes(q))
    );
  }
  if (params?.status && params.status !== "all") {
    filtered = filtered.filter((p) => p.status === params.status);
  }
  if (params?.type && params.type !== "all") {
    filtered = filtered.filter((p) => p.businessType === params.type);
  }

  return { payments: filtered, total: filtered.length };
}

export async function recordPayment(data: {
  businessId: string;
  feeYear: number;
  amount: number;
  status: "paid" | "unpaid";
  paymentDate?: string;
  receiptNumber?: string;
  notes?: string;
}): Promise<PaymentRecord> {
  try {
    const res = await api.post<ApiResponse<PaymentRecord>>("/garbage-fees/payments", data);
    if (res.data.success && res.data.data) {
      localPayments.unshift(res.data.data);
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend POST payment error, falling back locally", err);
  }

  const biz = localBusinesses.find((b) => b.id === data.businessId);
  const fallback: PaymentRecord = {
    id: `PAY-${data.feeYear}-${Date.now() % 1000}`,
    businessId: data.businessId,
    businessName: biz?.businessName || "Unknown Business",
    registrationNumber: biz?.registrationNumber || "BAL-BUS-2026-XXX",
    businessType: biz?.businessType || "General Trade / Retail",
    feeYear: data.feeYear,
    amount: data.amount || getEstablishedFee(data.businessId),
    status: data.status,
    paymentDate: data.status === "paid" ? data.paymentDate || new Date().toISOString().slice(0, 10) : undefined,
    receiptNumber: data.status === "paid" ? data.receiptNumber || `REC-${data.feeYear}-${Date.now() % 10000}` : undefined,
    notes: data.notes,
    createdAt: new Date().toISOString(),
    updatedAt: new Date().toISOString(),
  };

  localPayments.unshift(fallback);
  return fallback;
}

export async function updatePayment(
  id: string,
  data: {
    amount?: number;
    status?: "paid" | "unpaid";
    paymentDate?: string;
    receiptNumber?: string;
    notes?: string;
  }
): Promise<PaymentRecord> {
  try {
    const res = await api.put<ApiResponse<PaymentRecord>>(`/garbage-fees/payments/${id}`, data);
    if (res.data.success && res.data.data) {
      localPayments = localPayments.map((p) => (p.id === id ? res.data.data! : p));
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend PUT payment error, falling back locally", err);
  }

  const index = localPayments.findIndex((p) => p.id === id);
  if (index !== -1) {
    localPayments[index] = { ...localPayments[index], ...data };
    return localPayments[index];
  }
  throw new Error("Payment record not found");
}

export async function deletePayment(id: string): Promise<void> {
  try {
    await api.delete(`/garbage-fees/payments/${id}`);
  } catch (err) {
    console.warn("[USPB] Backend DELETE payment error, falling back locally", err);
  }
  localPayments = localPayments.filter((p) => p.id !== id);
}

// =============================================================================
// Annual Records API
// =============================================================================

export async function fetchAnnualRecords(
  year: number = 2026,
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
    if (res.data.success && res.data.data) {
      return res.data.data;
    }
  } catch (err) {
    console.warn("[USPB] Backend /garbage-fees/annual unreachable, using local fallback state", err);
  }

  // Fallback annual records synthesis
  const payments = localPayments.filter((p) => p.feeYear === year);
  const paymentMap = new Map(payments.map((p) => [p.businessId, p]));

  const records = localBusinesses.map((b) => {
    const p = paymentMap.get(b.id);
    return {
      businessId: b.id,
      registrationNumber: b.registrationNumber,
      businessName: b.businessName,
      ownerName: b.ownerName,
      ownerIdNumber: b.ownerIdNumber,
      address: b.address,
      contactNumber: b.contactNumber,
      businessType: b.businessType,
      categorySinhalaName: b.categorySinhalaName,
      feeYear: year,
      amount: p ? p.amount : b.price || 2000,
      paymentStatus: (p?.status || "unpaid") as "paid" | "unpaid",
      paymentDate: p?.paymentDate,
      businessStatus: b.status,
      receiptNumber: p?.receiptNumber,
      notes: p?.notes,
    };
  });

  const totalCollected = records
    .filter((r) => r.paymentStatus === "paid")
    .reduce((sum, r) => sum + r.amount, 0);

  const stats = {
    totalBusinesses: records.length,
    paidBusinesses: records.filter((r) => r.paymentStatus === "paid").length,
    unpaidBusinesses: records.filter((r) => r.paymentStatus === "unpaid").length,
    totalCollected,
  };

  return {
    year,
    availableYears: [2026, 2025, 2024],
    stats,
    records,
    total: records.length,
  };
}
