package db

import "strings"

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// LikePatterns готовит из пользовательского ввода шаблоны для ILIKE:
// contains — '%q%', prefix — 'q%'. Спецсимволы LIKE (%, _, \) экранируются,
// иначе ввод "100%" или "a_b" искал бы не то, что набрал пользователь.
func LikePatterns(q string) (contains, prefix string) {
	esc := likeEscaper.Replace(q)
	return "%" + esc + "%", esc + "%"
}
