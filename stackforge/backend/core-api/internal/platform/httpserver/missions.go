package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	taskshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/in/http"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// Каталог "Миссий" (задачи вне курсов) — составной: tasks (отбор, порядок,
// окно), submissions (статистика решения, состояние зрителя, порядок «по
// проценту сдач»), rank+duels (кю и дан зрителя — «по твоему уровню»).
// Живёт здесь, а не в модуле tasks: submissions строится после tasks
// (зависит от tasks.Query), и tasks не может держать порт на submissions.

// sortRate/sortPopular — «по проценту сдач» и «популярные»: порядки,
// ключ которых живёт вне tasks (статистика submissions, см.
// tasksport.CatalogSort).
const (
	sortRate    = "rate"
	sortPopular = "popular"
)

// catalogSorts — допустимые ?sort=. Пусто — по дате создания (каталог
// мастерской у админа).
var catalogSorts = map[string]bool{
	string(tasksport.CatalogSortCreated): true,
	string(tasksport.CatalogSortLevel):   true,
	string(tasksport.CatalogSortEasy):    true,
	string(tasksport.CatalogSortHard):    true,
	string(tasksport.CatalogSortFresh):   true,
	string(tasksport.CatalogSortTitle):   true,
	string(tasksport.CatalogSortPoints):  true,
	sortRate:                             true,
	sortPopular:                          true,
}

// Состояние зрителя для ?status= (см. submissions.ViewerTaskSets).
const (
	statusUnsolved  = "unsolved"
	statusSolved    = "solved"
	statusAttempted = "attempted"
)

// Уровень для ?level=: «мой уровень» и «на вырост».
const (
	levelMine    = "mine"
	levelStretch = "stretch"
)

// maxCatalogQuery — предел длины поиска по названию (в символах).
const maxCatalogQuery = 100

// catalogParams — разобранные параметры GET /tasks (кроме окна).
type catalogParams struct {
	sort         string
	branch       tasksdomain.Type
	tags         []string
	difficulties []tasksdomain.Difficulty
	query        string
	status       string
	level        string
	tier         *tasksport.Tier
}

// splitList — значения параметра списком: и через запятую (?tags=a,b), и
// повтором (?tags=a&tags=b); пустые элементы отбрасываются.
func splitList(lists ...[]string) []string {
	out := []string{}
	for _, v := range slices.Concat(lists...) {
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	}
	return out
}

// parseTier — тир из ?tier=: k1–k10 (кю) или d1–d7 (дан).
func parseTier(raw string) (*tasksport.Tier, bool) {
	if len(raw) < 2 {
		return nil, false
	}
	n, err := strconv.Atoi(raw[1:])
	if err != nil || strconv.Itoa(n) != raw[1:] {
		return nil, false
	}
	switch raw[0] {
	case 'k':
		if n >= 1 && n <= tasksdomain.MaxKyuTier {
			return &tasksport.Tier{Kyu: n}, true
		}
	case 'd':
		if n >= 1 && n <= tasksdomain.MaxDanTier {
			return &tasksport.Tier{Dan: n}, true
		}
	}
	return nil, false
}

