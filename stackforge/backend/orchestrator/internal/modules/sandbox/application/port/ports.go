// Package port описывает жизненный цикл изолированного окружения для
// SSH-задач (курс DevOps). DockerSandbox (adapters/out/docker) — реализация
// для MVP; переход на Kata Containers/Firecracker позже — новая реализация
// интерфейса Sandbox, без правки application-слоя.
package port

import (
	"context"
	"io"
	"time"

	sandboxdomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/domain"
)

// TerminalSession — интерактивная PTY-сессия внутри уже поднятой песочницы
// (терминал в браузере, см. adapters/in/http, handleTerminal). В отличие от
// Exec — двусторонний поток, а не разовый запуск с захватом вывода.
type TerminalSession interface {
	io.Reader // вывод PTY (stdout+stderr вместе, как в docker exec -t)
	io.Writer // ввод в PTY (stdin)
	Resize(cols, rows uint16) error
	Close() error
}

// Sandbox — порт хранения/управления песочницами. Единственная реализация —
// adapters/out/docker.DockerSandbox.
type Sandbox interface {
	// Create поднимает новую песочницу для задачи taskID. ttl — сколько ей
	// жить максимум: решение "сколько" остаётся бизнес-логикой на стороне
	// core-api (дефолт платформы или переопределение конкретной задачи),
	// orchestrator только хранит и соблюдает уже посчитанный срок — сам
	// понятия не имеет про Task.
	Create(ctx context.Context, taskID string, ttl time.Duration) (*sandboxdomain.Info, error)
	// Exec выполняет cmd внутри уже созданной песочницы. Stdin передаётся
	// процессу напрямую (не пишется в файл в песочнице) — это принципиально
	// для чекер-скриптов: студент с доступом к тому же контейнеру через
	// терминал не должен иметь возможности прочитать или подменить их логику.
	Exec(ctx context.Context, id string, cmd []string, stdin string) (*sandboxdomain.ExecResult, error)
	// AttachTerminal открывает интерактивный шелл внутри песочницы — то же
	// самое, что Exec, только с живым двусторонним потоком вместо разового
	// запуска команды. cols/rows — начальный размер терминала.
	AttachTerminal(ctx context.Context, id string, cols, rows uint16) (TerminalSession, error)
	Status(ctx context.Context, id string) (*sandboxdomain.Info, error)
	Destroy(ctx context.Context, id string) error
	// Reap уничтожает все песочницы, чей TTL истёк — единственная защита от
	// утечки: студент мог просто закрыть вкладку, ничего явно не завершив.
	// Возвращает количество уничтоженных, для логирования вызывающей стороной.
	Reap(ctx context.Context) (int, error)
}
