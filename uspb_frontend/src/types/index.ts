// USPB Core Domain Models matching Go Backend Structs

export type UserRole =
  | "ADMIN"
  | "FEE_OFFICER"
  | "ENV_OFFICER"
  | "GARBAGE_SUPERVISOR"
  | "TEACHER";

export interface User {
  id: number;
  name: string;
  username: string;
  email: string;
  phone: string;
  role: UserRole;
  school_id?: number | null;
  is_active: boolean;
  must_change_password: boolean;
  locked_until?: string | null;
  created_at: string;
  updated_at?: string;
}

export interface AuthResponse {
  user: User;
  csrf_token?: string;
}

export interface AuditLog {
  id: number;
  actor_user_id?: number | null;
  action: string;
  target_type: string;
  target_id: string;
  ip_address: string;
  metadata: Record<string, unknown>;
  created_at: string;
}

export interface AuditLogPage {
  logs: AuditLog[];
  total: number;
  page: number;
  limit: number;
}

export interface School {
  id: number;
  name: string;
  code: string;
  address: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface ActiveSession {
  id: string;
  user_id: number;
  username: string;
  role: UserRole;
  user_agent: string;
  ip_address: string;
  created_at: string;
  expires_at: string;
}

export interface CreateUserInput {
  name: string;
  username: string;
  email?: string;
  phone?: string;
  temporary_password: string;
  role: UserRole;
  school_id?: number | null;
}

export interface UpdateUserInput {
  name?: string;
  username?: string;
  email?: string;
  phone?: string;
  role?: UserRole;
  school_id?: number | null;
  is_active?: boolean;
}

export interface GarbageFeeRecord {
  id: string;
  tax_payer_name: string;
  ward_no: string;
  assessment_no: string;
  amount: number;
  status: "paid" | "pending" | "overdue";
  period: string;
  paid_at?: string;
  created_at: string;
}

// Full Garbage Fee Management Domain Models
export interface Business {
  id: string;
  registrationNumber: string;
  businessName: string;
  ownerName: string;
  ownerIdNumber?: string;
  businessType: string;
  categorySinhalaName?: string;
  categoryId?: number;
  price?: number;
  ward?: string;
  address: string;
  contactNumber: string;
  status: "active" | "inactive";
  createdAt: string;
  updatedAt?: string;
}

export interface PaymentRecord {
  id: string;
  businessId: string;
  businessName: string;
  registrationNumber: string;
  businessType: string;
  feeYear: number;
  amount: number;
  status: "paid" | "unpaid" | "reversed";
  paymentDate?: string;
  receiptNumber?: string;
  notes?: string;
  feeOverrideReason?: string;
  isReversed?: boolean;
  reversedAt?: string;
  reversalReason?: string;
  createdAt?: string;
  updatedAt: string;
}

export interface DashboardStats {
  totalBusinesses: number;
  paidBusinesses: number;
  unpaidBusinesses: number;
  totalCollected: number;
  totalExpected?: number;
  collectionRate?: number;
}

export interface BusinessFeeRecord {
  id: string;
  businessId?: string;
  registrationNumber?: string;
  businessName: string;
  ownerName?: string;
  ownerIdNumber?: string;
  businessType?: string;
  categorySinhalaName?: string;
  categoryId?: number;
  address?: string;
  contactNumber?: string;
  ward: string;
  feeYear: number;
  feeAmount: number;
  status: "paid" | "unpaid" | "overdue" | "reversed";
  paymentDate?: string;
  receiptNumber?: string;
}

export interface AnnualRecordItem {
  businessId: string;
  registrationNumber: string;
  businessName: string;
  ownerName: string;
  ownerIdNumber?: string;
  address: string;
  contactNumber: string;
  businessType: string;
  categorySinhalaName?: string;
  feeYear: number;
  amount: number;
  paymentStatus: "paid" | "unpaid" | "overdue" | "reversed";
  paymentDate?: string;
  businessStatus: "active" | "inactive";
  receiptNumber?: string;
  notes?: string;
}

export interface DashboardResponse {
  year: number;
  availableYears: number[];
  stats: DashboardStats;
  records: BusinessFeeRecord[];
  total?: number;
  page?: number;
  limit?: number;
  businessTypes: string[];
}

export interface AnnualRecordsResponse {
  year: number;
  availableYears: number[];
  stats: DashboardStats;
  records: AnnualRecordItem[];
  total: number;
  page?: number;
  limit?: number;
}

export type EnvCertStatus =
  | "PENDING"
  | "UNDER_INSPECTION"
  | "APPROVED"
  | "REJECTED"
  | "EXPIRED";

export interface EnvironmentalCert {
  id: number;
  registration_no: string;
  business_name: string;
  business_name_si?: string | null;
  owner_name: string;
  owner_name_si?: string | null;
  owner_nic: string;
  contact_phone: string;
  contact_email?: string | null;
  address: string;
  address_si?: string | null;
  ward_no?: string | null;
  business_category: string;
  business_category_si?: string | null;
  special_conditions_si?: string | null;
  status: EnvCertStatus;
  validity_years: number;
  issued_date?: string | null;
  expiry_date?: string | null;
  inspection_notes?: string | null;
  inspection_date?: string | null;
  inspected_by?: number | null;
  rejection_reason?: string | null;
  renewal_count: number;
  is_renewal_due: boolean;
  is_expired?: boolean;
  created_by?: number | null;
  updated_by?: number | null;
  created_at: string;
  updated_at: string;
}

export interface EnvCertRenewal {
  id: number;
  cert_id: number;
  certificate_no: string;
  previous_issued_date?: string | null;
  previous_expiry_date?: string | null;
  new_issued_date: string;
  new_expiry_date: string;
  validity_years: number;
  notes?: string | null;
  renewed_by?: number | null;
  created_at: string;
}

export interface EnvCertStats {
  total_applications: number;
  pending_count: number;
  inspecting_count: number;
  approved_active: number;
  expiring_soon_count: number;
  expired_count: number;
  rejected_count: number;
}

export interface EnvCertListResponse {
  records: EnvironmentalCert[];
  total: number;
  page: number;
  limit: number;
  stats?: EnvCertStats;
}

export interface EnvCertRenewalListResponse {
  records: EnvCertRenewal[];
  total: number;
  page: number;
  limit: number;
}

export interface ExpiryCheckResult {
  expired_count: number;
  checked_date: string;
}

export interface CreateEnvCertInput {
  business_name: string;
  business_name_si?: string;
  owner_name: string;
  owner_name_si?: string;
  owner_nic: string;
  contact_phone: string;
  contact_email?: string;
  address: string;
  address_si?: string;
  ward_no?: string;
  business_category: string;
  business_category_si?: string;
  special_conditions_si?: string;
  validity_years?: number;
}

export interface UpdateEnvCertInput {
  business_name?: string;
  business_name_si?: string;
  owner_name?: string;
  owner_name_si?: string;
  owner_nic?: string;
  contact_phone?: string;
  contact_email?: string;
  address?: string;
  address_si?: string;
  ward_no?: string;
  business_category?: string;
  business_category_si?: string;
  special_conditions_si?: string;
}

export interface UpdateEnvCertStatusInput {
  status: EnvCertStatus;
  inspection_notes?: string;
  rejection_reason?: string;
  validity_years?: number;
}

export interface RenewEnvCertInput {
  validity_years: number;
  notes?: string;
}

export interface SchoolReward {
  id: string;
  school_name: string;
  waste_type: "plastic" | "paper" | "electronic" | "organic";
  quantity_kg: number;
  points_earned: number;
  recorded_by: string;
  created_at: string;
}

export interface School {
  id: number;
  school_name: string;
  school_code: string;
  address: string;
  contact_number: string;
  status: "active" | "inactive";
  created_at: string;
  updated_at: string;
  student_count?: number | null;
}

export interface CreateSchoolDto {
  school_name: string;
  school_code: string;
  address: string;
  contact_number: string;
  status?: "active" | "inactive";
}

export interface UpdateSchoolDto {
  school_name: string;
  school_code: string;
  address: string;
  contact_number: string;
  status: "active" | "inactive";
}

export interface SchoolListResult {
  schools: School[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface SchoolStats {
  total_registered: number;
  active_schools: number;
  inactive_schools: number;
  program_coverage: number;
}

export interface ApiResponse<T = unknown> {
  success: boolean;
  message?: string;
  data?: T;
  error?: string;
}

// Waste Category Management Domain Models
export interface WasteCategory {
  id: number;
  name: string;
  description: string;
  measurement_unit: string;
  current_points_per_unit: number;
  status: "active" | "inactive";
  created_at: string;
  updated_at: string;
  total_collections?: number;
}

export interface CategoryRateHistory {
  id: number;
  category_id: number;
  points_per_unit: number;
  effective_from: string;
  effective_to?: string | null;
  reason: string;
  changed_by: string;
  created_at: string;
}

export interface CreateCategoryDto {
  name: string;
  description: string;
  measurement_unit: string;
  points_per_unit: number;
  status?: "active" | "inactive";
}

export interface UpdateCategoryDto {
  name: string;
  description: string;
  measurement_unit: string;
  status: "active" | "inactive";
}

export interface UpdateRateDto {
  points_per_unit: number;
  reason: string;
}

export interface CategoryListResult {
  categories: WasteCategory[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface CategoryStats {
  total_categories: number;
  active_categories: number;
  inactive_categories: number;
  average_rate: number;
}

// Badge Management Domain Models
export interface BadgeDefinition {
  id: number;
  name: string;
  description: string;
  icon_name: string;
  milestone_threshold: number;
  eligibility_metric: "lifetime_earned" | "available_points";
  status: "active" | "inactive";
  created_at: string;
  updated_at: string;
  award_count: number;
}

export interface BadgeThresholdHistory {
  id: number;
  badge_id: number;
  milestone_threshold: number;
  eligibility_metric: "lifetime_earned" | "available_points";
  effective_from: string;
  effective_to?: string | null;
  reason: string;
  changed_by: string;
  created_at: string;
}

export interface StudentEligibility {
  student_id: number;
  student_identifier: string;
  student_name: string;
  school_id: number;
  school_name: string;
  grade: string;
  badge_id: number;
  badge_name: string;
  badge_icon: string;
  milestone_threshold: number;
  eligibility_metric: "lifetime_earned" | "available_points";
  qualifying_points: number;
  is_eligible: boolean;
  is_awarded: boolean;
  award_id?: number | null;
  award_reference?: string | null;
  award_date?: string | null;
}

export interface StudentBadgeAward {
  id: number;
  award_reference: string;
  student_id: number;
  student_name: string;
  student_identifier: string;
  school_id: number;
  school_name: string;
  grade: string;
  badge_id: number;
  badge_name: string;
  badge_icon: string;
  qualifying_points: number;
  threshold_at_award: number;
  award_date: string;
  awarded_by: string;
  notes: string;
  status: "awarded" | "revoked";
  created_at: string;
  updated_at: string;
}

export interface BadgeStats {
  total_badges: number;
  active_badges: number;
  inactive_badges: number;
  total_awards: number;
}

export interface CreateBadgeDto {
  name: string;
  description: string;
  icon_name: string;
  milestone_threshold: number;
  eligibility_metric: "lifetime_earned" | "available_points";
  status?: "active" | "inactive";
}

export interface UpdateBadgeDto {
  name: string;
  description: string;
  icon_name: string;
  status: "active" | "inactive";
}

export interface UpdateThresholdDto {
  milestone_threshold: number;
  eligibility_metric: "lifetime_earned" | "available_points";
  reason: string;
}

export interface CreateAwardDto {
  student_id: number;
  badge_id: number;
  award_date?: string;
  notes?: string;
}

export interface UpdateAwardStatusDto {
  status: "awarded" | "revoked";
  reason?: string;
  notes?: string;
}

export interface TakeBackAwardDto {
  award_id?: number;
  student_id?: number;
  badge_id?: number;
  reason: string;
  hard_delete?: boolean;
}

export interface BadgeListResult {
  badges: BadgeDefinition[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface EligibilityListResult {
  records: StudentEligibility[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface AwardListResult {
  awards: StudentBadgeAward[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

// ==========================================
// FINANCIAL REPORTS MODULE TYPES
// ==========================================

export interface PaymentMethodBreakdown {
  method: PaymentMethod;
  method_label: string;
  count: number;
  total_amount_lkr: number;
  percentage: number;
}

export interface FinancialStats {
  total_points_earned: number;
  total_points_redeemed: number;
  total_cash_disbursed_lkr: number;
  completed_payouts_count: number;
  total_collected_kg: number;
  settled_schools_count: number;
  total_participating_schools: number;
  payment_methods_summary?: PaymentMethodBreakdown[];
  // Legacy / contextual metrics
  total_recycled_value_lkr?: number;
  total_points_liability?: number;
  total_disbursed_lkr?: number;
  outstanding_balance_lkr?: number;
  landfill_savings_lkr?: number;
}

export type SettlementStatus = "settled" | "partial" | "pending";

export interface SchoolFinancialStatement {
  school_id: number;
  school_code: string;
  school_name: string;
  contact_number: string;
  principal_name: string;
  total_collections_kg: number;
  total_points_earned: number;
  total_value_lkr: number;
  total_disbursed_lkr: number;
  pending_balance_lkr: number;
  settlement_status: SettlementStatus;
  last_collection_date?: string | null;
  last_disbursement_date?: string | null;
}

export interface CategoryValuation {
  category_id: number;
  category_name: string;
  measurement_unit: string;
  current_rate: number;
  total_weight_kg: number;
  total_value_lkr: number;
  volume_share_percentage: number;
  value_share_percentage: number;
}

export type PaymentMethod = "bank_transfer" | "cheque" | "eco_grant" | "cash_voucher";
export type DisbursementStatus = "pending" | "approved" | "disbursed" | "rejected";

export interface DisbursementRecord {
  id: number;
  voucher_reference: string;
  school_id: number;
  school_name: string;
  school_code: string;
  points_redeemed: number;
  amount_lkr: number;
  payment_method: PaymentMethod;
  disbursement_date: string;
  status: DisbursementStatus;
  authorized_by: string;
  notes?: string;
  created_at: string;
  updated_at: string;
}

export interface CreateDisbursementDto {
  school_id: number;
  points_to_redeem: number;
  amount_lkr: number;
  payment_method: PaymentMethod;
  disbursement_date?: string;
  notes?: string;
}

export interface FinancialFilterParams {
  school_id?: number;
  status?: string;
  start_date?: string;
  end_date?: string;
  report_type?: string;
  search?: string;
  page?: number;
  limit?: number;
}

export interface SchoolFinancialListResult {
  records: SchoolFinancialStatement[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface DisbursementListResult {
  disbursements: DisbursementRecord[];
  total_count: number;
  page: number;
  limit: number;
  total_pages: number;
}

export interface CategoryValuationListResult {
  categories: CategoryValuation[];
  total_weight_kg: number;
  total_value_lkr: number;
}

export interface MonthlyTrendDataPoint {
  month: string;
  month_label: string;
  cash_payout_lkr: number;
  points_redeemed: number;
  waste_collected_kg: number;
  voucher_count: number;
}

export interface FinancialTrendsResult {
  monthly_trends: MonthlyTrendDataPoint[];
  total_cash_payout_lkr: number;
  total_points_redeemed: number;
}

// ==========================================
// BACKUPS & SYSTEM HEALTH MODULE TYPES
// ==========================================

export type BackupTriggerType =
  | "SCHEDULED"
  | "MANUAL"
  | "PRE_RESTORE"
  | "PRE_DEPLOY"
  | "UPLOADED";

export type BackupStatus = "RUNNING" | "VERIFIED" | "FAILED" | "RESTORED";

export type OffsiteStatus =
  | "DISABLED"
  | "PENDING"
  | "SYNCED"
  | "FAILED"
  | "DELETED";

export type HealthSeverity = "CRITICAL" | "WARNING" | "INFO";

export type BackupDownloadFormat = "encrypted" | "decrypted";

export interface BackupSettings {
  id: number;
  schedule_enabled: boolean;
  cron_expr: string;
  daily_keep: number;
  weekly_keep: number;
  monthly_keep: number;
  min_keep: number;
  offsite_enabled: boolean;
  alert_email_enabled: boolean;
  alert_stale_hours: number;
  last_alert_sent_at?: string | null;
  last_alert_key: string;
  updated_by?: number | null;
  updated_at: string;
}

export interface UpdateBackupSettingsInput {
  schedule_enabled?: boolean;
  cron_expr?: string;
  daily_keep?: number;
  weekly_keep?: number;
  monthly_keep?: number;
  min_keep?: number;
  offsite_enabled?: boolean;
  alert_email_enabled?: boolean;
  alert_stale_hours?: number;
}

export interface BackupSettingsStatus {
  encryption_configured: boolean;
  key_fingerprint?: string;
  offsite_configured: boolean;
  offsite_endpoint_host?: string;
  offsite_bucket?: string;
  offsite_prefix?: string;
  alert_email_configured: boolean;
  alert_webhook_configured: boolean;
  pg_dump_available: boolean;
  pg_restore_available: boolean;
  max_upload_mb: number;
  maintenance_active: boolean;
}

export interface BackupSettingsResponse {
  settings: BackupSettings;
  status: BackupSettingsStatus;
}

export interface BackupRecord {
  id: string;
  filename: string;
  trigger_type: BackupTriggerType;
  status: BackupStatus;
  encrypted: boolean;
  key_fingerprint: string;
  plain_size_bytes: number;
  enc_size_bytes: number;
  plain_sha256: string;
  enc_sha256: string;
  includes_files: boolean;
  pg_version: string;
  schema_table_count: number;
  local_present: boolean;
  offsite_status: OffsiteStatus;
  offsite_key: string;
  offsite_attempts: number;
  last_error: string;
  verified_at?: string | null;
  created_by?: number | null;
  created_at: string;
  completed_at?: string | null;
  deleted_at?: string | null;
}

export interface BackupStorageSummary {
  total_count: number;
  local_verified_count: number;
  local_total_bytes: number;
  offsite_synced_count: number;
  offsite_pending_count: number;
  offsite_failed_count: number;
  disk_total_bytes: number;
  disk_used_bytes: number;
  disk_free_bytes: number;
  disk_used_percent: number;
}

export interface BackupListResponse {
  backups: BackupRecord[];
  storage: BackupStorageSummary;
}

export interface HealthWarning {
  code: string;
  severity: HealthSeverity;
  title: string;
  message: string;
}

export interface SystemHealthReport {
  status: "healthy" | "warning" | "critical";
  db_connected: boolean;
  db_ping_latency_ms: number;
  pg_version: string;
  app_uptime_seconds: number;
  memory_alloc_bytes: number;
  memory_sys_bytes: number;
  disk_total_bytes: number;
  disk_used_bytes: number;
  disk_free_bytes: number;
  disk_used_percent: number;
  last_verified_backup_at?: string | null;
  last_backup_age_hours?: number | null;
  local_verified_count: number;
  offsite_configured: boolean;
  offsite_enabled: boolean;
  offsite_endpoint_host?: string;
  offsite_bucket?: string;
  offsite_prefix?: string;
  offsite_pending_count: number;
  offsite_failed_count: number;
  schedule_enabled: boolean;
  cron_expr: string;
  next_scheduled_run?: string | null;
  encryption_configured: boolean;
  key_fingerprint?: string;
  pg_dump_available: boolean;
  pg_restore_available: boolean;
  alert_email_configured: boolean;
  alert_webhook_configured: boolean;
  maintenance_active: boolean;
  checked_at: string;
  warnings: HealthWarning[];
}

export interface BackupCleanupResult {
  deleted: string[];
  deleted_count: number;
  skipped_reason: string;
}

export interface BackupSyncResult {
  synced: number;
  failed: number;
}

export interface BackupRestoreResult {
  backup: BackupRecord;
  files_staging_dir: string;
}

export interface BackupDownloadInput {
  password: string;
  format: BackupDownloadFormat;
}

export interface BackupRestoreInput {
  password: string;
  confirmation: string;
  acknowledge_downtime: boolean;
  upgrade_schema: boolean;
}


