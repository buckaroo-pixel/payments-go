// Package domain — агрегат Course. Инварианты (обязательный title,
// допустимый Type) защищены самим агрегатом через конструктор и методы,
// а не проверяются снаружи в application.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

type Type string

const (
	TypeCodeJudge  Type = "code_judge"
	TypeSSHSandbox Type = "ssh_sandbox"
)

func (t Type) Valid() bool {
	return t == TypeCodeJudge || t == TypeSSHSandbox
}

// Audience — для кого курс. university — курс вуза: потоки, преподаватель,
// журнал, дедлайны, доступ по приглашению. platform — наш собственный курс
// для самостоятельного обучения: без потока и преподавателя (поэтому без
// ручной проверки), свой темп, продаётся (Offer.PriceRub; 0 — бесплатный).
type Audience string

const (
	AudienceUniversity Audience = "university"
	AudiencePlatform   Audience = "platform"
)

func (a Audience) Valid() bool { return a == AudienceUniversity || a == AudiencePlatform }

// MaxPriceRub — потолок цены в рублях: защита от опечатки в лишний нуль.
const MaxPriceRub = 1_000_000

// Offer — «коммерческая» часть курса: для кого он и сколько стоит. Нулевое
// значение — вузовский бесплатный курс (как все курсы до появления платформенных).
type Offer struct {
	Audience Audience
	PriceRub int
}

// State — жизненный цикл курса (Волна 2, Блок 2). Черновик не виден вузам
// (роль teacher) и студентам ни в списках, ни по прямой ссылке — только
// admin, кто его строит. Переходы: draft->live (Publish, публикация —
// необратима, live->draft не существует: то, что уже видели студенты, в
// черновик не возвращается), live->archived (Archive — идущие потоки
// доживают до конца, запрещено только заводить новые), archived->live
// (Unarchive — прогресс студентов считается из сабмитов, от состояния курса
// не зависит, возврат из архива ничего не ломает).
type State string

const (
	StateDraft    State = "draft"
	StateLive     State = "live"
	StateArchived State = "archived"
)

func (s State) Valid() bool {
	return s == StateDraft || s == StateLive || s == StateArchived
}

// Slug — value object: непустой стабильный идентификатор курса в URL.
type Slug string

func NewSlug(s string) (Slug, error) {
	if s == "" {
		return "", apperr.Invalid("slug обязателен")
	}
	return Slug(s), nil
}

func (s Slug) String() string { return string(s) }

// Course — агрегат. Поля приватные: менять их можно только через методы,
// которые проверяют инварианты; снаружи пакета доступен только через
// геттеры и adapters/in/http.DTO.
type Course struct {
	id          int64
	slug        Slug
	title       string
	description string
	// highlights — короткие пункты для карточки витрины (см. NormalizeHighlights).
	highlights []string
	courseType Type
	state      State
	audience   Audience
	priceRub   int
	// persistedState — состояние, в котором курс лежит в базе (прочитан или
	// последний раз сохранён): Save обновляет курс только из него, чтобы
	// параллельные запросы (правка названия и публикация, публикация и
	// архивация) не затирали переход друг друга — иначе правка черновика,
	// начатая до публикации, вернула бы опубликованный курс в draft.
	persistedState State
	createdAt      time.Time
	updatedAt      time.Time
}

// NewCourse создаёт новый курс, проверяя инварианты на месте — невалидный
// Course просто нельзя сконструировать. Новый курс всегда начинается
// черновиком: публикация — отдельное осознанное действие (см. Publish).
func NewCourse(slug Slug, title, description string, courseType Type) (*Course, error) {
	if title == "" {
		return nil, apperr.Invalid("title обязателен")
	}
	if !courseType.Valid() {
		return nil, apperr.Invalid("type должен быть code_judge или ssh_sandbox")
	}
	return &Course{slug: slug, title: title, description: description, courseType: courseType, state: StateDraft, audience: AudienceUniversity}, nil
}

// Hydrate реконструирует Course из уже персистентного и валидного
// состояния (SELECT-путь адаптера) — в отличие от NewCourse не проверяет
// инварианты повторно, доверяет БД.
func Hydrate(id int64, slug Slug, title, description string, highlights []string, courseType Type, state State, offer Offer, createdAt, updatedAt time.Time) *Course {
	return &Course{
		id: id, slug: slug, title: title, description: description, highlights: highlights,
		courseType: courseType, state: state, audience: offer.Audience, priceRub: offer.PriceRub, persistedState: state, createdAt: createdAt, updatedAt: updatedAt,
	}
}

// MarkPersisted — единственный экспортированный мутатор, которым адаптер
// вправе трогать агрегат снаружи пакета: заносит id/таймстемпы, сгенерированные
// БД при INSERT/UPDATE ... RETURNING. Для UPDATE id/createdAt те же, меняется
// только updatedAt — вызывается тем же методом, отдельного не заводим.
func (c *Course) MarkPersisted(id int64, createdAt, updatedAt time.Time) {
	c.id = id
	c.createdAt = createdAt
	c.updatedAt = updatedAt
	c.persistedState = c.state
}

