// Package lifecycle — сигнал «процесс останавливается» для долгоживущих
// запросов (SSE-потоки): http.Server.Shutdown ждёт завершения открытых
// запросов, а поток колокольчика живёт минуты, поэтому без этого сигнала
// каждая остановка упиралась бы в таймаут.
package lifecycle

import "sync"

var (
	once sync.Once
	done = make(chan struct{})
)

// BeginShutdown объявляет начало остановки; повторные вызовы безвредны.
func BeginShutdown() { once.Do(func() { close(done) }) }

// Done закрывается при начале остановки.
func Done() <-chan struct{} { return done }

// Draining — идёт ли остановка (для /readyz).
func Draining() bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}
