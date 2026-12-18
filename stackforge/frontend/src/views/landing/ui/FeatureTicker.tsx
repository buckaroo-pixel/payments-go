const ITEMS = [
  "Автопроверка кода",
  "SSH-песочницы в браузере",
  "Дуэли 1×1",
  "Лидерборд курса",
  "Комментарии к задачам",
  "Роли: студент · преподаватель · админ",
  "Приглашения по email",
];

const REVERSE_ITEMS = [
  "Курсы от преподавателей",
  "Открытая регистрация",
  "Рейтинг уровней",
  "Ручная проверка сабмитов",
  "Роль admin — вся платформа",
  "Аналитика по группе",
  "Инвайты по ссылке",
];

// Разделители идут по кругу brand → state → primary — та же тройка, что и в
// знаке StackForge, лента просто прокручивает её бесконечно.
const DOT_COLOR = ["text-brand", "text-state"] as const;

// Бесконечная лента — не статичный ряд бейджей, а живая деталь между
// секциями; список продублирован трижды (на широких мониторах даже двух
// копий может не хватить, чтобы всегда заполнять видимую область — лучше
// один лишний повтор, чем пустое место) и едет через CSS-анимацию
// (translateX(-33.3333%) — ровно на одну из трёх копий). reverse — вторая
// лента перед подвалом, едет в другую сторону (тот же keyframes marquee,
// но с animation-direction: reverse — см. globals.css), с другим набором
// фраз, чтобы не повторять слово в слово первую.
export function FeatureTicker({ reverse }: { reverse?: boolean }) {
  const base = reverse ? REVERSE_ITEMS : ITEMS;
  const items = [...base, ...base, ...base];
  return (
    // Лента — декор, а текст повторён трижды ради бесшовной прокрутки: скрыта от
    // скринридеров, чтобы они не читали одни и те же фразы по кругу.
    <div aria-hidden className="overflow-hidden border-b border-border bg-brand-soft py-3">
      {/* Отступ — mr-8 на каждом элементе, а не gap на общем ряду: gap даёт
          n-1 промежуток на n элементов, из-за чего одна половина (7
          элементов) оказывается на один gap уже другой, и translateX(-50%)
          не попадает точно на стык — ленту "дёргало" в момент склейки.
          С отступом на каждом элементе (в т.ч. последнем) обе половины
          всегда одной ширины, стык всегда бесшовный. */}
      <div className={reverse ? "animate-marquee-reverse flex w-max items-center" : "animate-marquee flex w-max items-center"}>
        {items.map((item, i) => (
          <span
            key={`${item}-${i}`}
            className="mr-8 flex items-center gap-8 font-mono text-xs whitespace-nowrap text-muted-foreground"
          >
            {item}
            <span aria-hidden className={DOT_COLOR[i % DOT_COLOR.length]}>
              ·
            </span>
          </span>
        ))}
      </div>
    </div>
  );
}
