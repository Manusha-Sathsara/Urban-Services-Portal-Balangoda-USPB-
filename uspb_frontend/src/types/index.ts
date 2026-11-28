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
  role: UserRole;
  school_id?: number | null;
  created_at: string;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface GarbageFeeRecord {
  id: string;
  tax_payer_name: string;
  ward_no: string;
  assessment_no: string;
  amount: number;
  status: "paid" | "pending" | "overdue";
  period: string; // e.g. "2026-Q1"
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
  status: "paid" | "unpaid";
  paymentDate?: string;
  receiptNumber?: string;
  notes?: string;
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
  status: "paid" | "unpaid" | "overdue";
  paymentDate?: string;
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
  paymentStatus: "paid" | "unpaid";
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
  businessTypes: string[];
}

export interface AnnualRecordsResponse {
  year: number;
  availableYears: number[];
  stats: DashboardStats;
  records: AnnualRecordItem[];
  total: number;
}

export interface EnvironmentalCert {
  id: string;
  business_name: string;
  registration_no: string;
  applicant_name: string;
  category: string;
  status: "submitted" | "inspected" | "approved" | "rejected";
  expiry_date?: string;
  created_at: string;
  updated_at: string;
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

export interface ApiResponse<T = unknown> {
  success: boolean;
  message?: string;
  data?: T;
  error?: string;
}
