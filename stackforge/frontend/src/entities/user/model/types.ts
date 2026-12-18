import type { Dan, Rank } from "@/entities/rank";
import type { MyAvatar } from "@/entities/avatar";

export interface Me {
  id: number;
  email: string;
  email_verified: boolean;
  role: string;
  nickname: string;
  first_name: string;
  last_name: string;
  display_name: string;
  // bio — «о себе» на публичном профиле, пустая строка — не заполнено.
  bio: string;
  // nickname_changeable_at — когда можно сменить ник (ISO); нет поля — можно сейчас.
  nickname_changeable_at?: string;
  roles: string[];
  rank: Rank;
  // duel_rating — рейтинг Эло от дуэлей, отдельный трек поверх кю.
  duel_rating: number;
  // duel_wins/duel_losses — только рейтинговые завершённые дуэли.
  duel_wins: number;
  duel_losses: number;
  // dan — отсутствует, пока duel_rating ниже 1-го дана.
  dan?: Dan;
  // avatar — аватар-кабуто: выбор по слотам (или по умолчанию) и пояс.
  avatar: MyAvatar;
}

// PublicProfile — GET /profiles/{nickname}: то, что видно любому вошедшему
// (без почты). frame — рамка аватара по рангу.
export interface PublicProfile {
  id: number;
  nickname: string;
  display_name: string;
  bio: string;
  role: string;
  created_at: string;
  rank: Rank;
  duel_rating: number;
  duel_wins: number;
  duel_losses: number;
  dan?: Dan;
  frame: string;
}

// SolvedStats — GET /users/{id}/solved: решённые задачи всего, по
// сложности (easy → expert, все четыре) и по ветке (code_judge, ssh_sandbox).
export interface SolvedStats {
  total: number;
  by_difficulty: { key: string; count: number }[];
  by_branch: { key: string; count: number }[];
}

// Строка пикера пользователей (владелец потока, студент в поток) — та же
// строка GET /admin/users, что и в таблице «Пользователи».
export type { UserRole } from "./admin-user";
// email/role есть только в админском поиске; пикер студентов для
// преподавателя (GET /users/students) отдаёт одни ник и имя.
export type UserSearchItem = Pick<import("./admin-user").AdminUser, "id" | "nickname" | "display_name"> &
  Partial<Pick<import("./admin-user").AdminUser, "email" | "role">>;
