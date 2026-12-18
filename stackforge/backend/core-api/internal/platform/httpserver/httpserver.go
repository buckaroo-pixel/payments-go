// Package httpserver — тонкий композиционный роутер поверх HTTP-адаптеров
// доменных модулей: общие миддлвари, health-check и составные эндпоинты,
// которым нужно больше одного модуля сразу (см. handleGetLesson,
// handleListMissions, handleResolveSandbox) — они не могут жить в самих
// модулях без цикла импортов (см. package doc lessons/domain), а для
// handleListMissions ещё и без цикла порядка сборки: submissions строится
// после tasks (зависит от tasks.Query), поэтому tasks не может держать
// порт на submissions в своём module.go.
package httpserver

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/authhttp"
	coursesquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/courses/application/query"
	duelsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/port"
	duelsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/duels/application/query"
	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
	lessonshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/adapters/in/http"
	lessonsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/lessons/application/query"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
	sandboxsessionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/sandboxsessions/application/query"
	seasonsmodule "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/seasons"
	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	taskshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/adapters/in/http"
	tasksport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/port"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	usersquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/users/application/query"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/composition"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/hiddentasks"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/ratelimit"
)

// Пороги лимитов — константы, а не переменные окружения: это решения о
// стоимости конкретных операций (прогон кода через go-judge, поднятие Docker-песочницы),
// не параметры среды деплоя.
const (
	globalIPLimit          = 300 // запросов в минуту с одного IP, до аутентификации
	globalUserLimit        = 600 // запросов в минуту от одного пользователя, любой эндпоинт (экран — до ~10 запросов)
	sandboxStartLimit      = 6   // POST /tasks/{id}/sandbox — поднимает Docker-контейнер
	submitCodeLimit        = 15  // прогон через go-judge по всем тест-кейсам задачи
	triggerCheckLimit      = 15  // выполнение чекер-скрипта в песочнице студента
	registerLimit          = 10  // POST /auth/register — единственный публичный, создающий данные эндпоинт
	forgotPasswordLimit    = 5   // POST /auth/forgot-password — шлёт письмо, дороже обычного чтения
	resetPasswordLimit     = 10  // POST /auth/reset-password
	loginLimit             = 10  // POST /auth/login — базовая защита от перебора пароля
	refreshLimit           = 30  // POST /auth/refresh — вызывается тихо на каждый почти-истёкший токен
	paymentsWebhookLimit   = 120 // POST /payments/webhook — уведомления провайдера (с запасом на повторы)
	publicCertificateLimit = 30  // GET /public/certificates/* — проверка подлинности; лимит страхует перебор кодов
	publicCatalogLimit     = 60  // GET /public/courses* — публичная витрина, читает несколько агрегатов
	bugReportLimit         = 10  // POST /bug-reports — репорты одного пользователя в час
	demoRequestLimit       = 5   // POST /demo-requests — публичная форма лендинга, создаёт данные
	changePasswordLimit    = 5   // POST /me/password — bcrypt-сверка, защита от перебора текущего пароля
	verifyRequestLimit     = 3   // POST /auth/verify-email/request — шлёт письмо
	verifyConfirmLimit     = 10  // POST /auth/verify-email/confirm
	emailChangeLimit       = 3   // POST /me/email — сверка пароля и два письма
	emailConfirmLimit      = 10  // POST /auth/email-change/confirm
	sessionsRevokeLimit    = 10  // DELETE /me/sessions/{id}, POST /me/sessions/revoke-others
	deleteAccountLimit     = 3   // DELETE /me — bcrypt-сверка пароля
	terminalTicketLimit    = 30  // POST /me/terminal-ticket — по тикету на каждое (пере)подключение терминала
	assistantSendLimit     = 15  // POST /assistant/threads/{id}/messages — вызов LLM стоит реальных денег/ресурсов сервера
)

// byUser — ключ лимита по id текущего пользователя (JWT sub). Работает
// только под authSvc.Middleware (claims уже в контексте) — иначе лимит был
// бы общим на все незалогиненные запросы разом, что бессмысленно.
func byUser(r *http.Request) string {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		return ratelimit.ByIP(r)
	}
	return claims.Subject
}

