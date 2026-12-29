"use client";

import { useEffect, useState } from "react";
import {
  AlertTriangle,
  Download,
  Lock,
  RotateCcw,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import backupService from "@/services/backupService";
import {
  BackupDownloadFormat,
  BackupRecord,
  BackupRestoreResult,
} from "@/types";
import {
  extractBackupErrorMessage,
  formatBytes,
  formatColomboDateTime,
  formatTriggerLabel,
} from "@/components/backups/backupFormatters";

interface ModalFrameProps {
  title: string;
  subtitle?: string;
  icon: React.ReactNode;
  onClose: () => void;
  busy?: boolean;
  children: React.ReactNode;
}

function ModalFrame({
  title,
  subtitle,
  icon,
  onClose,
  busy = false,
  children,
}: ModalFrameProps) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !busy) {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [busy, onClose]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-4"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
    >
      <div className="w-full max-w-lg rounded-xl border border-[#dcc6c4] bg-white shadow-2xl">
        <div className="flex items-start justify-between gap-3 border-b border-[#f0e6e5] px-6 py-4">
          <div className="flex items-start gap-3">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[#f0e0df] text-[#5a0000]">
              {icon}
            </div>
            <div>
              <h3 className="font-serif text-base font-bold text-[#5a0000] leading-snug">
                {title}
              </h3>
              {subtitle && (
                <p className="mt-0.5 text-xs text-[#8a5a58]">{subtitle}</p>
              )}
            </div>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            aria-label="Close dialog"
            className="rounded-lg p-1.5 text-[#8a5a58] hover:bg-[#faf4f3] hover:text-[#5a0000] disabled:opacity-40"
          >
            <X className="h-4 w-4" strokeWidth={1.8} />
          </button>
        </div>
        <div className="p-6">{children}</div>
      </div>
    </div>
  );
}

interface DownloadBackupModalProps {
  backup: BackupRecord;
  onClose: () => void;
  onSuccess: (filename: string, format: BackupDownloadFormat) => void;
}

