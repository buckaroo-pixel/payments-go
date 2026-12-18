// Package crm — клиент WayCRM: POST /api/v1/leads (заявки с сайта).
// Ключ с правом leads:write живёт только на сервере (CRM_API_KEY), в
// браузер не попадает. CRM сама находит или создаёт контакт и всегда
// создаёт новую сделку — за однократность отвечает вызывающий
// (command.SendToCRM по сохранённому ID сделки).
package crm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	demorequestsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/demorequests/application/port"
)

// Лимиты полей WayCRM — длиннее обрезаем сами, чтобы не получить отказ.
const (
	maxFullName = 200
	maxPhone    = 40
	maxEmail    = 320
	maxCompany  = 200
	maxMessage  = 5000
	maxPageURL  = 2048
)

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// New — nil, если CRM не настроена: сервис трактует это как «отправка
// выключена» (ErrCRMNotConfigured), а не как ошибку.
func New(baseURL, apiKey string) *Client {
	if baseURL == "" || apiKey == "" {
		return nil
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: &http.Client{Timeout: 15 * time.Second}}
}

var _ demorequestsport.CRMClient = (*Client)(nil)

type leadRequest struct {
	FullName string `json:"fullName"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Company  string `json:"company,omitempty"`
	Message  string `json:"message,omitempty"`
	PageURL  string `json:"pageUrl,omitempty"`
}

type leadResponse struct {
	DealID    string `json:"dealId"`
	ContactID string `json:"contactId"`
}

func (c *Client) SubmitLead(ctx context.Context, lead demorequestsport.Lead) (string, string, error) {
	body, err := json.Marshal(leadRequest{
		FullName: cut(lead.FullName, maxFullName),
		Phone:    cut(lead.Phone, maxPhone),
		Email:    cut(lead.Email, maxEmail),
		Company:  cut(lead.Company, maxCompany),
		Message:  cut(lead.Message, maxMessage),
		PageURL:  cut(lead.PageURL, maxPageURL),
	})
	if err != nil {
		return "", "", fmt.Errorf("сборка лида: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/v1/leads", bytes.NewReader(body))
	if err != nil {
		return "", "", fmt.Errorf("запрос в CRM: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", c.apiKey)

	res, err := c.http.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("CRM недоступна: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))

	if res.StatusCode == http.StatusCreated || res.StatusCode == http.StatusOK {
		var out leadResponse
		if err := json.Unmarshal(raw, &out); err != nil || out.DealID == "" {
			return "", "", fmt.Errorf("CRM ответила %d без dealId: %s", res.StatusCode, snippet(raw))
		}
		return out.DealID, out.ContactID, nil
	}
	// 429 и 5xx — временные: повторит брокер или админ. Остальные 4xx
	// (ключ, права, замороженное пространство, данные) повтор не исправит.
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return "", "", fmt.Errorf("CRM ответила %d: %s", res.StatusCode, snippet(raw))
	}
	return "", "", fmt.Errorf("%w: %d %s", demorequestsport.ErrCRMRejected, res.StatusCode, snippet(raw))
}

func cut(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

// snippet — короткий фрагмент ответа для текста ошибки (видит админ).
func snippet(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}
