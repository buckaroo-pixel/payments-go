package mailer

import (
	"fmt"
	"html"
	"strings"
)

// Message — письмо в двух видах: Text — запасной (клиенты без HTML, логи,
// проверки в тестах), HTML — основной, оформленный в стиле платформы.
type Message struct {
	Text string
	HTML string
}

// Letter — содержимое письма до вёрстки: заголовок, абзацы, необязательная
// кнопка (единственный CTA — ember, как в интерфейсе) и мелкая сноска.
type Letter struct {
	Preheader  string   // скрытый текст-превью в списке писем
	Title      string   // заголовок письма
	Paragraphs []string // абзацы; HTML не допускается — экранируется
	Items      []Item   // необязательный список пунктов (дайджест): заголовок, текст и ссылка
	Button     *Button
	Note       string // сноска под кнопкой: срок действия, «если это не вы»
}

// Item — пункт списка в письме; URL необязателен.
type Item struct {
	Title string
	Body  string
	URL   string
}

// Button — кнопка-ссылка письма.
type Button struct {
	Label string
	URL   string
}

// Цвета — роли из дизайн-системы (светлая тема: письма читают на любом фоне,
// тёмную клиенты рисуют сами). Шрифтов платформы в почте нет — системные
// стеки с тем же характером: моноширинный для заголовков, гротеск для текста.
const (
	colBg     = "#F0F0FA"
	colCard   = "#FFFFFF"
	colBorder = "#D8D8EB"
	colText   = "#17171F"
	colMuted  = "#5C5C78"
	colBrand  = "#312E81"
	colState  = "#DB2777"
	colEmber  = "#FB923C"

	fontMono = "'JetBrains Mono',SFMono-Regular,Menlo,Consolas,'Liberation Mono',monospace"
	fontSans = "Liter,-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif"
)

// Compose собирает письмо из содержимого: HTML-вёрстка на таблицах и
// inline-стилях (так читают все почтовые клиенты) плюс текстовый вариант.
func Compose(l Letter) Message {
	return Message{Text: l.text(), HTML: l.html()}
}

func (l Letter) text() string {
	var b strings.Builder
	b.WriteString(l.Title + "\n\n")
	for _, p := range l.Paragraphs {
		b.WriteString(p + "\n\n")
	}
	for _, it := range l.Items {
		b.WriteString("• " + it.Title + "\n  " + it.Body + "\n")
		if it.URL != "" {
			b.WriteString("  " + it.URL + "\n")
		}
		b.WriteString("\n")
	}
	if l.Button != nil {
		b.WriteString(l.Button.Label + ":\n" + l.Button.URL + "\n\n")
	}
	if l.Note != "" {
		b.WriteString(l.Note + "\n\n")
	}
	b.WriteString("— StackForge")
	return b.String()
}

