package gojudge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

// fakeGoJudge — поддельный go-judge: сборку (запрос с copyOutCached) и
// запуск отвечают функции теста, удаления файлов записываются.
type fakeGoJudge struct {
	t       *testing.T
	compile func(c cmd) runResult
	run     func(c cmd) runResult

	mu       sync.Mutex
	compiles int
	runs     []cmd
	deleted  []string
}

func newFake(t *testing.T) (*fakeGoJudge, *Engine) {
	t.Helper()
	f := &fakeGoJudge{t: t}
	f.compile = func(c cmd) runResult {
		return runResult{Status: gjAccepted, FileIDs: map[string]string{strings.TrimSuffix(c.CopyOutCached[0], "?"): fmt.Sprintf("file-%d", f.compileCount())}}
	}
	f.run = func(c cmd) runResult { return runResult{Status: gjAccepted} }

	mux := http.NewServeMux()
	mux.HandleFunc("POST /run", func(w http.ResponseWriter, r *http.Request) {
		var req runRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Cmd) != 1 {
			t.Errorf("неверный запрос /run: %v", err)
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		c := req.Cmd[0]
		var res runResult
		if len(c.CopyOutCached) > 0 {
			f.mu.Lock()
			f.compiles++
			f.mu.Unlock()
			res = f.compile(c)
		} else {
			f.mu.Lock()
			f.runs = append(f.runs, c)
			f.mu.Unlock()
			res = f.run(c)
		}
		_ = json.NewEncoder(w).Encode([]runResult{res})
	})
	mux.HandleFunc("DELETE /file/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.deleted = append(f.deleted, r.PathValue("id"))
		f.mu.Unlock()
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, New(srv.URL)
}

func (f *fakeGoJudge) compileCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.compiles
}

func (f *fakeGoJudge) runCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.runs)
}

func (f *fakeGoJudge) lastRun() cmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[len(f.runs)-1]
}

func (f *fakeGoJudge) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.deleted...)
}

func submit(t *testing.T, e *Engine, req judgedomain.SubmitRequest) *judgedomain.Result {
	t.Helper()
	res, err := e.Submit(t.Context(), req)
	if err != nil {
		t.Fatalf("Submit() вернул ошибку: %v", err)
	}
	return res
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

const cppSource = "int main(){}"

func TestCompileErrorIsCachedAndReported(t *testing.T) {
	f, e := newFake(t)
	f.compile = func(c cmd) runResult {
		if c.Args[0] != "/bin/bash" || !strings.Contains(c.Args[2], "g++") {
			t.Errorf("команда сборки = %v", c.Args)
		}
		if got := *c.CopyIn["main.cpp"].Content; got != cppSource {
			t.Errorf("исходник = %q", got)
		}
		return runResult{Status: gjNonZeroExit, ExitStatus: 1, Files: map[string]string{"stdout": "main.cpp:1: error: expected ';'"}}
	}

	for range 3 {
		res := submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54, ExpectedOutput: "1"})
		if res.Status.ID != 6 || res.Status.Description != "Compilation Error" {
			t.Fatalf("статус = %+v, ожидали 6 Compilation Error", res.Status)
		}
		if deref(res.CompileOutput) != "main.cpp:1: error: expected ';'" {
			t.Errorf("compile_output = %q", deref(res.CompileOutput))
		}
		if res.Stdout != nil || res.Time != nil || res.Memory != nil {
			t.Errorf("у ошибки компиляции не должно быть stdout/time/memory: %+v", res)
		}
	}
	if f.compileCount() != 1 {
		t.Errorf("сборок = %d, ожидали одну: ошибка компиляции кэшируется", f.compileCount())
	}
	if f.runCount() != 0 {
		t.Errorf("запусков = %d, ожидали ни одного", f.runCount())
	}
}

