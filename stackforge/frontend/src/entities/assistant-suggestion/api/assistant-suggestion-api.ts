import "server-only";
import { coreApiFetch } from "@/shared/api";

// Подсказки-вопросы для пустого экрана Stacky: сервер отдаёт случайный набор,
// по одной из каждой темы. Это украшение, а не данные экрана: сбой запроса
// не должен ронять страницу — тогда подсказок просто нет.
export async function listAssistantSuggestions(accessToken: string, limit = 4): Promise<string[]> {
  try {
    const res = await coreApiFetch<{ items: string[] }>("/assistant/suggestions", {
      accessToken,
      query: { limit },
    });
    return res.items;
  } catch {
    return [];
  }
}
