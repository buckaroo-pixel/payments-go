// Package command — операции sandboxsessions, которые мутируют состояние
// (Start/End) — обе идемпотентны с точки зрения студента.
package command

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	sandboxsessionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/port"
	sandboxsessionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// sandboxRunning — статус, который отдаёт sandbox.StatusRunning в
// orchestrator. Сравниваем со строкой, а не импортируем его internal-пакет:
// core-api не должен знать реализацию orchestrator, только HTTP-контракт.
const sandboxRunning = "running"

type Service struct {
	repo         sandboxsessionsport.Repository
	tasks        sandboxsessionsport.TaskReader
	orchestrator *orchestratorclient.Client
	// defaultTTL — платформенный дефолт срока жизни песочницы, если задача
	// не задала свой (Task.SandboxTTLMinutes). Решение "сколько" остаётся
	// здесь, а не в orchestrator — тот про Task ничего не знает и только
	// соблюдает уже посчитанное значение (см. sandbox.Sandbox.Create).
	defaultTTL time.Duration
}

func NewService(repo sandboxsessionsport.Repository, tasksReader sandboxsessionsport.TaskReader, orchestrator *orchestratorclient.Client, defaultTTL time.Duration) *Service {
	return &Service{repo: repo, tasks: tasksReader, orchestrator: orchestrator, defaultTTL: defaultTTL}
}

// Start поднимает песочницу для задачи ssh_sandbox или переиспользует уже
// живую — идемпотентно с точки зрения студента: повторный вызов не плодит
// лишние контейнеры. У студента одновременно живёт одна песочница: песочницы
// его других задач при этом уничтожаются (см. endOthers).
func (s *Service) Start(ctx context.Context, userID, taskID int64) (*sandboxsessionsdomain.Session, error) {
	t, err := s.tasks.Get(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if !t.HasCheckMode {
		return nil, apperr.Invalid("песочница применима только к задачам курса ssh_sandbox")
	}

	if err := s.endOthers(ctx, userID, taskID); err != nil {
		return nil, err
	}

	existing, err := s.repo.FindByUserAndTask(ctx, userID, taskID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		info, err := s.orchestrator.SandboxStatus(ctx, existing.SandboxID())
		if err == nil && info.Status == sandboxRunning {
			return existing, nil
		}
		// Песочница исчезла/упала на стороне orchestrator — запись стала
		// мусором, освобождаем слот и создаём заново.
		if err := s.repo.DeleteSession(ctx, userID, taskID, existing.SandboxID()); err != nil {
			return nil, err
		}
	}

	ttl := s.defaultTTL
	if minutes := t.SandboxTTLMinutes; minutes != nil {
		ttl = time.Duration(*minutes) * time.Minute
	}

	info, err := s.orchestrator.SandboxCreate(ctx, strconv.FormatInt(taskID, 10), ttl)
	if err != nil {
		return nil, fmt.Errorf("создание песочницы: %w", err)
	}

	sess := sandboxsessionsdomain.NewSession(taskID, userID, info.ID)
	inserted, err := s.repo.Save(ctx, sess)
	if err != nil {
		return nil, err
	}
	if !inserted {
		// Параллельный Start (двойной клик, вторая вкладка) успел записать
		// свою песочницу — наша лишняя: гасим её и отдаём ту же, что и ему,
		// иначе у студента два контейнера, а чекер смотрит в один.
		if err := s.orchestrator.SandboxDestroy(ctx, info.ID); err != nil {
			log.Printf("удаление лишней песочницы %s (task=%d, user=%d): %v", info.ID, taskID, userID, err)
		}
		winner, err := s.repo.FindByUserAndTask(ctx, userID, taskID)
		if err != nil {
			return nil, err
		}
		if winner == nil {
			return nil, apperr.Conflict("песочница как раз пересоздаётся — повторите")
		}
		return winner, nil
	}
	return sess, nil
}

// End уничтожает песочницу студента для задачи, если она есть. Не ошибка,
// если её и не было — студент мог не начинать (или уже завершить) сессию.
func (s *Service) End(ctx context.Context, userID, taskID int64) error {
	existing, err := s.repo.FindByUserAndTask(ctx, userID, taskID)
	if err != nil {
		return err
	}
	if existing == nil {
		return nil
	}

	if err := s.orchestrator.SandboxDestroy(ctx, existing.SandboxID()); err != nil {
		return fmt.Errorf("удаление песочницы: %w", err)
	}
	return s.repo.DeleteSession(ctx, userID, taskID, existing.SandboxID())
}

// endOthers уничтожает песочницы студента, открытые для других задач, —
// одновременно живёт одна, предыдущие не копятся до TTL. Контейнер, который
// не удалось уничтожить, не мешает запуску новой песочницы: ошибка
// логируется, а запись сессии всё равно снимается — контейнер уберёт reap по TTL.
func (s *Service) endOthers(ctx context.Context, userID, keepTaskID int64) error {
	sessions, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, other := range sessions {
		if other.TaskID() == keepTaskID {
			continue
		}
		if err := s.orchestrator.SandboxDestroy(ctx, other.SandboxID()); err != nil {
			log.Printf("удаление прежней песочницы %s (task=%d, user=%d): %v", other.SandboxID(), other.TaskID(), userID, err)
		}
		if err := s.repo.DeleteSession(ctx, userID, other.TaskID(), other.SandboxID()); err != nil {
			return err
		}
	}
	return nil
}
