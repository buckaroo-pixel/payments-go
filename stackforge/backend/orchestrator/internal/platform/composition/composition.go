// Package composition — общий сборщик модулей orchestrator: знает только
// какие модули собрать, саму сборку каждого делает его module.go.
package composition

import (
	"github.com/moby/moby/client"
	sandboxdocker "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/adapters/out/docker"

	judgemodule "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge"
	sandboxmodule "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox"
	"gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/platform/config"
)

// Services — собранные модули orchestrator.
type Services struct {
	Sandbox *sandboxmodule.Module
	Judge   *judgemodule.Module
}

// Build конструирует модули. dockerCli создаётся и закрывается вызывающим
// cmd/ (тем же образом, что и pool/redisClient в core-api) — composition не
// владеет его жизненным циклом.
func Build(cfg *config.Config, dockerCli *client.Client) *Services {
	return &Services{
		Sandbox: sandboxmodule.New(dockerCli, cfg.SandboxNetwork, cfg.SandboxImage, sandboxdocker.Limits{
			MemoryMB: cfg.SandboxMemoryMB,
			CPUs:     cfg.SandboxCPUs,
			Pids:     cfg.SandboxPids,
		}),
		Judge: judgemodule.New(cfg.GoJudgeURL),
	}
}
