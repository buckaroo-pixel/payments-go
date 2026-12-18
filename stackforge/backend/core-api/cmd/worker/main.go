package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	coursesdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/domain"
	enrollmentdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment/domain"
	lessonsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/domain"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	usersdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/broker"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/logger"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/scheduler"
)

// cmd/worker — композиционный корень для всего, что живёт на RabbitMQ:
// подписки каждого модуля-потребителя, диагностическое логирование событий,
// фоновый релей outbox→broker и тикер флаша счётчика лайков. Не поднимает
// HTTP вообще — публикация доменных событий в очередь и есть его единственная
// работа, само доменное состояние (Postgres/Redis) собирается тем же
// platform/composition, что и в cmd/core-api.
func main() {
	log := logger.New("worker")

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal(log, "конфигурация", err)
	}
	if cfg.RabbitMQURL == "" {
		log.Error("переменная окружения RABBITMQ_URL обязательна")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal(log, "подключение к базе", err)
	}
	defer pool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		logger.Fatal(log, "разбор REDIS_URL", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Fatal(log, "подключение к redis", err)
	}

	br, err := broker.Connect(ctx, cfg.RabbitMQURL)
	if err != nil {
		logger.Fatal(log, "подключение к RabbitMQ", err)
	}
	defer br.Close()

	svc := composition.Build(cfg, pool, redisClient)

	if err := svc.Leaderboard.RegisterConsumers(ctx, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.leaderboard", err)
	}
	if err := svc.Duels.RegisterConsumers(ctx, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.duels", err)
	}
	if err := svc.Invites.RegisterConsumers(ctx, br, pool, svc.Mailer, svc.WebPublicURL); err != nil {
		logger.Fatal(log, "подписка core-api.invites", err)
	}
	if err := svc.Notifications.RegisterConsumers(ctx, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.notifications", err)
	}
	if err := svc.Activity.RegisterConsumers(ctx, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.activity", err)
	}
	if err := svc.DemoRequests.RegisterConsumers(ctx, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.demo-requests-crm", err)
	}
	if err := subscribeLogging(ctx, log, br, pool); err != nil {
		logger.Fatal(log, "подписка core-api.event-log", err)
	}

	// Фоновый релей: забирает неопубликованные строки core.event_outbox и
	// публикует их в RabbitMQ с publisher confirm — см. platform/broker.
	br.StartRelay(ctx, pool, time.Second)

	// Лайки комментариев считаются в Redis на каждый клик (дёшево), в
	// Postgres счётчик уходит пачкой раз в 10с — не по одному UPDATE на
	// лайк (см. comments.Service.FlushLikeCounts).
	flusherDone := svc.Comments.Command.StartLikeCountFlusher(ctx, 10*time.Second)

	// Планировщик отложенных событий: у события есть назначенное время (напоминания по
	// расписанию потоков и т. п.); воркер спит до ближайшего, просыпается и публикует
	// всё созревшее одной пачкой в outbox, а новое событие будит его сразу (NOTIFY).
	// Безопасно при нескольких репликах: пачки берутся FOR UPDATE SKIP LOCKED.
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		scheduler.NewDispatcher(pool, scheduler.Config{}, log).Run(ctx)
	}()

	log.Info("worker запущен")
	<-ctx.Done()
	stop() // второй сигнал убьёт процесс сразу

	// Корректная остановка: подписчики перестали брать новые сообщения, начатые
	// обработчики и итерация релея доводятся до конца, счётчик лайков сбрасывается
	// в Postgres. Только после этого закрываются брокер, Redis и пул (defer).
	log.Info("получен сигнал остановки", "timeout", cfg.ShutdownTimeout.String())
	if !br.Wait(cfg.ShutdownTimeout) {
		log.Warn("обработчики событий не завершились вовремя")
	}
	select {
	case <-schedulerDone:
	case <-time.After(15 * time.Second):
		log.Warn("планировщик отложенных событий не остановился вовремя")
	}
	select {
	case <-flusherDone:
	case <-time.After(15 * time.Second):
		log.Warn("финальный флаш счётчиков лайков не завершился вовремя")
	}
	log.Info("worker остановлен")
}

// subscribeLogging — демонстрационные подписчики, просто логируют, все на
// одной очереди (нет содержательного побочного эффекта — незачем множить
// durable-очереди в RabbitMQ ради логирования). Рядом с ProgressUpdated
// есть и содержательный подписчик — leaderboardconsumer выше; у события
// может быть сколько угодно подписчиков одновременно, каждый на своей
// очереди.
func subscribeLogging(ctx context.Context, log *slog.Logger, br *broker.Broker, pool *pgxpool.Pool) error {
	routingKeys := []string{
		usersdomain.UserRegistered{}.Name(),
		coursesdomain.CourseCreated{}.Name(),
		enrollmentdomain.StudentEnrolled{}.Name(),
		enrollmentdomain.ProgressUpdated{}.Name(),
		lessonsdomain.Created{}.Name(),
		tasksdomain.Created{}.Name(),
		submissionsdomain.Graded{}.Name(),
	}
	return broker.Subscribe(ctx, br, pool, "core-api.event-log", routingKeys, "event-log", func(_ context.Context, e broker.Envelope) error {
		switch e.Name {
		case usersdomain.UserRegistered{}.Name():
			var ev usersdomain.UserRegistered
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("зарегистрирован пользователь", "user_id", ev.UserID, "email", ev.Email)
		case coursesdomain.CourseCreated{}.Name():
			var ev coursesdomain.CourseCreated
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("создан курс", "course_id", ev.CourseID, "slug", ev.Slug)
		case enrollmentdomain.StudentEnrolled{}.Name():
			var ev enrollmentdomain.StudentEnrolled
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("пользователь записался на курс", "user_id", ev.UserID, "course_id", ev.CourseID)
		case enrollmentdomain.ProgressUpdated{}.Name():
			var ev enrollmentdomain.ProgressUpdated
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("прогресс энролла обновлён", "enrollment_id", ev.EnrollmentID, "progress", ev.Progress)
		case lessonsdomain.Created{}.Name():
			var ev lessonsdomain.Created
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("создан урок", "lesson_id", ev.LessonID, "course_id", ev.CourseID, "slug", ev.Slug)
		case tasksdomain.Created{}.Name():
			var ev tasksdomain.Created
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("создана задача", "task_id", ev.TaskID, "course", formatCourseID(ev.CourseID), "slug", ev.Slug)
		case submissionsdomain.Graded{}.Name():
			var ev submissionsdomain.Graded
			if err := json.Unmarshal(e.Payload, &ev); err != nil {
				return err
			}
			log.Info("сабмит оценён", "submission_id", ev.SubmissionID, "task_id", ev.TaskID, "user_id", ev.UserID, "passed", ev.Passed)
		}
		return nil
	})
}

// formatCourseID — для логов: nil у миссии додзё вне курса.
func formatCourseID(courseID *int64) string {
	if courseID == nil {
		return "нет (миссия)"
	}
	return strconv.FormatInt(*courseID, 10)
}
