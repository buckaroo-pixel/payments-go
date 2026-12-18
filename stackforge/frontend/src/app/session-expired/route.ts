import { signOut } from "@/auth";

// Протухшая сессия (refresh не прошёл или core-api ответил 401 на токен):
// удаляем cookie сессии и ведём на вход с пояснением — вместо страницы
// ошибки. Route handler, а не страница: писать cookie можно только здесь
// или в server action.
export async function GET() {
  await signOut({ redirectTo: "/login?expired=1" });
}
