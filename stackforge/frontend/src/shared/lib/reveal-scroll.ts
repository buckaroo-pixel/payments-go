// revealAfterExpand — после раскрытия блока (аккордеон) доматывает ближайший
// прокручиваемый предок так, чтобы раскрытое содержимое оказалось на экране.
// Ждёт конца анимации раскрытия: пока блок растёт, прокручивать некуда, и
// браузер ограничил бы прокрутку старой высотой. Крутит ровно настолько,
// чтобы показать низ блока, и не дальше, чем до верха блока: заголовок
// раскрытого блока не уезжает за край, даже если содержимое выше экрана.
// Блок, который и так виден целиком, не трогает.
const EXPAND_MS = 220;
const MARGIN = 8;

function scrollParent(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const { overflowY } = getComputedStyle(p);
    if ((overflowY === "auto" || overflowY === "scroll") && p.scrollHeight > p.clientHeight) return p;
  }
  return null;
}

export function revealAfterExpand(el: HTMLElement | null): void {
  if (!el) return;
  window.setTimeout(() => {
    if (!el.isConnected) return;
    const parent = scrollParent(el);
    const box = el.getBoundingClientRect();
    const view = parent ? parent.getBoundingClientRect() : { top: 0, bottom: window.innerHeight };
    const hidden = box.bottom + MARGIN - view.bottom;
    if (hidden <= 0) return;
    const room = box.top - view.top - MARGIN;
    const delta = Math.min(hidden, Math.max(room, 0));
    if (delta <= 0) return;
    const behavior: ScrollBehavior = window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
    (parent ?? window).scrollBy({ top: delta, behavior });
  }, EXPAND_MS);
}
