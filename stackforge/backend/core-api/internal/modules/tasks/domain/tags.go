package domain

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// MaxTags/MaxTagLen — пределы набора тегов одной задачи: тег — короткая
// метка для фильтра каталога («#строки»), не описание.
const (
	MaxTags   = 10
	MaxTagLen = 32
)

// tagRe — разрешённые символы тега (после нормализации: нижний регистр,
// пробелы уже заменены дефисами).
var tagRe = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}+#.\-]*$`)

// NormalizeTags приводит набор тегов к единому виду до сохранения: обрезает
// пробелы и ведущие «#» (решётку рисует витрина, в данных её нет), переводит
// в нижний регистр, внутренние пробелы заменяет дефисом, выкидывает пустые и
// повторы (порядок первого вхождения сохраняется). Без этого «Строки»,
// «#строки» и « строки » стали бы тремя разными тегами в фильтре каталога.
// Символы тега — по списку разрешённых (tagRe): буквы любого алфавита,
// цифры, дефис и «+», «#», «.» — ради c++, c#, node.js; первый символ —
// буква или цифра. Всё остальное (запятая, пробелы, скобки, слеши,
// кавычки, эмодзи) отвергается: тег — метка фильтра, фильтр каталога
// принимает теги списком через запятую (?tags=a,b). В базе вдобавок CHECK
// tags_name_no_comma (миграция 53) — страховка от записи в обход домена.
// Всегда возвращает непустой срез ([] для пустого набора, не nil).
func NormalizeTags(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, tag := range raw {
		tag = strings.TrimLeft(strings.TrimSpace(tag), "#")
		tag = strings.ToLower(strings.Join(strings.Fields(tag), "-"))
		if tag == "" || seen[tag] {
			continue
		}
		if !tagRe.MatchString(tag) {
			return nil, apperr.Invalid(fmt.Sprintf("тег %q: допустимы буквы, цифры, дефис и знаки + # . — начинается с буквы или цифры", tag))
		}
		if utf8.RuneCountInString(tag) > MaxTagLen {
			return nil, apperr.Invalid(fmt.Sprintf("тег %q длиннее %d символов", tag, MaxTagLen))
		}
		seen[tag] = true
		out = append(out, tag)
	}
	if len(out) > MaxTags {
		return nil, apperr.Invalid(fmt.Sprintf("у задачи не больше %d тегов", MaxTags))
	}
	return out, nil
}