// PersistedState — см. поле persistedState.
func (c *Course) PersistedState() State { return c.persistedState }

// Rename меняет title/description. Slug и Type стабильны и не редактируются:
// slug — ключ, а Type определяет форму всех Task курса (см. пакет tasks) —
// смена типа задним числом рассинхронизировала бы уже созданные задачи с
// курсом, поэтому Type фиксируется при создании навсегда.
func (c *Course) Rename(title, description string) error {
	if title == "" {
		return apperr.Invalid("title обязателен")
	}
	c.title = title
	c.description = description
	return nil
}

const (
	// MaxHighlights и MaxHighlightLength — границы хайлайтов: карточка витрины
	// показывает их целиком, без обрезки, поэтому список короткий.
	MaxHighlights      = 6
	MaxHighlightLength = 120
)

// NormalizeHighlights убирает пробелы и пустые строки и проверяет границы.
// Результат — всегда непустой срез (nil в JSON стал бы null).
func NormalizeHighlights(list []string) ([]string, error) {
	out := make([]string, 0, len(list))
	for _, h := range list {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if utf8.RuneCountInString(h) > MaxHighlightLength {
			return nil, apperr.Invalid("пункт хайлайтов длиннее 120 символов")
		}
		out = append(out, h)
	}
	if len(out) > MaxHighlights {
		return nil, apperr.Invalid("хайлайтов не больше 6")
	}
	return out, nil
}

// SetHighlights заменяет хайлайты курса.
func (c *Course) SetHighlights(list []string) error {
	norm, err := NormalizeHighlights(list)
	if err != nil {
		return err
	}
	c.highlights = norm
	return nil
}

// ApplyOffer задаёт аудиторию и цену. Аудиторию можно менять только у
// черновика: после публикации у вузовского курса уже могут быть потоки, а у
// платформенного — самостоятельные студенты, и «перекрасить» курс значило бы
// сломать им доступ. Цена платформенного курса правится в любой момент. Пустая
// аудитория в offer — «не менять».
func (c *Course) ApplyOffer(o Offer) error {
	if o.Audience == "" {
		o.Audience = c.audience
	}
	if !o.Audience.Valid() {
		return apperr.Invalid("audience должен быть university или platform")
	}
	if o.Audience != c.audience && c.state != StateDraft {
		return apperr.Invalid("аудиторию курса нельзя менять после публикации")
	}
	if o.PriceRub < 0 || o.PriceRub > MaxPriceRub {
		return apperr.Invalid("цена должна быть от 0 до 1 000 000 ₽")
	}
	if o.Audience == AudienceUniversity && o.PriceRub != 0 {
		return apperr.Invalid("цена есть только у платформенного курса")
	}
	c.audience, c.priceRub = o.Audience, o.PriceRub
	return nil
}

// Publish — draft -> live. Публиковать можно только черновик.
func (c *Course) Publish() error {
	if c.state != StateDraft {
		return apperr.Invalid("опубликовать можно только черновик")
	}
	c.state = StateLive
	return nil
}

// Archive — live -> archived. Идущие потоки продолжаются как есть (см.
// package doc, State) — этот метод только переключает флаг, ничего не
// делает с groups/enrollments напрямую: они уже не зависят от состояния
// курса ни в чтении, ни в записи, кроме запрета на новый поток (см. groups).
func (c *Course) Archive() error {
	if c.state != StateLive {
		return apperr.Invalid("архивировать можно только идущий курс")
	}
	c.state = StateArchived
	return nil
}

// Unarchive — archived -> live. Ничего не пересчитывает: прогресс студентов
// уже считается из сабмитов, не из состояния курса.
func (c *Course) Unarchive() error {
	if c.state != StateArchived {
		return apperr.Invalid("вернуть из архива можно только архивный курс")
	}
	c.state = StateLive
	return nil
}

func (c *Course) ID() int64           { return c.id }
func (c *Course) Slug() Slug          { return c.slug }
func (c *Course) Title() string       { return c.title }
func (c *Course) Description() string { return c.description }

// Highlights — пункты для витрины; пустой срез, не nil.
func (c *Course) Highlights() []string {
	if c.highlights == nil {
		return []string{}
	}
	return c.highlights
}
func (c *Course) Type() Type         { return c.courseType }
func (c *Course) Audience() Audience { return c.audience }

// PriceRub — цена в рублях; 0 — бесплатный курс.
func (c *Course) PriceRub() int { return c.priceRub }

// Platform — наш курс для самостоятельного обучения.
func (c *Course) Platform() bool { return c.audience == AudiencePlatform }

// Free — доступ бесплатный (вузовский курс или платформенный с нулевой ценой).
func (c *Course) Free() bool           { return c.priceRub == 0 }
func (c *Course) State() State         { return c.state }
func (c *Course) CreatedAt() time.Time { return c.createdAt }
func (c *Course) UpdatedAt() time.Time { return c.updatedAt }

// CourseCreated — публикуется после успешного создания курса.
type CourseCreated struct {
	CourseID int64
	Slug     string
}

func (CourseCreated) Name() string { return "courses.CourseCreated" }
