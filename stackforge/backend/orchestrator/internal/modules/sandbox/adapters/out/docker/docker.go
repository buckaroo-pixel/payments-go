// Package docker — реализация sandbox/application/port.Sandbox для MVP:
// обычные Docker-контейнеры. У студента в песочнице настоящий шелл, поэтому
// контейнер изолирован от стека (см. hostConfig и ensureNetwork):
//   - своя сеть без доступа к сервисам платформы (Postgres, Redis, RabbitMQ,
//     core-api живут в другой сети) и без связи между песочницами (ICC
//     выключен); выход в интернет остаётся — задачам нужен apt;
//   - лимиты памяти, CPU и числа процессов — одна песочница не кладёт сервер;
//   - no-new-privileges и урезанные capabilities.
//
// Порт на хост не публикуется: терминал (AttachTerminal) и чекер (Exec)
// говорят с процессом внутри через Docker exec, сеть для этого не нужна.
// Kata Containers/Firecracker — цель для продакшна (новая реализация Sandbox).
package docker

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	dockernetwork "github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	sandboxport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/port"
	sandboxdomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/domain"
)

const (
	labelSandbox   = "stackforge.sandbox"
	labelTaskID    = "stackforge.task_id"
	labelExpiresAt = "stackforge.expires_at"
)

// Limits — ресурсы одной песочницы (из окружения, см. platform/config).
type Limits struct {
	MemoryMB int64
	CPUs     float64
	Pids     int64
}

// DockerSandbox реализует sandboxport.Sandbox.
type DockerSandbox struct {
	cli     *client.Client
	network string
	// image — образ песочницы (SANDBOX_IMAGE): Ubuntu 24.04 с sudo, curl, vim
	// и готовой apt-базой, собирается из infra/sandbox/Dockerfile.
	image  string
	limits Limits

	netMu    sync.Mutex
	netReady bool
}

func NewDockerSandbox(cli *client.Client, network, image string, limits Limits) *DockerSandbox {
	return &DockerSandbox{cli: cli, network: network, image: image, limits: limits}
}

// ensureImage тянет образ из реестра, только если его нет локально: собранный
// на хосте образ песочницы в реестре не лежит (pull упал бы), а лишний pull на
// каждое создание песочницы — это лишние секунды ожидания студента.
func (d *DockerSandbox) ensureImage(ctx context.Context) error {
	if _, err := d.cli.ImageInspect(ctx, d.image); err == nil {
		return nil
	} else if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("образ %s: %w", d.image, err)
	}
	pull, err := d.cli.ImagePull(ctx, d.image, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pull образа %s: %w", d.image, err)
	}
	if err := pull.Wait(ctx); err != nil {
		return fmt.Errorf("pull образа %s: %w", d.image, err)
	}
	return nil
}

// droppedCaps — capabilities сверх нужного для учебных задач (apt, chown,
// права на файлы, запуск сервисов на портах внутри контейнера остаются):
// сырые сокеты (сниффинг/спуфинг соседей), создание устройств, запись в
// аудит, выставление file capabilities.
var droppedCaps = []string{"NET_RAW", "MKNOD", "AUDIT_WRITE", "SETFCAP"}

// hostConfig — изоляция и лимиты контейнера песочницы.
func hostConfig(l Limits) *container.HostConfig {
	memory := l.MemoryMB * 1024 * 1024
	pids := l.Pids
	init := true
	return &container.HostConfig{
		Resources: container.Resources{
			Memory:     memory,
			MemorySwap: memory, // без swap сверх лимита
			NanoCPUs:   int64(l.CPUs * 1e9),
			PidsLimit:  &pids,
		},
		CapDrop:     droppedCaps,
		SecurityOpt: []string{"no-new-privileges:true"},
		// init собирает зомби-процессы — иначе они копятся до лимита pids.
		Init: &init,
	}
}

// sandboxNetworkOptions — отдельный bridge, контейнеры в нём не видят друг
// друга (ICC выключен); к сетям стека он не подключён.
var sandboxNetworkOptions = map[string]string{
	"com.docker.network.bridge.enable_icc": "false",
}