// parseCatalogParams — фильтр и порядок каталога из адреса. Все фильтры
// складываются через И; незнакомое значение — 400, а не молчаливый сброс:
// фронт сам формирует адрес, опечатка в нём — ошибка, а не «весь каталог».
// Старый ?tag= (один тег) принимается как синоним ?tags=, чтобы работали
// прежние ссылки.
func parseCatalogParams(q url.Values) (catalogParams, error) {
	var p catalogParams
	p.sort = q.Get("sort")
	if !catalogSorts[p.sort] {
		return p, apperr.Invalid("sort: level, easy, hard, fresh, rate, popular, points или title")
	}
	p.branch = tasksdomain.Type(q.Get("branch"))
	if p.branch != "" && p.branch != tasksdomain.TypeCodeJudge && p.branch != tasksdomain.TypeSSHSandbox {
		return p, apperr.Invalid("branch: code_judge или ssh_sandbox")
	}
	tags, err := tasksdomain.NormalizeTags(splitList(q["tags"], q["tag"]))
	if err != nil {
		return p, err
	}
	p.tags = tags
	seen := map[tasksdomain.Difficulty]bool{}
	p.difficulties = []tasksdomain.Difficulty{}
	for _, raw := range splitList(q["difficulty"]) {
		d := tasksdomain.Difficulty(raw)
		if !d.Valid() {
			return p, apperr.Invalid("difficulty: easy, medium, hard, expert через запятую")
		}
		if !seen[d] {
			seen[d] = true
			p.difficulties = append(p.difficulties, d)
		}
	}
	p.query = strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(p.query) > maxCatalogQuery {
		return p, apperr.Invalid(fmt.Sprintf("q: не длиннее %d символов", maxCatalogQuery))
	}
	p.status = q.Get("status")
	switch p.status {
	case "", statusUnsolved, statusSolved, statusAttempted:
	default:
		return p, apperr.Invalid("status: unsolved, solved или attempted")
	}
	p.level = q.Get("level")
	switch p.level {
	case "", levelMine, levelStretch:
	default:
		return p, apperr.Invalid("level: mine или stretch")
	}
	if raw := q.Get("tier"); raw != "" {
		if p.level != "" {
			return p, apperr.Invalid("level и tier вместе не задаются")
		}
		tier, ok := parseTier(raw)
		if !ok {
			return p, apperr.Invalid("tier: k1–k10 или d1–d7")
		}
		p.tier = tier
	}
	return p, nil
}

// tierFilter — набор тиров под ?level=/?tier= для tasksport.CatalogFilter:
// «мой уровень» — тиры, доступные зрителю (rankdomain.Available — то же
// правило, что у поля available и порядка «по твоему уровню»), «на вырост»
// — ровно ступень выше (nextTier; у 7 дана её нет — пустой набор), tier —
// ровно он. by=false — фильтра по тиру нет.
func tierFilter(lvl viewerLevel, p catalogParams) (by bool, tiers []tasksport.Tier) {
	switch {
	case p.tier != nil:
		return true, []tasksport.Tier{*p.tier}
	case p.level == levelStretch:
		kyu, dan, ok := nextTier(lvl)
		switch {
		case !ok:
			return true, []tasksport.Tier{}
		case kyu != nil:
			return true, []tasksport.Tier{{Kyu: *kyu}}
		default:
			return true, []tasksport.Tier{{Dan: *dan}}
		}
	case p.level == levelMine:
		tiers = []tasksport.Tier{}
		for _, tr := range allTiers() {
			kyu, dan := tierPtrs(tr)
			if rankdomain.Available(lvl.Kyu, lvl.Dan, kyu, dan) {
				tiers = append(tiers, tr)
			}
		}
		return true, tiers
	}
	return false, nil
}

// tierPtrs — тир в виде, который принимает rankdomain: nil — не задан.
func tierPtrs(tr tasksport.Tier) (kyu, dan *int) {
	if tr.Kyu != 0 {
		k := tr.Kyu
		kyu = &k
	}
	if tr.Dan != 0 {
		d := tr.Dan
		dan = &d
	}
	return kyu, dan
}

// allTiers — все возможные тиры задачи: кю 1–10, дан 1–7 и «тира нет».
func allTiers() []tasksport.Tier {
	out := make([]tasksport.Tier, 0, tasksdomain.MaxKyuTier+tasksdomain.MaxDanTier+1)
	for k := 1; k <= tasksdomain.MaxKyuTier; k++ {
		out = append(out, tasksport.Tier{Kyu: k})
	}
	for d := 1; d <= tasksdomain.MaxDanTier; d++ {
		out = append(out, tasksport.Tier{Dan: d})
	}
	return append(out, tasksport.Tier{})
}

// applyStatus — ?status= поверх фильтра: решённые и начатые зрителем
// задачи считает submissions (tasks сабмитов не видит), tasks получает
// готовые наборы id. «Не решённые» — всё, кроме решённых (начатые в том
// числе).
func applyStatus(f *tasksport.CatalogFilter, status string, solved, attempted []int64) {
	switch status {
	case statusSolved:
		f.ByIDs, f.IncludeIDs = true, solved
	case statusAttempted:
		f.ByIDs, f.IncludeIDs = true, attempted
	case statusUnsolved:
		f.ExcludeIDs = append(f.ExcludeIDs, solved...)
	}
}

