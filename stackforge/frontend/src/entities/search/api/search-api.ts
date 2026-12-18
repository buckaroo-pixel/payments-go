import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { SearchResults } from "../model/types";

export function searchCatalog(accessToken: string, q: string) {
  return coreApiFetch<SearchResults>("/search", { accessToken, query: { q } });
}
