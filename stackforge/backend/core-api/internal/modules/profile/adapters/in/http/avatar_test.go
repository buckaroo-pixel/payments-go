package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
)

func avatarRouter() http.Handler {
	r := chi.NewRouter()
	registerAvatarRoutes(r, nil, avatar.NewRenderer(avatar.Kabuto(), 16))
	return r
}

// Предпросмотр: формат по расширению, ETag и 304 на повтор, неизвестный
// вариант — 400.
func TestAvatarPreview(t *testing.T) {
	h := avatarRouter()
	const q = "?background=sky&helmet=crimson&lower=none&crest=kuwagata"

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/avatar/preview.svg"+q, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(rec.Body.String(), "<svg") {
		t.Fatalf("svg: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	etag := rec.Header().Get("ETag")
	if etag == "" || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("заголовки кэша: %v", rec.Header())
	}

	req := httptest.NewRequest(http.MethodGet, "/avatar/preview.svg"+q, nil)
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("повтор с ETag: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/avatar/preview.png"+q+"&scale=2", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("png: %d", rec.Code)
	}

	for _, bad := range []string{
		"/avatar/preview.svg?background=sky&helmet=purple&lower=none&crest=none",
		"/avatar/preview.svg?background=sky&helmet=crimson&lower=wings&crest=none",
	} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, ожидали 400", bad, rec.Code)
		}
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/avatar/preview.gif"+q, nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("gif: %d, ожидали 404", rec.Code)
	}
}

// Каталог: слоты в порядке слоёв, у каждого варианта подпись, запреты —
// массивом (не null).
func TestAvatarCatalog(t *testing.T) {
	rec := httptest.NewRecorder()
	avatarRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/avatar/catalog", nil))
	var got catalogDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, s := range got.Slots {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "background,helmet,lower,crest" || got.Forbid == nil {
		t.Fatalf("каталог: %s", rec.Body.String())
	}
}
