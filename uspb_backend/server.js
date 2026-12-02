/**
 * USPB Backend Development Server
 * Balangoda Urban Council (USPB)
 *
 * Standalone Node.js companion runtime for local testing when Go is not installed.
 * Matches all Go Fiber REST endpoints under /api/v1/garbage-fees/*
 */

const http = require("http");
const url = require("url");

const PORT = process.env.PORT || 8080;

// ── Initial Seed Data ────────────────────────────────────────────────────────
const CATEGORIES = [
  { id: 1, englishName: "Guest Houses", sinhalaName: "ගෙස්ට් හවුස්", price: 6000, formattedPrice: "6,000" },
  { id: 2, englishName: "Hotels", sinhalaName: "හෝටල්", price: 6000, formattedPrice: "6,000" },
  { id: 3, englishName: "Bakeries", sinhalaName: "බේකරි", price: 6500, formattedPrice: "6,500" },
  { id: 4, englishName: "Clothing Stores", sinhalaName: "රෙදි කඩ", price: 6500, formattedPrice: "6,500" },
  { id: 5, englishName: "Rice Shops, Restaurants, Tea & Coffee Shops", sinhalaName: "බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ", price: 3600, formattedPrice: "3,600" },
  { id: 6, englishName: "Dining Establishments", sinhalaName: "භෝජනාගාර", price: 6000, formattedPrice: "6,000" },
  { id: 7, englishName: "Supermarkets", sinhalaName: "සුපිරි වෙළඳසැල්", price: 15600, formattedPrice: "15,600" },
  { id: 8, englishName: "Retail Shops", sinhalaName: "සිල්ලර කඩ", price: 2500, formattedPrice: "2,500" },
  { id: 9, englishName: "Salons & Beauty Parlours", sinhalaName: "සැලූන් / රූපලාවන්යාගාර", price: 3500, formattedPrice: "3,500" },
  { id: 10, englishName: "Rice Mills", sinhalaName: "වී මෝල්", price: 4000, formattedPrice: "4,000" },
  { id: 11, englishName: "Private Tuition Classes", sinhalaName: "පෞද්ගලික පන්ති", price: 10000, formattedPrice: "10,000" },
  { id: 12, englishName: "Wholesale Businesses", sinhalaName: "තොග වෙළෙඳාම", price: 10000, formattedPrice: "10,000" },
  { id: 13, englishName: "Hardware Stores", sinhalaName: "හාඩ්වෙයාර්", price: 10000, formattedPrice: "10,000" },
  { id: 14, englishName: "General / Mixed Trading", sinhalaName: "මිශ්ර වෙළෙඳාම", price: null, formattedPrice: "—" },
  { id: 15, englishName: "Farm Shops", sinhalaName: "ෆාම් ෂොප්", price: null, formattedPrice: "—" },
  { id: 16, englishName: "Footwear Stores", sinhalaName: "පාවහන් අලෙවිය", price: null, formattedPrice: "—" },
  { id: 17, englishName: "Tyre Service Centres", sinhalaName: "ටයර් සර්විස්", price: null, formattedPrice: "—" },
  { id: 18, englishName: "Printing Services", sinhalaName: "මුද්රණ කටයුතු", price: null, formattedPrice: "—" },
  { id: 19, englishName: "Liquor Stores", sinhalaName: "සුරාසැල්", price: null, formattedPrice: "—" },
  { id: 20, englishName: "Vegetable & Fruit Shops", sinhalaName: "එළවළු / පලතුරු අලෙවිය", price: null, formattedPrice: "—" },
  { id: 21, englishName: "Animal Feed Stores", sinhalaName: "සත්ව ආහාර අලෙවිය", price: null, formattedPrice: "—" },
  { id: 22, englishName: "Fancy Goods Stores", sinhalaName: "විසිතුරු භාණ්ඩ", price: null, formattedPrice: "—" },
  { id: 23, englishName: "Betel Leaf Trading", sinhalaName: "බුලත් වෙළෙඳාම", price: null, formattedPrice: "—" },
  { id: 24, englishName: "Lubricant Sales", sinhalaName: "ලිහිසි තෙල්", price: null, formattedPrice: "—" },
  { id: 25, englishName: "Private Hospitals & Laboratories", sinhalaName: "පෞද්ගලික රෝහල් / රසායනාගාර", price: null, formattedPrice: "—" },
  { id: 26, englishName: "General & Life Insurance Businesses", sinhalaName: "සාමාන්ය හා ජීවිත රක්ෂණ ව්යාපාර කටයුතු", price: null, formattedPrice: "—" },
  { id: 27, englishName: "Gem Shops", sinhalaName: "මැණික් කඩ", price: null, formattedPrice: "—" },
  { id: 28, englishName: "Pharmacies", sinhalaName: "බෙහෙත් වෙළඳසැල්", price: null, formattedPrice: "—" },
  { id: 29, englishName: "Stationery Shops", sinhalaName: "ලිපි ද්රව්ය අලෙවිය", price: null, formattedPrice: "—" },
  { id: 30, englishName: "Function Halls", sinhalaName: "උත්සව ශාලා", price: null, formattedPrice: "—" },
  { id: 31, englishName: "Vehicle Repair Services", sinhalaName: "වාහන අලුත්වැඩියා", price: null, formattedPrice: "—" },
  { id: 32, englishName: "Vehicle Spare Parts Stores", sinhalaName: "වාහන අමතර කොටස් විකිණීම", price: null, formattedPrice: "—" },
  { id: 33, englishName: "Photography Studios", sinhalaName: "ස්ටුඩියෝ", price: null, formattedPrice: "—" },
  { id: 34, englishName: "Cattle Slaughterhouses", sinhalaName: "ගව ඝාතකාගාර", price: null, formattedPrice: "—" },
  { id: 35, englishName: "Goat Meat & Beef Shops", sinhalaName: "එළු මස් / ගව මස් විකිණීම", price: null, formattedPrice: "—" },
];

