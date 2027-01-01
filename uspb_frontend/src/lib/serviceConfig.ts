/**
 * serviceConfig.ts
 *
 * Single source of truth for section-specific, role-based header and sidebar
 * configuration across the Urban Services Portal Balangoda (USPB).
 *
 * Mappings:
 *  - /garbage-fees/*  -> Garbage Collection Fee Management
 *  - /environmental/* -> Environmental Certificate Management
 *  - /schools/*       -> School Garbage Collection & Rewards
 *  - /admin/*         -> System Administration
 *
 * Server-side authorization / authentication remains separate; this file drives
 * dynamic route-based UI presentation without duplicating detection logic.
 */

import { UserRole } from "@/types";

export interface NavItem {
  /** Label shown in the sidebar */
  name: string;
  /** Next.js destination route or '#' if page is not yet implemented */
  href: string;
  /** Optional icon identifier */
  icon?: string;
  /** Optional status badge */
  badge?: string;
  /** Optional roles allowed to see this item (omitted = all roles in config) */
  roles?: UserRole[];
  /** Optional sidebar section group header */
  group?: string;
}

export interface ServiceConfig {
  /** Unique key identifying the digital service */
  key: "garbage-fees" | "environmental" | "schools" | "admin" | "default";
  /** Full official service identity displayed in Header */
  serviceName: string;
  /** Secondary branding or council name */
  serviceSubtitle: string;
  /** Role title for the assigned officer */
  roleTitle: string;
  /** Default display name for the officer when no authenticated profile is provided */
  defaultUserName: string;
  /** Section heading rendered above sidebar navigation items */
  navSectionLabel: string;
  /** Service-specific navigation items */
  navItems: NavItem[];
}

// ---------------------------------------------------------------------------
// Service Configurations
// ---------------------------------------------------------------------------

/**
 * 1. Garbage Collection Fee Management
 *
 * Per requirements:
 * - Service identity: Garbage Collection Fee Management
 * - Role title: Garbage Management Fee Collection Officer
 * - Sidebar items in exact order:
 *     1. Dashboard (navigates to /garbage-fees/dashboard)
 *     2. Business List
 *     3. Payment Management
 *     4. Annual Payment Records
 *
 * Note on routes: All four Garbage Fee pages (/garbage-fees/dashboard,
 * /garbage-fees/business, /garbage-fees/payment, /garbage-fees/annual) are implemented.
 */
export const GARBAGE_FEES_SERVICE_CONFIG: ServiceConfig = {
  key: "garbage-fees",
  serviceName: "Garbage Collection Fee Management",
  serviceSubtitle: "Health Division — Balangoda Urban Council",
  roleTitle: "Garbage Management Fee Collection Officer",
  defaultUserName: "Municipal Revenue Officer",
  navSectionLabel: "Fee Management",
  navItems: [
    {
      name: "Dashboard",
      href: "/garbage-fees/dashboard",
      icon: "📊",
    },
    {
      name: "Business List",
      href: "/garbage-fees/business",
      icon: "🏪",
    },
    {
      name: "Payment Management",
      href: "/garbage-fees/payment",
      icon: "💳",
    },
    {
      name: "Annual Payment Records",
      href: "/garbage-fees/annual",
      icon: "📁",
    },
  ],
};

/**
 * 2. Environmental Certificate Management
 *
 * Per requirements:
 * - Service identity: Environmental Certificate Management
 * - Role title: Environmental Certificate Officer (or Authorized PHI)
 * - Navigation: Uses the existing /environmental route
 */
export const ENVIRONMENTAL_SERVICE_CONFIG: ServiceConfig = {
  key: "environmental",
  serviceName: "Environmental Certificate Management",
  serviceSubtitle: "Health Division — Balangoda Urban Council",
  roleTitle: "Environmental Certificate Officer",
  defaultUserName: "Environmental Officer",
  navSectionLabel: "Environmental Certificates",
  navItems: [
    {
      name: "Overview",
      href: "/environmental?tab=overview",
      icon: "LayoutDashboard",
      group: "Environmental Certificates",
    },
    {
      name: "Applications & Intake",
      href: "/environmental?tab=applications",
      icon: "FileText",
      group: "Environmental Certificates",
    },
    {
      name: "Inspections & Approvals",
      href: "/environmental?tab=inspections",
      icon: "ClipboardCheck",
      group: "Environmental Certificates",
    },
    {
      name: "Renewals & Expiring",
      href: "/environmental?tab=renewals",
      icon: "RefreshCw",
      group: "Environmental Certificates",
    },
    {
      name: "Print Certificate",
      href: "/environmental/print",
      icon: "Printer",
      group: "Printing & Output",
    },
  ],
};

