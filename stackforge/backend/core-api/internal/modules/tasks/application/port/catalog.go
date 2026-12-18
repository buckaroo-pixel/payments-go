package port

import tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"

// CatalogSort — порядок каталога миссий, который tasks умеет выдать сам.
// "По проценту сдач" сюда не входит: процент — статистика submissions,
// tasks её не видит; этот порядок собирает составной эндпоинт (tasks отдаёт
// id в порядке CatalogSortLevel, submissions переупорядочивает их по
// проценту, см. httpserver.handleListMissions).
type CatalogSort string

const (
	// CatalogSortCreated — по дате создания, старые первыми (каталог
	// мастерской у админа).
	CatalogSortCreated CatalogSort = ""
	// CatalogSortLevel — «по твоему уровню»: по ключу тира из
	// CatalogQuery.Levels, при равенстве — по дате создания.
	CatalogSortLevel CatalogSort = "level"
	// CatalogSortEasy — «сначала лёгкие»: по сложности easy → expert, внутри
	// сложности — как CatalogSortLevel.
	CatalogSortEasy CatalogSort = "easy"
	// CatalogSortFresh — «сначала свежие»: новые первыми, при одинаковой дате
	// — как CatalogSortLevel.
	CatalogSortFresh CatalogSort = "fresh"
	// CatalogSortHard — «сначала сложные»: зеркало CatalogSortEasy по
	// сложности (expert → easy), внутри сложности — как CatalogSortLevel.
	CatalogSortHard CatalogSort = "hard"
	// CatalogSortTitle — «по названию»: по алфавиту с русскими правилами
	// сравнения (ICU-сопоставление ru-RU), при равном названии — по id.
	CatalogSortTitle CatalogSort = "title"
	// CatalogSortPoints — «больше очков»: по очкам додзё задачи
	// (tasksdomain.Difficulty.Points) по убыванию, при равных очках — как
	// CatalogSortLevel.
	CatalogSortPoints CatalogSort = "points"
)

// TierRank — место тира задачи в порядке «по твоему уровню» для конкретного
// зрителя: Key меньше — выше в списке. Kyu/Dan — тир задачи, 0 — не задан
// (у задачи ровно одно из двух, у старых строк может не быть ни одного).
// Считает вызывающий (правило доступности и дистанции — rankdomain, tasks
// его не знает), tasks только сортирует по готовым ключам: тиров всего
// восемнадцать, поэтому ключи передаются таблицей, а не правилом в SQL —
// и у правила остаётся один источник истины.
type TierRank struct {
	Kyu, Dan int
	Key      int64
}

// Tier — тир задачи: Kyu или Dan, 0 — не задан (как в TierRank).
type Tier struct {
	Kyu, Dan int
}

// CatalogFilter — какие миссии попадают в каталог. Пустые поля не
// фильтруют; все заданные условия складываются через И.
type CatalogFilter struct {
	// VerifiedOnly — только проверенные (студент не видит непроверенных).
	VerifiedOnly bool
	// Type — ветка (code_judge/ssh_sandbox), "" — обе.
	Type tasksdomain.Type
	// Tags — точные имена тегов; у задачи должны быть ВСЕ.
	Tags []string
	// Difficulties — сложность задачи — любая из перечисленных.
	Difficulties []tasksdomain.Difficulty
	// Query — подстрока названия или имени тега без учёта регистра (ведущий
	// «#» отбрасывается), "" — без поиска.
	Query string
	// KyuTier/DanTier — ровно этот тир.
	KyuTier, DanTier *int
	// ByTiers — фильтр по набору тиров Tiers включён; пустой Tiers при
	// ByTiers — не подходит ни одна задача (например, «на вырост» у 7 дана).
	// Какие тиры входят в набор («мой уровень», «на вырост»), решает
	// вызывающий по правилам rankdomain — tasks только отбирает по списку.
	ByTiers bool
	Tiers   []Tier
	// ExcludeIDs — без этих задач (например, уже решённых).
	ExcludeIDs []int64
	// ByIDs — только задачи из IncludeIDs (пустой список — ни одной):
	// состояние зрителя (решённые, начатые) — у submissions, tasks получает
	// готовый набор id.
	ByIDs      bool
	IncludeIDs []int64
}

// CatalogQuery — страница каталога: фильтр, порядок и окно.
type CatalogQuery struct {
	Filter CatalogFilter
	Sort   CatalogSort
	// Levels — ключи тиров для порядка «по уровню» и тай-брейков
	// остальных порядков; тир без ключа
	// уходит в конец.
	Levels []TierRank
	Offset int
	// Limit — размер окна; 0 — только счётчики, без строк.
	Limit int
}

// TagCount — тег каталога и число миссий с ним.
type TagCount struct {
	Tag   string
	Count int
}

// CatalogCounts — сколько миссий проходит фильтр и сколько из них не видно
// студентам (не проверены; у студента фильтр их уже отсёк — там 0).
type CatalogCounts struct {
	Total  int
	Hidden int
}
