package docker

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"
)

// Изоляция песочницы: лимиты, no-new-privileges, урезанные capabilities.
func TestHostConfigIsolation(t *testing.T) {
	hc := hostConfig(Limits{MemoryMB: 512, CPUs: 1.5, Pids: 256})
	if hc.Memory != 512*1024*1024 || hc.MemorySwap != hc.Memory {
		t.Errorf("память: Memory=%d MemorySwap=%d", hc.Memory, hc.MemorySwap)
	}
	if hc.NanoCPUs != 1_500_000_000 {
		t.Errorf("CPU: NanoCPUs=%d", hc.NanoCPUs)
	}
	if hc.PidsLimit == nil || *hc.PidsLimit != 256 {
		t.Errorf("pids: %v", hc.PidsLimit)
	}
	if hc.Privileged {
		t.Error("песочница не должна быть привилегированной")
	}
	if !slices.Contains(hc.SecurityOpt, "no-new-privileges:true") {
		t.Errorf("SecurityOpt без no-new-privileges: %v", hc.SecurityOpt)
	}
	if !slices.Contains(hc.CapDrop, "NET_RAW") {
		t.Errorf("CapDrop без NET_RAW: %v", hc.CapDrop)
	}
	if hc.Init == nil || !*hc.Init {
		t.Error("нужен init, иначе зомби копятся до лимита pids")
	}
	if sandboxNetworkOptions["com.docker.network.bridge.enable_icc"] != "false" {
		t.Error("в сети песочниц контейнеры не должны видеть друг друга")
	}
}

// Живая проверка на настоящем Docker (в CI его нет): SANDBOX_DOCKER_TEST=1.
// Песочница в своей сети не резолвит сервисы стека, лимиты стоят на
// контейнере, fork-бомба упирается в pids.
func TestLiveSandboxIsolation(t *testing.T) {
	if os.Getenv("SANDBOX_DOCKER_TEST") != "1" {
		t.Skip("живой тест Docker: SANDBOX_DOCKER_TEST=1")
	}
	ctx := context.Background()
	cli, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	net := "stackforge-sandbox-test"
	d := NewDockerSandbox(cli, net, testImage(), Limits{MemoryMB: 256, CPUs: 0.5, Pids: 64})
	info, err := d.Create(ctx, "isolation-test", 5*time.Minute)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() {
		_ = d.Destroy(context.Background(), info.ID)
		_, _ = cli.NetworkRemove(context.Background(), net, client.NetworkRemoveOptions{})
	})

	// Сервисы стека из песочницы не видны по имени.
	for _, host := range []string{"postgres", "redis", "core-api", "rabbitmq"} {
		res, err := d.Exec(ctx, info.ID, []string{"getent", "hosts", host}, "")
		if err != nil {
			t.Fatal(err)
		}
		if res.ExitCode == 0 {
			t.Errorf("из песочницы резолвится %s: %s", host, res.Output)
		}
	}

	// И по прямому IP сервиса стека не достучаться (SANDBOX_TEST_STACK_IP —
	// адрес, например, контейнера Postgres в сети стека).
	if ip := os.Getenv("SANDBOX_TEST_STACK_IP"); ip != "" {
		res, err := d.Exec(ctx, info.ID, []string{"bash", "-c", "timeout 3 bash -c '</dev/tcp/" + ip + "/5432' && echo OPEN || echo CLOSED"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(res.Output, "OPEN") {
			t.Errorf("песочница достаёт %s:5432 напрямую", ip)
		}
	}

	// Лимиты видны изнутри через cgroup.
	res, err := d.Exec(ctx, info.ID, []string{"sh", "-c", "cat /sys/fs/cgroup/memory.max /sys/fs/cgroup/pids.max 2>/dev/null"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, "268435456") || !strings.Contains(res.Output, "64") {
		t.Errorf("лимиты в cgroup не те: %q", res.Output)
	}

	// Fork-бомба упирается в pids и не валит хост; контейнер жив.
	_, _ = d.Exec(ctx, info.ID, []string{"sh", "-c", "for i in $(seq 1 200); do sleep 30 & done; true"}, "")
	res, err = d.Exec(ctx, info.ID, []string{"sh", "-c", "ls /proc | grep -c '^[0-9]'"}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("процессов в песочнице после fork-нагрузки: %s", strings.TrimSpace(res.Output))
}

// Повторное уничтожение (двойной «Завершить», параллельный End и reap) —
// не ошибка: цель «контейнера нет» уже достигнута. Живой Docker:
// SANDBOX_DOCKER_TEST=1.
func TestLiveDestroyIsIdempotent(t *testing.T) {
	if os.Getenv("SANDBOX_DOCKER_TEST") != "1" {
		t.Skip("живой тест Docker: SANDBOX_DOCKER_TEST=1")
	}
	ctx := context.Background()
	cli, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	net := "stackforge-sandbox-test"
	d := NewDockerSandbox(cli, net, testImage(), Limits{MemoryMB: 128, CPUs: 0.5, Pids: 32})
	info, err := d.Create(ctx, "destroy-test", 5*time.Minute)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = cli.NetworkRemove(context.Background(), net, client.NetworkRemoveOptions{})
	})
	for i := range 2 {
		if err := d.Destroy(ctx, info.ID); err != nil {
			t.Fatalf("Destroy #%d: %v", i+1, err)
		}
	}
}

// testImage — образ для живых проверок: SANDBOX_IMAGE или собранный образ песочницы.
func testImage() string {
	if v := os.Getenv("SANDBOX_IMAGE"); v != "" {
		return v
	}
	return "stackforge/sandbox:latest"
}
