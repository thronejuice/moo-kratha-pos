"use client";

import { useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";
import { setSession } from "@/lib/auth/session";

type BranchRef = components["schemas"]["BranchRef"];

/** Set once the person has chosen a branch in this browser tab, so the picker is not shown again. */
export const BRANCH_CHOSEN_KEY = "mkp-branch-chosen";

/**
 * Moves the session to another branch and reloads the page, so screens and sockets start clean in that branch.
 * Returns an error message, or null when the reload has been started.
 */
async function chooseBranch(branchId: string): Promise<string | null> {
  const { data, error } = await api.POST("/auth/select-branch", { body: { branch_id: branchId } });
  if (!data) return errorMessage(error);
  setSession(data.data.access_token, data.data.user);
  sessionStorage.setItem(BRANCH_CHOSEN_KEY, "1");
  window.location.reload();
  return null;
}

/** Full-screen choice shown after sign-in to someone who may work in several branches. */
export function BranchPicker({ branches }: { branches: BranchRef[] }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function pick(id: string) {
    setBusy(true);
    setError(null);
    const message = await chooseBranch(id);
    if (message) {
      setError(message);
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center gap-4 p-6">
      <h1 className="text-2xl font-semibold">เลือกสาขา</h1>
      <p className="text-muted-foreground text-sm">เลือกสาขาที่จะทำงานวันนี้ สลับได้ภายหลังจากแถบด้านบน</p>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-col gap-2">
        {branches.map((b) => (
          <Button
            key={b.id}
            variant="outline"
            size="lg"
            disabled={busy}
            onClick={() => void pick(b.id)}
          >
            {b.name}
          </Button>
        ))}
      </div>
    </main>
  );
}

/** Header control to move to another branch. */
export function BranchSwitcher({ branches, current }: { branches: BranchRef[]; current: string }) {
  const [error, setError] = useState<string | null>(null);
  return (
    <>
      <NativeSelect
        aria-label="สาขา"
        className="h-10 w-auto sm:h-8"
        value={current}
        onChange={(e) => {
          void chooseBranch(e.target.value).then(setError);
        }}
      >
        {branches.map((b) => (
          <option key={b.id} value={b.id}>
            {b.name}
          </option>
        ))}
      </NativeSelect>
      {error && (
        <span role="alert" className="text-destructive text-sm">
          {error}
        </span>
      )}
    </>
  );
}
