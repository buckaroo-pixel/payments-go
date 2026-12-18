// Package rank — модуль ранга додзё: только чтение, считается из очков
// submissions; собственных HTTP-маршрутов нет (ранг отдаёт profile).
package rank

import (
	rankport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/port"
	rankquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/rank/application/query"
)

// Module — собранный модуль rank.
type Module struct {
	Query *rankquery.Service
}

// New строит модуль поверх источника очков додзё.
func New(dojoPoints rankport.DojoPointsReader) *Module {
	return &Module{Query: rankquery.NewService(dojoPoints)}
}
