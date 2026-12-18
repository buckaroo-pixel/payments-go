// Package apperr — общий "shared kernel" модульного монолита: классифицирует
// ошибки, которые возвращают Service доменов, чтобы HTTP-слой сопоставлял их
// с кодом ответа в одном месте, а не разбирал каждую ошибку каждого домена
// вручную в каждом хендлере.
package apperr

import "errors"

type Kind int

const (
	KindInternal Kind = iota
	KindInvalid
	KindNotFound
	KindConflict
	KindForbidden
	// KindUnavailable — возможность не подключена или временно недоступна (503):
	// не ошибка запроса и не поломка, например приём оплаты без провайдера.
	KindUnavailable
)

type Error struct {
	Kind Kind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func Invalid(msg string) error     { return &Error{Kind: KindInvalid, Msg: msg} }
func NotFound(msg string) error    { return &Error{Kind: KindNotFound, Msg: msg} }
func Conflict(msg string) error    { return &Error{Kind: KindConflict, Msg: msg} }
func Forbidden(msg string) error   { return &Error{Kind: KindForbidden, Msg: msg} }
func Unavailable(msg string) error { return &Error{Kind: KindUnavailable, Msg: msg} }

// As достаёт *Error из цепочки ошибок, если она там есть.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// IsNotFound — удобный шорткат для доменов, которым нужно отличить "не
// найдено" от прочих ошибок при обращении к чужому Service (например,
// enrollment мягко пропускает обогащение данными удалённого курса).
func IsNotFound(err error) bool {
	e, ok := As(err)
	return ok && e.Kind == KindNotFound
}
