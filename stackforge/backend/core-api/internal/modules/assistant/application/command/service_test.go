package command

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	assistantport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/application/port"
	assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
)

type fakeRepo struct {
	threads  map[int64]*assistantdomain.Thread
	messages map[int64][]*assistantdomain.Message
	nextID   int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{threads: map[int64]*assistantdomain.Thread{}, messages: map[int64][]*assistantdomain.Message{}}
}

func (r *fakeRepo) SaveThread(_ context.Context, _ db.Querier, t *assistantdomain.Thread) error {
	if t.ID() == 0 {
		r.nextID++
		t.MarkPersisted(r.nextID, time.Now(), time.Now())
	}
	r.threads[t.ID()] = t
	return nil
}

func (r *fakeRepo) FindThread(_ context.Context, id int64) (*assistantdomain.Thread, error) {
	return r.threads[id], nil
}

func (r *fakeRepo) ListThreadsByUser(context.Context, int64, int, int64) ([]*assistantdomain.Thread, int, error) {
	return nil, 0, nil
}

func (r *fakeRepo) DeleteThread(_ context.Context, id int64) error {
	delete(r.threads, id)
	return nil
}

func (r *fakeRepo) DeleteThreadsByUser(_ context.Context, userID int64, ids []int64) ([]int64, error) {
	deleted := []int64{}
	for _, id := range ids {
		if t := r.threads[id]; t != nil && t.UserID() == userID {
			delete(r.threads, id)
			deleted = append(deleted, id)
		}
	}
	return deleted, nil
}

func (r *fakeRepo) SetPinnedByUser(_ context.Context, userID int64, ids []int64, pinned bool) ([]int64, error) {
	changed := []int64{}
	for _, id := range ids {
		if t := r.threads[id]; t != nil && t.UserID() == userID {
			t.SetPinned(pinned)
			changed = append(changed, id)
		}
	}
	return changed, nil
}

func (r *fakeRepo) SaveMessage(_ context.Context, _ db.Querier, m *assistantdomain.Message) error {
	r.nextID++
	m.MarkPersisted(r.nextID, time.Now())
	r.messages[m.ThreadID()] = append(r.messages[m.ThreadID()], m)
	return nil
}

func (r *fakeRepo) FindMessage(_ context.Context, id int64) (*assistantdomain.Message, error) {
	for _, list := range r.messages {
		for _, m := range list {
			if m.ID() == id {
				return m, nil
			}
		}
	}
	return nil, nil
}

func (r *fakeRepo) DeleteMessagesFrom(_ context.Context, _ db.Querier, threadID, fromID int64) error {
	kept := r.messages[threadID][:0:0]
	for _, m := range r.messages[threadID] {
		if m.ID() < fromID {
			kept = append(kept, m)
		}
	}
	r.messages[threadID] = kept
	return nil
}

func (r *fakeRepo) ListMessagesByThread(context.Context, int64, int, int64) ([]*assistantdomain.Message, int, error) {
	return nil, 0, nil
}

func (r *fakeRepo) RecentMessages(_ context.Context, threadID int64, limit int) ([]*assistantdomain.Message, error) {
	list := r.messages[threadID]
	if len(list) > limit {
		list = list[len(list)-limit:]
	}
	return list, nil
}

type fakeTx struct{}

func (fakeTx) WithinTx(_ context.Context, fn func(db.Querier) error) error { return fn(nil) }

type fakeLLM struct {
	lastReq assistantport.CompletionRequest
	reply   string
}

func (f *fakeLLM) StreamTurn(_ context.Context, req assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	f.lastReq = req
	if err := onDelta(f.reply); err != nil {
		return assistantport.TurnResult{}, err
	}
	return assistantport.TurnResult{Text: f.reply}, nil
}

type fakeKnowledge struct {
	chunks []assistantport.KnowledgeChunk
}

func (f *fakeKnowledge) SearchChunks(context.Context, string, int) ([]assistantport.KnowledgeChunk, error) {
	return f.chunks, nil
}

func TestSendMessageWithoutLLMConfigured(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}

	s := NewService(repo, fakeTx{}, nil, &fakeKnowledge{})
	_, err := s.SendMessage(context.Background(), 1, th.ID(), "привет", Stream{})
	if err != ErrLLMNotConfigured {
		t.Fatalf("err = %v, ожидали ErrLLMNotConfigured", err)
	}
}

