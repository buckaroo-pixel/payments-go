// profileHref — адрес публичного профиля по нику. Одна функция на проект:
// ник ведёт на профиль из лидерборда, дуэлей, обсуждений и шапки.
export function profileHref(nickname: string): string {
  return `/users/${encodeURIComponent(nickname)}`;
}
