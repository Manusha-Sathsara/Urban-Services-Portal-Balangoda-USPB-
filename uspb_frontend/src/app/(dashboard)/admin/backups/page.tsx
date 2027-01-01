"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  CheckCircle2,
  CloudUpload,
  DatabaseBackup,
  HardDrive,
  KeyRound,
  Mail,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Upload,
  XCircle,
} from "lucide-react";
import backupService from "@/services/backupService";
import {
  BackupDownloadFormat,
  BackupRecord,
  BackupRestoreResult,
  BackupSettings,
  BackupSettingsStatus,
  BackupStorageSummary,
  HealthWarning,
  SystemHealthReport,
} from "@/types";
import {
  extractBackupErrorMessage,
  formatAgeHours,
  formatBytes,
  formatColomboDateTime,
  formatOffsiteBadge,
  formatStatusBadge,
  formatTriggerLabel,
  formatUptime,
  scheduleExprToTime,
  timeToScheduleExpr,
} from "@/components/backups/backupFormatters";
import {
  DeleteBackupModal,
  DownloadBackupModal,
  RestoreBackupModal,
  UploadBackupModal,
} from "@/components/backups/BackupModals";
import { HEALTH_UPDATED_EVENT } from "@/components/layouts/AdminHealthBanner";

type ActiveTab = "history" | "settings" | "health";

const EMPTY_STORAGE: BackupStorageSummary = {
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
};

