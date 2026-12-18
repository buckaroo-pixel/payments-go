package crm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
)

func TestSubmitLead(t *testing.T) {
	var got map[string]string
	status := http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/leads" || r.Header.Get("X-Api-Key") != "key-1" {
			t.Errorf("запрос: %s ключ=%q", r.URL.Path, r.Header.Get("X-Api-Key"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		if status == http.StatusCreated {
			_, _ = w.Write([]byte(`{"dealId":"d_1","contactId":"c_1"}`))
		} else {
			_, _ = w.Write([]byte(`{"code":"crm_invalid_input"}`))
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/", "key-1")
	lead := demorequestsport.Lead{FullName: "Анна Петрова", Email: "anna@bmstu.ru", Company: "МГТУ", Message: "демо", PageURL: "https://stage.stackforge.su/"}

	deal, contact, err := c.SubmitLead(context.Background(), lead)
	if err != nil || deal != "d_1" || contact != "c_1" {
		t.Fatalf("201: deal=%q contact=%q err=%v", deal, contact, err)
	}
	if got["fullName"] != "Анна Петрова" || got["company"] != "МГТУ" || got["email"] != "anna@bmstu.ru" {
		t.Errorf("тело запроса: %v", got)
	}
	if _, ok := got["phone"]; ok {
		t.Error("пустой телефон не должен уходить в CRM")
	}

	for code, rejected := range map[int]bool{400: true, 401: true, 409: true, 422: true, 429: false, 500: false, 503: false} {
		status = code
		_, _, err := c.SubmitLead(context.Background(), lead)
		if err == nil || errors.Is(err, demorequestsport.ErrCRMRejected) != rejected {
			t.Errorf("%d: err=%v, окончательный отказ=%v", code, err, rejected)
		}
	}
}

func TestNewNotConfigured(t *testing.T) {
	if New("", "k") != nil || New("https://crm", "") != nil {
		t.Error("без адреса или ключа клиент должен быть nil (отправка выключена)")
	}
}
