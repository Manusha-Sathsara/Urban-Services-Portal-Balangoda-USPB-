import api from "@/lib/api";
import {
  ApiResponse,
  CreateEnvCertInput,
  EnvCertListResponse,
  EnvCertRenewalListResponse,
  EnvCertStats,
  EnvCertStatus,
  EnvironmentalCert,
  ExpiryCheckResult,
  RenewEnvCertInput,
  UpdateEnvCertInput,
  UpdateEnvCertStatusInput,
} from "@/types";

export function createIdempotencyKey(prefix: string): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return `${prefix}-${crypto.randomUUID()}`;
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function unwrap<T>(payload: ApiResponse<T>): T {
  if (!payload.success || payload.data === undefined) {
    throw new Error(payload.error || payload.message || "Request failed");
  }
  return payload.data;
}

export interface ListEnvCertParams {
  status?: EnvCertStatus | string;
  search?: string;
  page?: number;
  limit?: number;
}

export async function listEnvCerts(params: ListEnvCertParams = {}): Promise<EnvCertListResponse> {
  const query: Record<string, string | number> = {};
  if (params.status) query.status = params.status;
  if (params.search?.trim()) query.search = params.search.trim();
  if (params.page && params.page > 0) query.page = params.page;
  if (params.limit && params.limit > 0) query.limit = params.limit;

  const { data } = await api.get<ApiResponse<EnvCertListResponse>>("/environmental-certs", {
    params: query,
  });
  return unwrap(data);
}

export async function getEnvCertStats(): Promise<EnvCertStats> {
  const { data } = await api.get<ApiResponse<EnvCertStats>>("/environmental-certs/stats");
  return unwrap(data);
}

export async function listApprovedEnvCerts(page = 1, limit = 100): Promise<EnvCertListResponse> {
  const { data } = await api.get<ApiResponse<EnvCertListResponse>>("/environmental-certs/approved", {
    params: { page, limit },
  });
  return unwrap(data);
}

export async function listExpiringEnvCerts(
  days = 90,
  page = 1,
  limit = 50
): Promise<EnvCertListResponse> {
  const { data } = await api.get<ApiResponse<EnvCertListResponse>>(
    "/environmental-certs/expiring-soon",
    { params: { days, page, limit } }
  );
  return unwrap(data);
}

export async function getEnvCertById(id: number): Promise<EnvironmentalCert> {
  const { data } = await api.get<ApiResponse<EnvironmentalCert>>(`/environmental-certs/${id}`);
  return unwrap(data);
}

export async function listEnvCertRenewals(
  certId: number,
  page = 1,
  limit = 20
): Promise<EnvCertRenewalListResponse> {
  const { data } = await api.get<ApiResponse<EnvCertRenewalListResponse>>(
    `/environmental-certs/${certId}/renewals`,
    { params: { page, limit } }
  );
  return unwrap(data);
}

export async function createEnvCert(
  input: CreateEnvCertInput,
  idempotencyKey?: string
): Promise<EnvironmentalCert> {
  const { data } = await api.post<ApiResponse<EnvironmentalCert>>("/environmental-certs", input, {
    headers: { "Idempotency-Key": idempotencyKey || createIdempotencyKey("env-create") },
  });
  return unwrap(data);
}

export async function updateEnvCertDetails(
  id: number,
  input: UpdateEnvCertInput
): Promise<EnvironmentalCert> {
  const { data } = await api.put<ApiResponse<EnvironmentalCert>>(
    `/environmental-certs/${id}`,
    input
  );
  return unwrap(data);
}

export async function updateEnvCertStatus(
  id: number,
  input: UpdateEnvCertStatusInput
): Promise<EnvironmentalCert> {
  const { data } = await api.patch<ApiResponse<EnvironmentalCert>>(
    `/environmental-certs/${id}/status`,
    input
  );
  return unwrap(data);
}

export async function renewEnvCert(
  id: number,
  input: RenewEnvCertInput,
  idempotencyKey?: string
): Promise<EnvironmentalCert> {
  const { data } = await api.post<ApiResponse<EnvironmentalCert>>(
    `/environmental-certs/${id}/renew`,
    input,
    {
      headers: { "Idempotency-Key": idempotencyKey || createIdempotencyKey("env-renew") },
    }
  );
  return unwrap(data);
}

export async function runEnvCertExpiryCheck(): Promise<ExpiryCheckResult> {
  const { data } = await api.post<ApiResponse<ExpiryCheckResult>>(
    "/environmental-certs/check-expiry"
  );
  return unwrap(data);
}

const envCertService = {
  listEnvCerts,
  getEnvCertStats,
  listApprovedEnvCerts,
  listExpiringEnvCerts,
  getEnvCertById,
  listEnvCertRenewals,
  createEnvCert,
  updateEnvCertDetails,
  updateEnvCertStatus,
  renewEnvCert,
  runEnvCertExpiryCheck,
};

export default envCertService;
