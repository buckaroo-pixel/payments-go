// markdownSpeech — текст ответа для озвучивания: без разметки, блоки кода
// заменены короткой фразой (читать код вслух бессмысленно), ссылки — только
// подписью.
export function markdownSpeech(md: string): string {
  return md
    .replace(/```[\s\S]*?```/g, " Фрагмент кода. ")
    .split("\n")
    .map((line) => line.replace(/^\s*#{1,6}\s+/, "").replace(/^\s*(?:[-*+]|\d+\.)\s+/, "").replace(/^\s*>\s?/, ""))
    .join("\n")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__|\*|~~|`)/g, "")
    .replace(/\|/g, " ")
    .replace(/\n{2,}/g, ". ")
    .replace(/\s+/g, " ")
    .trim();
}