func TestCompileTimeLimitIsNotCached(t *testing.T) {
	f, e := newFake(t)
	f.compile = func(c cmd) runResult { return runResult{Status: gjTimeLimit} }
	for range 2 {
		res := submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54})
		if res.Status.ID != 6 || deref(res.CompileOutput) != "Compilation time limit exceeded." {
			t.Fatalf("результат = %+v / %q", res.Status, deref(res.CompileOutput))
		}
	}
	if f.compileCount() != 2 {
		t.Errorf("сборок = %d, ожидали две: превышение времени сборки не кэшируется", f.compileCount())
	}
}

func TestRunVerdicts(t *testing.T) {
	tests := []struct {
		name     string
		res      runResult
		expected string
		wantID   int
		wantMsg  string
	}{
		{"зачтено", runResult{Status: gjAccepted, Files: map[string]string{"stdout": "42\n"}}, "42", 3, ""},
		{"без ожидаемого вывода — зачтено без сравнения", runResult{Status: gjAccepted, Files: map[string]string{"stdout": "что угодно"}}, "", 3, ""},
		{"неверный ответ", runResult{Status: gjAccepted, Files: map[string]string{"stdout": "41\n"}}, "42", 4, ""},
		{"пустой вывод — неверный ответ", runResult{Status: gjAccepted}, "42", 4, ""},
		{"превышено время", runResult{Status: gjTimeLimit, ExitStatus: 9}, "42", 5, "Time limit exceeded"},
		{"превышена память", runResult{Status: gjMemoryLimit}, "42", 12, "Memory limit exceeded"},
		{"ненулевой код выхода", runResult{Status: gjNonZeroExit, ExitStatus: 1, Files: map[string]string{"stderr": "Traceback"}}, "42", 11, "Exited with error status 1"},
		{"SIGSEGV", runResult{Status: gjSignalled, ExitStatus: 11}, "42", 7, "Caught fatal signal 11"},
		{"SIGFPE", runResult{Status: gjSignalled, ExitStatus: 8}, "42", 9, "Caught fatal signal 8"},
		{"SIGABRT", runResult{Status: gjSignalled, ExitStatus: 6}, "42", 10, "Caught fatal signal 6"},
		{"слишком много вывода", runResult{Status: gjOutputLimit}, "42", 8, "Output limit exceeded"},
		{"сбой движка", runResult{Status: gjInternalError, Error: "execve: no such file"}, "42", 13, "execve: no such file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, e := newFake(t)
			f.run = func(cmd) runResult { return tt.res }
			res := submit(t, e, judgedomain.SubmitRequest{SourceCode: "print(42)", LanguageID: 71, ExpectedOutput: tt.expected})
			if res.Status.ID != tt.wantID {
				t.Errorf("статус = %+v, ожидали %d", res.Status, tt.wantID)
			}
			if tt.wantMsg != "" && deref(res.Message) != tt.wantMsg {
				t.Errorf("message = %q, ожидали %q", deref(res.Message), tt.wantMsg)
			}
		})
	}
}

func TestRunTimeAndMemoryInJudge0Units(t *testing.T) {
	f, e := newFake(t)
	f.run = func(cmd) runResult {
		return runResult{Status: gjAccepted, Time: uint64(12345 * time.Microsecond), Memory: 9 << 20, Files: map[string]string{"stdout": "1", "stderr": "warn"}}
	}
	res := submit(t, e, judgedomain.SubmitRequest{SourceCode: "print(1)", LanguageID: 71, ExpectedOutput: "1"})
	if deref(res.Time) != "0.012" {
		t.Errorf("time = %q, ожидали 0.012 (секунды)", deref(res.Time))
	}
	if res.Memory == nil || *res.Memory != 9*1024 {
		t.Errorf("memory = %v, ожидали %d КБ", res.Memory, 9*1024)
	}
	if deref(res.Stderr) != "warn" {
		t.Errorf("stderr = %q", deref(res.Stderr))
	}
}