let businesses = [
  { id: "biz-001", registrationNumber: "BAL-BUS-2024-001", businessName: "Balangoda Commercial Hub", ownerName: "Sunil K. Perera", ownerIdNumber: "197812345678", businessType: "General Trade / Retail", categorySinhalaName: "මිශ්ර වෙළෙඳාම", price: 4500, ward: "Ward 01 - Balangoda Town", address: "No. 12, Main Street, Balangoda", contactNumber: "0712345678", status: "active", createdAt: "2024-01-15T00:00:00Z" },
  { id: "biz-002", registrationNumber: "BAL-BUS-2024-002", businessName: "K. G. Perera General Store", ownerName: "Kamala G. Perera", ownerIdNumber: "198256789012", businessType: "Retail Shops", categorySinhalaName: "සිල්ලර කඩ", categoryId: 8, price: 2500, ward: "Ward 03 - Pettigala", address: "No. 34, Temple Road, Balangoda", contactNumber: "0778901234", status: "active", createdAt: "2024-02-20T00:00:00Z" },
  { id: "biz-003", registrationNumber: "BAL-BUS-2024-003", businessName: "Balangoda Bakery & Sweets", ownerName: "Priyantha D. Silva", ownerIdNumber: "198590123456", businessType: "Bakeries", categorySinhalaName: "බේකරි", categoryId: 3, price: 6500, ward: "Ward 02 - Kirindigala", address: "No. 7, New Town Road, Balangoda", contactNumber: "0714567890", status: "active", createdAt: "2024-03-10T00:00:00Z" },
  { id: "biz-004", registrationNumber: "BAL-BUS-2024-004", businessName: "Sunrise Pharmacy (Pvt) Ltd", ownerName: "Dr. Nimal R. Fernando", ownerIdNumber: "197523456789", businessType: "Pharmacies", categorySinhalaName: "බෙහෙත් වෙළඳසැල්", categoryId: 28, price: 3200, ward: "Ward 06 - Hospital Road", address: "No. 56, Hospital Road, Balangoda", contactNumber: "0453456789", status: "active", createdAt: "2024-01-28T00:00:00Z" },
  { id: "biz-005", registrationNumber: "BAL-BUS-2024-005", businessName: "Ratnapura Road Hardware", ownerName: "Lasantha P. Gunasekara", ownerIdNumber: "198934567890", businessType: "Hardware Stores", categorySinhalaName: "හාඩ්වෙයාර්", categoryId: 13, price: 10000, ward: "Ward 04 - Meddekanda", address: "No. 89, Ratnapura Road, Balangoda", contactNumber: "0459012345", status: "active", createdAt: "2024-04-05T00:00:00Z" },
  { id: "biz-006", registrationNumber: "BAL-BUS-2024-006", businessName: "Lanka Textile Emporium", ownerName: "Sandya A. Wijesinghe", ownerIdNumber: "199145678901", businessType: "Clothing Stores", categorySinhalaName: "රෙදි කඩ", categoryId: 4, price: 6500, ward: "Ward 01 - Balangoda Town", address: "No. 23, Market Street, Balangoda", contactNumber: "0769876543", status: "inactive", createdAt: "2024-02-14T00:00:00Z" },
  { id: "biz-007", registrationNumber: "BAL-BUS-2024-007", businessName: "City Supermarket (Pvt) Ltd", ownerName: "Ruwan C. Jayawardena", ownerIdNumber: "198356789012", businessType: "Supermarkets", categorySinhalaName: "සුපිරි වෙළඳසැල්", categoryId: 7, price: 15600, ward: "Ward 12 - New Town", address: "No. 45, New Road, Balangoda", contactNumber: "0712233445", status: "active", createdAt: "2024-01-05T00:00:00Z" },
  { id: "biz-008", registrationNumber: "BAL-BUS-2024-008", businessName: "Green Valley Restaurant", ownerName: "Malkanthi S. Ranasinghe", ownerIdNumber: "198767890123", businessType: "Rice Shops, Restaurants, Tea & Coffee Shops", categorySinhalaName: "බත් කඩ, ආපනශාලා, තේ කඩ, කෝපි කඩ", categoryId: 5, price: 3600, ward: "Ward 03 - Pettigala", address: "No. 18, Court Road, Balangoda", contactNumber: "0783456789", status: "active", createdAt: "2024-03-25T00:00:00Z" },
  { id: "biz-009", registrationNumber: "BAL-BUS-2024-009", businessName: "Balangoda IT Solutions", ownerName: "Kavinda T. Wickramasinghe", ownerIdNumber: "199578901234", businessType: "Printing Services", categorySinhalaName: "මුද්රණ කටයුතු", categoryId: 18, price: 2400, ward: "Ward 07 - Barnes Ratwatte Mawatha", address: "No. 5, Station Road, Balangoda", contactNumber: "0701234567", status: "active", createdAt: "2024-05-12T00:00:00Z" },
  { id: "biz-010", registrationNumber: "BAL-BUS-2024-010", businessName: "Saman Guest Inn", ownerName: "Gamini S. Dissanayake", ownerIdNumber: "197289012345", businessType: "Guest Houses", categorySinhalaName: "ගෙස්ට් හවුස්", categoryId: 1, price: 6000, ward: "Ward 05 - Rassagala Road", address: "No. 3, Rassagala Road, Balangoda", contactNumber: "0452223344", status: "active", createdAt: "2024-01-20T00:00:00Z" },
];

