package postgres_test

import (
	"context"
	"testing"
	"time"

	assistantpostgres "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/adapters/out/postgres"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db/dbtest"
)

// Повтор того же (thread_id, role, content) в пределах окна дедупликации
// (10 секунд, см. messageRepeatWindow) не создаёт вторую строку — защита
// от двойного клика/ретрая во время медленного стрима.
func TestSaveMessageDeduplicatesRepeat(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	th := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, th); err != nil {
		t.Fatalf("SaveThread: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id = $1`, th.ID()) })

	m1, _ := assistantdomain.NewUserMessage(th.ID(), "один и тот же текст")
	if err := repo.SaveMessage(ctx, pool, m1); err != nil {
		t.Fatalf("SaveMessage: %v", err)
	}
	m2, _ := assistantdomain.NewUserMessage(th.ID(), "один и тот же текст")
	if err := repo.SaveMessage(ctx, pool, m2); err != nil {
		t.Fatalf("SaveMessage повтор: %v", err)
	}
	if m2.ID() != m1.ID() {
		t.Fatalf("повтор создал новую строку: %d != %d", m2.ID(), m1.ID())
	}

	m3, _ := assistantdomain.NewUserMessage(th.ID(), "другой текст")
	if err := repo.SaveMessage(ctx, pool, m3); err != nil {
		t.Fatalf("SaveMessage: %v", err)
	}
	if m3.ID() == m1.ID() {
		t.Fatal("другой текст не должен задедупиться")
	}
}

func TestRecentMessagesChronological(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	th := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, th); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id = $1`, th.ID()) })

	texts := []string{"первое", "второе", "третье"}
	for _, text := range texts {
		m, _ := assistantdomain.NewUserMessage(th.ID(), text)
		if err := repo.SaveMessage(ctx, pool, m); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.RecentMessages(ctx, th.ID(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(texts) {
		t.Fatalf("len = %d, ожидали %d", len(got), len(texts))
	}
	for i, text := range texts {
		if got[i].Content() != text {
			t.Fatalf("messages[%d] = %q, ожидали %q", i, got[i].Content(), text)
		}
	}
}

// Список тредов — последняя активность сверху, не дата создания.
func TestListThreadsByUserOrdersByActivity(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	older := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, older); err != nil {
		t.Fatal(err)
	}
	newer := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, newer); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id IN ($1, $2)`, older.ID(), newer.ID())
	})

	// "Трогаем" older позже newer — он должен подняться наверх списка.
	older.Touch(time.Now().Add(time.Hour))
	if err := repo.SaveThread(ctx, pool, older); err != nil {
		t.Fatal(err)
	}

	list, total, err := repo.ListThreadsByUser(ctx, userID, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total < 2 {
		t.Fatalf("total = %d", total)
	}
	if list[0].ID() != older.ID() {
		t.Fatalf("первый тред = %d, ожидали %d (более свежая активность)", list[0].ID(), older.ID())
	}
}

// Массовое удаление: свои треды уходят, чужой остаётся, вернулись только
// реально удалённые id.
func TestDeleteThreadsByUserKeepsForeign(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	me := dbtest.User(t, pool)
	other := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	mine := assistantdomain.NewThread(me)
	foreign := assistantdomain.NewThread(other)
	for _, th := range []*assistantdomain.Thread{mine, foreign} {
		if err := repo.SaveThread(ctx, pool, th); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id IN ($1, $2)`, mine.ID(), foreign.ID())
	})

	deleted, err := repo.DeleteThreadsByUser(ctx, me, []int64{mine.ID(), foreign.ID(), 999999999})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != mine.ID() {
		t.Fatalf("удалены %v, ожидали только %d", deleted, mine.ID())
	}
	if th, _ := repo.FindThread(ctx, foreign.ID()); th == nil {
		t.Fatal("чужой тред удалён")
	}
}

// Хвост треда: DeleteMessagesFrom убирает сообщение и все более поздние,
// более ранние остаются; FindMessage находит оставшееся.
func TestDeleteMessagesFromKeepsEarlier(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	th := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, th); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id = $1`, th.ID()) })

	var saved []*assistantdomain.Message
	for _, text := range []string{"один", "два", "три"} {
		m, _ := assistantdomain.NewUserMessage(th.ID(), text)
		if err := repo.SaveMessage(ctx, pool, m); err != nil {
			t.Fatal(err)
		}
		saved = append(saved, m)
	}
	if err := repo.DeleteMessagesFrom(ctx, pool, th.ID(), saved[1].ID()); err != nil {
		t.Fatal(err)
	}
	if m, _ := repo.FindMessage(ctx, saved[0].ID()); m == nil {
		t.Fatal("более раннее сообщение удалено")
	}
	if m, _ := repo.FindMessage(ctx, saved[2].ID()); m != nil {
		t.Fatal("более позднее сообщение осталось")
	}
}

