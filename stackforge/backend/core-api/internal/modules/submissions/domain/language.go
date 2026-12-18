package domain

import (
	"fmt"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Language — язык решения задачи с автопроверкой: id языка Judge0 и имя для
// выбора в редакторе.
type Language struct {
	ID   int
	Name string
}

// Languages — белый список языков, на которых принимается решение любой
// задачи code_judge (id — нумерация Judge0 1.13.1, её же понимает orchestrator). Тесты
// задачи — stdin/stdout, от языка не зависят, поэтому решение на любом из
// них проверяется теми же тест-кейсами. Язык задачи (tasks.language_id)
// разрешён всегда, даже если его нет в списке, и идёт первым — это язык по
// умолчанию. Контрольные прогоны (проверка задачи) идут на языке задачи:
// они проверяют тест-кейсы, а не язык.
var Languages = []Language{
	{ID: 71, Name: "Python 3"},
	{ID: 63, Name: "JavaScript (Node.js)"},
	{ID: 60, Name: "Go"},
	{ID: 62, Name: "Java"},
	{ID: 54, Name: "C++"},
	{ID: 50, Name: "C"},
	{ID: 51, Name: "C#"},
	{ID: 78, Name: "Kotlin"},
	{ID: 68, Name: "PHP"},
}

func languageName(id int) (string, bool) {
	for _, l := range Languages {
		if l.ID == id {
			return l.Name, true
		}
	}
	return "", false
}

// LanguagesFor — языки, доступные в задаче с языком taskLanguageID: он сам
// первым, дальше белый список без повтора.
func LanguagesFor(taskLanguageID int) []Language {
	name, ok := languageName(taskLanguageID)
	if !ok {
		name = fmt.Sprintf("язык задачи (#%d)", taskLanguageID)
	}
	out := make([]Language, 0, len(Languages)+1)
	out = append(out, Language{ID: taskLanguageID, Name: name})
	for _, l := range Languages {
		if l.ID != taskLanguageID {
			out = append(out, l)
		}
	}
	return out
}

// ResolveLanguage — язык, на котором прогонять решение: не указан — язык
// задачи; указан — только язык задачи или язык из белого списка.
func ResolveLanguage(taskLanguageID int, requested *int) (int, error) {
	if requested == nil || *requested == taskLanguageID {
		return taskLanguageID, nil
	}
	if _, ok := languageName(*requested); !ok {
		return 0, apperr.Invalid("язык решения не поддерживается")
	}
	return *requested, nil
}
