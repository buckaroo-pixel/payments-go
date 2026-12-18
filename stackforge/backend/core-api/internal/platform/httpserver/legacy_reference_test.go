package httpserver

import (
	"fmt"
	"sort"

	rankdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/domain"
	submissionsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/port"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
)

// Прежние расчёты обзора мастерской и прогресса по ветке — в Go поверх
// полного каталога. Из рабочего кода ушли (их заменили агрегаты в SQL), а
// здесь остались эталоном: тесты равносильности сверяют с ними новый путь
// на одних и тех же данных в настоящем Postgres.

// legacyCatalogAlerts — прежний computeCatalogAlerts: все задачи, их
// статистика сдач и число тест-кейсов в память, медиана по kyu-тиру в Go.
func legacyCatalogAlerts(tasks []*tasksdomain.Task, stats map[int64]submissionsport.TaskStats, testCaseCounts map[int64]int) []opsCatalogAlertDTO {
	alerts := []opsCatalogAlertDTO{}

	for _, t := range tasks {
		if !t.RequiresVerification() || t.Verified() {
			continue
		}
		detail := "не прошла контрольные прогоны"
		if t.Type() == tasksdomain.TypeCodeJudge && testCaseCounts[t.ID()] == 0 {
			detail = "нет тест-кейсов — прогонять код не по чему"
		}
		alerts = append(alerts, opsCatalogAlertDTO{TaskID: t.ID(), Title: t.Title(), Kind: "no_checker", Detail: detail})
	}

	rateByKyu := make(map[int][]int)
	for _, t := range tasks {
		s, ok := stats[t.ID()]
		if !ok || s.SolvedCount == 0 || t.KyuTier() == nil {
			continue
		}
		rateByKyu[*t.KyuTier()] = append(rateByKyu[*t.KyuTier()], s.SuccessRatePct)
	}
	medianByKyu := make(map[int]int, len(rateByKyu))
	for kyu, rates := range rateByKyu {
		if len(rates) < minTierSample {
			continue
		}
		medianByKyu[kyu] = median(rates)
	}
	for _, t := range tasks {
		s, ok := stats[t.ID()]
		if !ok || s.SolvedCount == 0 || t.KyuTier() == nil {
			continue
		}
		med, ok := medianByKyu[*t.KyuTier()]
		if !ok || med == 0 || float64(s.SuccessRatePct) >= float64(med)*lowSuccessRateRatio {
			continue
		}
		alerts = append(alerts, opsCatalogAlertDTO{
			TaskID: t.ID(), Title: t.Title(), Kind: "low_success_rate",
			Detail: fmt.Sprintf("сдают %d%%, у задач %d кю обычно %d%%", s.SuccessRatePct, *t.KyuTier(), med),
		})
	}
	return alerts
}

func median(nums []int) int {
	sorted := append([]int(nil), nums...)
	sort.Ints(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// legacyBranchProgress — прежний computeBranchProgress по полному каталогу.
func legacyBranchProgress(allTasks []*tasksdomain.Task, solved map[int64]bool, userKyu int, userDan *int) []branchProgressDTO {
	progress := map[tasksdomain.Type]*branchProgressDTO{
		tasksdomain.TypeCodeJudge:  {Branch: string(tasksdomain.TypeCodeJudge)},
		tasksdomain.TypeSSHSandbox: {Branch: string(tasksdomain.TypeSSHSandbox)},
	}
	for _, t := range allTasks {
		p, ok := progress[t.Type()]
		if !ok {
			continue
		}
		isSolved := solved[t.ID()]
		if !isSolved && !rankdomain.Available(userKyu, userDan, t.KyuTier(), t.DanTier()) {
			continue
		}
		p.Available++
		if isSolved {
			p.Solved++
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
