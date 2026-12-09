"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { useAuth } from "./auth-provider";
import { BRANCH_CHOSEN_KEY, BranchPicker } from "./branch";

/**
 * Guard for the full-screen staff pages (/monitor, /kitchen). Children mount only for a signed-in reader, so no
 * socket or request starts before that. The API enforces permissions; this only shapes the UI.
 */
export function StaffScreen({
  path,
  permission,
  denied,
  children,
}: {
  path: string;
  permission: string;
  denied: string;
  children: React.ReactNode;
}) {
  const { status, user, can } = useAuth();
  const mustChange = user?.must_change_password === true;
  const router = useRouter();

  useEffect(() => {
    if (status === "anonymous") router.replace(`/login?next=${encodeURIComponent(path)}`);
    if (mustChange) router.replace("/admin/account");
  }, [status, mustChange, path, router]);

  if (status !== "authenticated" || mustChange) {
    return (
      <p role="status" className="text-muted-foreground p-8">
        กำลังตรวจสอบสิทธิ์…
      </p>
    );
  }
  // Someone who may work in several branches should know which one this screen shows.
  if (user && user.branches.length > 1 && !sessionStorage.getItem(BRANCH_CHOSEN_KEY)) {
    return <BranchPicker branches={user.branches} />;
  }
  if (!can(permission)) return <p role="alert">{denied}</p>;
  return <>{children}</>;
}
