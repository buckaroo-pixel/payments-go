import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { Me, PublicProfile, SolvedStats, UserRole, UserSearchItem } from "../model/types";

export function getMe(accessToken: string) {
  return coreApiFetch<Me>("/me", { accessToken });
}

export function getPublicProfile(accessToken: string, nickname: string) {
  return coreApiFetch<PublicProfile>(`/profiles/${encodeURIComponent(nickname)}`, { accessToken });
}

export function getSolvedStats(accessToken: string, userId: number) {
  return coreApiFetch<SolvedStats>(`/users/${userId}/solved`, { accessToken });
}

// searchUsers — только admin (в ответе email). Не больше 20 строк — это
// пикер, а не каталог; пустой q отдаёт первых по нику.
// searchStudents — пикер «добавить в поток» для преподавателя и админа:
// только студенты, только по нику, без email.
export function searchStudents(accessToken: string, q: string) {
  return coreApiFetch<{ items: UserSearchItem[] }>("/users/students", { accessToken, query: { q } });
}

export function searchPublicUsers(accessToken: string, q: string) {
  return coreApiFetch<{ items: UserSearchItem[] }>("/users/search", { accessToken, query: { q } });
}

export function searchUsers(accessToken: string, q: string, role?: UserRole) {
  return coreApiFetch<{ items: UserSearchItem[] }>("/admin/users", { accessToken, query: { q, role } });
}