// New собирает HTTP-роутер поверх готовых command/query-объектов доменов
// (см. platform/composition).
func New(svc *composition.Services, authSvc *auth.Service, limiter *ratelimit.Limiter) http.Handler {
	// Курсы/задачи создаём и правим мы сами (по данным методистов) — teacher
	// это не делает, только ведёт свой класс: смотрит ростер, оценивает.
	canManageContent := auth.RequireAnyRole("admin")
	canGradeAndView := auth.RequireAnyRole("teacher", "admin")

	r := chi.NewRouter()
	// RealIP первым: и лимитер, и лог запросов видят адрес пользователя, а не
	// контейнера web (см. frontend coreApiFetch, X-Forwarded-For).
	r.Use(middleware.RealIP)
	r.Use(middleware.RequestLogger(accessLogFormatter{}))
	r.Use(middleware.Recoverer)
	r.Use(limitBodySize)
	r.Use(requireJSONBody)

	r.Get("/healthz", handleHealth)
	// Не под authSvc.Middleware — одноразовый тикет приходит query-параметром, не
	// заголовком (см. handleResolveSandbox), и достучаться сюда можно
	// только из docker-сети (core-api не публикует порт на хост). Без
	// глобального per-IP лимитера ниже: единственный источник этих запросов —
	// сам terminal-proxy, у всех вызовов от разных студентов будет один IP.
	r.Get("/internal/sandbox-sessions/resolve", handleResolveSandbox(authSvc, svc.Users.Query, svc.SandboxSessions.Query))

	authhttp.RegisterRoutes(r, authSvc, svc.Users.Command, svc.Users.Query, svc.PasswordReset, svc.EmailVerify, svc.EmailChange, svc.Mailer, svc.WebPublicURL, limiter, authhttp.RateLimits{
		Register: registerLimit, Login: loginLimit, Refresh: refreshLimit,
		ForgotPassword: forgotPasswordLimit, ResetPassword: resetPasswordLimit,
		ChangePassword: changePasswordLimit, VerifyEmailRequest: verifyRequestLimit, VerifyEmailConfirm: verifyConfirmLimit,
		EmailChangeRequest: emailChangeLimit, EmailChangeConfirm: emailConfirmLimit, SessionsRevoke: sessionsRevokeLimit, DeleteAccount: deleteAccountLimit, TerminalTicket: terminalTicketLimit,
	})

	// Заявка на демо с лендинга — без входа, лимит по IP.
	svc.DemoRequests.RegisterPublicRoutes(r, limiter.Middleware("demo-request", demoRequestLimit, time.Hour, ratelimit.ByIP))

	// Публичная витрина платформенных курсов для гостя — без входа, лимит по IP.
	registerPublicCertificateRoutes(r, svc, limiter.Middleware("public-certificate", publicCertificateLimit, time.Minute, ratelimit.ByIP))
	registerPublicCatalogRoutes(r, svc, hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query}, limiter.Middleware("public-catalog", publicCatalogLimit, time.Minute, ratelimit.ByIP))

	// Webhook платёжного провайдера — без входа (его шлёт сам провайдер), доверие по подписи.
	svc.Orders.RegisterPublicRoutes(r, limiter.Middleware("payments-webhook", paymentsWebhookLimit, time.Minute, ratelimit.ByIP))

	// Аватар Stacky — статичная картинка без пользовательских данных, без входа.
	svc.Assistant.RegisterPublicRoutes(r)

	r.Group(func(r chi.Router) {
		// По IP — до аутентификации, базовая защита от неавторизованного
		// перебора/скрейпинга. По пользователю — после, независимо от IP
		// (общий NAT/офис не должен давать одному студенту чужую квоту).
		r.Use(limiter.Middleware("global-ip", globalIPLimit, time.Minute, ratelimit.ByIP))
		r.Use(authSvc.Middleware)
		r.Use(svc.AdminAudit.Middleware)
		r.Use(limiter.Middleware("global-user", globalUserLimit, time.Minute, byUser))
		access := courseAccess{courses: svc.Courses.Query, enrollment: svc.Enrollment.Query, lessons: svc.Lessons.Query, tasks: svc.Tasks.Query,
			hidden: hiddentasks.Finder{Lessons: svc.Lessons.Query, Tasks: svc.Tasks.Query}}
		r.Use(access.gate)
		r.Use(teacherScope{groups: svc.Groups.Query, submissions: svc.Submissions.Query, tasks: svc.Tasks.Query, invites: svc.Invites.Query}.middleware)

		svc.Profile.RegisterRoutes(r)
		// Прогресс по ветке (Проге/Девопс) — составной с rank+duels+tasks+
		// submissions, ни один из них не должен знать про остальные три.
		r.Get("/me/branch-progress", handleBranchProgress(svc.Rank.Query, svc.Duels.Query, svc.Tasks.Query, svc.Submissions.Query))
		svc.Users.RegisterRoutes(r)
		// Поиск пользователей для пикеров админки (владелец потока, студент
		// в поток) — только admin, в ответе email.
		svc.Users.RegisterAdminRoutes(r, canManageContent)
		svc.Users.RegisterStaffRoutes(r, canGradeAndView)
		svc.DemoRequests.RegisterAdminRoutes(r, canManageContent)
		svc.BugReports.RegisterRoutes(r, limiter.Middleware("bug-report", bugReportLimit, time.Hour, byUser), canManageContent)

		// Уведомления (колокольчик в шапке) — терминальный потребитель
		// доменных событий, см. internal/notifications. Только свои, без
		// ролевого гейта.
		svc.Notifications.RegisterRoutes(r)

		svc.Courses.RegisterRoutes(r, canManageContent)
		svc.Enrollment.RegisterRoutes(r, canGradeAndView)

		// Приглашения на курс — энролл закрыт для самозаписи, попасть на курс
		// можно только погасив приглашение: именное (email) или ссылочное.
		svc.Invites.RegisterRoutes(r, canGradeAndView)

		// Потоки/группы — учебные группы преподавателя (ростер, сводка,
		// очередь проверки). Создаёт/удаляет/передаёт поток только admin,
		// смотрит и ведёт состав — владелец потока или admin (см. groups).
		svc.Groups.RegisterRoutes(r, canManageContent, canGradeAndView)
		svc.CourseRequests.RegisterRoutes(r, canManageContent, canGradeAndView)

		svc.Leaderboard.RegisterRoutes(r)
		// Глобальный лидерборд додзё — две независимые лестницы (Эло дуэлей,
		// очки додзё), составные с duels/submissions/tasks/users/groups разом;
		// живут только здесь (см. package doc выше).
		r.Get("/leaderboard/duels", handleDuelsLeaderboard(svc.Duels.Query, svc.Users.Query, svc.Groups.Query, svc.Seasons))
		r.Get("/leaderboard/dojo", handleDojoLeaderboard(svc.Submissions.Query, svc.Users.Query, svc.Groups.Query, svc.Seasons))
		svc.Seasons.RegisterRoutes(r)

		// Уроки — теория курса, подкреплённая практикой. Живут только внутри
		// курса. GET /lessons/{id} — составной (урок+практика), см. ниже.
		svc.Lessons.RegisterRoutes(r, canManageContent)
		r.Get("/lessons/{id}", handleGetLesson(svc.Lessons.Query, svc.Tasks.Query))
		// Оглавление курса — составной с tasks (какие задачи в каком уроке) и
		// submissions (что из них уже решено текущим пользователем), не
		// внутри svc.Lessons.RegisterRoutes — см. package doc lessons/http.go.
		r.Get("/courses/{id}/lessons", handleListLessonsByCourse(svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, svc.Groups.Query, access))

		registerDuplicateRoutes(r, svc, canManageContent)
		registerCourseTransferRoutes(r, svc, canManageContent)
		registerCourseEnrollRoutes(r, svc, canManageContent)
		registerAdminUserRoutes(r, svc, authSvc, canManageContent)
		registerCertificateRoutes(r, svc, access.hidden)
		svc.Reviews.RegisterRoutes(r, canManageContent)
		svc.Orders.RegisterRoutes(r)
		registerAdminOrderRoutes(r, svc, canManageContent)
		svc.Tasks.RegisterRoutes(r, canManageContent)
		// Каталог "Миссий" — составной с submissions (статистика решения,
		// состояние "решено/пробовал/новое" для текущего пользователя), не
		// внутри svc.Tasks.RegisterRoutes — см. package doc выше.
		r.Get("/search", handleSearch(svc.Courses.Query, svc.Tasks.Query, access.hidden))
		// Похожие задачи (страница задачи) — составной с courses (черновики)
		// и submissions (решено ли зрителем), см. similar.go.
		r.Get("/tasks/{id}/similar", handleSimilarTasks(svc.Courses.Query, svc.Tasks.Query, svc.Submissions.Query, access.hidden))
		r.Get("/tasks", handleListMissions(svc.Tasks.Query, svc.Submissions.Query, svc.Rank.Query, svc.Duels.Query))
		// Чипы тегов каталога и пул «Задачи на вырост» — там же,
		// рядом с каталогом (см. missions.go).
		r.Get("/tasks/tags", handleCatalogTags(svc.Tasks.Query))
		r.Get("/me/self-duel-pool", handleSelfDuelPool(svc.Tasks.Query, svc.Submissions.Query, svc.Rank.Query, svc.Duels.Query))

		// Профиль пользователя: решённое по сложности и ветке — составной с
		// submissions+tasks, см. user_solved.go.
		r.Get("/users/{id}/solved", handleUserSolved(svc.Submissions.Query, svc.Tasks.Query))

		// Витрина «Курсы» — составной с enrollment+lessons+tasks (запись и
		// прогресс зрителя, объём курса), см. courses_catalog.go.
		r.Get("/courses/catalog", handleCourseCatalog(svc.Courses.Query, svc.Enrollment.Query, svc.Lessons.Query, svc.Tasks.Query, svc.Submissions.Query, access.hidden, svc.Reviews.Query, svc.Orders.Enabled()))

		// Обзор мастерской (админ) — составной с courses+groups+tasks+
		// submissions разом, живёт только здесь.
		r.With(canManageContent).Get("/admin/platform-stats", func(w http.ResponseWriter, r *http.Request) {
			st, err := svc.AdminStats.Get(r.Context())
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, st)
		})
		r.With(canManageContent).Get("/admin/audit-log", handleAdminAuditLog(svc.AdminAudit))
		r.With(canManageContent).Get("/admin/ops", handleAdminOps(svc.Courses.Query, svc.Groups.Query, svc.Tasks.Query, svc.Submissions.Query))
		// Рабочий стол "Курсы" — составной с groups (потоки курса) и
		// lessons/tasks (объём содержимого), живёт только здесь.
		r.With(canManageContent).Get("/admin/courses-overview", handleAdminCoursesOverview(svc.Courses.Query, svc.Groups.Query, svc.Lessons.Query, svc.Tasks.Query))

		// Точечные лимиты поверх общего per-user — эти операции ощутимо дороже
		// обычного CRUD (поднятие Docker-контейнера, прогон через go-judge/чекер).
		svc.SandboxSessions.RegisterRoutes(r, limiter.Middleware("sandbox-start", sandboxStartLimit, time.Minute, byUser))
		svc.Submissions.RegisterRoutes(r,
			limiter.Middleware("submit-code", submitCodeLimit, time.Minute, byUser),
			limiter.Middleware("trigger-check", triggerCheckLimit, time.Minute, byUser),
			canGradeAndView, canManageContent)

		// Обсуждение задачи после её прохождения — гейт "только для решивших"
		// проверяет comments.
		svc.Comments.RegisterRoutes(r)

		// Дуэли — вызов один-на-один, гонку отслеживает duels подпиской на
		// submissions.Graded (см. duels/adapters/in/consumer).
		svc.Duels.RegisterRoutes(r)

		// Лента активности — только чтение, пишет исключительно консьюмер
		// worker'а (см. activity/adapters/in/consumer).
		svc.Activity.RegisterRoutes(r)

		// Stacky — тьютор-ассистент платформы, не привязан ни к одной
		// задаче/уроку. Доступен всем ролям, без ролевого гейта.
		svc.Assistant.RegisterRoutes(r, limiter.Middleware("assistant-send", assistantSendLimit, time.Minute, byUser))
	})

	return r
}

