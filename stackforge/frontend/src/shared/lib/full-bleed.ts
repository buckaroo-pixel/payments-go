// Экраны без внутренних отступов и точечной сетки рабочей области: урок и
// комната дуэли (см. CLAUDE.md, "Дизайн-система" → "Каркас"). Регэксп, не
// точный путь — /courses/[id]/lessons/[lessonId], /duels/[id]; список дуэлей
// (/duels) остаётся обычным экраном с сеткой.
const FULL_BLEED = [
  /^\/courses\/[^/]+\/lessons\/[^/]+/,
  /^\/duels\/[^/]+/,
  // Страница задачи — раскладка как у шага «Задача» урока; её сабмиты — обычный экран.
  /^\/missions\/[^/]+$/,
  /^\/courses\/[^/]+\/tasks\/[^/]+$/,
  // Stacky — чат на всю рабочую область, как урок/дуэль/задача.
  /^\/stacky/,
];

export function isFullBleed(pathname: string): boolean {
  return FULL_BLEED.some((re) => re.test(pathname));
}
