"use client";

import { useEffect } from "react";
import { usePathname, useRouter } from "next/navigation";
import Header from "@/components/layouts/Header";
import Sidebar from "@/components/layouts/Sidebar";
import AdminHealthBanner from "@/components/layouts/AdminHealthBanner";
import { useAuth } from "@/lib/auth";
import { UserRole } from "@/types";

function isRolePermittedForPath(role: UserRole, pathname: string): boolean {
  if (role === "ADMIN") return true;
  if (pathname.startsWith("/admin")) return false;
  if (pathname.startsWith("/garbage-fees")) return role === "FEE_OFFICER";
  if (pathname.startsWith("/environmental")) return role === "ENV_OFFICER";
  if (
    pathname.startsWith("/schools") ||
    pathname.startsWith("/categories") ||
    pathname.startsWith("/badges") ||
    pathname.startsWith("/financial-reports")
  ) {
    return role === "TEACHER" || role === "GARBAGE_SUPERVISOR";
  }
  return true;
}

export default function DashboardShell({
  children,
}: {
  children: React.ReactNode;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const { user, isLoading } = useAuth();

  useEffect(() => {
    if (isLoading) return;
    if (!user) {
      router.replace("/login");
      return;
    }
    if (user.must_change_password) {
      router.replace("/change-password");
      return;
    }
    if (!isRolePermittedForPath(user.role, pathname)) {
      router.replace("/access-denied");
    }
  }, [isLoading, user, pathname, router]);

  const permitted = Boolean(
    !isLoading &&
      user &&
      !user.must_change_password &&
      isRolePermittedForPath(user.role, pathname)
  );

  return (
    <div className="flex min-h-screen flex-col bg-[#fcf8f7] text-[#4a4a4a] print:block print:min-h-0 print:bg-white">
      <Header />
      <div className="flex flex-1 print:block">
        <Sidebar />
        <div className="flex min-w-0 flex-1 flex-col print:block">
          {permitted && (
            <div className="print:hidden">
              <AdminHealthBanner />
            </div>
          )}
          <main className="flex-1 overflow-y-auto p-6 md:p-8 print:overflow-visible print:p-0">
            {!permitted && (
              <div className="flex min-h-[50vh] items-center justify-center text-sm font-medium text-[#5a0000] print:hidden">
                Verifying session...
              </div>
            )}
            {permitted ? children : null}
          </main>
        </div>
      </div>
    </div>
  );
}
