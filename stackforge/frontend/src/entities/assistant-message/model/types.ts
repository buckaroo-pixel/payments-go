export type AssistantMessageRole = "user" | "assistant";

// Карточка найденной агентом сущности (задача и т.п.): собрана сервером из
// данных инструмента, ссылка — внутренняя.
export interface AssistantCard {
  kind: string;
  id: number;
  title: string;
  meta: string;
  href: string;
}

// Шаг работы агента — вызов инструмента: подпись («Ищу задачи: рекурсия»),
// исход, сводка («Найдено: 5») и найденные карточки.
export interface AssistantStep {
  id: string;
  name: string;
  label: string;
  status: "done" | "error";
  summary: string;
  cards: AssistantCard[];
}

export interface AssistantMessage {
  id: number;
  role: AssistantMessageRole;
  content: string;
  steps: AssistantStep[];
  created_at: string;
}
