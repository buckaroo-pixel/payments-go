import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { AccountSession } from "../model/types";

export async function listAccountSessions(accessToken: string): Promise<AccountSession[]> {
  const res = await coreApiFetch<{ items: AccountSession[] }>("/me/sessions", { accessToken });
  return res.items;
}

/** Адрес, смена почты на который ждёт подтверждения; null — ничего не ждёт. */
export async function getPendingEmailChange(accessToken: string): Promise<string | null> {
  const res = await coreApiFetch<{ pending_email: string }>("/me/email-change", { accessToken });
  return res.pending_email || null;
}