/**
 * 3. School Garbage Collection & Rewards
 *
 * Per requirements:
 * - Service identity: School Garbage Collection & Rewards
 * - Role title: School Garbage Collection & Rewards Officer
 * - Navigation: Uses the existing /schools route
 */
export const SCHOOLS_SERVICE_CONFIG: ServiceConfig = {
  key: "schools",
  serviceName: "School Waste Rewards Management",
  serviceSubtitle: "Health Division — Balangoda Urban Council",
  roleTitle: "Eco-Rewards Coordinator",
  defaultUserName: "Eco-Rewards Coordinator",
  navSectionLabel: "School Programme",
  navItems: [
    // Teacher workspace items (Record Collection first as primary duty)
    {
      name: "Record Collection",
      href: "/schools/teacher?tab=collect",
      icon: "Recycle",
      roles: ["TEACHER"],
      group: "Classroom & Rewards",
    },
    {
      name: "Redemptions & Payouts",
      href: "/schools/teacher?tab=payouts",
      icon: "Banknote",
      roles: ["TEACHER"],
      group: "Classroom & Rewards",
    },
    {
      name: "Collection History",
      href: "/schools/teacher?tab=history",
      icon: "History",
      roles: ["TEACHER"],
      group: "Classroom & Rewards",
    },
    {
      name: "Student Management",
      href: "/schools/teacher?tab=students",
      icon: "Users",
      roles: ["TEACHER"],
      group: "Classroom & Rewards",
    },
    {
      name: "Class Management",
      href: "/schools/teacher?tab=classes",
      icon: "FolderKanban",
      roles: ["TEACHER"],
      group: "Classroom & Rewards",
    },
    {
      name: "Badge View",
      href: "/badges",
      icon: "Award",
      roles: ["TEACHER"],
      group: "Badges & Reports",
    },
    {
      name: "Payouts & Reports",
      href: "/financial-reports",
      icon: "FileSpreadsheet",
      roles: ["TEACHER"],
      group: "Badges & Reports",
    },

    // Garbage Supervisor items
    {
      name: "School Management",
      href: "/schools",
      icon: "School",
      roles: ["GARBAGE_SUPERVISOR"],
      group: "Council Oversight",
    },
    {
      name: "Waste Categories",
      href: "/categories",
      icon: "Recycle",
      roles: ["GARBAGE_SUPERVISOR"],
      group: "Council Oversight",
    },
    {
      name: "Badge Management",
      href: "/badges",
      icon: "Award",
      roles: ["GARBAGE_SUPERVISOR"],
      group: "Council Oversight",
    },
    {
      name: "Payouts & Reports",
      href: "/financial-reports",
      icon: "FileSpreadsheet",
      roles: ["GARBAGE_SUPERVISOR"],
      group: "Council Oversight",
    },
  ],
};

/**
 * 4. System Administration (modular across all council divisions)
 */
