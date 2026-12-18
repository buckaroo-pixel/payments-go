// Package gojudge — реализация порта judgeport.Judge поверх go-judge
// (https://github.com/criyle/go-judge): песочница, которая только
// запускает программу с лимитами и ничего не знает о задачах. Сборка,
// кэш артефактов, лимиты по языкам и вердикт (сравнение вывода, id
// статусов Judge0) — здесь. Раннер кода мы по-прежнему не пишем: изоляцию,
// cgroup и учёт ресурсов делает go-judge.
package gojudge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

// Настройки кэша сборок: запись живёт 10 минут с последнего использования
// (сдача по всем тест-кейсам и повторные попытки одного кода укладываются),
// записей не больше 128 (артефакты лежат в /dev/shm контейнера go-judge,
// бинарник Go — около 1,5 МБ; shm_size в compose — с запасом).
const (
	cacheTTL        = 10 * time.Minute
	cacheMaxEntries = 128
)

// Engine — движок проверки поверх go-judge.
type Engine struct {
	client *client
	cache  *artifactCache
	log    *slog.Logger
}

// New собирает движок; baseURL — адрес go-judge (GOJUDGE_URL).
func New(baseURL string) *Engine {
	e := &Engine{client: newClient(baseURL), log: slog.Default().With("component", "gojudge")}
	e.cache = newArtifactCache(cacheTTL, cacheMaxEntries, e.deleteArtifact)
	return e
}

// Submit собирает решение (один раз на исходник, дальше — из кэша),
// запускает его на входе запроса и выносит вердикт в id статусов Judge0.
func (e *Engine) Submit(ctx context.Context, req judgedomain.SubmitRequest) (*judgedomain.Result, error) {
	lang, ok := languages[req.LanguageID]
	if !ok {
		return nil, fmt.Errorf("язык %d не поддерживается движком go-judge", req.LanguageID)
	}
	if !lang.compiled() {
		res, err := e.client.run(ctx, e.runCmd(lang, req, cmdFile{Content: ptr(req.SourceCode)}))
		if err != nil {
			return nil, err
		}
		return verdict(res, req), nil
	}

	key := cacheKey(req.LanguageID, req.SourceCode)
	// Вторая попытка — только если артефакт пропал из go-judge между
	// сборкой и запуском (движок перезапускался): собираем заново.
	for attempt := 0; ; attempt++ {
		b, release, err := e.cache.acquire(ctx, key, func(ctx context.Context) (build, error) {
			return e.compile(ctx, lang, req.SourceCode)
		})
		if err != nil {
			return nil, err
		}
		if b.failure != nil {
			release()
			return copyResult(b.failure), nil
		}
		res, err := e.client.run(ctx, e.runCmd(lang, req, cmdFile{FileID: ptr(b.fileID)}))
		release()
		if err != nil {
			return nil, err
		}
		if res.Status == gjFileError && attempt == 0 {
			e.log.Warn("артефакт сборки пропал из go-judge, собираем заново", "language_id", req.LanguageID, "error", res.Error)
			e.cache.invalidate(key, b.fileID)
			continue
		}
		return verdict(res, req), nil
	}
}

// compile собирает исходник в песочнице и сохраняет артефакт в кэше
// go-judge. Весь вывод компилятора (stdout и stderr вместе, как
// --stderr-to-stdout у Judge0) — compile_output ошибки компиляции.
func (e *Engine) compile(ctx context.Context, lang language, source string) (build, error) {
	memory := lang.compileMemory
	if memory == 0 {
		memory = compileMemory
	}
	res, err := e.client.run(ctx, cmd{
		Args: []string{"/bin/bash", "-c", "exec 2>&1; " + lang.compile},
		Env:  append(append([]string{}, baseEnv...), lang.compileEnv...),
		Files: []*cmdFile{
			{Content: ptr("")},
			{Name: ptr("stdout"), Max: ptr(int64(compileOutputMax))},
			{Name: ptr("stderr"), Max: ptr(int64(compileOutputMax))},
		},
		CPULimit:    uint64(compileCPULimit),
		ClockLimit:  uint64(compileClockLimit),
		MemoryLimit: memory,
		ProcLimit:   compileProcs,
		CopyIn:      map[string]cmdFile{lang.source: {Content: ptr(source)}},
		// «?» — необязательный файл: без артефакта (ошибка компиляции)
		// go-judge не подменяет статус на File Error.
		CopyOutCached: []string{lang.artifact + "?"},
	})
	if err != nil {
		return build{}, err
	}

	output := res.Files["stdout"]
	fileID := res.FileIDs[lang.artifact]
	switch res.Status {
	case gjAccepted:
		if fileID != "" {
			return build{fileID: fileID, cacheable: true}, nil
		}
		// Компилятор завершился успешно, но артефакта нет — для студента
		// это та же ошибка компиляции.
		return build{failure: compileError(output), cacheable: true}, nil
	case gjTimeLimit:
		// Как у Judge0: «Compilation time limit exceeded.». Не кэшируется —
		// могла помешать нагрузка на сервер.
		return build{failure: compileError("Compilation time limit exceeded.")}, nil
	case gjNonZeroExit, gjOutputLimit:
		return build{failure: compileError(output), cacheable: true}, nil
	case gjInternalError:
		return build{failure: internalError(res.Error)}, nil
	default:
		// Превышение памяти, сигнал, файловая ошибка — сборка не удалась,
		// итог может зависеть от нагрузки, поэтому не кэшируется.
		msg := output
		if msg == "" {
			msg = res.Status
		}
		return build{failure: compileError(msg)}, nil
	}
}

