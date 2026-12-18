package postgres

import (
	"context"
	"fmt"
	"strings"

	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

// catalogHidden — задача не видна студентам: требует проверки
// (tasksdomain.RequiresVerification — код или автопроверка песочницы) и ещё
// не проверена (tasksdomain.Verified). Правило то же, что у домена, — в SQL,
// чтобы фильтр и счётчики не тянули в Go весь каталог.
const catalogHidden = `(t.verified_at IS NULL AND (t.type = 'code_judge' OR COALESCE(t.check_mode = 'auto', false)))`

// catalogWhere — отбор миссий каталога ($1–$13 — см. catalogFilterArgs).
// Теги — точные имена через подзапрос по core.task_tags (первичный ключ
// (task_id, tag_id) и индекс по tag_id), без размножения строк: задача
// проходит, если у неё есть все выбранные теги (имена в core.tags
// уникальны, поэтому число совпавших равно числу выбранных). Поиск — по
// названию или по имени тега, ILIKE с экранированным шаблоном; название
// обслуживает триграммный индекс tasks_title_trgm_idx (миграция 000038),
// тегов на задачу единицы. Ведущий «#» в запросе отбрасывается — теги так
// и показываются. Набор тиров ($11–$13) —
// таблица, собранная вызывающим по правилам rankdomain.
const catalogWhere = `
	WHERE t.course_id IS NULL
	  AND (NOT $1 OR NOT ` + catalogHidden + `)
	  AND ($2::text = '' OR t.type = $2)
	  AND (cardinality($3::text[]) = 0 OR (
	        SELECT count(*) FROM core.task_tags tt JOIN core.tags g ON g.id = tt.tag_id
	        WHERE tt.task_id = t.id AND g.name = ANY($3)) = cardinality($3))
	  AND ($4::int IS NULL OR t.kyu_tier = $4)
	  AND ($5::int IS NULL OR t.dan_tier = $5)
	  AND NOT (t.id = ANY($6::bigint[]))
	  AND (NOT $7 OR t.id = ANY($8::bigint[]))
	  AND (cardinality($9::text[]) = 0 OR t.difficulty = ANY($9))
	  AND ($10::text = '' OR t.title ILIKE $10 OR EXISTS (
	        SELECT 1 FROM core.task_tags tt JOIN core.tags g ON g.id = tt.tag_id
	        WHERE tt.task_id = t.id AND g.name ILIKE $10))
	  AND (NOT $11 OR EXISTS (
	        SELECT 1 FROM unnest($12::int[], $13::int[]) AS tf(kyu, dan)
	        WHERE COALESCE(t.kyu_tier, 0) = tf.kyu AND COALESCE(t.dan_tier, 0) = tf.dan))`

// catalogLevelJoin — ключ «по твоему уровню» из таблицы тиров, которую
// передаёт вызывающий ($14–$16, см. tasksport.TierRank); незаданный тир — 0.
const catalogLevelJoin = `
	LEFT JOIN unnest($14::int[], $15::int[], $16::bigint[]) AS lv(kyu, dan, key)
	       ON COALESCE(t.kyu_tier, 0) = lv.kyu AND COALESCE(t.dan_tier, 0) = lv.dan`

// catalogDifficultyJoin — место сложности (0 — easy, по возрастанию) и
// очки додзё за неё ($17–$19, см. difficultyArgs): таблица строится из
// tasksdomain.Difficulties и Difficulty.Points, в SQL чисел нет.
const catalogDifficultyJoin = `
	LEFT JOIN unnest($17::text[], $18::int[], $19::int[]) AS df(name, ord, points)
	       ON df.name = t.difficulty`

// catalogLevelKey — тир без ключа (чего не бывает при полной таблице) —
// в самый конец.
const catalogLevelKey = `COALESCE(lv.key, 9223372036854775807)`

// catalogTitleCollation — русский алфавитный порядок: ICU-сопоставление
// ru-RU (ё рядом с е, строчная и заглавная рядом, латиница после
// кириллицы). Postgres из образов postgres:*-alpine собран с ICU, initdb
// заводит это сопоставление сам — проверено на 16 и 18.
const catalogTitleCollation = `"ru-RU-x-icu"`

// catalogOrder — ORDER BY для каждого порядка. Каждый заканчивается t.id —
// порядок полный, иначе OFFSET на равных ключах мог бы повторить или
// потерять строку между страницами. Тай-брейки — как было у каталога,
// когда он сортировался в браузере: «лёгкие», «свежие» переупорядочивали
// уже отсортированный «по уровню» список устойчивой сортировкой, поэтому
// внутри равных ключей порядок — «по уровню», а у него — по дате создания.
// «Сложные» и «больше очков» устроены так же. Незнакомая сложность (чего
// CHECK в базе не допускает) — в конце обоих порядков по сложности.
var catalogOrder = map[tasksport.CatalogSort]string{
	tasksport.CatalogSortCreated: `t.created_at, t.id`,
	tasksport.CatalogSortLevel:   catalogLevelKey + `, t.created_at, t.id`,
	tasksport.CatalogSortEasy:    `df.ord ASC NULLS LAST, ` + catalogLevelKey + `, t.created_at, t.id`,
	tasksport.CatalogSortHard:    `df.ord DESC NULLS LAST, ` + catalogLevelKey + `, t.created_at, t.id`,
	tasksport.CatalogSortFresh:   `t.created_at DESC, ` + catalogLevelKey + `, t.id`,
	tasksport.CatalogSortTitle:   `t.title COLLATE ` + catalogTitleCollation + `, t.id`,
	tasksport.CatalogSortPoints:  `COALESCE(df.points, 0) DESC, ` + catalogLevelKey + `, t.created_at, t.id`,
}

const catalogColumns = `t.id, t.course_id, t.type, t.lesson_id, t.slug, t.title, t.description, t.difficulty, t.language_id, t.cpu_time_limit, t.check_mode, t.checker_script, t.diagnostic_script, t.sandbox_ttl_minutes, t.kyu_tier, t.dan_tier, t.verified_at, t.created_at, t.updated_at`

// nonNil — пустой срез вместо nil: pgx передаёт nil-срез как NULL, а
// cardinality(NULL) и x = ANY(NULL) — не то, что «пустой список».
func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func catalogFilterArgs(f tasksport.CatalogFilter) []any {
	diffs := make([]string, len(f.Difficulties))
	for i, d := range f.Difficulties {
		diffs[i] = string(d)
	}
	title := ""
	if q := strings.TrimLeft(f.Query, "#"); q != "" {
		title, _ = db.LikePatterns(q)
	}
	tierKyu := make([]int32, len(f.Tiers))
	tierDan := make([]int32, len(f.Tiers))
	for i, tr := range f.Tiers {
		tierKyu[i], tierDan[i] = int32(tr.Kyu), int32(tr.Dan)
	}
	return []any{
		f.VerifiedOnly, string(f.Type), nonNil(f.Tags), f.KyuTier, f.DanTier, nonNil(f.ExcludeIDs),
		f.ByIDs, nonNil(f.IncludeIDs), diffs, title, f.ByTiers, tierKyu, tierDan,
	}
}

func levelArgs(levels []tasksport.TierRank) []any {
	kyu := make([]int32, len(levels))
	dan := make([]int32, len(levels))
	key := make([]int64, len(levels))
	for i, l := range levels {
		kyu[i], dan[i], key[i] = int32(l.Kyu), int32(l.Dan), l.Key
	}
	return []any{kyu, dan, key}
}

// difficultyArgs — таблица сложностей для catalogDifficultyJoin: имя,
// место по возрастанию и очки додзё.
func difficultyArgs() []any {
	names := make([]string, len(tasksdomain.Difficulties))
	ord := make([]int32, len(tasksdomain.Difficulties))
	points := make([]int32, len(tasksdomain.Difficulties))
	for i, d := range tasksdomain.Difficulties {
		names[i], ord[i], points[i] = string(d), int32(i), int32(d.Points())
	}
	return []any{names, ord, points}
}

// ListCatalog — см. порт.
func (r *Repository) ListCatalog(ctx context.Context, q tasksport.CatalogQuery) ([]*tasksdomain.Task, tasksport.CatalogCounts, error) {
	var counts tasksport.CatalogCounts
	order, ok := catalogOrder[q.Sort]
	if !ok {
		return nil, counts, fmt.Errorf("неизвестный порядок каталога %q", q.Sort)
	}
	filterArgs := catalogFilterArgs(q.Filter)

	countQuery := `SELECT count(*), count(*) FILTER (WHERE ` + catalogHidden + `) FROM core.tasks t` + catalogWhere
	if err := r.pool.QueryRow(ctx, countQuery, filterArgs...).Scan(&counts.Total, &counts.Hidden); err != nil {
		return nil, counts, fmt.Errorf("подсчёт миссий каталога: %w", err)
	}
	if counts.Total == 0 || q.Limit <= 0 || q.Offset >= counts.Total {
		return []*tasksdomain.Task{}, counts, nil
	}

	query := `SELECT ` + catalogColumns + ` FROM core.tasks t` + catalogLevelJoin + catalogDifficultyJoin + catalogWhere +
		` ORDER BY ` + order + ` OFFSET $20 LIMIT $21`
	args := append(append(append(filterArgs, levelArgs(q.Levels)...), difficultyArgs()...), q.Offset, q.Limit)
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, counts, fmt.Errorf("страница каталога миссий: %w", err)
	}
	defer rows.Close()

	list := make([]*tasksdomain.Task, 0, q.Limit)
	for rows.Next() {
		t, err := r.scanTask(rows)
		if err != nil {
			return nil, counts, err
		}
		list = append(list, t)
	}
	return list, counts, rows.Err()
}

