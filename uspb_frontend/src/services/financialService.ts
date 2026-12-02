import api from "@/lib/api";

export interface FinancialReportSummary {
  total_weight_kg: number;
  total_points_earned: number;
  student_redeemed_lkr: number;
  school_payouts_lkr: number;
  participating_schools: number;
  completed_school_payouts: number;
}

export interface SchoolFinancialRow {
  school_id: number;
  school_code: string;
  school_name: string;
  active_students: number;
  total_weight_kg: number;
  total_points_earned: number;
  student_redeemed_lkr: number;
  school_paid_lkr: number;
  outstanding_lkr: number;
}

export interface CategoryFinancialRow {
  category_id: number;
  category_name: string;
  unit: string;
  total_weight_kg: number;
  total_points: number;
}

export interface SchoolPayoutRecord {
  id: number;
  school_id: number;
  school_name: string;
  school_code: string;
  amount_lkr: number;
  payment_method: "cheque" | "bank_transfer" | "cash" | "eco_grant";
  reference_no: string;
  notes: string;
  status: "paid" | "reversed";
  recorded_by: number;
  reversed_by?: number;
  reversal_reason?: string;
  reversed_at?: string;
  paid_at: string;
}

export interface FinancialReportData {
  summary: FinancialReportSummary;
  schools: SchoolFinancialRow[];
  categories: CategoryFinancialRow[];
  school_payouts: SchoolPayoutRecord[];
}

export interface CreateSchoolPayoutInput {
  school_id: number;
  amount_lkr: number;
  payment_method: "cheque" | "bank_transfer" | "cash" | "eco_grant";
  reference_no: string;
  notes: string;
}

export const financialService = {
  async getFinancialReport(params?: {
    school_id?: number;
    start_date?: string;
    end_date?: string;
  }): Promise<FinancialReportData> {
    const query = new URLSearchParams();
    if (params?.school_id) query.set("school_id", String(params.school_id));
    if (params?.start_date) query.set("start_date", params.start_date);
    if (params?.end_date) query.set("end_date", params.end_date);
    const qs = query.toString();
    const res = await api.get(`/school-rewards/financial-report${qs ? `?${qs}` : ""}`);
    return res.data.data;
  },

  async createSchoolPayout(payload: CreateSchoolPayoutInput): Promise<SchoolPayoutRecord> {
    const res = await api.post("/school-rewards/school-payouts", payload);
    return res.data.data;
  },

  async reverseSchoolPayout(payoutId: number, reason: string): Promise<void> {
    await api.post(`/school-rewards/school-payouts/${payoutId}/reverse`, { reason });
  },
};

export default financialService;
