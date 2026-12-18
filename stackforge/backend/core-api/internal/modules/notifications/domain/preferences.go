package domain

import "gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"

// Category — категория уведомлений, по которой пользователь настраивает каналы.
// Виды уведомлений (kind) группируются в категории: настраивать каждый вид по
// отдельности было бы шумно, а категории понятны человеку.
type Category string

const (
	CategorySchedule   Category = "schedule"   // расписание потока: урок открылся, срок скоро
	CategoryGrading    Category = "grading"    // проверка работ преподавателем
	CategoryTeacher    Category = "teacher"    // заметки преподавателя
	CategoryDuels      Category = "duels"      // вызовы и дуэли
	CategoryEnrollment Category = "enrollment" // запись на курс
	CategoryPurchases  Category = "purchases"  // оплата курсов
)

// Channels — каналы доставки категории.
type Channels struct {
	// InApp — колокольчик в шапке; Email — письмо на почту.
	InApp bool
	Email bool
}

// CategoryInfo — категория для экрана настроек: название и пояснение.
type CategoryInfo struct {
	Category    Category
	Title       string
	Description string
	Default     Channels
}

// categories — все категории в порядке экрана настроек. Значения по умолчанию:
// колокольчик включён везде; письмо — там, где важно не пропустить (сроки, оценки,
// заметки преподавателя), и выключено там, где достаточно колокольчика (дуэли,
// запись на курс).
var categories = []CategoryInfo{
	{CategorySchedule, "Расписание потока", "Урок открылся по расписанию, срок сдачи скоро", Channels{InApp: true, Email: true}},
	{CategoryGrading, "Проверка работ", "Преподаватель зачёл или не зачёл вашу задачу", Channels{InApp: true, Email: true}},
	{CategoryTeacher, "Сообщения преподавателя", "Заметки преподавателя вашего потока", Channels{InApp: true, Email: true}},
	{CategoryDuels, "Дуэли", "Вызов на дуэль и принятый вызов", Channels{InApp: true, Email: false}},
	{CategoryPurchases, "Оплата курсов", "Подтверждение оплаты платного курса", Channels{InApp: true, Email: true}},
	{CategoryEnrollment, "Запись на курс", "Вы записаны на курс", Channels{InApp: true, Email: false}},
}

// Categories — категории в порядке экрана настроек.
func Categories() []CategoryInfo { return append([]CategoryInfo(nil), categories...) }

// ParseCategory проверяет имя категории из запроса.
func ParseCategory(s string) (Category, error) {
	for _, c := range categories {
		if string(c.Category) == s {
			return c.Category, nil
		}
	}
	return "", apperr.Invalid("неизвестная категория уведомлений")
}

// DefaultChannels — каналы категории, пока пользователь их не менял.
func DefaultChannels(c Category) Channels {
	for _, info := range categories {
		if info.Category == c {
			return info.Default
		}
	}
	return Channels{InApp: true}
}

// CategoryOf — категория вида уведомления. Неизвестный вид — колокольчик без
// почты: новый вид уведомления по умолчанию не должен сыпать письмами.
func CategoryOf(kind string) (Category, bool) {
	switch kind {
	case "lesson_opened", "deadline_soon":
		return CategorySchedule, true
	case "grading":
		return CategoryGrading, true
	case "teacher_note":
		return CategoryTeacher, true
	case "duel_challenge", "duel_accepted":
		return CategoryDuels, true
	case "purchase":
		return CategoryPurchases, true
	case "enrollment":
		return CategoryEnrollment, true
	}
	return "", false
}

// ChannelsFor — каналы для вида уведомления с учётом сохранённых настроек (prefs —
// настройки пользователя по категориям; нет записи — значения по умолчанию).
func ChannelsFor(kind string, prefs map[Category]Channels) Channels {
	c, ok := CategoryOf(kind)
	if !ok {
		return Channels{InApp: true}
	}
	if ch, set := prefs[c]; set {
		return ch
	}
	return DefaultChannels(c)
}

// EmailRequested — событие «нужно отправить письмо»: публикуется при создании
// уведомления тем, у кого в настройках включена почта для категории. Само письмо
// отправляет подписчик (канал почты — отдельный потребитель, как у любого канала):
// адрес и подтверждённость берутся на момент отправки, а не при публикации.
type EmailRequested struct {
	UserID   int64   `json:"user_id"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Body     string  `json:"body"`
	Link     *string `json:"link,omitempty"`
	DedupKey string  `json:"dedup_key"`
}

func (EmailRequested) Name() string { return "notifications.EmailRequested" }
