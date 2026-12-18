/** Категория уведомлений с каналами пользователя (`GET /me/notification-settings`). */
export interface NotificationCategory {
  category: string;
  title: string;
  description: string;
  in_app: boolean;
  email: boolean;
}

export type EmailMode = "instant" | "daily";

export interface NotificationSettings {
  /** Как приходят письма: сразу или одним дайджестом в день (в 8:00 по часовому поясу). */
  email_mode: EmailMode;
  timezone: string;
  /** Подключена ли на сервере отправка почты; пока нет, письма не уходят. */
  email_configured: boolean;
  categories: NotificationCategory[];
}