func TestSendMessageAssemblesContextAndAutoTitles(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}

	llm := &fakeLLM{reply: "держись, у тебя получится"}
	knowledge := &fakeKnowledge{chunks: []assistantport.KnowledgeChunk{{Title: "Дуэли", Content: "..."}}}
	s := NewService(repo, fakeTx{}, llm, knowledge)

	var deltas []string
	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "Как работают дуэли?", Stream{Delta: func(d string) error {
		deltas = append(deltas, d)
		return nil
	}})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if turn.Assistant.Content() != llm.reply {
		t.Fatalf("content = %q", turn.Assistant.Content())
	}
	if len(deltas) != 1 || deltas[0] != llm.reply {
		t.Fatalf("deltas = %v", deltas)
	}
	if !strings.Contains(llm.lastReq.System, "Дуэли") {
		t.Fatalf("системный промпт не содержит чанк базы знаний: %q", llm.lastReq.System)
	}
	if th.IsUntitled() {
		t.Fatal("тред должен получить автозаголовок после первого сообщения")
	}

	found := false
	for _, m := range llm.lastReq.Messages {
		if m.Role == assistantdomain.RoleUser && m.Content == "Как работают дуэли?" {
			found = true
		}
	}
	if !found {
		t.Fatalf("сообщение пользователя не попало в историю: %+v", llm.lastReq.Messages)
	}
}

// failOnceThenSucceedLLM — первая попытка ошибается, не прислав ни одной
// дельты (как cloud.ru/GigaChat3 иногда зависает до заголовков ответа — см.
// разбор зависания на 2+ сообщении в треде), вторая проходит нормально.
type failOnceThenSucceedLLM struct {
	calls int
	reply string
}

func (f *failOnceThenSucceedLLM) StreamTurn(_ context.Context, _ assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	f.calls++
	if f.calls == 1 {
		return assistantport.TurnResult{}, errors.New("context deadline exceeded (Client.Timeout exceeded while awaiting headers)")
	}
	if err := onDelta(f.reply); err != nil {
		return assistantport.TurnResult{}, err
	}
	return assistantport.TurnResult{Text: f.reply}, nil
}

func TestSendMessageRetriesOnceOnEmptyFailure(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	llm := &failOnceThenSucceedLLM{reply: "получилось со второй попытки"}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})

	turn, err := s.SendMessage(context.Background(), 1, th.ID(), "привет", Stream{})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if llm.calls != 2 {
		t.Fatalf("calls = %d, ожидали ровно 2 (один повтор)", llm.calls)
	}
	if turn.Assistant.Content() != llm.reply {
		t.Fatalf("content = %q", turn.Assistant.Content())
	}
}

// alwaysEmptyFailLLM — обе попытки проваливаются без единой дельты.
type alwaysEmptyFailLLM struct{ calls int }

func (f *alwaysEmptyFailLLM) StreamTurn(context.Context, assistantport.CompletionRequest, func(string) error) (assistantport.TurnResult, error) {
	f.calls++
	return assistantport.TurnResult{}, errors.New("context deadline exceeded")
}

func TestSendMessageGivesUpAfterOneRetry(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	llm := &alwaysEmptyFailLLM{}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})

	_, err := s.SendMessage(context.Background(), 1, th.ID(), "привет", Stream{})
	if err != ErrEngineUnavailable {
		t.Fatalf("err = %v, ожидали ErrEngineUnavailable", err)
	}
	if llm.calls != 2 {
		t.Fatalf("calls = %d, ожидали ровно 2 (одна попытка + один повтор, не бесконечно)", llm.calls)
	}
}

// partialFailLLM — успевает прислать дельту и только потом падает: повтор
// не нужен (пользователь уже увидел часть ответа, повтор задвоил бы текст).
type partialFailLLM struct{ calls int }

func (f *partialFailLLM) StreamTurn(_ context.Context, _ assistantport.CompletionRequest, onDelta func(string) error) (assistantport.TurnResult, error) {
	f.calls++
	_ = onDelta("начало ответа...")
	return assistantport.TurnResult{}, errors.New("соединение оборвалось")
}

func TestSendMessageDoesNotRetryAfterPartialDelta(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	llm := &partialFailLLM{}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})

	_, err := s.SendMessage(context.Background(), 1, th.ID(), "привет", Stream{})
	if err == nil {
		t.Fatal("ожидали ошибку")
	}
	if llm.calls != 1 {
		t.Fatalf("calls = %d, ожидали 1 — частичный ответ не повторяем", llm.calls)
	}
}

// Чужой тред — "не найден", не Forbidden (см. ownedThread).
func TestSendMessageToForeignThreadNotFound(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	s := NewService(repo, fakeTx{}, &fakeLLM{reply: "x"}, &fakeKnowledge{})

	_, err := s.SendMessage(context.Background(), 2, th.ID(), "привет", Stream{})
	if err == nil {
		t.Fatal("чужой тред должен отклоняться")
	}
}

