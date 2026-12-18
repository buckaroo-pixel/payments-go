package gojudge

import (
	"context"
	"sort"
	"sync"
	"time"

	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

// build — итог сборки одного исходника: либо артефакт в кэше go-judge
// (fileID), либо ошибка компиляции (failure — готовый результат для
// core-api). cacheable=false — сборка не дала надёжного итога (превышено
// время, сбой движка), запоминать его нельзя.
type build struct {
	fileID    string
	failure   *judgedomain.Result
	cacheable bool
}

// cacheEntry — одна сборка в кэше. done закрывается, когда сборка
// закончена; до этого все, кто пришёл за тем же ключом, ждут её, а не
// собирают второй раз (singleflight). refs — сколько запусков сейчас
// пользуются артефактом: пока он в деле, файл не удаляется, даже если
// запись уже вытеснена.
type cacheEntry struct {
	done     chan struct{}
	val      build
	err      error
	refs     int
	lastUsed time.Time
	removed  bool
}

// artifactCache — кэш собранных решений: ключ — язык + sha256 исходника,
// значение — id файла в кэше go-judge. Каждое решение core-api гоняет по
// всем тест-кейсам отдельными запросами, и без кэша, например, Kotlin
// собирался бы на каждый тест заново. Кэш одноразовый: живёт в памяти
// процесса, после перезапуска orchestrator пуст (осиротевшие файлы go-judge
// удалит сам по -file-timeout). Запись живёт ttl с последнего
// использования, записей не больше max; вытесненный артефакт удаляется из
// go-judge (DELETE /file/{id}), как только им перестают пользоваться.
type artifactCache struct {
	ttl    time.Duration
	max    int
	now    func() time.Time
	remove func(fileID string)

	mu      sync.Mutex
	entries map[string]*cacheEntry
}

func newArtifactCache(ttl time.Duration, max int, remove func(fileID string)) *artifactCache {
	return &artifactCache{
		ttl:     ttl,
		max:     max,
		now:     time.Now,
		remove:  remove,
		entries: make(map[string]*cacheEntry),
	}
}

// acquire возвращает сборку по ключу: готовую из кэша, общую с уже идущей
// или новую (compile). release обязателен после использования артефакта.
// compile выполняется в контексте, не зависящем от вызывающего: его отмена
// не должна обрывать сборку, которую ждут другие запросы.
func (c *artifactCache) acquire(ctx context.Context, key string, compile func(context.Context) (build, error)) (build, func(), error) {
	c.mu.Lock()
	stale := c.sweepLocked()
	e, ok := c.entries[key]
	if ok {
		e.refs++
		e.lastUsed = c.now()
		c.mu.Unlock()
		c.removeAll(stale)
		select {
		case <-e.done:
		case <-ctx.Done():
			c.release(e)
			return build{}, nil, ctx.Err()
		}
		if e.err != nil {
			c.release(e)
			return build{}, nil, e.err
		}
		return e.val, func() { c.release(e) }, nil
	}

	e = &cacheEntry{done: make(chan struct{}), refs: 1, lastUsed: c.now()}
	c.entries[key] = e
	c.mu.Unlock()
	c.removeAll(stale)

	val, err := compile(context.WithoutCancel(ctx))

	c.mu.Lock()
	e.val, e.err = val, err
	if err != nil || !val.cacheable {
		c.dropLocked(key, e)
	}
	close(e.done)
	evicted := c.evictLocked()
	c.mu.Unlock()
	c.removeAll(evicted)

	if err != nil {
		c.release(e)
		return build{}, nil, err
	}
	return val, func() { c.release(e) }, nil
}

// invalidate выкидывает запись, если в ней всё ещё лежит та же сборка:
// артефакт пропал из go-judge (перезапуск движка), следующий запрос
// соберёт заново.
func (c *artifactCache) invalidate(key string, fileID string) {
	c.mu.Lock()
	var gone []string
	if e, ok := c.entries[key]; ok && isDone(e) && e.val.fileID == fileID {
		gone = c.dropLocked(key, e)
	}
	c.mu.Unlock()
	c.removeAll(gone)
}

// release отпускает артефакт; если запись уже вытеснена и больше никем не
// используется — удаляет файл из go-judge.
func (c *artifactCache) release(e *cacheEntry) {
	c.mu.Lock()
	e.refs--
	e.lastUsed = c.now()
	var gone string
	if e.removed && e.refs == 0 {
		gone = e.val.fileID
	}
	c.mu.Unlock()
	if gone != "" {
		c.remove(gone)
	}
}

// dropLocked убирает запись из кэша. Файл удаляется сразу, если им никто
// не пользуется, иначе — последним release.
func (c *artifactCache) dropLocked(key string, e *cacheEntry) []string {
	if c.entries[key] == e {
		delete(c.entries, key)
	}
	e.removed = true
	if e.refs == 0 && e.val.fileID != "" {
		return []string{e.val.fileID}
	}
	return nil
}

// sweepLocked вытесняет записи, не использованные дольше ttl.
func (c *artifactCache) sweepLocked() []string {
	var gone []string
	now := c.now()
	for key, e := range c.entries {
		if e.refs == 0 && isDone(e) && now.Sub(e.lastUsed) > c.ttl {
			gone = append(gone, c.dropLocked(key, e)...)
		}
	}
	return gone
}

// evictLocked вытесняет самые давно использованные записи сверх max;
// записи в деле и незаконченные сборки не трогает.
func (c *artifactCache) evictLocked() []string {
	if len(c.entries) <= c.max {
		return nil
	}
	type candidate struct {
		key string
		e   *cacheEntry
	}
	idle := make([]candidate, 0, len(c.entries))
	for key, e := range c.entries {
		if e.refs == 0 && isDone(e) {
			idle = append(idle, candidate{key, e})
		}
	}
	sort.Slice(idle, func(i, j int) bool { return idle[i].e.lastUsed.Before(idle[j].e.lastUsed) })
	var gone []string
	for _, cand := range idle {
		if len(c.entries) <= c.max {
			break
		}
		gone = append(gone, c.dropLocked(cand.key, cand.e)...)
	}
	return gone
}

func (c *artifactCache) removeAll(fileIDs []string) {
	for _, id := range fileIDs {
		c.remove(id)
	}
}

func isDone(e *cacheEntry) bool {
	select {
	case <-e.done:
		return true
	default:
		return false
	}
}