// handleHealth сообщает оркестратору/балансировщику, что сервис жив.
func handleHealth(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// maxRequestBodyBytes — с запасом на код студента/чекер-скрипт, но не
// резиновый: без этого лимита тело запроса читается в память целиком
// вплоть до ReadTimeout, что позволяет завалить сервис парой огромных
// запросов.
const maxRequestBodyBytes = 1 << 20 // 1 МиБ

func limitBodySize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxRequestBodyBytes)
		if r.URL.Path == importPath {
			limit = maxImportBodyBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// requireJSONBody отвечает 415 на запрос с телом не в JSON: все наши эндпоинты
// принимают только application/json, а явный отказ закрывает «простые»
// кросс-сайтовые запросы (text/plain, form) и лишнюю работу разбора.
func requireJSONBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				httpx.WriteJSONError(w, http.StatusUnsupportedMediaType, "ожидается Content-Type: application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// handleResolveSandbox — internal-эндпоинт для terminal-proxy (nginx
// auth_request). core-api не публикует порт на хост (нет ports: в
// docker-compose) — вызвать этот путь может только другой контейнер внутри
// той же docker-сети, это и есть граница доверия, отдельный секрет сверх
// неё не заводим (тот же принцип, что и у orchestrator).
//
// nginx auth_request не поддерживает query-параметры в URI сабзапроса
// (nginx trac #761) — поэтому исходный путь+токен приходят одним заголовком
// X-Original-URI ($request_uri целиком), а не как обычные query-параметры
// этого запроса. Сам токен в принципе не мог прийти заголовком Authorization:
// исходный запрос браузера идёт через нативный WebSocket API, который не
// умеет проставлять свои заголовки при апгрейде соединения.
//
// Композиция auth+users+sandboxsessions для одного internal-эндпоинта —
// живёт здесь, а не в sandboxsessions/http.go (см. package doc там).
func handleResolveSandbox(authSvc *auth.Service, usersQry *usersquery.Service, sandboxQry *sandboxsessionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		original, err := url.Parse(r.Header.Get("X-Original-URI"))
		if err != nil {
			http.Error(w, "невалидный X-Original-URI", http.StatusBadRequest)
			return
		}

		// Путь вида /tasks/{id}/terminal.
		parts := strings.Split(strings.Trim(original.Path, "/"), "/")
		if len(parts) != 3 || parts[0] != "tasks" || parts[2] != "terminal" {
			http.Error(w, "невалидный путь", http.StatusBadRequest)
			return
		}
		taskID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			http.Error(w, "невалидный task_id", http.StatusBadRequest)
			return
		}

		ticket := original.Query().Get("ticket")
		if ticket == "" {
			http.Error(w, "отсутствует ticket", http.StatusUnauthorized)
			return
		}

		userID, err := authSvc.RedeemTerminalTicket(r.Context(), ticket)
		if err != nil {
			http.Error(w, "невалидный тикет", http.StatusUnauthorized)
			return
		}

		u, err := usersQry.GetByID(r.Context(), userID)
		if err != nil || u == nil {
			http.Error(w, "пользователь не найден", http.StatusForbidden)
			return
		}

		sandboxID, err := sandboxQry.ActiveSandboxID(r.Context(), u.ID(), taskID)
		if err != nil {
			http.Error(w, "сессия песочницы не найдена", http.StatusForbidden)
			return
		}

		w.Header().Set("X-Sandbox-ID", sandboxID)
		w.WriteHeader(http.StatusOK)
	}
}

