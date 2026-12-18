import api from "@/lib/api";
import {
  ApiResponse,
  BackupCleanupResult,
  BackupDownloadInput,
  BackupListResponse,
  BackupRecord,
  BackupRestoreInput,
  BackupRestoreResult,
  BackupSettings,
  BackupSettingsResponse,
  BackupSyncResult,
  SystemHealthReport,
  UpdateBackupSettingsInput,
} from "@/types";

function extractDownloadFilename(
  contentDisposition: string | undefined,
  fallback: string
): string {
  if (!contentDisposition) return fallback;

  const utf8Match = contentDisposition.match(/filename\*\s*=\s*UTF-8''([^;]+)/i);
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].trim());
    } catch {
      return utf8Match[1].trim();
    }
  }

  const quotedMatch = contentDisposition.match(/filename\s*=\s*"([^"]+)"/i);
  if (quotedMatch?.[1]) return quotedMatch[1].trim();

  const plainMatch = contentDisposition.match(/filename\s*=\s*([^;]+)/i);
  if (plainMatch?.[1]) return plainMatch[1].trim();

  return fallback;
}

export const backupService = {
  async listBackups(): Promise<BackupListResponse> {
    const res = await api.get<ApiResponse<BackupListResponse>>("/admin/backups");
    return (
      res.data.data || {
        backups: [],
        storage: {
          total_count: 0,
          local_verified_count: 0,
          local_total_bytes: 0,
          offsite_synced_count: 0,
          offsite_pending_count: 0,
          offsite_failed_count: 0,
          disk_total_bytes: 0,
          disk_used_bytes: 0,
          disk_free_bytes: 0,
          disk_used_percent: 0,
        },
      }
    );
  },

  async createBackup(): Promise<BackupRecord> {
    const res = await api.post<ApiResponse<BackupRecord>>("/admin/backups");
    if (!res.data.data) throw new Error(res.data.error || "Backup did not return a record.");
    return res.data.data;
  },

  async verifyBackup(id: string): Promise<BackupRecord> {
    const res = await api.post<ApiResponse<BackupRecord>>(`/admin/backups/${id}/verify`);
    if (!res.data.data) throw new Error(res.data.error || "Verification failed.");
    return res.data.data;
  },

  async downloadBackup(
    id: string,
    payload: BackupDownloadInput,
    fallbackFilename: string
  ): Promise<string> {
    const res = await api.post<Blob>(`/admin/backups/${id}/download`, payload, {
      responseType: "blob",
    });

    const rawHeader = res.headers["content-disposition"];
    const headerValue = typeof rawHeader === "string" ? rawHeader : undefined;
    const normalizedFallback =
      payload.format === "decrypted"
        ? `${fallbackFilename
            .replace(/\.uspb\.enc$/i, "")
            .replace(/\.enc$/i, "")
            .replace(/\.dump$/i, "")}.dump`
        : fallbackFilename;
    const filename = extractDownloadFilename(headerValue, normalizedFallback);

    const blobUrl = URL.createObjectURL(res.data);
    try {
      const link = document.createElement("a");
      link.href = blobUrl;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
    } finally {
      URL.revokeObjectURL(blobUrl);
    }

    return filename;
  },

  async restoreBackup(id: string, payload: BackupRestoreInput): Promise<BackupRestoreResult> {
    const res = await api.post<ApiResponse<BackupRestoreResult>>(
      `/admin/backups/${id}/restore`,
      payload
    );
    if (!res.data.data) throw new Error(res.data.error || "Restore did not return a result.");
    return res.data.data;
  },

  async deleteBackup(id: string, password: string): Promise<void> {
    await api.delete<ApiResponse<null>>(`/admin/backups/${id}`, {
      data: { password },
    });
  },

  async runCleanup(): Promise<BackupCleanupResult> {
    const res = await api.post<ApiResponse<BackupCleanupResult>>("/admin/backups/cleanup");
    return res.data.data || { deleted: [], deleted_count: 0, skipped_reason: "" };
  },

  async syncOffsite(): Promise<BackupSyncResult> {
    const res = await api.post<ApiResponse<BackupSyncResult>>("/admin/backups/sync-offsite");
    return res.data.data || { synced: 0, failed: 0 };
  },

  async uploadBackup(file: File): Promise<BackupRecord> {
    const formData = new FormData();
    formData.append("file", file);
    const res = await api.post<ApiResponse<BackupRecord>>("/admin/backups/upload", formData, {
      headers: {
        "Content-Type": "multipart/form-data",
      },
    });
    if (!res.data.data) throw new Error(res.data.error || "Upload did not return a backup record.");
    return res.data.data;
  },

  async getSettings(): Promise<BackupSettingsResponse> {
    const res = await api.get<ApiResponse<BackupSettingsResponse>>("/admin/backups/settings");
    if (!res.data.data) throw new Error(res.data.error || "Could not load backup settings.");
    return res.data.data;
  },

  async updateSettings(payload: UpdateBackupSettingsInput): Promise<BackupSettings> {
    const res = await api.put<ApiResponse<BackupSettings>>("/admin/backups/settings", payload);
    if (!res.data.data) throw new Error(res.data.error || "Could not save backup settings.");
    return res.data.data;
  },

  async sendTestAlert(): Promise<void> {
    await api.post<ApiResponse<null>>("/admin/backups/test-alert");
  },

  async getSystemHealth(): Promise<SystemHealthReport> {
    const res = await api.get<ApiResponse<SystemHealthReport>>("/admin/system/health");
    if (!res.data.data) throw new Error(res.data.error || "Could not load system health.");
    return res.data.data;
  },
};

export default backupService;
