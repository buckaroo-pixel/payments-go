package domain

// Card — карточка сущности платформы, которую агент нашёл инструментом
// (задача, курс): собирается сервером из данных инструмента, а не пишется
// моделью — модель не может подсунуть чужую ссылку. Meta — короткая строка
// под названием («5 кю · простая · Программирование»).
type Card struct {
	Kind  string
	ID    int64
	Title string
	Meta  string
	Href  string
}

// StepStatus — исход вызова инструмента.
type StepStatus string

const (
	StepDone  StepStatus = "done"
	StepError StepStatus = "error"
)

// Step — один вызов инструмента в ответе агента: что делал (Label), чем
// кончилось (Summary: «Найдено 5»), какие карточки нашёл. Сохраняется вместе
// с сообщением ассистента.
type Step struct {
	ID      string
	Name    string
	Label   string
	Status  StepStatus
	Summary string
	Cards   []Card
}
