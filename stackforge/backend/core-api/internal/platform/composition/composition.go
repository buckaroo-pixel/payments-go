// Package composition — общий сборщик доменных модулей для обоих
// бинарников core-api (cmd/core-api — HTTP, cmd/worker — RabbitMQ-
// консьюмеры). Знает только топологический порядок графа зависимостей:
// courses, users → enrollment, leaderboard, lessons → tasks, invites →
// sandboxsessions → submissions → notifications, groups → comments, duels,
// rank → profile. Внутреннюю сборку каждого модуля (репозиторий,
// публикатор, command/query) делает его собственный module.go.
package composition

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/adminaudit"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/adminstats"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailchange"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/emailverify"
	activitymodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/activity"
	assistantmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant"
	bugreportsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/bugreports"
	commentsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments"
	courserequestsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courserequests"
	coursesmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses"
	demorequestsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests"
	duelsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels"
	enrollmentmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/enrollment"
	groupsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups"
	invitesmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/invites"
	leaderboardmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/leaderboard"
	lessonsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons"
	notificationsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/notifications"
	ordersmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/orders"
	profilemodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/profile"
	rankmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank"
	reviewsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/reviews"
	sandboxsessionsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions"
	seasonsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons"
	submissionsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions"
	tasksmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks"
	usersmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/orchestratorclient"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/passwordreset"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition/bridge"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/config"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/db"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/event"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/mailer"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/payments"
)

// Services — все собранные доменные модули и общие адаптеры, нужные обоим
// бинарникам. auth.Service, ratelimit.Limiter и сам HTTP-роутер сюда не
// входят — они нужны только cmd/core-api.
type Services struct {
	Courses         *coursesmodule.Module
	Users           *usersmodule.Module
	Enrollment      *enrollmentmodule.Module
	Leaderboard     *leaderboardmodule.Module
	Lessons         *lessonsmodule.Module
	Tasks           *tasksmodule.Module
	Invites         *invitesmodule.Module
	Groups          *groupsmodule.Module
	CourseRequests  *courserequestsmodule.Module
	DemoRequests    *demorequestsmodule.Module
	BugReports      *bugreportsmodule.Module
	SandboxSessions *sandboxsessionsmodule.Module
	Submissions     *submissionsmodule.Module
	Comments        *commentsmodule.Module
	Duels           *duelsmodule.Module
	Rank            *rankmodule.Module
	Activity        *activitymodule.Module
	Seasons         *seasonsmodule.Module
	Notifications   *notificationsmodule.Module
	Profile         *profilemodule.Module
	Assistant       *assistantmodule.Module
	Reviews         *reviewsmodule.Module
	Orders          *ordersmodule.Module

	// AdminAudit — журнал действий администраторов (см. platform/adminaudit).
	AdminAudit *adminaudit.Log
	// AdminStats — сводка платформы для «Обзора» админа.
	AdminStats *adminstats.Reader

	PasswordReset *passwordreset.Service
	EmailVerify   *emailverify.Service
	EmailChange   *emailchange.Service
	Mailer        mailer.Mailer
	WebPublicURL  string
	// CertificateSecret — ключ защитного кода в номере сертификата (см. httpserver/certificate.go).
	CertificateSecret string
}

