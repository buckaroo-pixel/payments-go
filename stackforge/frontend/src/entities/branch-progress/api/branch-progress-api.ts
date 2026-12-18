import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { BranchProgress } from "../model/types";

export function getBranchProgress(accessToken: string) {
  return coreApiFetch<BranchProgress[]>("/me/branch-progress", { accessToken });
}