// ensureNetwork создаёт сеть песочниц, если её нет. Ошибку не кэшируем —
// следующая песочница попробует снова.
func (d *DockerSandbox) ensureNetwork(ctx context.Context) error {
	d.netMu.Lock()
	defer d.netMu.Unlock()
	if d.netReady {
		return nil
	}
	_, err := d.cli.NetworkInspect(ctx, d.network, client.NetworkInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		_, err = d.cli.NetworkCreate(ctx, d.network, client.NetworkCreateOptions{
			Driver:  "bridge",
			Options: sandboxNetworkOptions,
			Labels:  map[string]string{labelSandbox: "true"},
		})
		if cerrdefs.IsConflict(err) {
			err = nil // создали параллельно
		}
	}
	if err != nil {
		return fmt.Errorf("сеть песочниц %s: %w", d.network, err)
	}
	d.netReady = true
	return nil
}

func (d *DockerSandbox) Create(ctx context.Context, taskID string, ttl time.Duration) (*sandboxdomain.Info, error) {
	if err := d.ensureImage(ctx); err != nil {
		return nil, err
	}

	if err := d.ensureNetwork(ctx); err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(ttl)
	created, err := d.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		HostConfig: hostConfig(d.limits),
		Image:      d.image,
		Config: &container.Config{
			// Контейнеру нужен долгоживущий foreground-процесс, иначе он
			// немедленно остановится — шелл студента запускается снаружи
			// через AttachTerminal, а не как процесс самого контейнера.
			Cmd: []string{"sleep", "infinity"},
			Labels: map[string]string{
				labelSandbox:   "true",
				labelTaskID:    taskID,
				labelExpiresAt: expiresAt.Format(time.RFC3339),
			},
		},
		NetworkingConfig: &dockernetwork.NetworkingConfig{
			EndpointsConfig: map[string]*dockernetwork.EndpointSettings{
				d.network: {},
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("создание песочницы для задачи %s: %w", taskID, err)
	}

	if _, err := d.cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return nil, fmt.Errorf("запуск песочницы %s: %w", created.ID, err)
	}

	return d.Status(ctx, created.ID)
}

func (d *DockerSandbox) Status(ctx context.Context, id string) (*sandboxdomain.Info, error) {
	inspect, err := d.cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("инспекция песочницы %s: %w", id, err)
	}

	info := &sandboxdomain.Info{ID: id, Status: sandboxdomain.StatusStopped}
	if inspect.Container.State != nil && inspect.Container.State.Running {
		info.Status = sandboxdomain.StatusRunning
	}
	if createdAt, err := time.Parse(time.RFC3339Nano, inspect.Container.Created); err == nil {
		info.CreatedAt = createdAt
	}
	return info, nil
}

// closeWriter — то же самое, что старый docker-клиент называл CloseWriter:
// половинное закрытие соединения, чтобы процесс внутри увидел EOF на stdin,
// не обрывая при этом чтение stdout/stderr на нашей стороне.
type closeWriter interface {
	CloseWrite() error
}

// Exec выполняет cmd внутри песочницы, передавая stdin напрямую процессу —
// он никогда не попадает в файл внутри контейнера, поэтому студент с
// доступом к тому же контейнеру через терминал не может прочитать или
// подменить логику чекер-скрипта. Возвращает совместный stdout+stderr и exit code.
func (d *DockerSandbox) Exec(ctx context.Context, id string, cmd []string, stdin string) (*sandboxdomain.ExecResult, error) {
	created, err := d.cli.ExecCreate(ctx, id, client.ExecCreateOptions{
		Cmd:          cmd,
		AttachStdin:  stdin != "",
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return nil, fmt.Errorf("создание exec в песочнице %s: %w", id, err)
	}

	attached, err := d.cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, fmt.Errorf("подключение к exec в песочнице %s: %w", id, err)
	}
	defer attached.Close()

	if stdin != "" {
		if _, err := attached.Conn.Write([]byte(stdin)); err != nil {
			return nil, fmt.Errorf("запись stdin в exec в песочнице %s: %w", id, err)
		}
		if cw, ok := attached.Conn.(closeWriter); ok {
			if err := cw.CloseWrite(); err != nil {
				return nil, fmt.Errorf("завершение stdin в exec в песочнице %s: %w", id, err)
			}
		}
	}

	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, &out, attached.Reader); err != nil {
		return nil, fmt.Errorf("чтение вывода exec в песочнице %s: %w", id, err)
	}

	inspect, err := d.cli.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("получение exit code exec в песочнице %s: %w", id, err)
	}
	return &sandboxdomain.ExecResult{Output: out.String(), ExitCode: inspect.ExitCode}, nil
}

