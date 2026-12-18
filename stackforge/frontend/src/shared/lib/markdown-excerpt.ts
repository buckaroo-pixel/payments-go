// markdownExcerpt — короткий текст для превью (карточки каталога) из
// Markdown-описания: без заголовков, блоков кода, разметки выделения, ссылок
// и маркеров списков. Полный текст с разметкой рисует shared/ui/Markdown на
// странице сущности; в карточке нужна только суть в пару строк.
export function markdownExcerpt(md: string, maxLength = 220): string {
  const text = md
    .replace(/```[\s\S]*?```/g, " ")
    .split("\n")
    .map((line) => line.replace(/^\s*#{1,6}\s+/, "").replace(/^\s*(?:[-*+]|\d+\.)\s+/, "").replace(/^\s*>\s?/, ""))
    .join(" ")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__|\*|_|~~|`)/g, "")
    .replace(/\s+/g, " ")
    .trim();
  if (text.length <= maxLength) return text;
  const cut = text.slice(0, maxLength);
  const lastSpace = cut.lastIndexOf(" ");
  return `${(lastSpace > maxLength * 0.6 ? cut.slice(0, lastSpace) : cut).trimEnd()}…`;
}