func (l Letter) html() string {
	var b strings.Builder
	e := html.EscapeString
	fmt.Fprintf(&b, `<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light"><title>%s</title></head>`, e(l.Title))
	fmt.Fprintf(&b, `<body style="margin:0;padding:0;background:%s;">`, colBg)
	if l.Preheader != "" {
		fmt.Fprintf(&b, `<div style="display:none;max-height:0;overflow:hidden;opacity:0;color:%s;">%s</div>`, colBg, e(l.Preheader))
	}
	fmt.Fprintf(&b, `<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" style="background:%s;"><tr><td align="center" style="padding:32px 16px;">`, colBg)
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;">`)

	// Шапка: три шеврона логотипа полосами (индиго, pink, ember) и название.
	fmt.Fprintf(&b, `<tr><td style="padding:0 0 16px 0;"><table role="presentation" cellpadding="0" cellspacing="0"><tr>`+
		`<td style="padding-right:10px;"><table role="presentation" cellpadding="0" cellspacing="0">`+
		`<tr><td width="8" height="3" style="background:%s;font-size:0;line-height:0;">&nbsp;</td><td width="14" height="3" style="background:%s;font-size:0;line-height:0;">&nbsp;</td><td width="8" height="3" style="background:%s;font-size:0;line-height:0;">&nbsp;</td></tr>`+
		`</table></td>`+
		`<td style="font-family:%s;font-size:18px;font-weight:700;color:%s;letter-spacing:-0.3px;">StackForge</td></tr></table></td></tr>`,
		colBrand, colState, colEmber, fontMono, colBrand)

	// Карточка: рамка 1 px, верхняя линия индиго 2 px, скругление 4 px, без теней.
	fmt.Fprintf(&b, `<tr><td style="background:%s;border:1px solid %s;border-top:2px solid %s;border-radius:4px;padding:28px 28px 24px 28px;">`, colCard, colBorder, colBrand)
	fmt.Fprintf(&b, `<h1 style="margin:0 0 16px 0;font-family:%s;font-size:21px;line-height:1.3;font-weight:700;letter-spacing:-0.3px;color:%s;">%s</h1>`, fontMono, colText, e(l.Title))
	for _, p := range l.Paragraphs {
		fmt.Fprintf(&b, `<p style="margin:0 0 14px 0;font-family:%s;font-size:15px;line-height:1.6;color:%s;">%s</p>`, fontSans, colText, e(p))
	}
	for _, it := range l.Items {
		title := e(it.Title)
		if it.URL != "" {
			title = fmt.Sprintf(`<a href="%s" style="color:%s;text-decoration:none;">%s</a>`, e(it.URL), colBrand, title)
		}
		fmt.Fprintf(&b, `<div style="margin:0 0 12px 0;padding:12px 14px;border:1px solid %s;border-left:2px solid %s;border-radius:4px;">`+
			`<div style="font-family:%s;font-size:14px;font-weight:700;color:%s;">%s</div>`+
			`<div style="margin-top:4px;font-family:%s;font-size:14px;line-height:1.5;color:%s;">%s</div></div>`,
			colBorder, colBrand, fontMono, colText, title, fontSans, colMuted, e(it.Body))
	}
	if l.Button != nil {
		fmt.Fprintf(&b, `<table role="presentation" cellpadding="0" cellspacing="0" style="margin:22px 0 8px 0;"><tr><td style="background:%s;border-radius:4px;">`+
			`<a href="%s" style="display:inline-block;padding:12px 22px;font-family:%s;font-size:14px;font-weight:700;color:%s;text-decoration:none;">%s</a></td></tr></table>`,
			colEmber, e(l.Button.URL), fontMono, colText, e(l.Button.Label))
		fmt.Fprintf(&b, `<p style="margin:12px 0 0 0;font-family:%s;font-size:12px;line-height:1.5;color:%s;">Кнопка не работает? Скопируйте ссылку в браузер:<br><a href="%s" style="color:%s;word-break:break-all;">%s</a></p>`,
			fontSans, colMuted, e(l.Button.URL), colBrand, e(l.Button.URL))
	}
	if l.Note != "" {
		fmt.Fprintf(&b, `<p style="margin:20px 0 0 0;padding-top:16px;border-top:1px solid %s;font-family:%s;font-size:13px;line-height:1.5;color:%s;">%s</p>`, colBorder, fontSans, colMuted, e(l.Note))
	}
	b.WriteString(`</td></tr>`)

	fmt.Fprintf(&b, `<tr><td style="padding:16px 4px 0 4px;font-family:%s;font-size:12px;line-height:1.5;color:%s;">Письмо отправлено автоматически платформой StackForge — отвечать на него не нужно.</td></tr>`, fontSans, colMuted)
	b.WriteString(`</table></td></tr></table></body></html>`)
	// Строки письма ограничены 998 символами (RFC 5322) — переносим между тегами.
	return strings.ReplaceAll(b.String(), "><", ">\n<")
}
