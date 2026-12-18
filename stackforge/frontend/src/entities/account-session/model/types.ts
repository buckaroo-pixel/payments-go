// AccountSession — вход пользователя на одном устройстве (GET /me/sessions).
// device — «Chrome · Linux», собранный сервером из User-Agent; current —
// сессия, из которой сделан запрос.
export interface AccountSession {
  id: string;
  device: string;
  ip: string;
  created_at: string | null;
  last_seen_at: string | null;
  current: boolean;
}
