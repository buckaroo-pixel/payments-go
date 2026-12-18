package http

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	sandboxcommand "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/command"
	sandboxport "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/sandbox/application/port"
)

const (
	// terminalBufferSize — сколько последних байт вывода хранится для
	// переподключения: по ним браузер заново рисует экран.
	terminalBufferSize = 128 * 1024
	// terminalIdleTimeout — сколько шелл живёт без браузера, прежде чем его
	// закроют (обрыв сети, закрытая вкладка). Сама песочница живёт по TTL.
	terminalIdleTimeout = 30 * time.Minute
	terminalWriteWait   = 10 * time.Second

	// Код закрытия WS, когда терминал открыли в другой вкладке: клиент не
	// должен переподключаться, иначе две вкладки будут отбирать его друг у друга.
	closeTakenOver = 4001
)

// terminalHub держит по одному интерактивному шеллу на песочницу и не убивает
// его при обрыве WebSocket: браузер переподключается к тому же шеллу, а не
// получает новый (иначе обрыв сети рвал запущенные команды). Шелл закрывается,
// когда пользователь вышел из него (exit), песочница уничтожена или он
// terminalIdleTimeout провисел без клиента.
type terminalHub struct {
	cmd *sandboxcommand.Service

	mu    sync.Mutex
	terms map[string]*persistentTerminal
}

func newTerminalHub(cmd *sandboxcommand.Service) *terminalHub {
	return &terminalHub{cmd: cmd, terms: make(map[string]*persistentTerminal)}
}

// acquire отдаёт живой шелл песочницы или запускает новый. cols/rows — размер
// окна подключающегося клиента.
func (h *terminalHub) acquire(id string, cols, rows uint16) (*persistentTerminal, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if pt, ok := h.terms[id]; ok {
		if err := pt.session.Resize(cols, rows); err != nil {
			log.Printf("resize терминала песочницы %s: %v", id, err)
		}
		return pt, nil
	}

	// Шелл переживает запрос, поэтому контекст — не запроса.
	session, err := h.cmd.AttachTerminal(context.Background(), id, cols, rows)
	if err != nil {
		return nil, err
	}
	pt := &persistentTerminal{id: id, session: session, hub: h}
	h.terms[id] = pt
	go pt.pump()
	return pt, nil
}

func (h *terminalHub) remove(pt *persistentTerminal) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.terms[pt.id] == pt {
		delete(h.terms, pt.id)
	}
}

type persistentTerminal struct {
	id      string
	session sandboxport.TerminalSession
	hub     *terminalHub

	mu        sync.Mutex
	buf       []byte
	conn      *websocket.Conn
	idleTimer *time.Timer
	closed    bool
}

// pump читает вывод шелла в буфер и, пока есть клиент, отправляет ему.
func (pt *persistentTerminal) pump() {
	chunk := make([]byte, 32*1024)
	for {
		n, err := pt.session.Read(chunk)
		if n > 0 {
			pt.mu.Lock()
			pt.buf = append(pt.buf, chunk[:n]...)
			if over := len(pt.buf) - terminalBufferSize; over > 0 {
				pt.buf = append(pt.buf[:0], pt.buf[over:]...)
			}
			if pt.conn != nil {
				pt.writeLocked(chunk[:n])
			}
			pt.mu.Unlock()
		}
		if err != nil {
			pt.finish()
			return
		}
	}
}

// writeLocked отправляет вывод клиенту; клиент, который не принимает данные,
// отключается (шелл остаётся). Вызывать под pt.mu.
func (pt *persistentTerminal) writeLocked(data []byte) {
	_ = pt.conn.SetWriteDeadline(time.Now().Add(terminalWriteWait))
	if err := pt.conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		_ = pt.conn.Close()
		pt.conn = nil
		pt.armIdleLocked()
	}
}

func (pt *persistentTerminal) armIdleLocked() {
	if pt.closed || pt.idleTimer != nil {
		return
	}
	pt.idleTimer = time.AfterFunc(terminalIdleTimeout, pt.finish)
}

// attach подключает клиента: прежнего (другая вкладка) закрывает, новому
// сразу отдаёт накопленный вывод. Возвращает false, если шелл уже завершён.
func (pt *persistentTerminal) attach(conn *websocket.Conn) bool {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if pt.closed {
		return false
	}
	if pt.idleTimer != nil {
		pt.idleTimer.Stop()
		pt.idleTimer = nil
	}
	if pt.conn != nil {
		_ = pt.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(closeTakenOver, "терминал открыт в другой вкладке"), time.Now().Add(terminalWriteWait))
		_ = pt.conn.Close()
	}
	pt.conn = conn
	if len(pt.buf) > 0 {
		pt.writeLocked(pt.buf)
	}
	return true
}

// detach отпускает клиента, но не шелл: тот ждёт переподключения.
func (pt *persistentTerminal) detach(conn *websocket.Conn) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if pt.conn == conn {
		pt.conn = nil
		pt.armIdleLocked()
	}
}

// finish закрывает шелл окончательно (exit, песочница удалена, простой).
func (pt *persistentTerminal) finish() {
	pt.mu.Lock()
	if pt.closed {
		pt.mu.Unlock()
		return
	}
	pt.closed = true
	if pt.idleTimer != nil {
		pt.idleTimer.Stop()
	}
	if pt.conn != nil {
		_ = pt.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "шелл завершён"), time.Now().Add(terminalWriteWait))
		_ = pt.conn.Close()
		pt.conn = nil
	}
	pt.mu.Unlock()

	pt.hub.remove(pt)
	_ = pt.session.Close()
}
