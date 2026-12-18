import "server-only";
import { coreApiFetch, coreApiRaw } from "@/shared/api";
import type { AvatarCatalog } from "../model/types";

export function getAvatarCatalog(accessToken: string) {
  return coreApiFetch<AvatarCatalog>("/avatar/catalog", { accessToken });
}

export function fetchUserAvatar(accessToken: string, userId: string, ifNoneMatch: string | null) {
  return coreApiRaw(`/users/${encodeURIComponent(userId)}/avatar.svg`, { accessToken, ifNoneMatch });
}

// Рамка аватара пользователя по рангу: id рамки (имя файла на фронте).
export function getUserAvatarFrame(accessToken: string, userId: string) {
  return coreApiFetch<{ belt: string; frame: string }>(`/users/${encodeURIComponent(userId)}/avatar-frame`, { accessToken });
}

export function fetchAvatarPreview(accessToken: string, query: Record<string, string>, ifNoneMatch: string | null) {
  return coreApiRaw("/avatar/preview.svg", { accessToken, query, ifNoneMatch });
}
