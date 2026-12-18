package orchestratorclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJudgeSubmit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/judge/submit", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("метод = %s, ожидали POST", r.Method)
		}
		var req JudgeSubmitRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("разбор тела запроса: %v", err)
		}
		if req.LanguageID != 71 {
			t.Errorf("language_id = %d, ожидали 71", req.LanguageID)
		}
		w.Header().Set("Content-Type", "application/json")
		msg := "все тесты пройдены"
		_ = json.NewEncoder(w).Encode(JudgeResult{
			Stdout: &msg,
			Status: JudgeStatus{ID: 3, Description: "Accepted"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL)
	result, err := c.JudgeSubmit(t.Context(), JudgeSubmitRequest{SourceCode: "print(1)", LanguageID: 71})
	if err != nil {
		t.Fatalf("JudgeSubmit() вернул ошибку: %v", err)
	}
	if result.Status.Description != "Accepted" {
		t.Errorf("Status.Description = %q, ожидали Accepted", result.Status.Description)
	}
}

func TestSandboxLifecycle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/sandboxes", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["task_id"] != "task-42" {
			t.Errorf("task_id = %v, ожидали task-42", body["task_id"])
		}
		if body["ttl_minutes"] != float64(30) {
			t.Errorf("ttl_minutes = %v, ожидали 30", body["ttl_minutes"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(SandboxInfo{ID: "sbx-1", Status: "running"})
	})
	mux.HandleFunc("/sandboxes/sbx-1", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(SandboxInfo{ID: "sbx-1", Status: "running"})
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("неожиданный метод %s на /sandboxes/sbx-1", r.Method)
		}
	})
	mux.HandleFunc("/sandboxes/sbx-1/exec", func(w http.ResponseWriter, r *http.Request) {
		var req SandboxExecRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Cmd) == 0 || req.Cmd[0] != "bash" {
			t.Errorf("cmd = %v, ожидали начинающийся с bash", req.Cmd)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(SandboxExecResult{Output: "ok", ExitCode: 0})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL)

	created, err := c.SandboxCreate(t.Context(), "task-42", 30*time.Minute)
	if err != nil {
		t.Fatalf("SandboxCreate() вернул ошибку: %v", err)
	}
	if created.ID != "sbx-1" {
		t.Errorf("ID = %q, ожидали sbx-1", created.ID)
	}

	status, err := c.SandboxStatus(t.Context(), "sbx-1")
	if err != nil {
		t.Fatalf("SandboxStatus() вернул ошибку: %v", err)
	}
	if status.Status != "running" {
		t.Errorf("Status = %q, ожидали running", status.Status)
	}

	execResult, err := c.SandboxExec(t.Context(), "sbx-1", SandboxExecRequest{Cmd: []string{"bash", "-c", "echo ok"}})
	if err != nil {
		t.Fatalf("SandboxExec() вернул ошибку: %v", err)
	}
	if execResult.ExitCode != 0 || execResult.Output != "ok" {
		t.Errorf("execResult = %+v, ожидали ExitCode=0 Output=ok", execResult)
	}

	if err := c.SandboxDestroy(t.Context(), "sbx-1"); err != nil {
		t.Fatalf("SandboxDestroy() вернул ошибку: %v", err)
	}
}

func TestDoReturnsErrorOnNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL)
	_, err := c.SandboxStatus(t.Context(), "does-not-exist")
	if err == nil {
		t.Fatal("ожидали ошибку на статус 500 от orchestrator")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("ошибка %q не упоминает код статуса", err.Error())
	}
}

func TestDoReturnsErrorOnMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("не json"))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL)
	_, err := c.SandboxStatus(t.Context(), "sbx-1")
	if err == nil {
		t.Fatal("ожидали ошибку разбора невалидного JSON")
	}
}
