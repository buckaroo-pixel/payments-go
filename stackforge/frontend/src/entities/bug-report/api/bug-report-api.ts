import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { BugReport, BugReportState } from "../model/types";

// Страница баг-репортов, свежие сверху; state — фильтр (пусто — все).
export function listBugReports(accessToken: string, { state, cursor }: { state?: BugReportState; cursor?: string } = {}) {
  return coreApiFetch<Page<BugReport>>("/admin/bug-reports", { accessToken, query: { state, cursor } });
}
