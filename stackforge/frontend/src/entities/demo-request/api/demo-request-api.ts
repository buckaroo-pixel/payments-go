import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { DemoRequest, DemoRequestState } from "../model/types";

// Страница заявок на демо, свежие сверху; state — фильтр по статусу (пусто — все).
export function listDemoRequests(accessToken: string, { state, cursor }: { state?: DemoRequestState; cursor?: string } = {}) {
  return coreApiFetch<Page<DemoRequest>>("/admin/demo-requests", { accessToken, query: { state, cursor } });
}