func TestCyrillicRoundTrip(t *testing.T) {
	f, e := newFake(t)
	f.run = func(c cmd) runResult {
		in := *c.Files[0].Content
		r := []rune(strings.TrimRight(in, "\n"))
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}
		return runResult{Status: gjAccepted, Files: map[string]string{"stdout": string(r) + "\n"}}
	}
	res := submit(t, e, judgedomain.SubmitRequest{
		SourceCode:     "print(input()[::-1])  # переворот",
		LanguageID:     71,
		Stdin:          "Привет, мир!\n",
		ExpectedOutput: "!рим ,тевирП",
	})
	if res.Status.ID != 3 {
		t.Fatalf("статус = %+v, stdout = %q", res.Status, deref(res.Stdout))
	}
	if deref(res.Stdout) != "!рим ,тевирП\n" {
		t.Errorf("stdout = %q", deref(res.Stdout))
	}
	if got := *f.lastRun().CopyIn["script.py"].Content; got != "print(input()[::-1])  # переворот" {
		t.Errorf("исходник дошёл как %q", got)
	}
}

func TestRunLimits(t *testing.T) {
	f, e := newFake(t)
	limit := 2.0
	submit(t, e, judgedomain.SubmitRequest{SourceCode: "class Main {}", LanguageID: 62, CPUTimeLimit: &limit})
	c := f.lastRun()
	if c.CPULimit != uint64(2*time.Second) || c.ClockLimit != uint64(6*time.Second) {
		t.Errorf("cpu/clock = %v/%v, ожидали 2s/6s", time.Duration(c.CPULimit), time.Duration(c.ClockLimit))
	}
	if c.MemoryLimit != 512<<20 || c.ProcLimit != 128 {
		t.Errorf("память/процессы Java = %d/%d", c.MemoryLimit, c.ProcLimit)
	}
	if c.CopyIn["main.jar"].FileID == nil {
		t.Errorf("запуск Java без артефакта сборки: %+v", c.CopyIn)
	}

	huge := 100.0
	submit(t, e, judgedomain.SubmitRequest{SourceCode: "print(1)", LanguageID: 71, CPUTimeLimit: &huge})
	c = f.lastRun()
	if c.CPULimit != uint64(maxCPULimit) || c.MemoryLimit != defaultMemory || c.StackLimit != defaultStack {
		t.Errorf("лимиты Python = cpu %v, память %d, стек %d", time.Duration(c.CPULimit), c.MemoryLimit, c.StackLimit)
	}

	submit(t, e, judgedomain.SubmitRequest{SourceCode: "print(1)", LanguageID: 71})
	if c = f.lastRun(); c.CPULimit != uint64(defaultCPULimit) {
		t.Errorf("cpu без лимита задачи = %v, ожидали %v", time.Duration(c.CPULimit), defaultCPULimit)
	}
}

func TestUnknownLanguage(t *testing.T) {
	_, e := newFake(t)
	if _, err := e.Submit(t.Context(), judgedomain.SubmitRequest{SourceCode: "x", LanguageID: 999}); err == nil {
		t.Fatal("ожидали ошибку для неизвестного языка")
	}
}

func TestCompiledOnceAndReused(t *testing.T) {
	f, e := newFake(t)
	for range 3 {
		submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54})
	}
	if f.compileCount() != 1 || f.runCount() != 3 {
		t.Fatalf("сборок/запусков = %d/%d, ожидали 1/3", f.compileCount(), f.runCount())
	}
	if id := *f.lastRun().CopyIn["main"].FileID; id != "file-1" {
		t.Errorf("запуск с артефактом %q, ожидали file-1", id)
	}
	// Тот же код на другом языке и другой код — отдельные сборки.
	submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 50})
	submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource + " ", LanguageID: 54})
	if f.compileCount() != 3 {
		t.Errorf("сборок = %d, ожидали 3", f.compileCount())
	}
}