// missionsPage — страница каталога: общий конверт {items, limit,
// next_cursor, total_count} (курсор — непрозрачная строка, см.
// pagination.OffsetPage) и, только преподавателю и админу, сколько миссий
// под фильтром не видно студентам (не проверены).
type missionsPage struct {
	pagination.OffsetPage[taskshttp.DTO]
	UnverifiedCount *int `json:"unverified_count,omitempty"`
}

// viewerLevel — кю и дан зрителя (дан — nil, пока рейтинг ниже 1-го дана).
type viewerLevel struct {
	Kyu int
	Dan *int
}

func loadViewerLevel(ctx context.Context, rankQry *rankquery.Service, duelsQry *duelsquery.Service, userID int64) (viewerLevel, error) {
	rk, err := rankQry.Get(ctx, userID)
	if err != nil {
		return viewerLevel{}, err
	}
	rating, err := duelsQry.Rating(ctx, userID)
	if err != nil {
		return viewerLevel{}, err
	}
	lvl := viewerLevel{Kyu: rk.Kyu}
	if dan, ok := rankQry.Dan(rating); ok {
		d := dan.Dan
		lvl.Dan = &d
	}
	return lvl, nil
}

// levelKey — место задачи в порядке «по твоему уровню»: доступные (см.
// rankdomain.Available) вперёд, внутри группы — по возрастанию дистанции
// (rankdomain.LevelDistance, не больше 2^30, поэтому флаг — старше 32-го
// бита).
func levelKey(lvl viewerLevel, kyuTier, danTier *int) int64 {
	key := int64(rankdomain.LevelDistance(lvl.Kyu, lvl.Dan, kyuTier, danTier))
	if !rankdomain.Available(lvl.Kyu, lvl.Dan, kyuTier, danTier) {
		key += 1 << 32
	}
	return key
}

// tierRanks — ключ levelKey для каждого возможного тира задачи (кю 1–10,
// дан 1–7 и «тира нет»): tasks сортирует по этой таблице в SQL, а правило
// остаётся одно — rankdomain.
func tierRanks(lvl viewerLevel) []tasksport.TierRank {
	out := make([]tasksport.TierRank, 0, tasksdomain.MaxKyuTier+tasksdomain.MaxDanTier+1)
	for _, tr := range allTiers() {
		kyu, dan := tierPtrs(tr)
		out = append(out, tasksport.TierRank{Kyu: tr.Kyu, Dan: tr.Dan, Key: levelKey(lvl, kyu, dan)})
	}
	return out
}

func isStaff(ctx context.Context) bool {
	claims, ok := auth.ClaimsFromContext(ctx)
	return ok && (claims.HasRole("teacher") || claims.HasRole("admin"))
}