// Закреплённые треды идут первыми независимо от активности, закрепление
// не двигает updated_at, а курсорная пагинация не теряет и не дублирует строки.
func TestListThreadsPinnedFirstWithCursor(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	oldest := assistantdomain.NewThread(userID)
	middle := assistantdomain.NewThread(userID)
	newest := assistantdomain.NewThread(userID)
	for _, th := range []*assistantdomain.Thread{oldest, middle, newest} {
		if err := repo.SaveThread(ctx, pool, th); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE user_id = $1`, userID)
	})

	before := oldest.UpdatedAt()
	oldest.SetPinned(true)
	if err := repo.SaveThread(ctx, pool, oldest); err != nil {
		t.Fatal(err)
	}
	if !oldest.UpdatedAt().Equal(before) {
		t.Fatal("закрепление изменило updated_at")
	}

	first, _, err := repo.ListThreadsByUser(ctx, userID, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].ID() != oldest.ID() || first[1].ID() != newest.ID() {
		t.Fatalf("первая страница: закреплённый, затем самый свежий; получили %v", ids(first))
	}
	second, _, err := repo.ListThreadsByUser(ctx, userID, 2, first[1].ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].ID() != middle.ID() {
		t.Fatalf("вторая страница: остаток; получили %v", ids(second))
	}
}

func ids(list []*assistantdomain.Thread) []int64 {
	out := make([]int64, len(list))
	for i, t := range list {
		out[i] = t.ID()
	}
	return out
}

// Подсказки: вторые вопросы любой темы идут только после первых вопросов всех
// тем — набор из N разнообразен по темам, а не N вопросов из одной.
func TestRandomSuggestionsSpreadsTopics(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM core.assistant_suggestions WHERE topic LIKE 'test-topic-%'`)
	})
	topicOf := map[string]string{
		"тест-а1": "a", "тест-а2": "a", "тест-а3": "a",
		"тест-б1": "b", "тест-б2": "b",
	}
	for text, topic := range topicOf {
		if _, err := pool.Exec(ctx, `INSERT INTO core.assistant_suggestions (text, topic) VALUES ($1, $2) ON CONFLICT DO NOTHING`, text, "test-topic-"+topic); err != nil {
			t.Fatal(err)
		}
	}
	got, err := assistantpostgres.NewSuggestionRepository(pool).RandomSuggestions(ctx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	positions := map[string][]int{}
	for i, text := range got {
		if topic, ok := topicOf[text]; ok {
			positions[topic] = append(positions[topic], i)
		}
	}
	if len(positions["a"]) != 3 || len(positions["b"]) != 2 {
		t.Fatalf("не все тестовые подсказки вернулись: %v", positions)
	}
	if positions["a"][1] < positions["b"][0] || positions["b"][1] < positions["a"][0] {
		t.Fatalf("вторые вопросы темы идут раньше первых вопросов другой: %v", positions)
	}
}

// Шаги агента (вызовы инструментов с карточками) сохраняются вместе с
// сообщением и читаются обратно в том же виде; у обычных сообщений — пустой список.
func TestMessageStepsRoundTrip(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	userID := dbtest.User(t, pool)
	repo := assistantpostgres.NewRepository(pool)

	th := assistantdomain.NewThread(userID)
	if err := repo.SaveThread(ctx, pool, th); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM core.assistant_threads WHERE id = $1`, th.ID()) })

	question, _ := assistantdomain.NewUserMessage(th.ID(), "найди задачу")
	answer, _ := assistantdomain.NewAssistantMessage(th.ID(), "вот она")
	answer.WithSteps([]assistantdomain.Step{{
		ID: "c1", Name: "search_tasks", Label: "Ищу задачи", Status: assistantdomain.StepDone, Summary: "Найдено: 1",
		Cards: []assistantdomain.Card{{Kind: "task", ID: 5, Title: "Рекурсия", Meta: "8 кю", Href: "/missions/5"}},
	}})
	for _, m := range []*assistantdomain.Message{question, answer} {
		if err := repo.SaveMessage(ctx, pool, m); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.RecentMessages(ctx, th.ID(), 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("сообщений %d err=%v", len(got), err)
	}
	if len(got[0].Steps()) != 0 {
		t.Fatalf("у вопроса шагов быть не должно: %+v", got[0].Steps())
	}
	steps := got[1].Steps()
	if len(steps) != 1 || steps[0].Name != "search_tasks" || steps[0].Summary != "Найдено: 1" ||
		len(steps[0].Cards) != 1 || steps[0].Cards[0].Href != "/missions/5" {
		t.Fatalf("шаги не сохранились: %+v", steps)
	}
	if one, _ := repo.FindMessage(ctx, answer.ID()); one == nil || len(one.Steps()) != 1 {
		t.Fatal("FindMessage потерял шаги")
	}
}