// branchProgressDTO — прогресс по одной ветке (code_judge/ssh_sandbox,
// "Проге"/"Девопс" — маппинг названия делает фронтенд, см. CLAUDE.md,
// «Архитектурные принципы»/доменную модель: branch как явное поле не
// заводим, ветка — представление tasks.Type). Available/Solved — только
// задачи "по уровню" пользователя (см. rankdomain.Available), а не вообще
// все задачи ветки.
type branchProgressDTO struct {
	Branch      string `json:"branch"`
	Solved      int    `json:"solved"`
	Available   int    `json:"available"`
	ProgressPct int    `json:"progress_pct"`
}

// handleBranchProgress — процент прохождения по ветке относительно задач
// "по уровню" пользователя (не относительно вообще всех задач ветки, см.
// rankdomain.Available: дан не открывает задачи сам по себе, это две
// независимые оси). Составной с rank (кю), duels (рейтинг → дан), tasks
// (тип+тир каждой задачи) и submissions (что уже решено) — ни один из них
// не должен знать про остальные три, поэтому живёт здесь, а не в одном из
// модулей (см. package doc выше).
func handleBranchProgress(rankQry *rankquery.Service, duelsQry *duelsquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		lvl, err := loadViewerLevel(r.Context(), rankQry, duelsQry, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		result, _, err := loadBranchProgress(r.Context(), tasksQry, submissionsQry, userID, lvl)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	}
}

// computeBranchProgress — "решено из доступного" по каждой ветке. Доступное —
// задачи твоего уровня (rankdomain.Available) плюс уже решённые: решённая
// задача выше уровня — настоящий прогресс по ветке, а не ноль (иначе решивший
// три задачи видел бы "0 из 0"). Ветка без единой такой задачи отдаётся с
// available=0 — фронт не рисует её вовсе, а не показывает 0 из 0. На входе —
// не задачи, а их число по (тип, тир, решена ли) (tasks.CountTiers): правило
// «по уровню» зависит только от тира, поэтому применяется к строке агрегата
// целиком, а весь каталог в память не грузится.
func computeBranchProgress(tiers []tasksport.TierCount, userKyu int, userDan *int) []branchProgressDTO {
	progress := map[tasksdomain.Type]*branchProgressDTO{
		tasksdomain.TypeCodeJudge:  {Branch: string(tasksdomain.TypeCodeJudge)},
		tasksdomain.TypeSSHSandbox: {Branch: string(tasksdomain.TypeSSHSandbox)},
	}
	for _, t := range tiers {
		p, ok := progress[t.Type]
		if !ok {
			continue
		}
		if !t.Solved && !rankdomain.Available(userKyu, userDan, t.KyuTier, t.DanTier) {
			continue
		}
		p.Available += t.Count
		if t.Solved {
			p.Solved += t.Count
		}
	}
	result := make([]branchProgressDTO, 0, len(progress))
	for _, branch := range []tasksdomain.Type{tasksdomain.TypeCodeJudge, tasksdomain.TypeSSHSandbox} {
		p := progress[branch]
		if p.Available > 0 {
			p.ProgressPct = p.Solved * 100 / p.Available
		}
		result = append(result, *p)
	}
	return result
}

// lessonDetail — урок вместе со своей практикой: студенту незачем делать
// два отдельных запроса за теорией и задачами одного и того же урока.
type lessonDetail struct {
	lessonshttp.DTO
	Tasks []taskshttp.DTO `json:"tasks"`
}