// runCmd — запуск решения на одном входе: program — исходник
// (интерпретируемый язык) или артефакт сборки.
func (e *Engine) runCmd(lang language, req judgedomain.SubmitRequest, program cmdFile) cmd {
	cpu := defaultCPULimit
	if req.CPUTimeLimit != nil && *req.CPUTimeLimit > 0 {
		cpu = time.Duration(*req.CPUTimeLimit * float64(time.Second))
	}
	cpu = min(cpu, maxCPULimit)
	memory := lang.memory
	if memory == 0 {
		memory = defaultMemory
	}
	procs := lang.procs
	if procs == 0 {
		procs = defaultProcs
	}
	name := lang.source
	if lang.compiled() {
		name = lang.artifact
	}
	return cmd{
		Args: lang.run,
		Env:  baseEnv,
		Files: []*cmdFile{
			{Content: ptr(req.Stdin)},
			{Name: ptr("stdout"), Max: ptr(int64(outputMax))},
			{Name: ptr("stderr"), Max: ptr(int64(outputMax))},
		},
		CPULimit:    uint64(cpu),
		ClockLimit:  uint64(cpu * clockFactor),
		MemoryLimit: memory,
		StackLimit:  defaultStack,
		ProcLimit:   procs,
		CopyIn:      map[string]cmdFile{name: program},
	}
}

// verdict переводит результат go-judge в результат Judge0: тот же id
// статуса, time — процессорное время в секундах строкой, memory — КБ,
// пустые stdout/stderr — null. Соответствие статусов:
//   - Accepted → сравнение с expected_output: 3 Accepted / 4 Wrong Answer;
//   - Time Limit Exceeded → 5;
//   - Nonzero Exit Status → 11 NZEC;
//   - Signalled → 7–10/12 по номеру сигнала, как у Judge0;
//   - Output Limit Exceeded → 8 SIGXFSZ: у Judge0 вывод сверх
//     MAX_FILE_SIZE убивал программу этим сигналом;
//   - Memory Limit Exceeded → 12 Runtime Error (Other): у Judge0 программу
//     сверх лимита cgroup убивал OOM-killer сигналом 9;
//   - Dangerous Syscall → 12;
//   - Internal Error, File Error → 13 Internal Error.
func verdict(res *runResult, req judgedomain.SubmitRequest) *judgedomain.Result {
	stdout := res.Files["stdout"]
	out := &judgedomain.Result{
		Stdout: nonEmpty(stdout),
		Stderr: nonEmpty(res.Files["stderr"]),
		Time:   ptr(strconv.FormatFloat(float64(res.Time)/float64(time.Second), 'f', 3, 64)),
		Memory: ptr(int(res.Memory / 1024)),
	}
	switch res.Status {
	case gjAccepted:
		if req.ExpectedOutput == "" || judgedomain.OutputMatches(req.ExpectedOutput, stdout) {
			out.Status = judgedomain.StatusAccepted
		} else {
			out.Status = judgedomain.StatusWrongAnswer
		}
	case gjTimeLimit:
		out.Status = judgedomain.StatusTimeLimit
		out.Message = ptr("Time limit exceeded")
	case gjNonZeroExit:
		out.Status = judgedomain.StatusNZEC
		out.Message = ptr(fmt.Sprintf("Exited with error status %d", res.ExitStatus))
	case gjSignalled:
		out.Status = judgedomain.StatusBySignal(res.ExitStatus)
		out.Message = ptr(fmt.Sprintf("Caught fatal signal %d", res.ExitStatus))
	case gjOutputLimit:
		out.Status = judgedomain.StatusSIGXFSZ
		out.Message = ptr("Output limit exceeded")
	case gjMemoryLimit:
		out.Status = judgedomain.StatusRuntimeOther
		out.Message = ptr("Memory limit exceeded")
	case gjDangerousSyscall:
		out.Status = judgedomain.StatusRuntimeOther
		out.Message = ptr("Forbidden system call")
	default:
		msg := res.Error
		if msg == "" {
			msg = res.Status
		}
		out.Status = judgedomain.StatusInternalError
		out.Message = ptr(msg)
	}
	return out
}

func compileError(output string) *judgedomain.Result {
	return &judgedomain.Result{Status: judgedomain.StatusCompileError, CompileOutput: nonEmpty(output)}
}

func internalError(msg string) *judgedomain.Result {
	return &judgedomain.Result{Status: judgedomain.StatusInternalError, Message: nonEmpty(msg)}
}

// copyResult — копия закэшированного результата: вызывающий получает свой
// экземпляр и может его менять.
func copyResult(r *judgedomain.Result) *judgedomain.Result {
	c := *r
	return &c
}

// deleteArtifact удаляет вытесненный артефакт из go-judge. Ошибка не
// критична — файл истечёт сам по -file-timeout.
func (e *Engine) deleteArtifact(fileID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.client.deleteFile(ctx, fileID); err != nil {
		e.log.Warn("не удалось удалить артефакт из go-judge", "file_id", fileID, "error", err)
	}
}

func cacheKey(languageID int, source string) string {
	sum := sha256.Sum256([]byte(source))
	return strconv.Itoa(languageID) + ":" + hex.EncodeToString(sum[:])
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