// Build конструирует все доменные модули в топологическом порядке.
// Публикация доменных событий — общий порт (см. platform/event), одна
// реализация (outbox) на весь процесс, каждый публикующий модуль оборачивает
// её своим adapters/out/publisher.
func Build(cfg *config.Config, pool *pgxpool.Pool, redisClient *redis.Client) *Services {
	publisher := event.NewOutboxPublisher()
	tx := db.NewTransactor(pool)

	courses := coursesmodule.New(pool, tx, publisher)
	users := usersmodule.New(pool, tx, publisher)
	enrollment := enrollmentmodule.New(pool, tx, publisher, bridge.Courses(courses.Query, bridge.EnrollmentCourse), bridge.Users(users.Query, bridge.EnrollmentUser))
	leaderboard := leaderboardmodule.New(redisClient, bridge.Courses(courses.Query, bridge.LeaderboardCourse), bridge.Users(users.Query, bridge.LeaderboardUser))
	lessons := lessonsmodule.New(pool, tx, publisher, bridge.Courses(courses.Query, bridge.LessonsCourse))

	// tasksRepo/tasksEarlyQuery — см. Волна 2, Блок 4: sandboxsessions и
	// submissions нужен tasks.Query раньше, чем весь модуль tasks готов к
	// сборке — полному tasks.New() нужен controlRuns, узкий порт на
	// submissions.Query, а submissions сам зависит от tasks.Query; прямой
	// мост создал бы цикл. Тот же приём, что и у duels.NewRepository/NewQuery
	// ниже — два лёгких tasksquery.Service поверх одного репозитория.
	tasksRepo := tasksmodule.NewRepository(pool)
	tasksEarlyQuery := tasksmodule.NewQuery(tasksRepo, bridge.Courses(courses.Query, bridge.TasksCourse))
	// Задачи уроков-черновиков: общее правило для прогресса, потоков и ассистента.
	hiddenFinder := hiddentasks.Finder{Lessons: lessons.Query, Tasks: tasksEarlyQuery}
	// courses строится раньше tasks, поэтому проверку содержимого курса (ручная
	// проверка недопустима в платформенном) подключаем после.
	courses.Command.SetContentGuard(bridge.NewCoursesContentGuard(tasksEarlyQuery))
	invites := invitesmodule.New(pool, tx, publisher, bridge.Courses(courses.Query, bridge.InvitesCourse), bridge.NewEnrollment(enrollment.Command), bridge.Users(users.Query, bridge.InvitesUser))

	orchestrator := orchestratorclient.NewClient(cfg.OrchestratorURL)
	sandboxSessions := sandboxsessionsmodule.New(pool, bridge.Tasks(tasksEarlyQuery, bridge.SandboxSessionsTask), orchestrator, cfg.SandboxDefaultTTL)

	// duelsRepo строится здесь, раньше остального duels: submissions нужна
	// активная дуэль участника уже на создании сабмита (Волна 2, Блок 1,
	// duel_id), а duels.New() ниже зависит от rank, который зависит от
	// submissions — прямой мост создал бы цикл. duelsEarlyQuery — лёгкий
	// query-сервис поверх того же repo, что и полный duels.New() ниже;
	// два инстанса, один источник истины (см. duels.NewRepository/NewQuery).
	duelsRepo := duelsmodule.NewRepository(pool)
	duelsEarlyQuery := duelsmodule.NewQuery(duelsRepo, tx, publisher)
	submissions := submissionsmodule.New(pool, tx, publisher, bridge.NewSubmissionsTasks(tasksEarlyQuery, hiddenFinder), bridge.NewEnrollment(enrollment.Command), sandboxSessions.Query, sandboxSessions.Command, orchestrator, duelsEarlyQuery)

	// tasks — полный модуль, собирается только теперь: controlRuns мостом на
	// submissions.Query (см. выше, tasksRepo/tasksEarlyQuery). Тот же repo,
	// что и у tasksEarlyQuery — два инстанса, один источник истины.
	tasks := tasksmodule.New(tasksRepo, tx, publisher, bridge.Courses(courses.Query, bridge.TasksCourse), bridge.NewTasksLessons(lessons.Query), bridge.NewTasksControlRuns(submissions.Query))

	// SMTP_HOST может быть пуст (нет почтового сервера) — осознанно валидное состояние
	// (mailer.ErrNotConfigured), не причина падать при старте. Почтовый канал
	// уведомлений от этого не ломается: письма пропускаются, а когда SMTP подключат,
	// начинают уходить без правок кода.
	mailerClient := mailer.New(cfg.SMTP)

	// notifications строится здесь, раньше обычного места (после duels) —
	// заметка преподавателя студенту (Волна 2, Блок 7) шлётся groups
	// синхронно, в момент запроса, а не по доменному событию; в остальном
	// notifications ничего из duels/rank не требует (её зависимости —
	// courses/tasks/users — уже готовы).
	notifications := notificationsmodule.New(pool, tx, redisClient, bridge.Courses(courses.Query, bridge.NotificationsCourse), bridge.Tasks(tasks.Query, bridge.NotificationsTask), bridge.Users(users.Query, bridge.NotificationsUser),
		publisher, mailerClient, mailer.IsConfigured(mailerClient), cfg.WebPublicURL)

	groups := groupsmodule.New(pool, tx,
		bridge.Courses(courses.Query, bridge.GroupsCourse), bridge.NewGroupsUsers(users.Query), bridge.NewGroupsEnrollment(enrollment.Command, enrollment.Query),
		bridge.NewGroupsTasks(tasks.Query, hiddenFinder), bridge.NewGroupsSubmissions(submissions.Query, tasks.Query), bridge.NewGroupsNotifications(notifications.Command),
		bridge.NewGroupsContent(lessons.Query, tasks.Query, hiddenFinder))
	// Получателей напоминаний по расписанию определяет groups, а доставляет
	// notifications: groups строится позже (ему нужен notifications для заметок
	// преподавателя), поэтому зависимость подключается после.
	notifications.SetReminderAudience(bridge.NewNotificationsReminders(groups.Query))

	courseRequests := courserequestsmodule.New(pool, tx, bridge.NewCourseRequestsGroups(groups.Query), bridge.NewCourseRequestsCourses(courses.Query), bridge.NewCourseRequestsUsers(users.Query))
	// Заявки на демо с лендинга — листовой модуль, соседей не знает.
	demoRequests := demorequestsmodule.New(pool, tx, publisher, demorequestsmodule.CRMConfig{URL: cfg.CRMURL, APIKey: cfg.CRMAPIKey, PageURL: cfg.WebPublicURL})
	// Баг-репорты пользователей — листовой модуль.
	bugReports := bugreportsmodule.New(pool, tx)
	comments := commentsmodule.New(pool, redisClient, tx,
		bridge.Tasks(tasks.Query, bridge.CommentsTask), bridge.NewCommentsSubmissions(submissions.Query),
		bridge.Users(users.Query, bridge.CommentsHTTPUser), bridge.Submissions(submissions.Query, bridge.CommentsHTTPSubmission))
	// rank строится до duels: комнате дуэли (roomView) нужен дан обеих
	// сторон, duels.New берёт его мостом bridge.NewDuelsDan(rank.Query).
	rank := rankmodule.New(submissions.Query)
	// submissions.Query удовлетворяет duelsport.ProgressReader структурно
	// (метод LatestDuelProgress) — моста не нужно, тот же приём, что и у
	// duelsEarlyQuery/ActiveDuelFinder выше, только в обратную сторону.
	duels := duelsmodule.New(duelsRepo, tx, publisher, bridge.Tasks(tasks.Query, bridge.DuelsTask), bridge.Users(users.Query, bridge.DuelsUser), bridge.Users(users.Query, bridge.DuelsHTTPUser), bridge.NewDuelsTaskTitles(tasks.Query), bridge.NewDuelsDan(rank.Query), submissions.Query)
	// duels.Query удовлетворяет activityport.DuelRatingReader структурно
	// (метод Rating) — тот же приём, что и у duelshttp.RatingReader.
	activity := activitymodule.New(pool, tx,
		bridge.NewActivityTasks(tasks.Query), bridge.NewActivityLessons(lessons.Query, tasks.Query),
		bridge.NewActivitySubmissions(submissions.Query), bridge.NewActivityRank(rank.Query), duels.Query)
	seasons := seasonsmodule.New(pool, tx, bridge.NewSeasonsLadder(submissions.Query), bridge.NewSeasonsElo(duels.Query), bridge.NewSeasonsUsers(users.Query))
	profile := profilemodule.New(bridge.Users(users.Query, bridge.ProfileUser), bridge.NewProfileRank(rank.Query), duels.Query, bridge.NewProfileDan(rank.Query), users.Query)
	// Stacky — тьютор-ассистент, листовой модуль: справку берёт из своей базы
	// знаний, а задачи платформы для инструментов агента читает через мост
	// (модуль соседей не импортирует). Строится после rank и duels — мосту
	// нужны их запросы.
	assistantCourses := bridge.NewAssistantCourses(courses.Query, enrollment.Query, lessons.Query, tasks.Query, submissions.Query, rank.Query, duels.Query, users.Query, hiddenFinder)
	assistantMod := assistantmodule.New(pool, tx, assistantmodule.LLMConfig{
		Provider:           cfg.AssistantLLMProvider,
		AnthropicAPIKey:    cfg.AssistantAnthropicAPIKey,
		AnthropicModel:     cfg.AssistantAnthropicModel,
		OpenAICompatURL:    cfg.AssistantOpenAICompatURL,
		OpenAICompatAPIKey: cfg.AssistantOpenAICompatAPIKey,
		OpenAICompatModel:  cfg.AssistantOpenAICompatModel,
	}, assistantmodule.Data{
		Tasks:    bridge.NewAssistantTasks(tasks.Query, courses.Query, enrollment.Query, submissions.Query, rank.Query, duels.Query, users.Query, hiddenFinder),
		Courses:  assistantCourses,
		Progress: assistantCourses,
	})

	// Отзывы о платформенных курсах — листовой модуль, строится после
	// курсов, записей и пользователей, которые читает через мосты.
	reviews := reviewsmodule.New(pool, tx, bridge.Courses(courses.Query, bridge.ReviewsCourse), bridge.NewReviewsEnrollment(enrollment.Query), bridge.NewReviewsUsers(users.Query))

	// Заказы и приём оплаты. Провайдер выбирается конфигурацией; без него
	// (payments.ErrNotConfigured) оплата выключена — валидное состояние, как
	// SMTP без SMTP_HOST. Неизвестное имя провайдера отсёк config.Load.
	paymentGateway, _ := payments.New(cfg.Payments, cfg.WebPublicURL)
	orders := ordersmodule.New(pool, tx, publisher, paymentGateway, bridge.Courses(courses.Query, bridge.OrdersCourse),
		bridge.NewOrdersEnroller(enrollment.Command, enrollment.Query), bridge.NewOrdersUsers(users.Query), cfg.WebPublicURL)

	// Токены восстановления пароля — тот же Redis, что и лимитер/лидерборд,
	// без отдельной инфраструктуры.
	passwordResetSvc := passwordreset.NewService(redisClient)
	// Токены подтверждения почты — так же, в Redis с TTL.
	emailVerifySvc := emailverify.NewService(redisClient)
	emailChangeSvc := emailchange.NewService(redisClient)

	return &Services{
		Courses: courses, Users: users, Enrollment: enrollment, Leaderboard: leaderboard,
		Lessons: lessons, Tasks: tasks, Invites: invites, Groups: groups, CourseRequests: courseRequests, DemoRequests: demoRequests, BugReports: bugReports, SandboxSessions: sandboxSessions,
		Submissions: submissions, Comments: comments, Duels: duels, Rank: rank, Activity: activity, Seasons: seasons,
		Notifications: notifications, Profile: profile, Assistant: assistantMod, Reviews: reviews, Orders: orders,
		AdminAudit: adminaudit.New(pool), AdminStats: adminstats.New(pool), PasswordReset: passwordResetSvc, EmailVerify: emailVerifySvc, EmailChange: emailChangeSvc, Mailer: mailerClient, WebPublicURL: cfg.WebPublicURL, CertificateSecret: cfg.JWTSigningSecret,
	}
}
