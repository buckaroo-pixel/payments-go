import { redirect } from "next/navigation";
import type { Session } from "next-auth";
import { auth } from "@/auth";

// proxy.ts (см. src/proxy.ts, корень — так требует Next.js) уже отсекает
// неавторизованных до рендера, но это только оптимистичная проверка по
// cookie — Next.js сам предупреждает не полагаться на неё как на
// единственный слой (matcher легко перестаёт покрывать роут после
// рефакторинга). Любой Server Component/Action, которому реально нужен
// accessToken для похода в core-api, перепроверяет сессию здесь ещё раз.
export async function requireSession(): Promise<Session & { accessToken: string }> {
  const session = await auth();
  if (!session?.accessToken) {
    redirect("/login");
  }
  // Refresh-токен не обновился (отозван выходом/сменой пароля, истёк) —
  // access-токен core-api уже не примет: закрываем сессию и ведём на вход,
  // а не падаем на первом же запросе.
  if (session.error) {
    redirect(SESSION_EXPIRED_PATH);
  }
  return session as Session & { accessToken: string };
}

/** Маршрут, который закрывает протухшую сессию и ведёт на вход (app/session-expired). */
export const SESSION_EXPIRED_PATH = "/session-expired";

/** Сессия есть, но пользоваться ей нельзя — для страниц, где вход не обязателен. */
export function isUsableSession(session: Session | null): session is Session {
  return !!session?.user && !session.error;
}

export function hasRole(session: Pick<Session, "roles">, role: string): boolean {
  return session.roles.includes(role);
}

export function isStaff(session: Pick<Session, "roles">): boolean {
  return hasRole(session, "teacher") || hasRole(session, "admin");
}
