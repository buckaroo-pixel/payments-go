package bridge

import (
	"context"
	"fmt"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"slices"
	"strconv"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	enrollmentquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/application/query"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// AssistantTasks — мост инструментов Stacky к задачам платформы. Видимость
// та же, что у каталога миссий и страницы задачи: студент не видит
// непроверенные задачи и задачи черновиков курсов; роль берётся из БД по id
// пользователя, а не из запроса.
type AssistantTasks struct {
	tasks       *tasksquery.Service
	courses     *coursesquery.Service
	enrollment  *enrollmentquery.Service
	submissions *submissionsquery.Service
	rank        *rankquery.Service
	duels       *duelsquery.Service
	users       *usersquery.Service
	hidden      hiddentasks.Finder
}

func NewAssistantTasks(tasks *tasksquery.Service, courses *coursesquery.Service, enrollment *enrollmentquery.Service, submissions *submissionsquery.Service, rank *rankquery.Service, duels *duelsquery.Service, users *usersquery.Service, hidden hiddentasks.Finder) *AssistantTasks {
	return &AssistantTasks{tasks: tasks, courses: courses, enrollment: enrollment, submissions: submissions, rank: rank, duels: duels, users: users, hidden: hidden}
}

var _ assistantport.TaskCatalog = (*AssistantTasks)(nil)

// isStaff — преподаватель или админ (видят и непроверенные задачи).
func (a *AssistantTasks) isStaff(ctx context.Context, userID int64) (bool, error) {
	u, err := a.users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	if u == nil {
		return false, apperr.NotFound("пользователь не найден")
	}
	return u.Role() == usersdomain.RoleTeacher || u.Role() == usersdomain.RoleAdmin, nil
}

// viewerLevel — кю и дан пользователя (дан — nil, пока рейтинг ниже первого).
func (a *AssistantTasks) viewerLevel(ctx context.Context, userID int64) (kyu int, dan *int, err error) {
	rk, err := a.rank.Get(ctx, userID)
	if err != nil {
		return 0, nil, err
	}
	rating, err := a.duels.Rating(ctx, userID)
	if err != nil {
		return 0, nil, err
	}
	if d, ok := a.rank.Dan(rating); ok {
		v := d.Dan
		dan = &v
	}
	return rk.Kyu, dan, nil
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

func tierPtrs(t tasksport.Tier) (kyu, dan *int) {
	if t.Kyu != 0 {
		k := t.Kyu
		kyu = &k
	}
	if t.Dan != 0 {
		d := t.Dan
		dan = &d
	}
	return kyu, dan
}

// levelKey — место тира в порядке «по твоему уровню»: доступные вперёд, внутри
// — по дистанции (то же правило, что у каталога миссий, см. httpserver,
// rankdomain.Available/LevelDistance).
func levelKey(kyuLevel int, danLevel *int, t tasksport.Tier) int64 {
	kyu, dan := tierPtrs(t)
	key := int64(rankdomain.LevelDistance(kyuLevel, danLevel, kyu, dan))
	if !rankdomain.Available(kyuLevel, danLevel, kyu, dan) {
		key += 1 << 32
	}
	return key
}

// parseTier — «k5» / «d2»; ok=false для всего остального.
func parseTier(raw string) (tasksport.Tier, bool) {
	if len(raw) < 2 {
		return tasksport.Tier{}, false
	}
	n, err := strconv.Atoi(raw[1:])
	if err != nil || strconv.Itoa(n) != raw[1:] {
		return tasksport.Tier{}, false
	}
	switch raw[0] {
	case 'k':
		if n >= 1 && n <= tasksdomain.MaxKyuTier {
			return tasksport.Tier{Kyu: n}, true
		}
	case 'd':
		if n >= 1 && n <= tasksdomain.MaxDanTier {
			return tasksport.Tier{Dan: n}, true
		}
	}
	return tasksport.Tier{}, false
}

func tierLabel(kyu, dan *int) string {
	switch {
	case kyu != nil:
		return fmt.Sprintf("%d кю", *kyu)
	case dan != nil:
		return fmt.Sprintf("%d дан", *dan)
	}
	return ""
}

func (a *AssistantTasks) SearchTasks(ctx context.Context, actor assistantport.Actor, q assistantport.TaskQuery) ([]assistantport.TaskBrief, int, error) {
	staff, err := a.isStaff(ctx, actor.UserID)
	if err != nil {
		return nil, 0, err
	}
	kyuLevel, danLevel, err := a.viewerLevel(ctx, actor.UserID)
	if err != nil {
		return nil, 0, err
	}

	filter := tasksport.CatalogFilter{VerifiedOnly: !staff, Type: tasksdomain.Type(q.Branch), Tags: q.Tags, Query: q.Text}
	for _, d := range q.Difficulties {
		filter.Difficulties = append(filter.Difficulties, tasksdomain.Difficulty(d))
	}
	if q.Tier != "" {
		tier, ok := parseTier(q.Tier)
		if !ok {
			return nil, 0, fmt.Errorf("тир %q не разобран", q.Tier)
		}
		filter.KyuTier, filter.DanTier = tierPtrs(tier)
	}
	if q.Level == "mine" {
		filter.ByTiers, filter.Tiers = true, []tasksport.Tier{}
		for _, t := range allTiers() {
			kyu, dan := tierPtrs(t)
			if rankdomain.Available(kyuLevel, danLevel, kyu, dan) {
				filter.Tiers = append(filter.Tiers, t)
			}
		}
	}
	if q.OnlyUnsolved {
		solved, _, err := a.submissions.ViewerTaskSets(ctx, actor.UserID)
		if err != nil {
			return nil, 0, err
		}
		filter.ExcludeIDs = append(filter.ExcludeIDs, solved...)
	}

	sort := tasksport.CatalogSortLevel
	switch q.Sort {
	case "easy":
		sort = tasksport.CatalogSortEasy
	case "hard":
		sort = tasksport.CatalogSortHard
	case "fresh":
		sort = tasksport.CatalogSortFresh
	case "points":
		sort = tasksport.CatalogSortPoints
	}
	levels := make([]tasksport.TierRank, 0, tasksdomain.MaxKyuTier+tasksdomain.MaxDanTier+1)
	for _, t := range allTiers() {
		levels = append(levels, tasksport.TierRank{Kyu: t.Kyu, Dan: t.Dan, Key: levelKey(kyuLevel, danLevel, t)})
	}

	list, counts, err := a.tasks.Catalog(ctx, tasksport.CatalogQuery{Filter: filter, Sort: sort, Levels: levels, Limit: q.Limit})
	if err != nil {
		return nil, 0, err
	}
	briefs, err := a.briefs(ctx, actor.UserID, list)
	if err != nil {
		return nil, 0, err
	}
	return briefs, counts.Total, nil
}

// briefs — карточки задач с тегами и состоянием пользователя, батчами.
func (a *AssistantTasks) briefs(ctx context.Context, userID int64, list []*tasksdomain.Task) ([]assistantport.TaskBrief, error) {
	ids := make([]int64, len(list))
	for i, t := range list {
		ids[i] = t.ID()
	}
	tags, err := a.tasks.TagsBatch(ctx, ids)
	if err != nil {
		return nil, err
	}
	states, err := a.submissions.ViewerStatesBatch(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]assistantport.TaskBrief, len(list))
	for i, t := range list {
		state := "new"
		if s, ok := states[t.ID()]; ok {
			state = s
		}
		out[i] = assistantport.TaskBrief{
			ID: t.ID(), Title: t.Title(), Branch: string(t.Type()), Difficulty: string(t.Difficulty()),
			Tier: tierLabel(t.KyuTier(), t.DanTier()), Tags: tags[t.ID()], Points: t.Difficulty().Points(),
			State: state, CourseID: t.CourseID(),
		}
	}
	return out, nil
}

func (a *AssistantTasks) GetTask(ctx context.Context, actor assistantport.Actor, id int64) (*assistantport.TaskDetail, error) {
	staff, err := a.isStaff(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	t, err := a.tasks.Get(ctx, id)
	if err != nil {
		if ae, ok := apperr.As(err); ok && ae.Kind == apperr.KindNotFound {
			return nil, nil
		}
		return nil, err
	}
	if !staff {
		if !t.Verified() {
			return nil, nil
		}
		// Задача черновика курса студенту недоступна, как и в поиске.
		if t.CourseID() != nil {
			drafts, err := a.courses.ListDraftIDs(ctx)
			if err != nil {
				return nil, err
			}
			if slices.Contains(drafts, *t.CourseID()) {
				return nil, nil
			}
			// И задача урока-черновика.
			hiddenInCourse, err := a.hidden.ForCourse(ctx, *t.CourseID())
			if err != nil {
				return nil, err
			}
			if hiddenInCourse[t.ID()] {
				return nil, nil
			}
			// Условие задачи курса — материал курса: только записанным, как и
			// в HTTP-API (httpserver, courseAccess).
			enrolled, err := a.enrollment.Enrolled(ctx, actor.UserID, *t.CourseID())
			if err != nil {
				return nil, err
			}
			if !enrolled {
				return nil, nil
			}
		}
	}
	briefs, err := a.briefs(ctx, actor.UserID, []*tasksdomain.Task{t})
	if err != nil {
		return nil, err
	}
	return &assistantport.TaskDetail{TaskBrief: briefs[0], Description: t.Description()}, nil
}