export const ADMIN_SERVICE_CONFIG: ServiceConfig = {
  key: "admin",
  serviceName: "Urban Services Portal",
  serviceSubtitle: "Balangoda Urban Council — System Administration",
  roleTitle: "System Administrator",
  defaultUserName: "UC System Administrator",
  navSectionLabel: "Administration",
  navItems: [
    {
      name: "Overview",
      href: "/admin",
      icon: "LayoutDashboard",
      group: "System & Access",
    },
    {
      name: "Staff Management",
      href: "/admin/staff",
      icon: "Users",
      group: "System & Access",
    },
    {
      name: "Audit & Monitoring",
      href: "/admin/audit-logs",
      icon: "ShieldCheck",
      group: "System & Access",
    },
    {
      name: "Backups & Health",
      href: "/admin/backups",
      icon: "DatabaseBackup",
      group: "System & Access",
    },
    {
      name: "Settings & Security",
      href: "/admin/settings",
      icon: "Settings",
      group: "System & Access",
    },
    {
      name: "Schools Registry",
      href: "/schools",
      icon: "School",
      group: "School Waste Rewards",
    },
    {
      name: "Waste Categories",
      href: "/categories",
      icon: "Recycle",
      group: "School Waste Rewards",
    },
    {
      name: "Badge Management",
      href: "/badges",
      icon: "Award",
      group: "School Waste Rewards",
    },
    {
      name: "Payouts & Reports",
      href: "/financial-reports",
      icon: "FileSpreadsheet",
      group: "School Waste Rewards",
    },
    {
      name: "Teacher Workspace",
      href: "/schools/teacher",
      icon: "FolderKanban",
      group: "School Waste Rewards",
    },
    {
      name: "Dashboard",
      href: "/garbage-fees/dashboard",
      icon: "LayoutDashboard",
      group: "Garbage Fee Management",
    },
    {
      name: "Business List",
      href: "/garbage-fees/business",
      icon: "FolderKanban",
      group: "Garbage Fee Management",
    },
    {
      name: "Payment Management",
      href: "/garbage-fees/payment",
      icon: "Banknote",
      group: "Garbage Fee Management",
    },
    {
      name: "Annual Records",
      href: "/garbage-fees/annual",
      icon: "FileSpreadsheet",
      group: "Garbage Fee Management",
    },
    {
      name: "Overview",
      href: "/environmental?tab=overview",
      icon: "ShieldCheck",
      group: "Environmental Certificates",
    },
    {
      name: "Applications & Intake",
      href: "/environmental?tab=applications",
      icon: "FileText",
      group: "Environmental Certificates",
    },
    {
      name: "Inspections & Approvals",
      href: "/environmental?tab=inspections",
      icon: "ClipboardCheck",
      group: "Environmental Certificates",
    },
    {
      name: "Renewals & Expiring",
      href: "/environmental?tab=renewals",
      icon: "RefreshCw",
      group: "Environmental Certificates",
    },
    {
      name: "Print Certificate",
      href: "/environmental/print",
      icon: "Printer",
      group: "Environmental Certificates",
    },
  ],
};

/**
 * Fallback configuration for any other dashboard route
 */
export const DEFAULT_SERVICE_CONFIG: ServiceConfig = {
  key: "default",
  serviceName: "Urban Services Portal",
  serviceSubtitle: "Balangoda Urban Council",
  roleTitle: "Municipal Officer",
  defaultUserName: "Municipal Officer",
  navSectionLabel: "Navigation",
  navItems: [
    {
      name: "Admin Dashboard",
      href: "/admin",
      icon: "⚙️",
    },
    {
      name: "Garbage Fees",
      href: "/garbage-fees/dashboard",
      icon: "📊",
    },
    {
      name: "Environmental Certs",
      href: "/environmental",
      icon: "🛡️",
    },
    {
      name: "School Rewards",
      href: "/schools",
      icon: "🎓",
    },
  ],
};

// ---------------------------------------------------------------------------
// Route Mapping
// ---------------------------------------------------------------------------

const SERVICE_ROUTES: Array<{ prefix: string; config: ServiceConfig }> = [
  { prefix: "/garbage-fees", config: GARBAGE_FEES_SERVICE_CONFIG },
  { prefix: "/environmental", config: ENVIRONMENTAL_SERVICE_CONFIG },
  { prefix: "/schools", config: SCHOOLS_SERVICE_CONFIG },
  { prefix: "/categories", config: SCHOOLS_SERVICE_CONFIG },
  { prefix: "/badges", config: SCHOOLS_SERVICE_CONFIG },
  { prefix: "/financial-reports", config: SCHOOLS_SERVICE_CONFIG },
  { prefix: "/admin", config: ADMIN_SERVICE_CONFIG },
];

/**
 * Dynamically resolves the active ServiceConfig based on the current Next.js pathname.
 */
export function getServiceConfig(
  pathname: string | null | undefined,
  userRole?: UserRole | null
): ServiceConfig {
  if (userRole === "ADMIN") return ADMIN_SERVICE_CONFIG;
  if (!pathname) return DEFAULT_SERVICE_CONFIG;

  for (const { prefix, config } of SERVICE_ROUTES) {
    if (pathname.startsWith(prefix)) {
      return config;
    }
  }

  return DEFAULT_SERVICE_CONFIG;
}

/**
 * Checks whether a given navigation item should be marked as active.
 */
export function isNavItemActive(pathname: string | null | undefined, href: string): boolean {
  if (!pathname || !href || href === "#") return false;

  // Exact match
  if (pathname === href) return true;

  // Admin Overview and Schools root should only highlight on exact match
  if (href === "/admin" || href === "/schools") return false;

  // Handle base route (/garbage-fees) as active for dashboard
  if (
    href === "/garbage-fees/dashboard" &&
    pathname === "/garbage-fees"
  ) {
    return true;
  }

  // Active if pathname starts with href (e.g. sub-pages under a section, excluding root)
  if (href !== "/" && pathname.startsWith(href)) {
    return true;
  }

  return false;
}