// Массовое удаление трогает только свои треды: чужой id молча пропускается.
func TestDeleteThreadsSkipsForeign(t *testing.T) {
	repo := newFakeRepo()
	mine := assistantdomain.NewThread(1)
	foreign := assistantdomain.NewThread(2)
	for _, th := range []*assistantdomain.Thread{mine, foreign} {
		if err := repo.SaveThread(context.Background(), nil, th); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService(repo, fakeTx{}, nil, &fakeKnowledge{})

	deleted, err := s.DeleteThreads(context.Background(), 1, []int64{mine.ID(), foreign.ID(), mine.ID()})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != mine.ID() {
		t.Fatalf("удалены %v, ожидали только %d", deleted, mine.ID())
	}
	if repo.threads[foreign.ID()] == nil {
		t.Fatal("чужой тред удалён")
	}
	if _, err := s.DeleteThreads(context.Background(), 1, nil); err == nil {
		t.Fatal("пустой список должен отклоняться")
	}
}

// Правка вопроса отбрасывает его и всё после, новый текст заменяет старый;
// чужое/ответное сообщение править нельзя.
func TestEditMessageReplacesTail(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	llm := &fakeLLM{reply: "ответ"}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})
	noop := Stream{}

	first, err := s.SendMessage(context.Background(), 1, th.ID(), "старый вопрос", noop)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SendMessage(context.Background(), 1, th.ID(), "второй вопрос", noop); err != nil {
		t.Fatal(err)
	}

	if _, err := s.EditMessage(context.Background(), 1, th.ID(), first.Assistant.ID(), "x", noop); err == nil {
		t.Fatal("ответ Stacky править нельзя")
	}
	if _, err := s.EditMessage(context.Background(), 2, th.ID(), first.User.ID(), "x", noop); err == nil {
		t.Fatal("чужой тред править нельзя")
	}

	if _, err := s.EditMessage(context.Background(), 1, th.ID(), first.User.ID(), "новый вопрос", noop); err != nil {
		t.Fatal(err)
	}
	msgs := repo.messages[th.ID()]
	if len(msgs) != 2 || msgs[0].Content() != "новый вопрос" || msgs[1].Role() != assistantdomain.RoleAssistant {
		t.Fatalf("после правки ожидали [вопрос, ответ], получили %d сообщений", len(msgs))
	}
}

// Перегенерация убирает последний ответ и отвечает на тот же вопрос; без
// вопроса — ошибка.
func TestRegenerateReplacesLastAnswer(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	llm := &fakeLLM{reply: "ответ"}
	s := NewService(repo, fakeTx{}, llm, &fakeKnowledge{})
	noop := Stream{}

	if _, err := s.Regenerate(context.Background(), 1, th.ID(), noop); err == nil {
		t.Fatal("в пустом треде перегенерировать нечего")
	}
	first, err := s.SendMessage(context.Background(), 1, th.ID(), "вопрос", noop)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Regenerate(context.Background(), 1, th.ID(), noop)
	if err != nil {
		t.Fatal(err)
	}
	msgs := repo.messages[th.ID()]
	if len(msgs) != 2 || msgs[1].ID() != again.Assistant.ID() || again.Assistant.ID() == first.Assistant.ID() {
		t.Fatalf("ожидали [вопрос, новый ответ], получили %d сообщений", len(msgs))
	}
	if again.User.ID() != first.User.ID() {
		t.Fatal("вопрос не должен сохраняться заново")
	}
}

// Закрепить можно только свой тред; повтор — не ошибка.
func TestPinThreadOwnerOnly(t *testing.T) {
	repo := newFakeRepo()
	th := assistantdomain.NewThread(1)
	if err := repo.SaveThread(context.Background(), nil, th); err != nil {
		t.Fatal(err)
	}
	s := NewService(repo, fakeTx{}, nil, &fakeKnowledge{})

	if err := s.PinThread(context.Background(), 2, th.ID(), true); err == nil {
		t.Fatal("чужой тред закреплять нельзя")
	}
	for i := 0; i < 2; i++ {
		if err := s.PinThread(context.Background(), 1, th.ID(), true); err != nil {
			t.Fatal(err)
		}
	}
	if !th.Pinned() {
		t.Fatal("тред не закреплён")
	}
}

// Массовое закрепление трогает только свои треды.
func TestPinThreadsSkipsForeign(t *testing.T) {
	repo := newFakeRepo()
	mine := assistantdomain.NewThread(1)
	foreign := assistantdomain.NewThread(2)
	for _, th := range []*assistantdomain.Thread{mine, foreign} {
		if err := repo.SaveThread(context.Background(), nil, th); err != nil {
			t.Fatal(err)
		}
	}
	s := NewService(repo, fakeTx{}, nil, &fakeKnowledge{})
	changed, err := s.PinThreads(context.Background(), 1, []int64{mine.ID(), foreign.ID()}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || !mine.Pinned() || foreign.Pinned() {
		t.Fatalf("changed=%v mine=%v foreign=%v", changed, mine.Pinned(), foreign.Pinned())
	}
}