export default function AdminBackupsPage() {
  const [activeTab, setActiveTab] = useState<ActiveTab>("history");
  const [loading, setLoading] = useState(true);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    type: "ok" | "err" | "warn";
    title?: string;
    text: string;
    stagingDir?: string;
    showSignIn?: boolean;
  } | null>(null);

  const [backups, setBackups] = useState<BackupRecord[]>([]);
  const [storage, setStorage] = useState<BackupStorageSummary>(EMPTY_STORAGE);
  const [settings, setSettings] = useState<BackupSettings | null>(null);
  const [settingsStatus, setSettingsStatus] = useState<BackupSettingsStatus | null>(null);
  const [health, setHealth] = useState<SystemHealthReport | null>(null);

  // Editable settings form state
  const [scheduleEnabled, setScheduleEnabled] = useState(true);
  const [dailyTime, setDailyTime] = useState("02:00");
  const [useCustomSchedule, setUseCustomSchedule] = useState(false);
  const [customScheduleExpr, setCustomScheduleExpr] = useState("0 2 * * *");
  const [dailyKeep, setDailyKeep] = useState(7);
  const [weeklyKeep, setWeeklyKeep] = useState(4);
  const [monthlyKeep, setMonthlyKeep] = useState(3);
  const [minKeep, setMinKeep] = useState(3);
  const [offsiteEnabled, setOffsiteEnabled] = useState(false);
  const [alertEmailEnabled, setAlertEmailEnabled] = useState(true);
  const [alertStaleHours, setAlertStaleHours] = useState(26);

  // Modals
  const [downloadTarget, setDownloadTarget] = useState<BackupRecord | null>(null);
  const [restoreTarget, setRestoreTarget] = useState<BackupRecord | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<BackupRecord | null>(null);
  const [showUploadModal, setShowUploadModal] = useState(false);

  const applySettingsToForm = useCallback((next: BackupSettings) => {
    setSettings(next);
    setScheduleEnabled(next.schedule_enabled);
    const parsed = scheduleExprToTime(next.cron_expr);
    setDailyTime(parsed.time);
    setUseCustomSchedule(!parsed.isDaily);
    setCustomScheduleExpr(next.cron_expr);
    setDailyKeep(next.daily_keep);
    setWeeklyKeep(next.weekly_keep);
    setMonthlyKeep(next.monthly_keep);
    setMinKeep(next.min_keep);
    setOffsiteEnabled(next.offsite_enabled);
    setAlertEmailEnabled(next.alert_email_enabled);
    setAlertStaleHours(next.alert_stale_hours);
  }, []);

  const refreshAll = useCallback(
    async (notifyBanner = true) => {
      const [listRes, settingsRes, healthRes] = await Promise.all([
        backupService.listBackups(),
        backupService.getSettings(),
        backupService.getSystemHealth(),
      ]);
      setBackups(listRes.backups || []);
      setStorage(listRes.storage || EMPTY_STORAGE);
      applySettingsToForm(settingsRes.settings);
      setSettingsStatus(settingsRes.status);
      setHealth(healthRes);
      if (notifyBanner) {
        window.dispatchEvent(
          new CustomEvent<HealthWarning[]>(HEALTH_UPDATED_EVENT, {
            detail: healthRes.warnings || [],
          })
        );
      }
    },
    [applySettingsToForm]
  );

  const refreshAfterSuccess = useCallback(
    async (
      successText: string,
      options?: {
        type?: "ok" | "warn";
        title?: string;
        stagingDir?: string;
        showSignIn?: boolean;
      }
    ) => {
      try {
        await refreshAll();
        setFeedback({
          type: options?.type || "ok",
          title: options?.title,
          text: successText,
          stagingDir: options?.stagingDir,
          showSignIn: options?.showSignIn,
        });
      } catch {
        setFeedback({
          type: "warn",
          title: options?.title,
          text: `${successText} Action completed, but the list could not refresh — please reload.`,
          stagingDir: options?.stagingDir,
          showSignIn: options?.showSignIn,
        });
      }
    },
    [refreshAll]
  );

  useEffect(() => {
    let active = true;
    Promise.all([
      backupService.listBackups(),
      backupService.getSettings(),
      backupService.getSystemHealth(),
    ])
      .then(([listRes, settingsRes, healthRes]) => {
        if (!active) return;
        setBackups(listRes.backups || []);
        setStorage(listRes.storage || EMPTY_STORAGE);
        applySettingsToForm(settingsRes.settings);
        setSettingsStatus(settingsRes.status);
        setHealth(healthRes);
        window.dispatchEvent(
          new CustomEvent<HealthWarning[]>(HEALTH_UPDATED_EVENT, {
            detail: healthRes.warnings || [],
          })
        );
      })
      .catch(async (err) => {
        if (!active) return;
        const msg = await extractBackupErrorMessage(
          err,
          "Could not load backup details right now."
        );
        setFeedback({ type: "err", text: msg });
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
    };
  }, [applySettingsToForm]);

  const maxVerifiedTableCount = useMemo(() => {
    let maxCount = 0;
    for (const rec of backups) {
      if (
        (rec.status === "VERIFIED" || rec.status === "RESTORED") &&
        rec.schema_table_count > maxCount
      ) {
        maxCount = rec.schema_table_count;
      }
    }
    return maxCount;
  }, [backups]);

  const handleCreateBackup = async () => {
    setBusyAction("create");
    setFeedback(null);
    try {
      const rec = await backupService.createBackup();
      await refreshAfterSuccess(
        `Safe copy created and checked (${formatBytes(rec.enc_size_bytes)}).`
      );
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not create a backup right now.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleRunCleanup = async () => {
    setBusyAction("cleanup");
    setFeedback(null);
    try {
      const res = await backupService.runCleanup();
      const message =
        res.deleted_count === 0
          ? res.skipped_reason
            ? `No old copies removed. ${res.skipped_reason}`
            : "No old copies needed removal. All recent backups are kept safely."
          : `Automatic daily cleanup removed ${res.deleted_count} older local cop${
              res.deleted_count === 1 ? "y" : "ies"
            }.`;
      await refreshAfterSuccess(message);
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not run cleanup right now.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleSyncOffsite = async () => {
    setBusyAction("sync");
    setFeedback(null);
    try {
      const res = await backupService.syncOffsite();
      await refreshAfterSuccess(
        res.failed > 0
          ? `Uploaded ${res.synced} safe cop${res.synced === 1 ? "y" : "ies"}. ${res.failed} still could not upload.`
          : `All pending copies uploaded safely online (${res.synced} synced).`,
        { type: res.failed > 0 ? "warn" : "ok" }
      );
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not sync online copies right now.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleVerify = async (rec: BackupRecord) => {
    setBusyAction(`verify-${rec.id}`);
    setFeedback(null);
    try {
      await backupService.verifyBackup(rec.id);
      await refreshAfterSuccess(
        `Checked backup from ${formatColomboDateTime(rec.created_at)}. File is complete and readable.`
      );
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Backup check failed.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleCheckHealth = async () => {
    setBusyAction("health");
    setFeedback(null);
    try {
      await refreshAll();
      setFeedback({ type: "ok", text: "System health check updated." });
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not refresh health status.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusyAction("settings");
    setFeedback(null);
    try {
      const expr = useCustomSchedule ? customScheduleExpr.trim() : timeToScheduleExpr(dailyTime);
      await backupService.updateSettings({
        schedule_enabled: scheduleEnabled,
        cron_expr: expr,
        daily_keep: Number(dailyKeep),
        weekly_keep: Number(weeklyKeep),
        monthly_keep: Number(monthlyKeep),
        min_keep: Number(minKeep),
        offsite_enabled: settingsStatus?.offsite_configured ? offsiteEnabled : undefined,
        alert_email_enabled: alertEmailEnabled,
        alert_stale_hours: Number(alertStaleHours),
      });
      await refreshAfterSuccess("Backup schedule and safety settings saved.");
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not save settings.");
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleSendTestAlert = async () => {
    setBusyAction("test-alert");
    setFeedback(null);
    try {
      await backupService.sendTestAlert();
      setFeedback({
        type: "ok",
        text: "Test alert message sent. Please check your configured email inbox.",
      });
    } catch (err) {
      const msg = await extractBackupErrorMessage(
        err,
        "Could not send test alert. Check that email alerts are set up on the server."
      );
      setFeedback({ type: "err", text: msg });
    } finally {
      setBusyAction(null);
    }
  };

  const handleDownloadSuccess = (filename: string, format: BackupDownloadFormat) => {
    setDownloadTarget(null);
    setFeedback({
      type: format === "decrypted" ? "warn" : "ok",
      text:
        format === "decrypted"
          ? `Downloaded unlocked database file "${filename}". Please store it privately and delete it after use.`
          : `Downloaded protected safe copy "${filename}".`,
    });
  };

  const handleRestoreSuccess = async (result: BackupRestoreResult) => {
    setRestoreTarget(null);
    await refreshAfterSuccess(
      `Restored backup from ${formatColomboDateTime(result.backup.created_at)}. An automatic safety backup of the previous data was saved first.`,
      {
        title: "Portal data restored successfully",
        stagingDir: result.files_staging_dir || undefined,
        showSignIn: true,
      }
    );
  };

  const handleDeleteSuccess = async () => {
    setDeleteTarget(null);
    await refreshAfterSuccess(
      "Local server copy removed. Any online copy follows its automatic expiration rule."
    );
  };

  const handleUploadSuccess = async (rec: BackupRecord) => {
    setShowUploadModal(false);
    await refreshAfterSuccess(
      `Uploaded and checked backup file (${formatBytes(rec.enc_size_bytes)}). It is now ready in Backup History.`
    );
  };

  const pendingOrFailedOnline = storage.offsite_pending_count + storage.offsite_failed_count;
  const diskUsedPct = health?.disk_used_percent ?? storage.disk_used_percent ?? 0;
  const diskFreeBytes = health?.disk_free_bytes ?? storage.disk_free_bytes ?? 0;
  const diskTotalBytes = health?.disk_total_bytes ?? storage.disk_total_bytes ?? 0;
  const currentScheduleDisplay = useMemo(() => {
    if (!settings) return "—";
    const parsed = scheduleExprToTime(settings.cron_expr);
    if (!parsed.isDaily) return "Custom daily rule";
    const [hh, mm] = parsed.time.split(":");
    const hour = Number(hh);
    const suffix = hour >= 12 ? "PM" : "AM";
    const hour12 = hour % 12 === 0 ? 12 : hour % 12;
    return `${hour12}:${mm} ${suffix} daily`;
  }, [settings]);

  const actionableWarnings = useMemo(
    () =>
      (health?.warnings || []).filter(
        (w) => w.severity === "CRITICAL" || w.severity === "WARNING"
      ),
    [health]
  );

  const healthItems = useMemo(() => {
    if (!health) return [];
    return [
      {
        label: "Database",
        ok: health.db_connected,
        value: health.db_connected ? "Connected" : "Unreachable",
        detail: health.db_connected
          ? `Response: ${health.db_ping_latency_ms} ms${health.pg_version ? ` • ${health.pg_version}` : ""}`
          : "The portal cannot reach its database right now.",
        icon: DatabaseBackup,
      },
      {
        label: "Backup Tool",
        ok: health.pg_dump_available && health.pg_restore_available,
        value:
          health.pg_dump_available && health.pg_restore_available
            ? "Ready"
            : "Missing on Server",
        detail:
          health.pg_dump_available && health.pg_restore_available
            ? "Both save and restore tools are installed."
            : "Ask server support to install database backup tools.",
        icon: ShieldCheck,
      },
      {
        label: "Encryption Key",
        ok: health.encryption_configured,
        value: health.encryption_configured ? "Active" : "Missing",
        detail: health.encryption_configured
          ? `Recovery key fingerprint: ${health.key_fingerprint || "Available"}`
          : "Backups cannot be locked or restored until the recovery key is set.",
        icon: KeyRound,
      },
      {
        label: "Disk Space",
        ok: diskUsedPct < 80,
        warn: diskUsedPct >= 80 && diskUsedPct < 90,
        value: `${diskUsedPct.toFixed(1)}% Used`,
        detail:
          diskTotalBytes > 0
            ? `${formatBytes(diskFreeBytes)} free of ${formatBytes(diskTotalBytes)}`
            : "Storage size unavailable.",
        icon: HardDrive,
      },
      {
        label: "Online Backup Storage",
        ok:
          health.offsite_configured &&
          health.offsite_enabled &&
          health.offsite_failed_count === 0 &&
          health.offsite_pending_count === 0,
        warn:
          !health.offsite_configured ||
          !health.offsite_enabled ||
          (health.offsite_failed_count === 0 && health.offsite_pending_count > 0),
        value: !health.offsite_configured
          ? "Not Set Up"
          : health.offsite_enabled
          ? health.offsite_failed_count > 0
            ? `${health.offsite_failed_count} Failed`
            : health.offsite_pending_count > 0
            ? `${health.offsite_pending_count} Waiting`
            : "Ready"
          : "Paused",
        detail: health.offsite_configured
          ? `${health.offsite_bucket || "Online storage"}${
              health.offsite_endpoint_host ? ` • ${health.offsite_endpoint_host}` : ""
            }`
          : "Copies are currently stored only on this server.",
        icon: CloudUpload,
      },
      {
        label: "Email Alerts",
        ok: health.alert_email_configured,
        warn: !health.alert_email_configured,
        value: health.alert_email_configured ? "Ready" : "Not Set Up",
        detail: health.alert_email_configured
          ? `Warnings can be emailed automatically${
              health.alert_webhook_configured ? " (+ backup alert channel)" : ""
            }.`
          : health.alert_webhook_configured
          ? "Email is not set up, but an extra alert channel is active."
          : "Set up server email details to receive automatic warning emails.",
        icon: Mail,
      },
      {
        label: "Next Scheduled Backup",
        ok: health.schedule_enabled && Boolean(health.next_scheduled_run),
        warn: !health.schedule_enabled,
        value: health.schedule_enabled
          ? formatColomboDateTime(health.next_scheduled_run)
          : "Auto-Backup Paused",
        detail: `Sri Lanka time • Portal uptime: ${formatUptime(health.app_uptime_seconds)} • Memory: ${formatBytes(
          health.memory_alloc_bytes
        )}`,
        icon: RefreshCw,
      },
    ];
  }, [health, diskUsedPct, diskFreeBytes, diskTotalBytes]);

  return (
    <div className="space-y-6">
      {/* Header & Action Bar */}
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div>
          <h2 className="font-serif text-[22px] text-[#5a0000] leading-tight">
            Backups &amp; Health
          </h2>
          <p className="mt-1 text-[13px] text-[#8a5a58]">
            Keep safe copies of Balangoda Urban Council portal records, restore data if needed, and check system health.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            disabled={loading || busyAction !== null}
            onClick={() => void handleCreateBackup()}
            className="btn-hover-fx inline-flex items-center gap-2 rounded-lg bg-[#800000] px-4 py-2.5 text-sm font-semibold text-white shadow-xs hover:bg-[#5a0000] disabled:opacity-60"
          >
            <DatabaseBackup className="h-4 w-4" strokeWidth={1.8} />
            <span>{busyAction === "create" ? "Creating Backup..." : "Create Backup Now"}</span>
          </button>

          <button
            type="button"
            disabled={loading || busyAction !== null}
            onClick={() => void handleRunCleanup()}
            title="Automatic Daily Cleanup — removes older local copies while keeping your safety floor"
            className="inline-flex items-center gap-2 whitespace-nowrap rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-60"
          >
            <Sparkles className="h-4 w-4" strokeWidth={1.8} />
            <span>{busyAction === "cleanup" ? "Cleaning Up..." : "Run Cleanup"}</span>
          </button>

          {pendingOrFailedOnline > 0 && (
            <button
              type="button"
              disabled={loading || busyAction !== null}
              onClick={() => void handleSyncOffsite()}
              className="inline-flex items-center gap-2 rounded-lg border border-[#fbbf24] bg-[#fff8e1] px-4 py-2.5 text-sm font-semibold text-[#5a3a00] hover:bg-[#fef3c7] disabled:opacity-60"
            >
              <CloudUpload className="h-4 w-4" strokeWidth={1.8} />
              <span>
                {busyAction === "sync"
                  ? "Uploading..."
                  : `Sync Online Copy (${pendingOrFailedOnline})`}
              </span>
            </button>
          )}

          <button
            type="button"
            disabled={loading || busyAction !== null}
            onClick={() => setShowUploadModal(true)}
            className="inline-flex items-center gap-2 whitespace-nowrap rounded-lg border border-[#dcc6c4] bg-white px-3.5 py-2 text-sm font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-60"
          >
            <Upload className="h-4 w-4" strokeWidth={1.8} />
            <span>Upload Backup File</span>
          </button>
        </div>
      </div>

      {/* Feedback Banner */}
      {feedback && (
        <div
          className={`rounded-xl border px-4 py-3 text-sm ${
            feedback.type === "ok"
              ? "border-emerald-200 bg-emerald-50 text-emerald-900"
              : feedback.type === "warn"
              ? "border-[#fbbf24] bg-[#fff8e1] text-[#5a3a00]"
              : "border-red-200 bg-red-50 text-[#800000]"
          }`}
        >
          {feedback.title && <p className="font-semibold">{feedback.title}</p>}
          <p className={feedback.title ? "mt-0.5 text-xs" : "text-xs font-medium"}>
            {feedback.text}
          </p>
          {feedback.stagingDir && (
            <p className="mt-2 rounded-md border border-emerald-200 bg-white px-3 py-1.5 text-xs text-[#5a413d]">
              Uploaded files from this backup were unpacked to:{" "}
              <span className="font-mono font-semibold">{feedback.stagingDir}</span>
            </p>
          )}
          {feedback.showSignIn && (
            <div className="mt-3">
              <Link
                href="/login"
                className="inline-flex items-center rounded-lg bg-[#800000] px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#5a0000]"
              >
                Sign In Again
              </Link>
            </div>
          )}
        </div>
      )}

      {/* Active Health Warnings */}
      {!loading && actionableWarnings.length > 0 && (
        <div className="rounded-xl border border-[#dcc6c4] bg-white p-4 shadow-[0_2px_10px_rgba(90,0,0,0.06)] space-y-2.5">
          <p className="text-xs font-semibold text-[#5a0000]">Needs Attention</p>
          <div className="space-y-2">
            {actionableWarnings.map((w) => (
              <div
                key={w.code}
                className={`flex items-start gap-2.5 rounded-lg border px-3 py-2 text-xs ${
                  w.severity === "CRITICAL"
                    ? "border-red-200 bg-red-50 text-[#800000]"
                    : "border-[#fbbf24] bg-[#fff8e1] text-[#5a3a00]"
                }`}
              >
                <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" strokeWidth={1.8} />
                <div>
                  <span className="font-semibold">{w.title}:</span> {w.message}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* 4 KPI Cards */}
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <div className="rounded-xl border border-[#f0e6e5] bg-white p-5 shadow-[0_2px_10px_rgba(90,0,0,0.06)]">
          <p className="text-xs font-semibold text-[#8a5a58]">Last Verified Backup</p>
          <p className="mt-2 text-xl font-bold text-[#5a0000]">
            {loading ? "Checking..." : formatAgeHours(health?.last_backup_age_hours)}
          </p>
          <p className="mt-1 text-xs text-[#5a413d]">
            {health?.last_verified_backup_at
              ? formatColomboDateTime(health.last_verified_backup_at)
              : `${storage.local_verified_count} local checked`}
          </p>
        </div>

        <div className="rounded-xl border border-[#f0e6e5] bg-white p-5 shadow-[0_2px_10px_rgba(90,0,0,0.06)]">
          <p className="text-xs font-semibold text-[#8a5a58]">Online Copy</p>
          <p className="mt-2 text-xl font-bold text-[#5a0000]">
            {loading
              ? "Checking..."
              : !health?.offsite_configured
              ? "Not Set Up"
              : `${storage.offsite_synced_count} Saved`}
          </p>
          <p className="mt-1 text-xs text-[#5a413d]">
            {!health?.offsite_configured
              ? "Local server storage only"
              : storage.offsite_failed_count > 0
              ? `${storage.offsite_failed_count} failed • ${storage.offsite_pending_count} waiting`
              : storage.offsite_pending_count > 0
              ? `${storage.offsite_pending_count} waiting to upload`
              : health.offsite_enabled
              ? "Online Safe Copy active"
              : "Online copy paused"}
          </p>
        </div>

        <div className="rounded-xl border border-[#f0e6e5] bg-white p-5 shadow-[0_2px_10px_rgba(90,0,0,0.06)]">
          <p className="text-xs font-semibold text-[#8a5a58]">Disk Space</p>
          <p
            className={`mt-2 text-xl font-bold ${
              diskUsedPct >= 90
                ? "text-[#800000]"
                : diskUsedPct >= 80
                ? "text-[#b45309]"
                : "text-[#5a0000]"
            }`}
          >
            {loading ? "Checking..." : `${diskUsedPct.toFixed(1)}% Used`}
          </p>
          <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-[#f0e6e5]">
            <div
              className={`h-full rounded-full transition-all ${
                diskUsedPct >= 90
                  ? "bg-[#800000]"
                  : diskUsedPct >= 80
                  ? "bg-[#fbbf24]"
                  : "bg-emerald-600"
              }`}
              style={{ width: `${Math.min(100, Math.max(0, diskUsedPct))}%` }}
            />
          </div>
          <p className="mt-1 text-xs text-[#5a413d]">
            {diskTotalBytes > 0
              ? `${formatBytes(diskFreeBytes)} free on server`
              : `${formatBytes(storage.local_total_bytes)} used by backups`}
          </p>
        </div>

        <div className="rounded-xl border border-[#f0e6e5] bg-white p-5 shadow-[0_2px_10px_rgba(90,0,0,0.06)]">
          <p className="text-xs font-semibold text-[#8a5a58]">Auto-Backup</p>
          <p
            className={`mt-2 text-xl font-bold ${
              settings?.schedule_enabled ? "text-emerald-700" : "text-[#8a5a58]"
            }`}
          >
            {loading
              ? "Checking..."
              : settings?.schedule_enabled
              ? "On"
              : "Paused"}
          </p>
          <p className="mt-1 text-xs text-[#5a413d]">
            {settings?.schedule_enabled
              ? `${currentScheduleDisplay} (Sri Lanka)`
              : "Turn on in Schedule & Safety Settings"}
          </p>
        </div>
      </div>

      {/* Tab Navigation */}
      <div className="flex flex-wrap gap-2 border-b border-[#dcc6c4] pb-2">
        <button
          type="button"
          onClick={() => setActiveTab("history")}
          className={`rounded-lg px-4 py-2 text-sm font-semibold transition-colors ${
            activeTab === "history"
              ? "bg-[#800000] text-white"
              : "bg-white text-[#5a0000] border border-[#dcc6c4] hover:bg-[#f0e0df]"
          }`}
        >
          Backup History ({backups.length})
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("settings")}
          className={`rounded-lg px-4 py-2 text-sm font-semibold transition-colors ${
            activeTab === "settings"
              ? "bg-[#800000] text-white"
              : "bg-white text-[#5a0000] border border-[#dcc6c4] hover:bg-[#f0e0df]"
          }`}
        >
          Schedule &amp; Safety Settings
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("health")}
          className={`rounded-lg px-4 py-2 text-sm font-semibold transition-colors ${
            activeTab === "health"
              ? "bg-[#800000] text-white"
              : "bg-white text-[#5a0000] border border-[#dcc6c4] hover:bg-[#f0e0df]"
          }`}
        >
          System Health
        </button>
      </div>

      {/* Tab 1: Backup History */}
      {activeTab === "history" && (
        <div className="rounded-xl border border-[#f0e6e5] bg-white shadow-[0_2px_10px_rgba(90,0,0,0.06)]">
          <div className="flex flex-col gap-2 border-b border-[#f0e6e5] p-4 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h3 className="font-serif text-base font-bold text-[#5a0000]">
                Saved Backups
              </h3>
              <p className="text-xs text-[#8a5a58]">
                All dates and times are shown in Sri Lanka time (Asia/Colombo).
              </p>
            </div>
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void handleCheckHealth()}
              className="inline-flex items-center gap-1.5 self-start rounded-lg border border-[#dcc6c4] bg-white px-3 py-1.5 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50 sm:self-auto"
            >
              <RefreshCw className="h-3.5 w-3.5" strokeWidth={1.8} />
              <span>Check Backup Health</span>
            </button>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead className="bg-[#faf4f3] text-[#5a0000]">
                <tr>
                  <th className="px-4 py-3 font-semibold">Date &amp; Time</th>
                  <th className="px-4 py-3 font-semibold">Type</th>
                  <th className="px-4 py-3 font-semibold">Status</th>
                  <th className="px-4 py-3 font-semibold">Online Copy</th>
                  <th className="px-4 py-3 font-semibold">Size</th>
                  <th className="px-4 py-3 font-semibold">Where Saved</th>
                  <th className="px-4 py-3 text-right font-semibold">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0e6e5]">
                {loading ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-8 text-center text-[#8a5a58]">
                      Loading backup history...
                    </td>
                  </tr>
                ) : backups.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-10 text-center space-y-2">
                      <p className="text-sm font-semibold text-[#5a0000]">
                        No backups saved yet
                      </p>
                      <p className="text-xs text-[#8a5a58]">
                        Click &ldquo;Create Backup Now&rdquo; above to save and check your first safe copy.
                      </p>
                    </td>
                  </tr>
                ) : (
                  backups.map((rec) => {
                    const statusBadge = formatStatusBadge(rec.status);
                    const offsiteBadge = formatOffsiteBadge(rec.offsite_status);
                    const canAccess =
                      rec.local_present || rec.offsite_status === "SYNCED";
                    const isRestorable =
                      canAccess &&
                      (rec.status === "VERIFIED" || rec.status === "RESTORED");

                    return (
                      <tr key={rec.id} className="hover:bg-[#fcf8f7]">
                        <td className="px-4 py-3 whitespace-nowrap">
                          <p className="font-semibold text-[#1b1c1c]">
                            {formatColomboDateTime(rec.created_at)}
                          </p>
                          <p className="text-[11px] text-[#8a5a58]">
                            {rec.includes_files ? "Database + uploaded files" : "Database only"}
                          </p>
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap text-[#5a413d]">
                          {formatTriggerLabel(rec.trigger_type)}
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className={`inline-block rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${statusBadge.className}`}
                          >
                            {statusBadge.label}
                          </span>
                          {rec.last_error && (
                            <p
                              className="mt-1 max-w-[200px] truncate text-[11px] text-[#800000]"
                              title={rec.last_error}
                            >
                              {rec.last_error}
                            </p>
                          )}
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap">
                          <span
                            className={`inline-block rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${offsiteBadge.className}`}
                          >
                            {offsiteBadge.label}
                          </span>
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap text-[#5a413d]">
                          {rec.enc_size_bytes > 0 ? formatBytes(rec.enc_size_bytes) : "—"}
                        </td>
                        <td className="px-4 py-3 whitespace-nowrap text-[#5a413d]">
                          {rec.status === "RUNNING"
                            ? "Saving..."
                            : rec.local_present
                            ? rec.offsite_status === "SYNCED"
                              ? "Server + Online"
                              : "Server only"
                            : rec.offsite_status === "SYNCED"
                            ? "Online only"
                            : "Removed"}
                        </td>
                        <td className="px-4 py-3 text-right whitespace-nowrap space-x-1.5">
                          <button
                            type="button"
                            disabled={!canAccess || busyAction !== null || rec.status === "RUNNING"}
                            onClick={() => void handleVerify(rec)}
                            className="rounded-md border border-[#dcc6c4] bg-white px-2.5 py-1.5 text-[11px] font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
                          >
                            {busyAction === `verify-${rec.id}` ? "Checking..." : "Verify"}
                          </button>
                          <button
                            type="button"
                            disabled={!canAccess || busyAction !== null || rec.status === "RUNNING"}
                            onClick={() => setDownloadTarget(rec)}
                            className="rounded-md border border-[#dcc6c4] bg-white px-2.5 py-1.5 text-[11px] font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-40"
                          >
                            Download
                          </button>
                          <button
                            type="button"
                            disabled={!isRestorable || busyAction !== null}
                            onClick={() => setRestoreTarget(rec)}
                            className="rounded-md border border-[#800000] bg-[#fcf8f7] px-2.5 py-1.5 text-[11px] font-semibold text-[#800000] hover:bg-[#f0e0df] disabled:opacity-40"
                          >
                            Restore
                          </button>
                          <button
                            type="button"
                            disabled={!rec.local_present || busyAction !== null || rec.status === "RUNNING"}
                            onClick={() => setDeleteTarget(rec)}
                            className="rounded-md border border-[#dcc6c4] bg-white px-2.5 py-1.5 text-[11px] font-semibold text-[#800000] hover:bg-red-50 disabled:opacity-40"
                          >
                            Delete
                          </button>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Tab 2: Schedule & Safety Settings */}
      {activeTab === "settings" && (
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
          <form
            onSubmit={handleSaveSettings}
            className="lg:col-span-2 rounded-xl border border-[#f0e6e5] bg-white p-6 shadow-[0_2px_10px_rgba(90,0,0,0.06)] space-y-6"
          >
            <div>
              <h3 className="font-serif text-base font-bold text-[#5a0000]">
                Daily Backup Schedule &amp; Cleanup Rules
              </h3>
              <p className="mt-1 text-xs text-[#8a5a58]">
                Choose when automatic safe copies run and how long older copies are kept on this server.
              </p>
            </div>

            {/* Auto-backup Toggle + Daily Time */}
            <div className="rounded-lg border border-[#f0e6e5] bg-[#faf4f3] p-4 space-y-4">
              <div className="flex items-center justify-between gap-4">
                <div>
                  <p className="text-sm font-semibold text-[#5a0000]">
                    Automatic Daily Backup
                  </p>
                  <p className="text-xs text-[#5a413d]">
                    Saves and checks a full safe copy automatically every day.
                  </p>
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-checked={scheduleEnabled}
                  onClick={() => setScheduleEnabled((v) => !v)}
                  className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full transition-colors ${
                    scheduleEnabled ? "bg-[#800000]" : "bg-[#dcc6c4]"
                  }`}
                >
                  <span
                    className={`inline-block h-5 w-5 transform rounded-full bg-white shadow transition-transform mt-0.5 ${
                      scheduleEnabled ? "translate-x-5" : "translate-x-0.5"
                    }`}
                  />
                </button>
              </div>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {!useCustomSchedule ? (
                  <div>
                    <label
                      htmlFor="daily-backup-time"
                      className="block text-xs font-semibold text-[#5a0000]"
                    >
                      Time of Day (Sri Lanka time)
                    </label>
                    <input
                      id="daily-backup-time"
                      type="time"
                      value={dailyTime}
                      onChange={(e) => setDailyTime(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-[#dcc6c4] bg-white px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                    />
                  </div>
                ) : (
                  <div className="sm:col-span-2 space-y-2">
                    <p className="text-xs text-[#5a3a00] rounded-md border border-[#fbbf24] bg-[#fff8e1] px-3 py-2">
                      This server currently uses a custom repeat rule (
                      <span className="font-mono font-semibold">{customScheduleExpr}</span>).
                    </p>
                    <button
                      type="button"
                      onClick={() => {
                        setUseCustomSchedule(false);
                        setDailyTime("02:00");
                      }}
                      className="text-xs font-semibold text-[#800000] underline"
                    >
                      Switch to a simple daily time instead
                    </button>
                  </div>
                )}
              </div>
            </div>

            {/* Retention Counts */}
            <div className="space-y-3">
              <h4 className="text-sm font-semibold text-[#5a0000]">
                Automatic Daily Cleanup — Copies to Keep
              </h4>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label
                    htmlFor="keep-daily"
                    className="block text-xs font-semibold text-[#5a0000]"
                  >
                    Daily Copies (1–90)
                  </label>
                  <input
                    id="keep-daily"
                    type="number"
                    min={1}
                    max={90}
                    required
                    value={dailyKeep}
                    onChange={(e) => setDailyKeep(Number(e.target.value))}
                    className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                  />
                </div>
                <div>
                  <label
                    htmlFor="keep-weekly"
                    className="block text-xs font-semibold text-[#5a0000]"
                  >
                    Weekly Copies (0–52)
                  </label>
                  <input
                    id="keep-weekly"
                    type="number"
                    min={0}
                    max={52}
                    required
                    value={weeklyKeep}
                    onChange={(e) => setWeeklyKeep(Number(e.target.value))}
                    className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                  />
                </div>
                <div>
                  <label
                    htmlFor="keep-monthly"
                    className="block text-xs font-semibold text-[#5a0000]"
                  >
                    Monthly Copies (0–36)
                  </label>
                  <input
                    id="keep-monthly"
                    type="number"
                    min={0}
                    max={36}
                    required
                    value={monthlyKeep}
                    onChange={(e) => setMonthlyKeep(Number(e.target.value))}
                    className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                  />
                </div>
                <div>
                  <label
                    htmlFor="keep-min"
                    className="block text-xs font-semibold text-[#5a0000]"
                  >
                    Minimum Safety Floor (1–30)
                  </label>
                  <input
                    id="keep-min"
                    type="number"
                    min={1}
                    max={30}
                    required
                    value={minKeep}
                    onChange={(e) => setMinKeep(Number(e.target.value))}
                    className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                  />
                  <p className="mt-1 text-[11px] text-[#8a5a58]">
                    Cleanup will never delete below this number of checked local copies.
                  </p>
                </div>
              </div>
            </div>

            {/* Online Safe Copy + Email Alerts */}
            <div className="space-y-3 border-t border-[#f0e6e5] pt-5">
              <div className="flex items-center justify-between gap-4 rounded-lg border border-[#f0e6e5] p-3.5">
                <div>
                  <p className="text-sm font-semibold text-[#5a0000]">
                    Online Safe Copy
                  </p>
                  <p className="text-xs text-[#5a413d]">
                    {settingsStatus?.offsite_configured
                      ? `Uploads each backup automatically to ${settingsStatus.offsite_bucket || "online storage"}.`
                      : "Not configured on the server yet. Contact technical support to enable online copies."}
                  </p>
                </div>
                <button
                  type="button"
                  role="switch"
                  disabled={!settingsStatus?.offsite_configured}
                  aria-checked={offsiteEnabled}
                  onClick={() => setOffsiteEnabled((v) => !v)}
                  className={`relative inline-flex h-6 w-11 shrink-0 rounded-full transition-colors disabled:opacity-40 ${
                    offsiteEnabled && settingsStatus?.offsite_configured
                      ? "bg-[#800000] cursor-pointer"
                      : "bg-[#dcc6c4] cursor-not-allowed"
                  }`}
                >
                  <span
                    className={`inline-block h-5 w-5 transform rounded-full bg-white shadow transition-transform mt-0.5 ${
                      offsiteEnabled && settingsStatus?.offsite_configured
                        ? "translate-x-5"
                        : "translate-x-0.5"
                    }`}
                  />
                </button>
              </div>

              <div className="rounded-lg border border-[#f0e6e5] p-3.5 space-y-3">
                <div className="flex items-center justify-between gap-4">
                  <div>
                    <p className="text-sm font-semibold text-[#5a0000]">
                      Email Alerts
                    </p>
                    <p className="text-xs text-[#5a413d]">
                      Send an alert if a backup fails, becomes overdue, or disk space runs low.
                    </p>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={alertEmailEnabled}
                    onClick={() => setAlertEmailEnabled((v) => !v)}
                    className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full transition-colors ${
                      alertEmailEnabled ? "bg-[#800000]" : "bg-[#dcc6c4]"
                    }`}
                  >
                    <span
                      className={`inline-block h-5 w-5 transform rounded-full bg-white shadow transition-transform mt-0.5 ${
                        alertEmailEnabled ? "translate-x-5" : "translate-x-0.5"
                      }`}
                    />
                  </button>
                </div>

                <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
                  <div className="flex-1">
                    <label
                      htmlFor="alert-stale-hours"
                      className="block text-xs font-semibold text-[#5a0000]"
                    >
                      Warn if no backup after (hours)
                    </label>
                    <input
                      id="alert-stale-hours"
                      type="number"
                      min={6}
                      max={168}
                      required
                      value={alertStaleHours}
                      onChange={(e) => setAlertStaleHours(Number(e.target.value))}
                      className="mt-1 w-full max-w-[180px] rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
                    />
                  </div>
                  <button
                    type="button"
                    disabled={busyAction !== null}
                    onClick={() => void handleSendTestAlert()}
                    className="inline-flex items-center justify-center gap-1.5 rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#f0e0df] disabled:opacity-50"
                  >
                    <Mail className="h-3.5 w-3.5" strokeWidth={1.8} />
                    <span>
                      {busyAction === "test-alert" ? "Sending..." : "Send Test Alert"}
                    </span>
                  </button>
                </div>
              </div>
            </div>

            <div className="flex justify-end pt-2">
              <button
                type="submit"
                disabled={busyAction !== null || loading}
                className="btn-hover-fx rounded-lg bg-[#800000] px-5 py-2.5 text-sm font-semibold text-white hover:bg-[#5a0000] disabled:opacity-60"
              >
                {busyAction === "settings" ? "Saving..." : "Save Settings"}
              </button>
            </div>
          </form>

          {/* Read-only Offline Recovery Key Reminder */}
          <aside className="rounded-xl border border-[#dcc6c4] bg-[#fcf8f7] p-6 shadow-2xs space-y-4 self-start">
            <div className="flex items-center gap-2.5">
              <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#f0e0df] text-[#5a0000]">
                <KeyRound className="h-4 w-4" strokeWidth={1.8} />
              </div>
              <h3 className="font-serif text-base font-bold text-[#5a0000]">
                Offline Recovery Key
              </h3>
            </div>

            <div className="rounded-lg border border-[#f0e6e5] bg-white p-3.5 space-y-2 text-xs">
              <p className="font-semibold text-[#5a0000]">Status</p>
              <p
                className={`font-semibold ${
                  settingsStatus?.encryption_configured
                    ? "text-emerald-700"
                    : "text-[#800000]"
                }`}
              >
                {settingsStatus?.encryption_configured
                  ? "Configured and locking backups"
                  : "Not configured on server"}
              </p>

              <p className="pt-2 font-semibold text-[#5a0000]">Key Fingerprint</p>
              <p className="rounded bg-[#faf4f3] px-2.5 py-1.5 font-mono text-[11px] break-all text-[#5a413d]">
                {settingsStatus?.key_fingerprint || "Not available"}
              </p>
            </div>

            <p className="text-xs leading-relaxed text-[#5a413d]">
              For security, the full recovery key is never displayed on this screen. Keep your printed or sealed offline copy in a locked council safe so backups can still be opened even if this server is replaced.
            </p>
            {settings?.updated_at && (
              <p className="text-[11px] text-[#8a5a58]">
                Settings last saved: {formatColomboDateTime(settings.updated_at)}
              </p>
            )}
          </aside>
        </div>
      )}

      {/* Tab 3: System Health */}
      {activeTab === "health" && (
        <div className="rounded-xl border border-[#f0e6e5] bg-white p-6 shadow-[0_2px_10px_rgba(90,0,0,0.06)] space-y-5">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h3 className="font-serif text-base font-bold text-[#5a0000]">
                System Health Checklist
              </h3>
              <p className="text-xs text-[#8a5a58]">
                {health?.checked_at
                  ? `Last checked: ${formatColomboDateTime(health.checked_at)} (Sri Lanka time)`
                  : "Checking portal services..."}
              </p>
            </div>
            <button
              type="button"
              disabled={busyAction !== null}
              onClick={() => void handleCheckHealth()}
              className="inline-flex items-center gap-2 self-start rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] disabled:opacity-60 sm:self-auto"
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${busyAction === "health" ? "animate-spin" : ""}`}
                strokeWidth={1.8}
              />
              <span>Check Backup Health</span>
            </button>
          </div>

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {healthItems.map((item) => {
              const Icon = item.icon;
              const isWarn = Boolean(item.warn);
              return (
                <div
                  key={item.label}
                  className="flex items-start justify-between gap-3 rounded-xl border border-[#f0e6e5] bg-[#fcf8f7] p-4"
                >
                  <div className="flex items-start gap-3 min-w-0">
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-white border border-[#dcc6c4] text-[#5a0000]">
                      <Icon className="h-4 w-4" strokeWidth={1.8} />
                    </div>
                    <div className="min-w-0">
                      <p className="text-sm font-semibold text-[#5a0000]">
                        {item.label}
                      </p>
                      <p className="mt-0.5 text-xs text-[#5a413d] break-words">
                        {item.detail}
                      </p>
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5 text-xs font-semibold">
                    {item.ok ? (
                      <>
                        <CheckCircle2 className="h-4 w-4 text-emerald-700" strokeWidth={1.8} />
                        <span className="text-emerald-800">{item.value}</span>
                      </>
                    ) : isWarn ? (
                      <>
                        <AlertTriangle className="h-4 w-4 text-[#b45309]" strokeWidth={1.8} />
                        <span className="text-[#78350f]">{item.value}</span>
                      </>
                    ) : (
                      <>
                        <XCircle className="h-4 w-4 text-[#800000]" strokeWidth={1.8} />
                        <span className="text-[#800000]">{item.value}</span>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Modals */}
      {downloadTarget && (
        <DownloadBackupModal
          key={downloadTarget.id}
          backup={downloadTarget}
          onClose={() => setDownloadTarget(null)}
          onSuccess={handleDownloadSuccess}
        />
      )}

      {restoreTarget && (
        <RestoreBackupModal
          key={restoreTarget.id}
          backup={restoreTarget}
          isOlderSnapshot={
            maxVerifiedTableCount > 0 &&
            restoreTarget.schema_table_count > 0 &&
            restoreTarget.schema_table_count < maxVerifiedTableCount
          }
          onClose={() => setRestoreTarget(null)}
          onSuccess={handleRestoreSuccess}
        />
      )}

      {deleteTarget && (
        <DeleteBackupModal
          key={deleteTarget.id}
          backup={deleteTarget}
          onClose={() => setDeleteTarget(null)}
          onSuccess={handleDeleteSuccess}
        />
      )}

      {showUploadModal && (
        <UploadBackupModal
          key="upload-backup-modal"
          maxUploadMB={settingsStatus?.max_upload_mb || 500}
          onClose={() => setShowUploadModal(false)}
          onSuccess={handleUploadSuccess}
        />
      )}
    </div>
  );
}