func TestCacheEvictionDeletesArtifact(t *testing.T) {
	f, e := newFake(t)
	now := time.Now()
	e.cache.now = func() time.Time { return now }

	submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54})
	if len(f.deletedIDs()) != 0 {
		t.Fatalf("артефакт удалён раньше времени: %v", f.deletedIDs())
	}

	now = now.Add(cacheTTL + time.Second)
	// Любой следующий запрос выметает просроченное.
	submit(t, e, judgedomain.SubmitRequest{SourceCode: "другой", LanguageID: 54})
	if got := f.deletedIDs(); len(got) != 1 || got[0] != "file-1" {
		t.Fatalf("удалены %v, ожидали [file-1]", got)
	}
	// Вытесненный код собирается заново.
	submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54})
	if f.compileCount() != 3 {
		t.Errorf("сборок = %d, ожидали 3", f.compileCount())
	}
}

func TestCacheCapacityEvictsLeastRecentlyUsed(t *testing.T) {
	f, e := newFake(t)
	e.cache.max = 2
	now := time.Now()
	e.cache.now = func() time.Time { now = now.Add(time.Second); return now }

	for i := range 3 {
		submit(t, e, judgedomain.SubmitRequest{SourceCode: fmt.Sprint(i), LanguageID: 54})
	}
	if got := f.deletedIDs(); len(got) != 1 || got[0] != "file-1" {
		t.Fatalf("удалены %v, ожидали самый старый [file-1]", got)
	}
}

func TestConcurrentIdenticalCompilesShareOneBuild(t *testing.T) {
	f, e := newFake(t)
	release := make(chan struct{})
	var inCompile atomic.Int32
	f.compile = func(c cmd) runResult {
		inCompile.Add(1)
		<-release
		return runResult{Status: gjAccepted, FileIDs: map[string]string{"main": "shared"}}
	}

	const n = 8
	var wg sync.WaitGroup
	results := make([]*judgedomain.Result, n)
	for i := range n {
		wg.Go(func() {
			results[i] = submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54})
		})
	}
	// Ждём, пока первая сборка начнётся, и даём остальным дойти до кэша.
	for inCompile.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if f.compileCount() != 1 {
		t.Errorf("сборок = %d, ожидали одну на %d одновременных запросов", f.compileCount(), n)
	}
	if f.runCount() != n {
		t.Errorf("запусков = %d, ожидали %d", f.runCount(), n)
	}
	for i, r := range results {
		if r == nil || r.Status.ID != 3 {
			t.Errorf("результат %d = %+v", i, r)
		}
	}
}

func TestLostArtifactIsRebuilt(t *testing.T) {
	f, e := newFake(t)
	var failed atomic.Bool
	f.run = func(c cmd) runResult {
		if !failed.Swap(true) {
			return runResult{Status: gjFileError, Error: "file not found"}
		}
		return runResult{Status: gjAccepted, Files: map[string]string{"stdout": "ok"}}
	}
	res := submit(t, e, judgedomain.SubmitRequest{SourceCode: cppSource, LanguageID: 54, ExpectedOutput: "ok"})
	if res.Status.ID != 3 {
		t.Fatalf("статус = %+v", res.Status)
	}
	if f.compileCount() != 2 {
		t.Errorf("сборок = %d, ожидали пересборку после пропажи артефакта", f.compileCount())
	}
	if id := *f.lastRun().CopyIn["main"].FileID; id != "file-2" {
		t.Errorf("второй запуск с артефактом %q, ожидали file-2", id)
	}
}

func TestGoJudgeUnavailable(t *testing.T) {
	e := New("http://127.0.0.1:1")
	if _, err := e.Submit(t.Context(), judgedomain.SubmitRequest{SourceCode: "print(1)", LanguageID: 71}); err == nil {
		t.Fatal("ожидали ошибку, когда go-judge недоступен")
	}
}
