// Черновики редактора — удобство одного браузера, не данные платформы:
// код по задаче и языку и последний выбранный язык лежат в localStorage под
// ключом пользователя (на общем компьютере черновики не смешиваются).
// Хранилище может быть недоступно (приватный режим, квота) — тогда просто
// работаем без черновиков.

function key(userId: number, taskId: number, suffix: string): string {
  return `sf:u${userId}:task:${taskId}:${suffix}`;
}

function read(k: string): string | null {
  try {
    return window.localStorage.getItem(k);
  } catch {
    return null;
  }
}

function write(k: string, value: string): void {
  try {
    window.localStorage.setItem(k, value);
  } catch {
    // без черновика — не ошибка
  }
}

export function readDraft(userId: number, taskId: number, languageId: number): string | null {
  return read(key(userId, taskId, `code:${languageId}`));
}

export function writeDraft(userId: number, taskId: number, languageId: number, code: string): void {
  write(key(userId, taskId, `code:${languageId}`), code);
}

export function readLanguage(userId: number, taskId: number): number | null {
  const v = read(key(userId, taskId, "lang"));
  const n = v ? Number(v) : NaN;
  return Number.isFinite(n) ? n : null;
}

export function writeLanguage(userId: number, taskId: number, languageId: number): void {
  write(key(userId, taskId, "lang"), String(languageId));
}
