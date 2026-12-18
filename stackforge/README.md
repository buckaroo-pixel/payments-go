# StackForge

LMS-платформа для учебных заведений: классический функционал LMS (курсы, энролл, дашборды, лидерборды), задачи в стиле LeetCode с автопроверкой кода и задачи в стиле SadServers — реальные Linux-окружения с доступом по SSH через терминал в браузере.

**Текущий этап:** MVP с двумя пилотными курсами — Python (автопроверка кода) и DevOps (SSH-песочницы).

## Стек

- **Frontend:** Next.js (App Router), TypeScript, NextAuth.js, Monaco Editor, xterm.js, Tailwind CSS + shadcn/ui
- **Backend:** Go (`core-api` — HTTP, `worker` — RabbitMQ-консьюмеры и фоновые задачи, `orchestrator`)
- **Авторизация:** свой JWT-based auth в `core-api` — без внешнего IdP
- **Данные:** PostgreSQL, Redis
- **Исполнение кода:** go-judge (автопроверка, свой образ `infra/go-judge`), Docker-песочницы + свой WS↔PTY мост в orchestrator (SSH-задачи)
- **Инфраструктура:** Docker Compose, GitLab CI/CD

## Структура репозитория

```
frontend/                 # Next.js фронтенд
backend/
  core-api/               # Go — курсы, юзеры, энролл, дашборды, лидерборд (cmd/core-api + cmd/worker)
  orchestrator/           # Go — исполнение кода + жизненный цикл песочниц
infra/
  docker-compose.yml      # деплой MVP
  k8s/, terraform/        # заготовки под будущий продакшн
migrations/               # миграции БД
docs/brand/               # логотипы, брендовые SVG, исходники рамок аватара
```

## Локальная разработка

1. Скопировать `.env.example` в `.env` (в корне репозитория) и заполнить переменные.
2. Поднять все сервисы:

```bash
docker compose --env-file .env -f infra/docker-compose.yml up -d --build
```

`--env-file .env` обязателен: `.env` лежит в корне, а `docker-compose.yml` — в `infra/`, и Compose по умолчанию ищет `.env` рядом с файлом `-f`, а не в текущей директории.

Поднимутся `web`, `core-api`, `worker`, `orchestrator`, `migrate` (разово применяет миграции `core`-схемы), `postgres`, `redis`, `rabbitmq`, `go-judge`, `terminal-proxy`.

### Проверка кода: go-judge

Задачи code_judge проверяет [go-judge](https://github.com/criyle/go-judge)
(образ `infra/go-judge`), он работает и на cgroup v2 — локально ничего
настраивать не нужно. Контейнеру нужны `privileged` и `cgroup: host` (уже в
compose): в собственном cgroup-пространстве имён go-judge падает при старте
с `cgroup path is empty`.

Живой тест адаптера по всем языкам:

```bash
docker build -t stackforge-go-judge infra/go-judge
docker run -d --rm --name go-judge --privileged --cgroupns=host --shm-size=512m -p 127.0.0.1:5050:5050 stackforge-go-judge
cd backend/orchestrator && GOJUDGE_TEST=1 go test -v ./internal/modules/judge/adapters/out/gojudge/
docker stop go-judge
```

## Ветвление и коммиты

- `main` — продакшн, `dev` — интеграционная ветка, `feature/*` / `fix/*` / `chore/*` — от `dev`, `hotfix/*` — от `main`.
- Коммиты — однострочные, на русском языке.
