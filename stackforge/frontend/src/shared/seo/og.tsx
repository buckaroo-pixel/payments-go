import { readFile } from "node:fs/promises";
import path from "node:path";
import { ImageResponse } from "next/og";

// Общая отрисовка Open Graph-картинок (1200×630): карточка при публикации ссылки
// в соцсетях и мессенджерах. Оформление — по дизайн-системе (тёмная тема,
// JetBrains Mono, знак из трёх шевронов). Картинку рисует сервер, поэтому цвета
// заданы значениями, а не ролями Tailwind.

export const OG_SIZE = { width: 1200, height: 630 };
export const OG_CONTENT_TYPE = "image/png";

const BG = "#0B0B16";
const BORDER = "#28283F";
const FG = "#F2F2F7";
const MUTED = "#A3A3BF";
const BRAND = "#818cf8";
const STATE = "#f472b6";
const EMBER = "#fb9d4b";

// Шрифты лежат в public/seo/fonts (JetBrains Mono, лицензия OFL): папка public
// копируется в образ как есть, а читать файлы через fetch(import.meta.url) на
// сборке Turbopack не умеет. Для кириллицы и латиницы у шрифта отдельные файлы
// (подмножества), оба подключены под одним именем: satori берёт глиф из того,
// где он есть.
async function fonts() {
  const load = async (name: string) => {
    const buf = await readFile(path.join(process.cwd(), "public", "seo", "fonts", name));
    return buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.byteLength) as ArrayBuffer;
  };
  const [bold, boldLatin, regular, regularLatin] = await Promise.all([
    load("jetbrains-mono-cyrillic-700-normal.woff"),
    load("jetbrains-mono-latin-700-normal.woff"),
    load("jetbrains-mono-cyrillic-400-normal.woff"),
    load("jetbrains-mono-latin-400-normal.woff"),
  ]);
  return [
    { name: "JetBrains Mono", data: bold, weight: 700 as const, style: "normal" as const },
    { name: "JetBrains Mono", data: boldLatin, weight: 700 as const, style: "normal" as const },
    { name: "JetBrains Mono", data: regular, weight: 400 as const, style: "normal" as const },
    { name: "JetBrains Mono", data: regularLatin, weight: 400 as const, style: "normal" as const },
  ];
}

function Mark() {
  return (
    <svg width="56" height="56" viewBox="0 0 36 36" fill="none" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round">
      <path d="M4,32 L18,24 L32,32" stroke={BRAND} />
      <path d="M8,21 L18,13 L28,21" stroke={STATE} />
      <path d="M12,10 L18,2 L24,10" stroke={EMBER} />
    </svg>
  );
}

// renderOg рисует карточку: надпись-ярлык сверху, крупный заголовок, подзаголовок
// и нижняя строка (цена, рейтинг, адрес).
export async function renderOg({ eyebrow, title, subtitle, footer }: { eyebrow: string; title: string; subtitle?: string; footer?: string }) {
  // Длинное название не должно вылезти за карточку: кегль падает по длине.
  const titleSize = title.length > 70 ? 46 : title.length > 40 ? 56 : 68;
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          background: BG,
          color: FG,
          padding: "56px 72px",
          fontFamily: "JetBrains Mono",
          borderTop: `8px solid ${BRAND}`,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 20 }}>
          <Mark />
          <div style={{ display: "flex", fontSize: 34, fontWeight: 700 }}>StackForge</div>
          <div style={{ display: "flex", marginLeft: "auto", fontSize: 22, color: BRAND, border: `2px solid ${BORDER}`, padding: "8px 18px" }}>
            {eyebrow}
          </div>
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 24 }}>
          <div style={{ display: "flex", fontSize: titleSize, fontWeight: 700, lineHeight: 1.12, letterSpacing: -1 }}>{title}</div>
          {subtitle ? <div style={{ display: "flex", fontSize: 30, color: MUTED, lineHeight: 1.35 }}>{subtitle}</div> : null}
        </div>
        <div style={{ display: "flex", fontSize: 24, color: MUTED, borderTop: `2px solid ${BORDER}`, paddingTop: 24 }}>{footer ?? ""}</div>
      </div>
    ),
    { ...OG_SIZE, fonts: await fonts() },
  );
}