// handleListMissions — GET /tasks?branch=&tags=&difficulty=&q=&status=
// &level=|tier=&sort=&limit=&cursor=: страница каталога. Фильтры
// складываются через И (см. parseCatalogParams), порядок и окно считает
// сервер, total_count — под всеми фильтрами; фронт рисует как пришло:
//
//   - level — «по твоему уровню»: доступные вперёд, дальше по дистанции до
//     уровня (rankdomain.Available/LevelDistance), затем по дате создания;
//   - easy/hard — по сложности easy → expert и обратно, внутри — как level;
//   - fresh — новые первыми, при равной дате — как level;
//   - title — по алфавиту (русское сопоставление), затем по id;
//   - points — по очкам додзё задачи по убыванию, внутри — как level;
//   - rate — по проценту сдач по убыванию, задачи без сдач в конце, при
//     равном проценте — как level;
//   - popular — по числу решивших по убыванию, при равенстве — как level;
//   - без sort — по дате создания, старые первыми (каталог мастерской).
//
// Статистика, состояние зрителя и available/level_distance считаются
// только для отданной страницы. Студент не видит непроверенных миссий
// вовсе (Волна 2, Блок 4).
func handleListMissions(tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, rankQry *rankquery.Service, duelsQry *duelsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		p, err := parseCatalogParams(r.URL.Query())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		params := pagination.ParseOffsetParams(r)
		staff := isStaff(ctx)

		userID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		lvl, err := loadViewerLevel(ctx, rankQry, duelsQry, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		levels := tierRanks(lvl)
		filter := tasksport.CatalogFilter{
			VerifiedOnly: !staff, Type: p.branch, Tags: p.tags,
			Difficulties: p.difficulties, Query: p.query,
		}
		filter.ByTiers, filter.Tiers = tierFilter(lvl, p)
		if p.status != "" {
			solved, attempted, err := submissionsQry.ViewerTaskSets(ctx, userID)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			applyStatus(&filter, p.status, solved, attempted)
		}

		var list []*tasksdomain.Task
		var counts tasksport.CatalogCounts
		switch p.sort {
		case sortRate:
			list, counts, err = catalogPageByStat(ctx, tasksQry, submissionsQry.PageBySuccessRate, filter, levels, params)
		case sortPopular:
			list, counts, err = catalogPageByStat(ctx, tasksQry, submissionsQry.PageBySolvers, filter, levels, params)
		default:
			list, counts, err = tasksQry.Catalog(ctx, tasksport.CatalogQuery{
				Filter: filter, Sort: tasksport.CatalogSort(p.sort), Levels: levels,
				Offset: params.Offset, Limit: params.Limit,
			})
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		dtos, err := enrichMissions(ctx, tasksQry, submissionsQry, list, staff, userID, lvl)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		page := missionsPage{OffsetPage: pagination.NewOffsetPage(dtos, params, counts.Total)}
		if staff {
			hidden := counts.Hidden
			page.UnverifiedCount = &hidden
		}
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

// statPager — окно id, переупорядоченных по статистике submissions
// (процент сдач, число решивших).
type statPager func(ctx context.Context, taskIDs []int64, offset, limit int) ([]int64, error)

// catalogPageByStat — страница порядка, ключ которого — статистика
// submissions: tasks отдаёт id всех миссий под фильтром в порядке level
// (узкая выборка — только id), submissions переупорядочивает их и режет
// окно в SQL, tasks дочитывает только задачи страницы. Счётчики — тем же
// запросом каталога без строк.
func catalogPageByStat(ctx context.Context, tasksQry *tasksquery.Service, pageBy statPager, filter tasksport.CatalogFilter, levels []tasksport.TierRank, params pagination.OffsetParams) ([]*tasksdomain.Task, tasksport.CatalogCounts, error) {
	_, counts, err := tasksQry.Catalog(ctx, tasksport.CatalogQuery{Filter: filter, Sort: tasksport.CatalogSortLevel, Levels: levels})
	if err != nil {
		return nil, counts, err
	}
	ids, err := tasksQry.CatalogIDs(ctx, filter, levels)
	if err != nil {
		return nil, counts, err
	}
	pageIDs, err := pageBy(ctx, ids, params.Offset, params.Limit)
	if err != nil {
		return nil, counts, err
	}
	found, err := tasksQry.GetMany(ctx, pageIDs)
	if err != nil {
		return nil, counts, err
	}
	byID := make(map[int64]*tasksdomain.Task, len(found))
	for _, t := range found {
		byID[t.ID()] = t
	}
	list := make([]*tasksdomain.Task, 0, len(pageIDs))
	for _, id := range pageIDs {
		if t, ok := byID[id]; ok {
			list = append(list, t)
		}
	}
	return list, counts, nil
}

// enrichMissions — DTO страницы каталога: теги, статистика решения,
// состояние зрителя (solved/attempted/new) и доступность «по уровню».
// Значения available/level_distance считает сервер, а не фронт — иначе
// предикат разъедется на первой же правке правила.
func enrichMissions(ctx context.Context, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, list []*tasksdomain.Task, staff bool, userID int64, lvl viewerLevel) ([]taskshttp.DTO, error) {
	convert := taskshttp.NewStudentDTO
	if staff {
		convert = taskshttp.NewDTO
	}
	dtos := make([]taskshttp.DTO, len(list))
	ids := make([]int64, len(list))
	for i, t := range list {
		dtos[i] = convert(t)
		ids[i] = t.ID()
	}
	dtos, err := taskshttp.WithTags(ctx, tasksQry, dtos)
	if err != nil {
		return nil, err
	}
	stats, err := submissionsQry.TaskStatsBatch(ctx, ids)
	if err != nil {
		return nil, err
	}
	states, err := submissionsQry.ViewerStatesBatch(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	for i := range dtos {
		if st, ok := stats[dtos[i].ID]; ok {
			solved, rate := st.SolvedCount, st.SuccessRatePct
			dtos[i].SolvedCount, dtos[i].SuccessRatePct = &solved, &rate
		}
		state := "new"
		if s, ok := states[dtos[i].ID]; ok {
			state = s
		}
		dtos[i].State = &state

		avail := rankdomain.Available(lvl.Kyu, lvl.Dan, dtos[i].KyuTier, dtos[i].DanTier)
		dist := rankdomain.LevelDistance(lvl.Kyu, lvl.Dan, dtos[i].KyuTier, dtos[i].DanTier)
		dtos[i].Available, dtos[i].LevelDistance = &avail, &dist
	}
	return dtos, nil
}

// catalogTagDTO — чип фильтра каталога: тег и сколько миссий с ним.
type catalogTagDTO struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// handleCatalogTags — GET /tasks/tags?branch=: теги видимых зрителю
// миссий (с ?branch= — только этой ветки), частые первыми (при равенстве —
// по имени). Фронт показывает первые чипами, остальные — в «ещё теги»,
// порядок не пересчитывает.
func handleCatalogTags(tasksQry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		branch := tasksdomain.Type(r.URL.Query().Get("branch"))
		if branch != "" && branch != tasksdomain.TypeCodeJudge && branch != tasksdomain.TypeSSHSandbox {
			httpx.WriteError(w, apperr.Invalid("branch: code_judge или ssh_sandbox"))
			return
		}
		tags, err := tasksQry.CatalogTags(r.Context(), !isStaff(r.Context()), branch)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out := make([]catalogTagDTO, len(tags))
		for i, t := range tags {
			out[i] = catalogTagDTO{Tag: t.Tag, Count: t.Count}
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// selfDuelPoolLimit — сколько кандидатов «Задачи на вырост» берётся с одного
// шага подбора (см. selfDuelSteps): из пула фронт выбирает случайного.
const selfDuelPoolLimit = pagination.MaxLimit

// loadBranchProgress — «решено из доступного» по веткам (см.
// computeBranchProgress) и id решённых зрителем задач.
func loadBranchProgress(ctx context.Context, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, userID int64, lvl viewerLevel) ([]branchProgressDTO, []int64, error) {
	solvedIDs, err := submissionsQry.SolvedTaskIDs(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	// Число задач по (ветка, тир, решена ли) — агрегат в SQL, а не весь
	// каталог в память (см. tasksQry.CountTiers).
	tiers, err := tasksQry.CountTiers(ctx, solvedIDs)
	if err != nil {
		return nil, nil, err
	}
	return computeBranchProgress(tiers, lvl.Kyu, lvl.Dan), solvedIDs, nil
}

// nextTier — тир «на ступень выше» зрителя: кю считается вниз (10 → 1),
// после 1 кю — дан, следующий за текущим (без дана — первый). Выше 7 дана
// ступени нет — ok=false.
func nextTier(lvl viewerLevel) (kyu, dan *int, ok bool) {
	if lvl.Kyu > 1 {
		k := lvl.Kyu - 1
		return &k, nil, true
	}
	d := 1
	if lvl.Dan != nil {
		d = *lvl.Dan + 1
	}
	if d > tasksdomain.MaxDanTier {
		return nil, nil, false
	}
	return nil, &d, true
}

// handleSelfDuelPool — GET /me/self-duel-pool: кандидаты карточки
// «Задача на вырост» в каталоге (Волна 2, Блок 6) — нерешённые
// миссии на ступень выше зрителя из самой слабой ветки (наименьший процент
// «решено из доступного»; при равенстве — в порядке веток, программирование
// первым). Пока в пуле меньше selfDuelPoolMin задач, он добирается той же
// ступенью из других веток, ступенью ещё выше, своим тиром и тирами ниже
// (см. selfDuelSteps) — иначе у кнопки «Бросить кости» бывает одна задача и
// бросок ничего не меняет. Пул считает сервер
// целиком — каталог теперь приходит страницами, и выбирать из страницы
// значило бы выбирать не из всех. Фронт только бросает кости по пулу;
// пустой пул — карточки нет.
func handleSelfDuelPool(tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, rankQry *rankquery.Service, duelsQry *duelsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		userID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		lvl, err := loadViewerLevel(ctx, rankQry, duelsQry, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		progress, solvedIDs, err := loadBranchProgress(ctx, tasksQry, submissionsQry, userID, lvl)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		sort.SliceStable(progress, func(i, j int) bool { return progress[i].ProgressPct < progress[j].ProgressPct })

		staff := isStaff(ctx)
		convert := taskshttp.NewStudentDTO
		if staff {
			convert = taskshttp.NewDTO
		}
		out := make([]taskshttp.DTO, 0, selfDuelPoolMin)
		seen := make(map[int64]bool)
		for _, step := range selfDuelSteps(lvl, progress) {
			if len(out) >= selfDuelPoolMin {
				break
			}
			list, _, err := tasksQry.Catalog(ctx, tasksport.CatalogQuery{
				Filter: tasksport.CatalogFilter{
					VerifiedOnly: !staff, Type: tasksdomain.Type(step.branch),
					KyuTier: step.kyu, DanTier: step.dan, ExcludeIDs: solvedIDs,
				},
				Sort:  tasksport.CatalogSortCreated,
				Limit: selfDuelPoolLimit,
			})
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			for _, t := range list {
				if !seen[t.ID()] {
					seen[t.ID()] = true
					out = append(out, convert(t))
				}
			}
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// selfDuelPoolMin — меньше скольких кандидатов пул добирается следующим
// шагом (см. selfDuelSteps): с одной задачей бросать кости не из чего.
const selfDuelPoolMin = 3

// selfDuelStep — одна ступень подбора кандидатов: ветка и тир.
type selfDuelStep struct {
	branch string
	kyu    *int
	dan    *int
}

// selfDuelSteps — порядок подбора пула «Задачи на вырост»: ступень выше
// зрителя (сначала самая слабая ветка, потом остальные), затем ещё ступенью
// выше, затем свой тир, затем тиры ниже — от ближнего к дальнему. Пул
// добирается по шагам, пока в нём меньше selfDuelPoolMin задач: миссий на
// каждый тир бывает по одной, и одной ступени часто не хватает. branches —
// ветки по возрастанию процента «решено из доступного».
func selfDuelSteps(lvl viewerLevel, branches []branchProgressDTO) []selfDuelStep {
	var tiers []selfDuelStep
	if kyu, dan, ok := nextTier(lvl); ok {
		tiers = append(tiers, selfDuelStep{kyu: kyu, dan: dan})
		if kyu2, dan2, ok := nextTier(levelAt(kyu, dan)); ok {
			tiers = append(tiers, selfDuelStep{kyu: kyu2, dan: dan2})
		}
	}
	kyu, dan := currentTier(lvl)
	tiers = append(tiers, selfDuelStep{kyu: kyu, dan: dan})
	tiers = append(tiers, tiersBelow(lvl)...)

	steps := make([]selfDuelStep, 0, len(tiers)*len(branches))
	for _, t := range tiers {
		for _, b := range branches {
			steps = append(steps, selfDuelStep{branch: b.Branch, kyu: t.kyu, dan: t.dan})
		}
	}
	return steps
}

// levelAt — уровень зрителя, стоящего на тире (kyu или dan): для шага
// «ещё ступенью выше».
func levelAt(kyu, dan *int) viewerLevel {
	if dan != nil {
		d := *dan
		return viewerLevel{Kyu: 1, Dan: &d}
	}
	return viewerLevel{Kyu: *kyu}
}

// tiersBelow — тиры ниже своего, от ближнего к дальнему: даны вниз до 1,
// затем кю от 1 до 10 (кю считается вниз: 1 кю — старший).
func tiersBelow(lvl viewerLevel) []selfDuelStep {
	var out []selfDuelStep
	if lvl.Dan != nil {
		for d := *lvl.Dan - 1; d >= 1; d-- {
			dd := d
			out = append(out, selfDuelStep{dan: &dd})
		}
		for k := 1; k <= tasksdomain.MaxKyuTier; k++ {
			kk := k
			out = append(out, selfDuelStep{kyu: &kk})
		}
		return out
	}
	for k := lvl.Kyu + 1; k <= tasksdomain.MaxKyuTier; k++ {
		kk := k
		out = append(out, selfDuelStep{kyu: &kk})
	}
	return out
}

// currentTier — тир самого зрителя: дан, если он есть, иначе кю.
func currentTier(lvl viewerLevel) (kyu, dan *int) {
	if lvl.Dan != nil {
		d := *lvl.Dan
		return nil, &d
	}
	k := lvl.Kyu
	return &k, nil
}