export function DownloadBackupModal({
  backup,
  onClose,
  onSuccess,
}: DownloadBackupModalProps) {
  const [password, setPassword] = useState("");
  const [format, setFormat] = useState<BackupDownloadFormat>("encrypted");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!password) {
      setError("Please enter your admin password to confirm this download.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const filename = await backupService.downloadBackup(
        backup.id,
        { password, format },
        backup.filename
      );
      onSuccess(filename, format);
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not download backup file.");
      setError(msg);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <ModalFrame
      title="Download Safe Copy"
      subtitle={`${formatColomboDateTime(backup.created_at)} (Sri Lanka time)`}
      icon={<Download className="h-4 w-4" strokeWidth={1.8} />}
      onClose={onClose}
      busy={submitting}
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="rounded-lg border border-[#f0e6e5] bg-[#faf4f3] px-3.5 py-2.5 text-xs text-[#5a413d]">
          <span className="font-semibold text-[#5a0000]">Selected backup:</span>{" "}
          {formatTriggerLabel(backup.trigger_type)} copy, {formatBytes(backup.enc_size_bytes)}
        </div>

        <fieldset className="space-y-2.5">
          <legend className="text-xs font-semibold text-[#5a0000]">
            Choose File Type
          </legend>

          <label
            className={`flex cursor-pointer items-start gap-3 rounded-lg border p-3.5 text-xs transition-colors ${
              format === "encrypted"
                ? "border-[#800000] bg-[#fcf8f7]"
                : "border-[#dcc6c4] bg-white hover:bg-[#faf4f3]"
            }`}
          >
            <input
              type="radio"
              name="download-format"
              value="encrypted"
              checked={format === "encrypted"}
              onChange={() => setFormat("encrypted")}
              className="mt-0.5 accent-[#800000]"
            />
            <div>
              <p className="font-semibold text-[#5a0000]">
                Encrypted Safe Copy — Recommended
              </p>
              <p className="mt-0.5 text-[#5a413d]">
                Protected with the council recovery key. Safe to store on an office drive or USB disk.
              </p>
            </div>
          </label>

          <label
            className={`flex cursor-pointer items-start gap-3 rounded-lg border p-3.5 text-xs transition-colors ${
              format === "decrypted"
                ? "border-[#b45309] bg-[#fff8e1]"
                : "border-[#dcc6c4] bg-white hover:bg-[#faf4f3]"
            }`}
          >
            <input
              type="radio"
              name="download-format"
              value="decrypted"
              checked={format === "decrypted"}
              onChange={() => setFormat("decrypted")}
              className="mt-0.5 accent-[#b45309]"
            />
            <div>
              <p className="font-semibold text-[#78350f]">
                Decrypted Database Dump — Sensitive
              </p>
              <p className="mt-0.5 text-[#5a3a00]">
                Contains readable portal data with no lock protection. Only download when urgently needed and delete after use.
              </p>
            </div>
          </label>
        </fieldset>

        <div>
          <label
            htmlFor="download-admin-password"
            className="block text-xs font-semibold text-[#5a0000]"
          >
            Confirm Your Admin Password
          </label>
          <input
            id="download-admin-password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Enter your password"
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>

        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs font-medium text-[#800000]">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#faf4f3] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] disabled:opacity-60"
          >
            {submitting
              ? "Preparing file..."
              : format === "encrypted"
              ? "Download Safe Copy"
              : "Download Unlocked File"}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}

interface RestoreBackupModalProps {
  backup: BackupRecord;
  isOlderSnapshot: boolean;
  onClose: () => void;
  onSuccess: (result: BackupRestoreResult) => void;
}

export function RestoreBackupModal({
  backup,
  isOlderSnapshot,
  onClose,
  onSuccess,
}: RestoreBackupModalProps) {
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [acknowledgeDowntime, setAcknowledgeDowntime] = useState(false);
  const [showUpgradeOption, setShowUpgradeOption] = useState(isOlderSnapshot);
  const [upgradeSchema, setUpgradeSchema] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const canSubmit =
    password.length > 0 &&
    confirmation === "RESTORE" &&
    acknowledgeDowntime &&
    !submitting;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (confirmation !== "RESTORE") {
      setError('Please type "RESTORE" in capital letters to confirm.');
      return;
    }
    if (!acknowledgeDowntime) {
      setError("Please tick the box acknowledging the brief portal pause.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const result = await backupService.restoreBackup(backup.id, {
        password,
        confirmation,
        acknowledge_downtime: acknowledgeDowntime,
        upgrade_schema: upgradeSchema,
      });
      onSuccess(result);
    } catch (err) {
      const msg = await extractBackupErrorMessage(
        err,
        "Restore could not be completed. Your current data was not lost."
      );
      if (msg.toLowerCase().includes("upgrade_schema") || msg.toLowerCase().includes("older")) {
        setShowUpgradeOption(true);
        setError(
          "This backup was created on an older version of the portal database. Tick the upgrade checkbox below and try again to update it safely after restoring."
        );
      } else {
        setError(msg);
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <ModalFrame
      title="Restore From This Backup"
      subtitle={`${formatColomboDateTime(backup.created_at)} (Sri Lanka time)`}
      icon={<RotateCcw className="h-4 w-4" strokeWidth={1.8} />}
      onClose={onClose}
      busy={submitting}
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="rounded-lg border border-[#fbbf24] bg-[#fff8e1] p-3.5 text-xs text-[#5a3a00] space-y-1.5">
          <div className="flex items-center gap-1.5 font-semibold">
            <AlertTriangle className="h-4 w-4 shrink-0 text-[#b45309]" strokeWidth={1.8} />
            <span>Automatic safety backup included</span>
          </div>
          <p className="leading-relaxed">
            Any records added after {formatColomboDateTime(backup.created_at)} will be replaced
            by this backup — however, they are kept safely inside an automatic safety backup
            created right before restoring begins.
          </p>
          {!backup.local_present && backup.offsite_status === "SYNCED" && (
            <p className="font-medium text-[#78350f]">
              Note: This copy will be fetched from online storage first, so restoring may take a little longer.
            </p>
          )}
        </div>

        <label className="flex cursor-pointer items-start gap-2.5 rounded-lg border border-[#f0e6e5] bg-[#faf4f3] p-3 text-xs text-[#5a413d]">
          <input
            type="checkbox"
            checked={acknowledgeDowntime}
            onChange={(e) => setAcknowledgeDowntime(e.target.checked)}
            className="mt-0.5 accent-[#800000]"
          />
          <span>
            I understand staff cannot use the portal briefly (about 1–2 minutes) while data is being restored.
          </span>
        </label>

        {showUpgradeOption ? (
          <label className="flex cursor-pointer items-start gap-2.5 rounded-lg border border-[#fbbf24] bg-[#fff8e1] p-3 text-xs text-[#5a3a00]">
            <input
              type="checkbox"
              checked={upgradeSchema}
              onChange={(e) => setUpgradeSchema(e.target.checked)}
              className="mt-0.5 accent-[#800000]"
            />
            <span>
              <span className="font-semibold">
                Upgrade restored database to match current portal version
              </span>
              <span className="block mt-0.5">
                Required when restoring an older backup made before a recent portal update.
              </span>
            </span>
          </label>
        ) : (
          <button
            type="button"
            onClick={() => setShowUpgradeOption(true)}
            className="text-[11px] font-medium text-[#8a5a58] underline hover:text-[#5a0000]"
          >
            Restoring a backup from an older portal version?
          </button>
        )}

        <div>
          <label
            htmlFor="restore-confirm-word"
            className="block text-xs font-semibold text-[#5a0000]"
          >
            Type <span className="font-mono">RESTORE</span> to confirm
          </label>
          <input
            id="restore-confirm-word"
            type="text"
            required
            value={confirmation}
            onChange={(e) => setConfirmation(e.target.value)}
            placeholder="RESTORE"
            autoComplete="off"
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 font-mono text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>

        <div>
          <label
            htmlFor="restore-admin-password"
            className="block text-xs font-semibold text-[#5a0000]"
          >
            Confirm Your Admin Password
          </label>
          <input
            id="restore-admin-password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Enter your password"
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>

        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs font-medium text-[#800000]">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#faf4f3] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={!canSubmit}
            className="rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] disabled:opacity-50"
          >
            {submitting ? "Restoring backup..." : "Restore From This Backup"}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}

interface DeleteBackupModalProps {
  backup: BackupRecord;
  onClose: () => void;
  onSuccess: () => void;
}

export function DeleteBackupModal({
  backup,
  onClose,
  onSuccess,
}: DeleteBackupModalProps) {
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!password) {
      setError("Please enter your admin password to remove this local copy.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await backupService.deleteBackup(backup.id, password);
      onSuccess();
    } catch (err) {
      const msg = await extractBackupErrorMessage(err, "Could not remove local backup copy.");
      setError(msg);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <ModalFrame
      title="Remove Local Copy"
      subtitle={`${formatColomboDateTime(backup.created_at)} (Sri Lanka time)`}
      icon={<Trash2 className="h-4 w-4" strokeWidth={1.8} />}
      onClose={onClose}
      busy={submitting}
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="rounded-lg border border-[#f0e6e5] bg-[#faf4f3] px-3.5 py-3 text-xs text-[#5a413d] space-y-1.5">
          <p>
            <span className="font-semibold text-[#5a0000]">File size on server:</span>{" "}
            {formatBytes(backup.enc_size_bytes)}
          </p>
          <p className="leading-relaxed">
            Removes local server copy only. Online copy (if synced) expires automatically via the Cloudflare R2 lifecycle rule.
          </p>
        </div>

        <div>
          <label
            htmlFor="delete-admin-password"
            className="block text-xs font-semibold text-[#5a0000]"
          >
            Confirm Your Admin Password
          </label>
          <input
            id="delete-admin-password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="Enter your password"
            className="mt-1 w-full rounded-lg border border-[#dcc6c4] px-3 py-2 text-sm focus:border-[#800000] focus:outline-none"
          />
        </div>

        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs font-medium text-[#800000]">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#faf4f3] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={submitting}
            className="rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] disabled:opacity-60"
          >
            {submitting ? "Removing..." : "Remove Local Copy"}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}

interface UploadBackupModalProps {
  maxUploadMB: number;
  onClose: () => void;
  onSuccess: (record: BackupRecord) => void;
}

export function UploadBackupModal({
  maxUploadMB,
  onClose,
  onSuccess,
}: UploadBackupModalProps) {
  const [file, setFile] = useState<File | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setError(null);
    const chosen = e.target.files?.[0] || null;
    if (!chosen) {
      setFile(null);
      return;
    }
    if (!chosen.name.toLowerCase().endsWith(".uspb.enc")) {
      setFile(null);
      setError("Please select a backup file ending in .uspb.enc.");
      return;
    }
    const maxBytes = maxUploadMB * 1024 * 1024;
    if (chosen.size > maxBytes) {
      setFile(null);
      setError(`This file is larger than the ${maxUploadMB} MB upload limit.`);
      return;
    }
    if (chosen.size === 0) {
      setFile(null);
      setError("This file is empty. Please choose a valid backup file.");
      return;
    }
    setFile(chosen);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!file) {
      setError("Please choose a .uspb.enc backup file first.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const record = await backupService.uploadBackup(file);
      onSuccess(record);
    } catch (err) {
      const msg = await extractBackupErrorMessage(
        err,
        "Could not upload this backup file. Check that it matches this portal's recovery key and is not damaged."
      );
      setError(msg);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <ModalFrame
      title="Upload Backup File"
      subtitle="Restore or verify a saved safe copy from your computer or USB drive."
      icon={<Upload className="h-4 w-4" strokeWidth={1.8} />}
      onClose={onClose}
      busy={submitting}
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="rounded-lg border border-dashed border-[#dcc6c4] bg-[#fcf8f7] p-5 text-center space-y-3">
          <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-full bg-[#f0e0df] text-[#5a0000]">
            <Lock className="h-4 w-4" strokeWidth={1.8} />
          </div>
          <div className="space-y-1">
            <p className="text-xs font-semibold text-[#5a0000]">
              Choose a protected backup file (.uspb.enc)
            </p>
            <p className="text-[11px] text-[#8a5a58]">
              Maximum size: {maxUploadMB} MB. The file is checked automatically using the council recovery key before it appears in your list.
            </p>
          </div>
          <input
            type="file"
            accept=".enc,.uspb.enc"
            onChange={handleFileChange}
            disabled={submitting}
            className="mx-auto block w-full max-w-xs cursor-pointer text-xs text-[#5a413d] file:mr-3 file:cursor-pointer file:rounded-lg file:border file:border-[#dcc6c4] file:bg-white file:px-3 file:py-1.5 file:text-xs file:font-semibold file:text-[#5a0000] hover:file:bg-[#f0e0df]"
          />
          {file && (
            <p className="rounded-md bg-white px-3 py-1.5 text-xs font-medium text-emerald-800 border border-emerald-200 inline-block">
              Selected: {file.name} ({formatBytes(file.size)})
            </p>
          )}
        </div>

        {error && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs font-medium text-[#800000]">
            {error}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="rounded-lg border border-[#dcc6c4] bg-white px-4 py-2 text-xs font-semibold text-[#5a0000] hover:bg-[#faf4f3] disabled:opacity-50"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={submitting || !file}
            className="rounded-lg bg-[#800000] px-4 py-2 text-xs font-semibold text-white hover:bg-[#5a0000] disabled:opacity-50"
          >
            {submitting ? "Uploading & checking..." : "Upload & Check Backup"}
          </button>
        </div>
      </form>
    </ModalFrame>
  );
}