// handleGetLesson — композиция lessons+tasks для одного эндпоинта, живёт
// здесь, а не в lessons/http.go (см. package doc там).
func handleGetLesson(lessonsQry *lessonsquery.Service, tasksQry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		l, err := lessonsQry.Get(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		taskList, err := tasksQry.ListByLesson(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		convert := taskshttp.NewStudentDTO
		claims, ok := auth.ClaimsFromContext(r.Context())
		if ok && (claims.HasRole("teacher") || claims.HasRole("admin")) {
			convert = taskshttp.NewDTO
		} else {
			// Непроверенная задача урока не отдаётся студенту вовсе (см.
			// Волна 2, Блок 4) — урок в этом случае просто без практики,
			// не с недоделанной задачей внутри.
			verified := make([]*tasksdomain.Task, 0, len(taskList))
			for _, t := range taskList {
				if t.Verified() {
					verified = append(verified, t)
				}
			}
			taskList = verified
		}
		taskDTOs := make([]taskshttp.DTO, len(taskList))
		for i, t := range taskList {
			taskDTOs[i] = convert(t)
		}
		httpx.WriteJSON(w, http.StatusOK, lessonDetail{DTO: lessonshttp.NewDTO(l), Tasks: taskDTOs})
	}
}

// lessonListItemDTO — урок в оглавлении курса вместе со статусом по задачам.
// HasTasks различает "урок без задачи" (панель задачи в интерфейсе вообще не
// рендерится) от "урок с задачами, но ноль решено" — у обоих TasksPassed=0,
// не разделить без этого поля. "Пройден"/"начат"/"не начат" — сравнение двух
// уже готовых чисел на фронте, не бизнес-правило (см. CLAUDE.md, "Шаг 3").
type lessonListItemDTO struct {
	lessonshttp.DTO
	HasTasks    bool `json:"has_tasks"`
	TasksTotal  int  `json:"tasks_total"`
	TasksPassed int  `json:"tasks_passed"`
	// Schedule — расписание урока в потоке студента (нет у самостоятельного курса и
	// у урока без дат). Это подсказки: урок доступен всегда.
	Schedule *lessonScheduleDTO `json:"schedule,omitempty"`
}

// lessonScheduleDTO — открытие и срок урока в потоке и его состояние на сейчас:
// upcoming | open | due_soon | overdue | done (считает сервер, groupsdomain.EvaluateSchedule).
type lessonScheduleDTO struct {
	OpensAt *time.Time `json:"opens_at,omitempty"`
	DueAt   *time.Time `json:"due_at,omitempty"`
	State   string     `json:"state"`
}

// lessonsByCourseDTO — оглавление курса вместе с прогрессом. Прогресс на
// уровне курса — по ВСЕМ задачам курса (та же пара чисел, что уже копит
// submissions.RecomputeProgress для процента энролла, см. application/command,
// finish), не по сумме задач уроков: у курса могут быть задачи вне уроков.
// "Решено X из Y уроков" здесь нет и не будет — теория без задачи статуса не
// имеет, такое число было бы враньём (см. CLAUDE.md, "Шаг 3").
type lessonsByCourseDTO struct {
	CourseTasksTotal  int                 `json:"course_tasks_total"`
	CourseTasksPassed int                 `json:"course_tasks_passed"`
	Lessons           []lessonListItemDTO `json:"lessons"`
	// Modules — разделы курса в порядке автора; студенту — только те, где есть
	// видимые ему уроки. У курса без разделов — пустой список.
	Modules []lessonshttp.ModuleDTO `json:"modules"`
}

// handleListLessonsByCourse — композиция lessons+tasks+submissions, живёт
// здесь, а не в lessons/http.go (см. package doc там).
func handleListLessonsByCourse(lessonsQry *lessonsquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, groupsQry *groupsquery.Service, access courseAccess) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		courseID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		list, err := lessonsQry.ListByCourse(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Курс существует (lessonsQry.ListByCourse проверил), поэтому полные
		// задачи с тест-кейсами не нужны — только их id.
		idsByCourse, err := tasksQry.ListIDsByCourses(r.Context(), []int64{courseID})
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		courseTaskIDs := idsByCourse[courseID]
		// Уроки-черновики и их задачи видит только админ: остальным их нет ни в
		// списке, ни в «всего задач» курса.
		if !isAdminCtx(r.Context()) {
			hidden, err := access.hidden.ForCourse(r.Context(), courseID)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			if len(hidden) > 0 {
				kept := courseTaskIDs[:0:0]
				for _, id := range courseTaskIDs {
					if !hidden[id] {
						kept = append(kept, id)
					}
				}
				courseTaskIDs = kept
			}
			published := list[:0:0]
			for _, l := range list {
				if l.Published() {
					published = append(published, l)
				}
			}
			list = published
		}
		taskIDsByLesson, err := tasksQry.IDsGroupedByLesson(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, err := auth.CurrentUserID(r.Context())
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		// Пройденные — только среди задач этого курса: стоимость не растёт
		// с историей пользователя по всей платформе.
		solvedIDs, err := submissionsQry.SolvedAmong(r.Context(), userID, courseTaskIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		coursePassed := len(solvedIDs)
		solved := make(map[int64]bool, len(solvedIDs))
		for _, id := range solvedIDs {
			solved[id] = true
		}

		// Расписание потока студента по этому курсу (пусто, если потока нет).
		schedule, err := groupsQry.ScheduleForUser(r.Context(), userID, courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		now := time.Now()

		lessons := make([]lessonListItemDTO, len(list))
		for i, l := range list {
			taskIDs := taskIDsByLesson[l.ID()]
			passed := 0
			for _, id := range taskIDs {
				if solved[id] {
					passed++
				}
			}
			lessons[i] = lessonListItemDTO{
				DTO: lessonshttp.NewDTO(l), HasTasks: len(taskIDs) > 0,
				TasksTotal: len(taskIDs), TasksPassed: passed,
			}
			if e, ok := schedule[l.ID()]; ok {
				state := groupsdomain.EvaluateSchedule(e, now, len(taskIDs) > 0, len(taskIDs) > 0 && passed >= len(taskIDs))
				lessons[i].Schedule = &lessonScheduleDTO{OpensAt: e.OpensAt, DueAt: e.DueAt, State: string(state)}
			}
		}
		// Оглавление видно всем (витрина курса), теория — только тем, кому
		// открыт курс.
		readable, err := access.canRead(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !readable {
			for i := range lessons {
				lessons[i].Theory = ""
			}
		}
		modules, err := lessonsQry.ListModules(r.Context(), courseID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		inUse := make(map[int64]bool, len(modules))
		for _, l := range list {
			if l.ModuleID() != nil {
				inUse[*l.ModuleID()] = true
			}
		}
		admin := isAdminCtx(r.Context())
		moduleDTOs := make([]lessonshttp.ModuleDTO, 0, len(modules))
		for _, m := range modules {
			if admin || inUse[m.ID()] {
				moduleDTOs = append(moduleDTOs, lessonshttp.NewModuleDTO(m))
			}
		}
		httpx.WriteJSON(w, http.StatusOK, lessonsByCourseDTO{
			CourseTasksTotal: len(courseTaskIDs), CourseTasksPassed: coursePassed, Lessons: lessons, Modules: moduleDTOs,
		})
	}
}

// opsGroupDTO — компактная витрина потока для обзора мастерской: те же
// поля, что и у карточки потока в /groups (см. groups), плюс средний
// прогресс и число участников, требующих внимания — по тем же правилам,
// что Summary и колонка "внимание" Roster (groups, Digests), но посчитанные
// batch-запросами на всю страницу потоков сразу.
type opsGroupDTO struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Institution     string `json:"institution"`
	CourseTitle     string `json:"course_title"`
	AverageProgress int    `json:"average_progress"`
	AttentionCount  int    `json:"attention_count"`
}

// opsCatalogAlertDTO — задача каталога, которую нельзя отдавать студентам
// как есть. Kind — "no_checker" | "low_success_rate", только то, что
// реально следует из схемы (см. catalogAlerts) — никаких "заявок на правку"
// (эндпоинта нет) и никакой "скрытости" урока (такого поля в схеме нет).
type opsCatalogAlertDTO struct {
	TaskID int64  `json:"task_id"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// opsOverviewDTO — обзор мастерской. Groups — страница потоков (keyset по
// убыванию id, internal/pagination: ?limit=&cursor=, по умолчанию 20,
// максимум 100), GroupsTotal — сколько их всего, GroupsNextCursor — курсор
// следующей страницы (нет — дальше пусто). CatalogAlerts — не больше
// opsCatalogAlertsLimit тревог (сначала no_checker, затем
// low_success_rate, внутри вида — по id), CatalogAlertsTotal — сколько их
// всего, NoCheckerCount — сколько из них no_checker (цифра шапки «без
// чекера» не зависит от потолка списка).
type opsOverviewDTO struct {
	CoursesInWork      int                  `json:"courses_in_work"`
	Institutions       int                  `json:"institutions"`
	CatalogTasks       int                  `json:"catalog_tasks"`
	CatalogAlerts      []opsCatalogAlertDTO `json:"catalog_alerts"`
	CatalogAlertsTotal int                  `json:"catalog_alerts_total"`
	NoCheckerCount     int                  `json:"no_checker_count"`
	Groups             []opsGroupDTO        `json:"groups"`
	GroupsTotal        int                  `json:"groups_total"`
	GroupsNextCursor   int64                `json:"groups_next_cursor,omitempty"`
}

// opsCatalogAlertsLimit — потолок списка тревог каталога на обзоре: это
// сводка «куда смотреть сейчас», а не реестр; остаток — числом.
const opsCatalogAlertsLimit = 20

// minTierSample — меньше задач в тире, и "медиана" не значит ничего (легко
// совпадает с единственным же значением).
const minTierSample = 3

// lowSuccessRateRatio — "резко ниже медианы", не абсолютный "ожидаемый
// процент" (такого поля никто не настраивал, выдумывать его не будем, см.
// CLAUDE.md, "обзор мастерской") — вполовину от медианы своего тира.
const lowSuccessRateRatio = 0.5

// handleAdminOps — обзор мастерской ("куда смотреть сейчас"): составной с
// courses+groups+tasks+submissions, ни один из них не должен знать про
// остальные три. Число запросов не зависит от числа потоков, участников и
// задач: сводка потоков — batch-запросами на страницу (groups.Digests),
// тревоги каталога — агрегатами в SQL с потолком (tasks.ListUnverified,
// submissions.LowSuccessRateTasks).
func handleAdminOps(coursesQry *coursesquery.Service, groupsQry *groupsquery.Service, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actorID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		courses, err := coursesQry.List(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		courseTitleByID := make(map[int64]string, len(courses))
		for _, c := range courses {
			courseTitleByID[c.ID()] = c.Title()
		}

		params := pagination.ParseParams(r)
		groups, groupsTotal, err := groupsQry.ListAllPage(ctx, params.Limit, params.Cursor)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		digests, err := groupsQry.Digests(ctx, actorID, true, groups)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		groupDTOs := make([]opsGroupDTO, len(groups))
		for i, g := range groups {
			d := digests[g.ID()]
			groupDTOs[i] = opsGroupDTO{
				ID: g.ID(), Name: g.Name(), Institution: g.Institution(),
				CourseTitle:     courseTitleByID[g.CourseID()],
				AverageProgress: d.AverageProgress, AttentionCount: d.AttentionCount,
			}
		}
		var nextCursor int64
		if len(groups) == params.Limit {
			nextCursor = groups[len(groups)-1].ID()
		}

		institutions, err := groupsQry.CountInstitutions(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		catalogTasks, err := tasksQry.CountAll(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		alerts, noChecker, alertsTotal, err := catalogAlerts(ctx, tasksQry, submissionsQry, opsCatalogAlertsLimit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		httpx.WriteJSON(w, http.StatusOK, opsOverviewDTO{
			CoursesInWork:      len(courses),
			Institutions:       institutions,
			CatalogTasks:       catalogTasks,
			CatalogAlerts:      alerts,
			CatalogAlertsTotal: alertsTotal,
			NoCheckerCount:     noChecker,
			Groups:             groupDTOs,
			GroupsTotal:        groupsTotal,
			GroupsNextCursor:   nextCursor,
		})
	}
}

// catalogAlerts — только условия, которые реально следуют из схемы:
// "нет чекера" — задача требует проверки (code_judge, ssh_sandbox
// check_mode=auto), но не прошла три контрольных прогона (см. Волна 2,
// Блок 4, tasksdomain.Task.Verified/RequiresVerification); у code_judge без
// единого тест-кейса — отдельная формулировка. Второе условие — процент
// сдач резко ниже медианы своего kyu-тира, среди задач хотя бы с одним
// решением (без решений "процент" ничего не значит); задачи без kyu_tier
// (дан или нетированные) во вторую проверку не попадают — слишком
// маленькие и разнородные выборки для медианы. "Урок скрыт/черновик" сюда
// не входит — в core.lessons такого поля нет вовсе, проверить нечего.
//
// Оба условия считает SQL, в Go приходит не больше limit строк: сначала
// no_checker, остаток лимита — low_success_rate (по id внутри вида).
// Возвращает список (всегда не nil — пустой срез сериализуется в "[]", а
// фронт зовёт .map() на этом поле безусловно), число no_checker и общее
// число тревог.
func catalogAlerts(ctx context.Context, tasksQry *tasksquery.Service, submissionsQry *submissionsquery.Service, limit int) ([]opsCatalogAlertDTO, int, int, error) {
	alerts := make([]opsCatalogAlertDTO, 0, limit)

	unverified, noChecker, err := tasksQry.ListUnverified(ctx, limit)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, t := range unverified {
		detail := "не прошла контрольные прогоны"
		if t.NoTestCases {
			detail = "нет тест-кейсов — прогонять код не по чему"
		}
		alerts = append(alerts, opsCatalogAlertDTO{TaskID: t.ID, Title: t.Title, Kind: "no_checker", Detail: detail})
	}

	// Лимит запроса не меньше единицы: даже если список уже полон, нужно
	// общее число low_success_rate для CatalogAlertsTotal.
	room := limit - len(alerts)
	low, lowTotal, err := submissionsQry.LowSuccessRateTasks(ctx, minTierSample, lowSuccessRateRatio, max(room, 1))
	if err != nil {
		return nil, 0, 0, err
	}
	if room < len(low) {
		low = low[:room]
	}
	if len(low) > 0 {
		ids := make([]int64, len(low))
		for i, t := range low {
			ids[i] = t.TaskID
		}
		found, err := tasksQry.GetMany(ctx, ids)
		if err != nil {
			return nil, 0, 0, err
		}
		titles := make(map[int64]string, len(found))
		for _, t := range found {
			titles[t.ID()] = t.Title()
		}
		for _, t := range low {
			alerts = append(alerts, opsCatalogAlertDTO{
				TaskID: t.TaskID, Title: titles[t.TaskID], Kind: "low_success_rate",
				Detail: fmt.Sprintf("сдают %d%%, у задач %d кю обычно %d%%", t.SuccessRatePct, t.KyuTier, t.MedianPct),
			})
		}
	}
	return alerts, noChecker, noChecker + lowTotal, nil
}

// adminCourseOverviewDTO — строка экрана "Курсы" (рабочий стол мастерской).
// State — теперь настоящее поле core.courses (см. Волна 2, Блок 2), не
// выводится из числа уроков.
type adminCourseOverviewDTO struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	Type         string    `json:"type"`
	State        string    `json:"state"`
	Audience     string    `json:"audience"`
	PriceRub     int       `json:"price_rub"`
	Streams      []string  `json:"streams"`
	LessonsCount int       `json:"lessons_count"`
	TasksCount   int       `json:"tasks_count"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// handleAdminCoursesOverview — составной с groups (потоки курса) и
// lessons/tasks (объём содержимого); ни один из них не должен знать про
// остальные. Объём — два агрегата (уроки и задачи по всем курсам разом), а
// не выгрузка уроков и задач каждого курса.
func handleAdminCoursesOverview(coursesQry *coursesquery.Service, groupsQry *groupsquery.Service, lessonsQry *lessonsquery.Service, tasksQry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actorID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		courses, err := coursesQry.List(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		groups, err := groupsQry.List(ctx, actorID, true, "")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		streamsByCourse := make(map[int64][]string, len(groups))
		for _, g := range groups {
			streamsByCourse[g.CourseID()] = append(streamsByCourse[g.CourseID()], g.Institution()+" · "+g.Name())
		}

		courseIDs := make([]int64, len(courses))
		for i, c := range courses {
			courseIDs[i] = c.ID()
		}
		lessonCounts, err := lessonsQry.CountByCourses(ctx, courseIDs, true)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		taskCounts, err := tasksQry.CountByCourses(ctx, courseIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		dtos := make([]adminCourseOverviewDTO, len(courses))
		for i, c := range courses {
			// []string{}, не nil — курс без потоков иначе сериализуется в
			// streams: null, а фронт зовёт .length/.join() безусловно (см.
			// widgets/admin-courses-table).
			streams := streamsByCourse[c.ID()]
			if streams == nil {
				streams = []string{}
			}
			dtos[i] = adminCourseOverviewDTO{
				ID: c.ID(), Title: c.Title(), Type: string(c.Type()), State: string(c.State()),
				Audience: string(c.Audience()), PriceRub: c.PriceRub(),
				Streams:      streams,
				LessonsCount: lessonCounts[c.ID()], TasksCount: taskCounts[c.ID()],
				UpdatedAt: c.UpdatedAt(),
			}
		}

		httpx.WriteJSON(w, http.StatusOK, dtos)
	}
}

// --- лидерборд ---
//
// Две независимые лестницы (см. CLAUDE.md, "Шаг 5"): Эло дуэлей и очки
// додзё — составные с duels/submissions/tasks/users/groups разом, ни один
// из них не должен знать про остальные. "Своя строка" — обязательный `me`
// в ответе, а не то, что фронт ищет в странице: своей строки в выдаче
// может просто не быть. Недельное движение у обеих лестниц — от снимка
// мест на понедельник (seasons, Sync лениво пишет его на первом чтении).

const (
	defaultLeaderboardLimit = 50
	// maxLeaderboardLimit — потолок ?limit=: больше страницы лидерборд не
	// отдаёт, сколько бы ни попросили (своя строка приходит отдельно в me).
	maxLeaderboardLimit = 100
)

// leaderboardPeerIDs — фильтр "моя группа" (?scope=group), один
// индексированный запрос (см. groups.Peers), без фильтра — вся лестница.
func leaderboardPeerIDs(ctx context.Context, r *http.Request, actorID int64, groupsQry *groupsquery.Service) ([]int64, error) {
	if r.URL.Query().Get("scope") != "group" {
		return nil, nil
	}
	return groupsQry.Peers(ctx, actorID)
}

func leaderboardLimit(r *http.Request) int {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultLeaderboardLimit
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defaultLeaderboardLimit
	}
	return min(n, maxLeaderboardLimit)
}

// duelsLeaderboardEntryDTO — строка лестницы Эло. Dan — только если рейтинг
// уже выше первого дана (см. rankdomain.DanForRating) — ниже кю рядом с Эло
// не показываем (см. CLAUDE.md, "Шаг 5": "не показывай кю рядом с Эло").
type duelsLeaderboardEntryDTO struct {
	Place     int    `json:"place"`
	UserID    int64  `json:"user_id"`
	Nickname  string `json:"nickname"`
	Dan       *int   `json:"dan,omitempty"`
	DanVirtue string `json:"dan_virtue,omitempty"`
	Elo       int    `json:"elo"`
	Wins      int    `json:"wins"`
	Losses    int    `json:"losses"`
	IsMe      bool   `json:"is_me"`
	// Movement — сдвиг места по общей лестнице Эло за неделю (положительное
	// — поднялся); опускается, если участника не было в недельном снимке.
	Movement *int `json:"movement,omitempty"`
}

type duelsLeaderboardDTO struct {
	Items []duelsLeaderboardEntryDTO `json:"items"`
	Total int                        `json:"total"`
	// Me — nil, если пользователь ещё не сыграл ни одной рейтинговой дуэли
	// (нет строки в core.duel_ratings) — состояние "ты ещё не в рейтинге".
	Me *duelsLeaderboardEntryDTO `json:"me"`
}

func handleDuelsLeaderboard(duelsQry *duelsquery.Service, usersQry *usersquery.Service, groupsQry *groupsquery.Service, seasons *seasonsmodule.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actorID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		peerIDs, err := leaderboardPeerIDs(ctx, r, actorID, groupsQry)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		limit := leaderboardLimit(r)

		now := time.Now()
		if err := seasons.Command.Sync(ctx, now); err != nil {
			httpx.WriteError(w, err)
			return
		}
		movements, err := seasons.Query.EloMovements(ctx, now)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		page, err := duelsQry.RatingsPage(ctx, peerIDs, actorID, limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		neededIDs := make([]int64, 0, len(page.Items)+1)
		for _, e := range page.Items {
			neededIDs = append(neededIDs, e.UserID)
		}
		if page.Me != nil && page.Me.Place > limit {
			neededIDs = append(neededIDs, actorID)
		}

		usersList, err := usersQry.GetMany(ctx, neededIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		nicknameByID := make(map[int64]string, len(usersList))
		for _, u := range usersList {
			nicknameByID[u.ID()] = u.Nickname()
		}
		wl, err := duelsQry.WinsLossesBatch(ctx, neededIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		toDTO := func(e duelsport.RankedRating) duelsLeaderboardEntryDTO {
			dto := duelsLeaderboardEntryDTO{
				Place: e.Place, UserID: e.UserID, Nickname: nicknameByID[e.UserID], Elo: e.Rating,
				IsMe: e.UserID == actorID,
			}
			if w, ok := wl[e.UserID]; ok {
				dto.Wins, dto.Losses = w.Wins, w.Losses
			}
			if delta, ok := movements[e.UserID]; ok {
				dto.Movement = &delta
			}
			if dan, ok := rankdomain.DanForRating(e.Rating); ok {
				d := dan.Dan
				dto.Dan, dto.DanVirtue = &d, dan.Virtue
			}
			return dto
		}

		items := make([]duelsLeaderboardEntryDTO, len(page.Items))
		for i, e := range page.Items {
			items[i] = toDTO(e)
		}

		var me *duelsLeaderboardEntryDTO
		if page.Me != nil {
			dto := toDTO(*page.Me)
			me = &dto
		}

		httpx.WriteJSON(w, http.StatusOK, duelsLeaderboardDTO{Items: items, Total: page.Total, Me: me})
	}
}

// dojoLeaderboardEntryDTO — строка лестницы очков додзё.
type dojoLeaderboardEntryDTO struct {
	Place     int    `json:"place"`
	UserID    int64  `json:"user_id"`
	Nickname  string `json:"nickname"`
	Kyu       int    `json:"kyu"`
	KyuVirtue string `json:"kyu_virtue"`
	Points    int    `json:"points"`
	Solved    int    `json:"solved"`
	IsMe      bool   `json:"is_me"`
	// Movement — сдвиг места по общей лестнице за неделю (положительное —
	// поднялся); опускается, если участника не было в недельном снимке.
	Movement *int `json:"movement,omitempty"`
}

type dojoLeaderboardDTO struct {
	Items []dojoLeaderboardEntryDTO `json:"items"`
	Total int                       `json:"total"`
	// Me — nil, если пользователь ещё не решил ни одной задачи — состояние
	// "ты ещё не в рейтинге".
	Me *dojoLeaderboardEntryDTO `json:"me"`
}

func handleDojoLeaderboard(submissionsQry *submissionsquery.Service, usersQry *usersquery.Service, groupsQry *groupsquery.Service, seasons *seasonsmodule.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actorID, err := auth.CurrentUserID(ctx)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		peerIDs, err := leaderboardPeerIDs(ctx, r, actorID, groupsQry)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		limit := leaderboardLimit(r)

		now := time.Now()
		if err := seasons.Command.Sync(ctx, now); err != nil {
			httpx.WriteError(w, err)
			return
		}
		movements, err := seasons.Query.Movements(ctx, now)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		// Очки, места, верх и своя строка — одним SQL-запросом в submissions
		// (сумма очков РАЗНЫХ пройденных задач, как у DojoPointsAndSolved;
		// при равенстве очков — по id).
		page, err := submissionsQry.DojoLeaderboard(ctx, peerIDs, actorID, limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		neededIDs := make([]int64, 0, len(page.Items)+1)
		for _, e := range page.Items {
			neededIDs = append(neededIDs, e.UserID)
		}
		if page.Me != nil && page.Me.Place > limit {
			neededIDs = append(neededIDs, actorID)
		}
		usersList, err := usersQry.GetMany(ctx, neededIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		nicknameByID := make(map[int64]string, len(usersList))
		for _, u := range usersList {
			nicknameByID[u.ID()] = u.Nickname()
		}

		toDTO := func(e submissionsport.DojoLadderRow) dojoLeaderboardEntryDTO {
			rk := rankdomain.ForPoints(e.Points)
			dto := dojoLeaderboardEntryDTO{
				Place: e.Place, UserID: e.UserID, Nickname: nicknameByID[e.UserID],
				Kyu: rk.Kyu, KyuVirtue: rk.Virtue, Points: e.Points, Solved: e.Solved,
				IsMe: e.UserID == actorID,
			}
			if delta, ok := movements[e.UserID]; ok {
				dto.Movement = &delta
			}
			return dto
		}

		items := make([]dojoLeaderboardEntryDTO, len(page.Items))
		for i, e := range page.Items {
			items[i] = toDTO(e)
		}

		var me *dojoLeaderboardEntryDTO
		if page.Me != nil {
			dto := toDTO(*page.Me)
			me = &dto
		}

		httpx.WriteJSON(w, http.StatusOK, dojoLeaderboardDTO{Items: items, Total: page.Total, Me: me})
	}
}
