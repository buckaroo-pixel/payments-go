package httpserver

import (
	"net/http"

	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	tasksquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/application/query"
	tasksdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/tasks/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

type solvedCountDTO struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// userSolvedDTO — решённые задачи пользователя для профиля: всего, по
// сложности (все четыре, по возрастанию — tasksdomain.Difficulties) и по
// ветке (код, терминал). Решённая — с зачтённой не пробной сдачей.
type userSolvedDTO struct {
	Total        int              `json:"total"`
	ByDifficulty []solvedCountDTO `json:"by_difficulty"`
	ByBranch     []solvedCountDTO `json:"by_branch"`
}

// handleUserSolved — GET /users/{id}/solved, составной с submissions
// (какие задачи решены) и tasks (их сложность и ветка); ни один из них не
// должен знать про другой.
func handleUserSolved(submissionsQry *submissionsquery.Service, tasksQry *tasksquery.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		solvedIDs, _, err := submissionsQry.ViewerTaskSets(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		tasks, err := tasksQry.GetMany(r.Context(), solvedIDs)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		byDifficulty := make(map[tasksdomain.Difficulty]int, len(tasksdomain.Difficulties))
		byBranch := make(map[tasksdomain.Type]int, 2)
		for _, t := range tasks {
			byDifficulty[t.Difficulty()]++
			byBranch[t.Type()]++
		}
		dto := userSolvedDTO{
			Total:        len(tasks),
			ByDifficulty: make([]solvedCountDTO, 0, len(tasksdomain.Difficulties)),
			ByBranch:     make([]solvedCountDTO, 0, 2),
		}
		for _, d := range tasksdomain.Difficulties {
			dto.ByDifficulty = append(dto.ByDifficulty, solvedCountDTO{Key: string(d), Count: byDifficulty[d]})
		}
		for _, b := range []tasksdomain.Type{tasksdomain.TypeCodeJudge, tasksdomain.TypeSSHSandbox} {
			dto.ByBranch = append(dto.ByBranch, solvedCountDTO{Key: string(b), Count: byBranch[b]})
		}
		httpx.WriteJSON(w, http.StatusOK, dto)
	}
}