let payments = [
  // 2026
  { id: "PAY-2026-001", businessId: "biz-001", businessName: "Balangoda Commercial Hub", registrationNumber: "BAL-BUS-2024-001", businessType: "General Trade / Retail", feeYear: 2026, amount: 4500, status: "paid", paymentDate: "2026-02-14", receiptNumber: "REC-2026-0841", notes: "Annual fee paid in full via counter cash payment.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-02-14T00:00:00Z" },
  { id: "PAY-2026-002", businessId: "biz-002", businessName: "K. G. Perera General Store", registrationNumber: "BAL-BUS-2024-002", businessType: "Retail Shops", feeYear: 2026, amount: 2500, status: "paid", paymentDate: "2026-01-28", receiptNumber: "REC-2026-0412", notes: "Direct bank transfer payment confirmed.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-28T00:00:00Z" },
  { id: "PAY-2026-003", businessId: "biz-003", businessName: "Balangoda Bakery & Sweets", registrationNumber: "BAL-BUS-2024-003", businessType: "Bakeries", feeYear: 2026, amount: 6500, status: "unpaid", notes: "First payment notice issued in January 2026.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" },
  { id: "PAY-2026-004", businessId: "biz-004", businessName: "Sunrise Pharmacy (Pvt) Ltd", registrationNumber: "BAL-BUS-2024-004", businessType: "Pharmacies", feeYear: 2026, amount: 3200, status: "paid", paymentDate: "2026-03-05", receiptNumber: "REC-2026-1120", notes: "Paid at Urban Council revenue counter.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-03-05T00:00:00Z" },
  { id: "PAY-2026-005", businessId: "biz-005", businessName: "Ratnapura Road Hardware", registrationNumber: "BAL-BUS-2024-005", businessType: "Hardware Stores", feeYear: 2026, amount: 10000, status: "unpaid", notes: "Bill delivered. Awaiting proprietor confirmation.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" },
  { id: "PAY-2026-006", businessId: "biz-006", businessName: "Lanka Textile Emporium", registrationNumber: "BAL-BUS-2024-006", businessType: "Clothing Stores", feeYear: 2026, amount: 6500, status: "unpaid", notes: "Follow-up reminder scheduled for next week.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" },
  { id: "PAY-2026-007", businessId: "biz-007", businessName: "City Supermarket (Pvt) Ltd", registrationNumber: "BAL-BUS-2024-007", businessType: "Supermarkets", feeYear: 2026, amount: 15600, status: "paid", paymentDate: "2026-04-02", receiptNumber: "REC-2026-1590", notes: "Corporate cheque payment cleared.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-04-02T00:00:00Z" },
  { id: "PAY-2026-008", businessId: "biz-008", businessName: "Green Valley Restaurant", registrationNumber: "BAL-BUS-2024-008", businessType: "Rice Shops, Restaurants, Tea & Coffee Shops", feeYear: 2026, amount: 3600, status: "unpaid", notes: "Payment due date extended on request.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" },
  { id: "PAY-2026-009", businessId: "biz-009", businessName: "Balangoda IT Solutions", registrationNumber: "BAL-BUS-2024-009", businessType: "Printing Services", feeYear: 2026, amount: 2400, status: "paid", paymentDate: "2026-02-20", receiptNumber: "REC-2026-0955", notes: "Paid via online government portal.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-02-20T00:00:00Z" },
  { id: "PAY-2026-010", businessId: "biz-010", businessName: "Saman Guest Inn", registrationNumber: "BAL-BUS-2024-010", businessType: "Guest Houses", feeYear: 2026, amount: 6000, status: "unpaid", notes: "Seasonal assessment pending proprietor review.", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" },

  // 2025
  { id: "PAY-2025-001", businessId: "biz-001", businessName: "Balangoda Commercial Hub", registrationNumber: "BAL-BUS-2024-001", businessType: "General Trade / Retail", feeYear: 2025, amount: 4500, status: "paid", paymentDate: "2025-02-10", receiptNumber: "REC-2025-0720", notes: "Settled in full.", createdAt: "2025-01-01T00:00:00Z", updatedAt: "2025-02-10T00:00:00Z" },
  { id: "PAY-2025-002", businessId: "biz-002", businessName: "K. G. Perera General Store", registrationNumber: "BAL-BUS-2024-002", businessType: "Retail Shops", feeYear: 2025, amount: 2500, status: "paid", paymentDate: "2025-01-20", receiptNumber: "REC-2025-0210", notes: "Settled at counter.", createdAt: "2025-01-01T00:00:00Z", updatedAt: "2025-01-20T00:00:00Z" },
  { id: "PAY-2025-003", businessId: "biz-003", businessName: "Balangoda Bakery & Sweets", registrationNumber: "BAL-BUS-2024-003", businessType: "Bakeries", feeYear: 2025, amount: 6500, status: "paid", paymentDate: "2025-03-15", receiptNumber: "REC-2025-1034", notes: "Direct cash settlement.", createdAt: "2025-01-01T00:00:00Z", updatedAt: "2025-03-15T00:00:00Z" },
  { id: "PAY-2025-004", businessId: "biz-004", businessName: "Sunrise Pharmacy (Pvt) Ltd", registrationNumber: "BAL-BUS-2024-004", businessType: "Pharmacies", feeYear: 2025, amount: 3200, status: "paid", paymentDate: "2025-02-28", receiptNumber: "REC-2025-0899", notes: "Bank deposit slip confirmed.", createdAt: "2025-01-01T00:00:00Z", updatedAt: "2025-02-28T00:00:00Z" },
  { id: "PAY-2025-007", businessId: "biz-007", businessName: "City Supermarket (Pvt) Ltd", registrationNumber: "BAL-BUS-2024-007", businessType: "Supermarkets", feeYear: 2025, amount: 15600, status: "paid", paymentDate: "2025-03-30", receiptNumber: "REC-2025-1310", notes: "Corporate payment cleared.", createdAt: "2025-01-01T00:00:00Z", updatedAt: "2025-03-30T00:00:00Z" },

  // 2024
  { id: "PAY-2024-001", businessId: "biz-001", businessName: "Balangoda Commercial Hub", registrationNumber: "BAL-BUS-2024-001", businessType: "General Trade / Retail", feeYear: 2024, amount: 4500, status: "paid", paymentDate: "2024-02-15", receiptNumber: "REC-2024-0610", notes: "Initial municipal fee settled.", createdAt: "2024-01-01T00:00:00Z", updatedAt: "2024-02-15T00:00:00Z" },
  { id: "PAY-2024-002", businessId: "biz-002", businessName: "K. G. Perera General Store", registrationNumber: "BAL-BUS-2024-002", businessType: "Retail Shops", feeYear: 2024, amount: 2500, status: "paid", paymentDate: "2024-01-25", receiptNumber: "REC-2024-0150", notes: "Paid at council revenue division.", createdAt: "2024-01-01T00:00:00Z", updatedAt: "2024-01-25T00:00:00Z" },
];

// ── HTTP Helpers ─────────────────────────────────────────────────────────────
function sendJSON(res, status, data) {
  res.writeHead(status, {
    "Content-Type": "application/json",
    "Access-Control-Allow-Origin": "*",
    "Access-Control-Allow-Methods": "GET, POST, PUT, PATCH, DELETE, OPTIONS",
    "Access-Control-Allow-Headers": "Origin, Content-Type, Accept, Authorization",
  });
  res.end(JSON.stringify(data));
}

function parseBody(req) {
  return new Promise((resolve) => {
    let body = "";
    req.on("data", (chunk) => (body += chunk));
    req.on("end", () => {
      try {
        resolve(body ? JSON.parse(body) : {});
      } catch {
        resolve({});
      }
    });
  });
}

// ── Server Request Handler ───────────────────────────────────────────────────
const server = http.createServer(async (req, res) => {
  // Handle CORS Preflight
  if (req.method === "OPTIONS") {
    res.writeHead(204, {
      "Access-Control-Allow-Origin": "*",
      "Access-Control-Allow-Methods": "GET, POST, PUT, PATCH, DELETE, OPTIONS",
      "Access-Control-Allow-Headers": "Origin, Content-Type, Accept, Authorization",
    });
    res.end();
    return;
  }

  const parsedUrl = url.parse(req.url, true);
  const pathname = parsedUrl.pathname;
  const query = parsedUrl.query;
  const method = req.method;

  // 1. Health check
  if (pathname === "/api/v1/health") {
    return sendJSON(res, 200, {
      success: true,
      message: "USPB API is healthy and running",
      data: { status: "operational", version: "1.0.0" },
    });
  }

  // 2. Categories
  if (pathname === "/api/v1/garbage-fees/categories" && method === "GET") {
    return sendJSON(res, 200, {
      success: true,
      message: "Gazetted business categories retrieved",
      data: CATEGORIES,
    });
  }

  // 3. Next Registration Number
  if (pathname === "/api/v1/garbage-fees/next-reg-no" && method === "GET") {
    const year = parseInt(query.year, 10) || 2026;
    const prefix = `BAL-BUS-${year}-`;
    const matches = businesses
      .filter((b) => b.registrationNumber && b.registrationNumber.startsWith(prefix))
      .map((b) => parseInt(b.registrationNumber.replace(prefix, ""), 10) || 0);
    const maxNum = matches.length ? Math.max(...matches) : 0;
    const regNo = `BAL-BUS-${year}-${String(maxNum + 1).padStart(3, "0")}`;
    return sendJSON(res, 200, {
      success: true,
      data: { registrationNumber: regNo, year },
    });
  }

  // 4. Next Receipt Number
  if (pathname === "/api/v1/garbage-fees/next-receipt-no" && method === "GET") {
    const year = parseInt(query.year, 10) || 2026;
    const prefix = `REC-${year}-`;
    const matches = payments
      .filter((p) => p.receiptNumber && p.receiptNumber.startsWith(prefix))
      .map((p) => parseInt(p.receiptNumber.replace(prefix, ""), 10) || 0);
    const maxNum = matches.length ? Math.max(...matches) : 0;
    const recNo = `REC-${year}-${String(maxNum + 1).padStart(4, "0")}`;
    return sendJSON(res, 200, {
      success: true,
      data: { receiptNumber: recNo, year },
    });
  }

  // 5. Dashboard
  if ((pathname === "/api/v1/garbage-fees/dashboard" || pathname === "/api/v1/garbage-fees") && method === "GET") {
    const year = parseInt(query.year, 10) || 2026;
    const search = (query.search || "").toLowerCase().trim();
    const status = query.status;
    const type = query.type;

    const bizMap = new Map(businesses.map((b) => [b.id, b]));
    const yearPayments = payments.filter((p) => p.feeYear === year);

    // Merge businesses with no payment record as unpaid
    const paidBizIds = new Set(yearPayments.map((p) => p.businessId));
    businesses.forEach((b) => {
      if (!paidBizIds.has(b.id)) {
        yearPayments.push({
          id: `TEMP-PAY-${b.id}-${year}`,
          businessId: b.id,
          businessName: b.businessName,
          registrationNumber: b.registrationNumber,
          businessType: b.businessType,
          feeYear: year,
          amount: b.price || 2000,
          status: "unpaid",
        });
      }
    });

    const totalExpected = yearPayments.reduce((s, p) => s + p.amount, 0);
    const paidRecords = yearPayments.filter((p) => p.status === "paid");
    const totalCollected = paidRecords.reduce((s, p) => s + p.amount, 0);
    const collectionRate = totalExpected > 0 ? Math.round((totalCollected / totalExpected) * 1000) / 10 : 0;

    const stats = {
      totalBusinesses: yearPayments.length,
      paidBusinesses: paidRecords.length,
      unpaidBusinesses: yearPayments.length - paidRecords.length,
      totalCollected,
      totalExpected,
      collectionRate,
    };

    let records = yearPayments.map((p) => {
      const b = bizMap.get(p.businessId) || {};
      return {
        id: p.registrationNumber,
        businessName: p.businessName,
        ownerName: b.ownerName || "",
        ownerIdNumber: b.ownerIdNumber || "",
        businessType: p.businessType,
        categorySinhalaName: b.categorySinhalaName || "",
        categoryId: b.categoryId,
        address: b.address || "",
        contactNumber: b.contactNumber || "",
        ward: b.ward || "Ward 01",
        feeYear: p.feeYear,
        feeAmount: p.amount,
        status: p.status,
        paymentDate: p.paymentDate,
      };
    });

    if (search) {
      records = records.filter(
        (r) =>
          r.businessName.toLowerCase().includes(search) ||
          r.id.toLowerCase().includes(search) ||
          r.ownerName.toLowerCase().includes(search)
      );
    }
    if (status && status !== "all") {
      records = records.filter((r) => r.status === status);
    }
    if (type && type !== "all") {
      records = records.filter((r) => r.businessType === type);
    }

    const businessTypes = Array.from(new Set(businesses.map((b) => b.businessType))).sort();

    return sendJSON(res, 200, {
      success: true,
      message: "Garbage fee dashboard data retrieved",
      data: {
        year,
        availableYears: [2026, 2025, 2024],
        stats,
        records,
        businessTypes,
      },
    });
  }

  // 6. Annual Records
  if (pathname === "/api/v1/garbage-fees/annual" && method === "GET") {
    const year = parseInt(query.year, 10) || 2026;
    const search = (query.search || "").toLowerCase().trim();
    const status = query.status;
    const type = query.type;

    const payMap = new Map(payments.filter((p) => p.feeYear === year).map((p) => [p.businessId, p]));

    let records = businesses.map((b) => {
      const p = payMap.get(b.id);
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
        paymentStatus: p ? p.status : "unpaid",
        paymentDate: p ? p.paymentDate : undefined,
        businessStatus: b.status,
        receiptNumber: p ? p.receiptNumber : undefined,
        notes: p ? p.notes : undefined,
      };
    });

    const totalCollected = records.filter((r) => r.paymentStatus === "paid").reduce((s, r) => s + r.amount, 0);
    const stats = {
      totalBusinesses: records.length,
      paidBusinesses: records.filter((r) => r.paymentStatus === "paid").length,
      unpaidBusinesses: records.filter((r) => r.paymentStatus === "unpaid").length,
      totalCollected,
    };

    if (search) {
      records = records.filter(
        (r) =>
          r.businessName.toLowerCase().includes(search) ||
          r.registrationNumber.toLowerCase().includes(search) ||
          r.ownerName.toLowerCase().includes(search)
      );
    }
    if (status && status !== "all") {
      records = records.filter((r) => r.paymentStatus === status);
    }
    if (type && type !== "all") {
      records = records.filter((r) => r.businessType === type);
    }

    return sendJSON(res, 200, {
      success: true,
      message: "Annual payment records retrieved",
      data: {
        year,
        availableYears: [2026, 2025, 2024],
        stats,
        records,
        total: records.length,
      },
    });
  }

  // 7. Businesses CRUD
  if (pathname === "/api/v1/garbage-fees/businesses" && method === "GET") {
    let result = [...businesses];
    const search = (query.search || "").toLowerCase().trim();
    if (search) {
      result = result.filter(
        (b) =>
          b.businessName.toLowerCase().includes(search) ||
          b.ownerName.toLowerCase().includes(search) ||
          b.registrationNumber.toLowerCase().includes(search)
      );
    }
    if (query.status && query.status !== "all") {
      result = result.filter((b) => b.status === query.status);
    }
    if (query.type && query.type !== "all") {
      result = result.filter((b) => b.businessType === query.type);
    }
    return sendJSON(res, 200, {
      success: true,
      data: { businesses: result, total: result.length },
    });
  }

  if (pathname === "/api/v1/garbage-fees/businesses" && method === "POST") {
    const data = await parseBody(req);
    const newBiz = {
      id: `biz-${Date.now() % 1000000}`,
      registrationNumber: data.registrationNumber || `BAL-BUS-2026-${String(businesses.length + 1).padStart(3, "0")}`,
      businessName: data.businessName || "New Business",
      ownerName: data.ownerName || "",
      ownerIdNumber: data.ownerIdNumber || "",
      businessType: data.businessType || "General Trade / Retail",
      categorySinhalaName: data.categorySinhalaName || "",
      categoryId: data.categoryId,
      price: data.price || 2000,
      ward: data.ward || "Ward 01 - Balangoda Town",
      address: data.address || "",
      contactNumber: data.contactNumber || "",
      status: data.status || "active",
      createdAt: new Date().toISOString(),
    };
    businesses.unshift(newBiz);

    // Initial unpaid payment record
    payments.unshift({
      id: `PAY-2026-${Date.now() % 10000}`,
      businessId: newBiz.id,
      businessName: newBiz.businessName,
      registrationNumber: newBiz.registrationNumber,
      businessType: newBiz.businessType,
      feeYear: 2026,
      amount: newBiz.price,
      status: "unpaid",
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    });

    return sendJSON(res, 201, {
      success: true,
      message: "Business registered successfully",
      data: newBiz,
    });
  }

  if (pathname.startsWith("/api/v1/garbage-fees/businesses/") && method === "PATCH") {
    const id = pathname.split("/")[5];
    const biz = businesses.find((b) => b.id === id || b.registrationNumber === id);
    if (!biz) {
      return sendJSON(res, 404, { success: false, error: "Business not found" });
    }
    biz.status = biz.status === "active" ? "inactive" : "active";
    return sendJSON(res, 200, { success: true, data: biz });
  }

  // 8. Payments CRUD
  if (pathname === "/api/v1/garbage-fees/payments" && method === "GET") {
    let result = [...payments];
    const year = parseInt(query.year, 10);
    if (year) result = result.filter((p) => p.feeYear === year);
    if (query.status && query.status !== "all") result = result.filter((p) => p.status === query.status);
    if (query.type && query.type !== "all") result = result.filter((p) => p.businessType === query.type);
    return sendJSON(res, 200, {
      success: true,
      data: { payments: result, total: result.length },
    });
  }

  if (pathname === "/api/v1/garbage-fees/payments" && method === "POST") {
    const data = await parseBody(req);
    const biz = businesses.find((b) => b.id === data.businessId);
    const existing = payments.find((p) => p.businessId === data.businessId && p.feeYear === data.feeYear);

    if (existing) {
      existing.amount = data.amount || existing.amount;
      existing.status = data.status || existing.status;
      existing.paymentDate = data.status === "paid" ? data.paymentDate || new Date().toISOString().slice(0, 10) : undefined;
      existing.receiptNumber = data.status === "paid" ? data.receiptNumber || `REC-${data.feeYear}-${Date.now() % 10000}` : undefined;
      existing.notes = data.notes;
      existing.updatedAt = new Date().toISOString();
      return sendJSON(res, 200, { success: true, data: existing });
    }

    const newPayment = {
      id: `PAY-${data.feeYear}-${Date.now() % 10000}`,
      businessId: data.businessId,
      businessName: biz ? biz.businessName : "Unknown Business",
      registrationNumber: biz ? biz.registrationNumber : "BAL-BUS-2026-XXX",
      businessType: biz ? biz.businessType : "General Trade / Retail",
      feeYear: data.feeYear,
      amount: data.amount,
      status: data.status,
      paymentDate: data.status === "paid" ? data.paymentDate || new Date().toISOString().slice(0, 10) : undefined,
      receiptNumber: data.status === "paid" ? data.receiptNumber || `REC-${data.feeYear}-${Date.now() % 10000}` : undefined,
      notes: data.notes,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    };
    payments.unshift(newPayment);
    return sendJSON(res, 201, { success: true, data: newPayment });
  }

  if (pathname.startsWith("/api/v1/garbage-fees/payments/") && method === "PUT") {
    const id = pathname.split("/")[5];
    const data = await parseBody(req);
    const payment = payments.find((p) => p.id === id);
    if (!payment) {
      return sendJSON(res, 404, { success: false, error: "Payment record not found" });
    }
    if (data.amount) payment.amount = data.amount;
    if (data.status) {
      payment.status = data.status;
      if (data.status === "paid") {
        payment.paymentDate = data.paymentDate || new Date().toISOString().slice(0, 10);
        payment.receiptNumber = data.receiptNumber || `REC-${payment.feeYear}-${Date.now() % 10000}`;
      } else {
        payment.paymentDate = undefined;
        payment.receiptNumber = undefined;
      }
    }
    if (data.notes !== undefined) payment.notes = data.notes;
    payment.updatedAt = new Date().toISOString();
    return sendJSON(res, 200, { success: true, data: payment });
  }

  // Not found
  sendJSON(res, 404, { success: false, error: "Endpoint not found" });
});

server.listen(PORT, "0.0.0.0", () => {
  console.log(`[USPB Backend] Server is listening on http://localhost:${PORT}`);
});