// dockerTerminalSession реализует sandboxport.TerminalSession поверх
// hijacked-соединения exec'а с Tty: true — Docker сам аллоцирует
// псевдотерминал внутри контейнера (то же, что делает `docker exec -it`),
// отдельная PTY-библиотека на нашей стороне не нужна.
type dockerTerminalSession struct {
	cli    *client.Client
	execID string
	hijack client.ExecAttachResult
}

func (s *dockerTerminalSession) Read(p []byte) (int, error)  { return s.hijack.Reader.Read(p) }
func (s *dockerTerminalSession) Write(p []byte) (int, error) { return s.hijack.Conn.Write(p) }

func (s *dockerTerminalSession) Resize(cols, rows uint16) error {
	_, err := s.cli.ExecResize(context.Background(), s.execID, client.ExecResizeOptions{
		Height: uint(rows), Width: uint(cols),
	})
	return err
}

func (s *dockerTerminalSession) Close() error {
	s.hijack.Close()
	return nil
}

// AttachTerminal открывает интерактивный bash внутри песочницы — тот же
// Docker exec API, что и Exec, но с Tty: true и живым двусторонним потоком
// вместо разового захвата вывода (используется терминалом в браузере, см.
// adapters/in/http, handleTerminal).
func (d *DockerSandbox) AttachTerminal(ctx context.Context, id string, cols, rows uint16) (sandboxport.TerminalSession, error) {
	consoleSize := client.ConsoleSize{Height: uint(rows), Width: uint(cols)}
	created, err := d.cli.ExecCreate(ctx, id, client.ExecCreateOptions{
		Cmd:          []string{"/bin/bash", "-l"},
		TTY:          true,
		ConsoleSize:  consoleSize,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return nil, fmt.Errorf("создание терминала в песочнице %s: %w", id, err)
	}

	attached, err := d.cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{TTY: true, ConsoleSize: consoleSize})
	if err != nil {
		return nil, fmt.Errorf("подключение к терминалу в песочнице %s: %w", id, err)
	}

	return &dockerTerminalSession{cli: d.cli, execID: created.ID, hijack: attached}, nil
}

// Destroy идемпотентен: уже удалённая песочница (повторный запрос,
// параллельный End, reap успел раньше) — не ошибка, цель "контейнера нет"
// достигнута.
func (d *DockerSandbox) Destroy(ctx context.Context, id string) error {
	if _, err := d.cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("удаление песочницы %s: %w", id, err)
	}
	return nil
}

// Reap — единственная защита от утечки контейнеров: студент мог просто
// закрыть вкладку, не нажав "Завершить сессию" и не дождавшись проверки.
// Ищем по метке labelSandbox (не по имени/образу — мало ли что ещё в сети
// использует тот же образ), сверяем labelExpiresAt с текущим временем.
// Контейнер без валидной метки (не должен встречаться в норме) молча
// пропускаем — лучше оставить лишний контейнер живым, чем удалить что-то
// по ошибке из-за повреждённой метки.
func (d *DockerSandbox) Reap(ctx context.Context) (int, error) {
	filters := client.Filters{}
	filters.Add("label", labelSandbox+"=true")

	list, err := d.cli.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: filters})
	if err != nil {
		return 0, fmt.Errorf("список песочниц для reap: %w", err)
	}

	now := time.Now()
	destroyed := 0
	for _, c := range list.Items {
		expiresAt, err := time.Parse(time.RFC3339, c.Labels[labelExpiresAt])
		if err != nil || now.Before(expiresAt) {
			continue
		}
		if err := d.Destroy(ctx, c.ID); err != nil {
			return destroyed, fmt.Errorf("удаление просроченной песочницы %s: %w", c.ID, err)
		}
		destroyed++
	}
	return destroyed, nil
}