// CatalogIDs — см. порт.
func (r *Repository) CatalogIDs(ctx context.Context, f tasksport.CatalogFilter, levels []tasksport.TierRank) ([]int64, error) {
	query := `SELECT t.id FROM core.tasks t` + catalogLevelJoin + catalogWhere +
		` ORDER BY ` + catalogOrder[tasksport.CatalogSortLevel]
	rows, err := r.pool.Query(ctx, query, append(catalogFilterArgs(f), levelArgs(levels)...)...)
	if err != nil {
		return nil, fmt.Errorf("id миссий каталога: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение id миссии: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CatalogTags — см. порт. При равной частоте — по имени, чтобы порядок
// чипов не прыгал между запросами.
func (r *Repository) CatalogTags(ctx context.Context, verifiedOnly bool, branch tasksdomain.Type) ([]tasksport.TagCount, error) {
	const query = `
		SELECT g.name, count(*) AS n
		FROM core.task_tags tt
		JOIN core.tags g ON g.id = tt.tag_id
		JOIN core.tasks t ON t.id = tt.task_id
		WHERE t.course_id IS NULL AND (NOT $1 OR NOT ` + catalogHidden + `)
		  AND ($2::text = '' OR t.type = $2)
		GROUP BY g.name
		ORDER BY n DESC, g.name`
	rows, err := r.pool.Query(ctx, query, verifiedOnly, string(branch))
	if err != nil {
		return nil, fmt.Errorf("теги каталога: %w", err)
	}
	defer rows.Close()

	tags := make([]tasksport.TagCount, 0)
	for rows.Next() {
		var tc tasksport.TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, fmt.Errorf("чтение тега каталога: %w", err)
		}
		tags = append(tags, tc)
	}
	return tags, rows.Err()
}
