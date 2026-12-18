package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var phonePattern = regexp.MustCompile(`^\+7[0-9]{10}$`)
var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

func normalizePhone(phone string) string {
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(phone)
	if len(phone) == 11 && phone[0] == '8' {
		return "+7" + phone[1:]
	}
	return phone
}

func (a *app) issuePhoneCode(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	var body struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		problem(w, 400, "expected phone")
		return
	}
	phone := normalizePhone(body.Phone)
	if !phonePattern.MatchString(phone) {
		problem(w, 400, "invalid phone")
		return
	}
	gateway := os.Getenv("SMS_GATEWAY_URL")
	if gateway == "" && os.Getenv("DEMO_PHONE_CODES") != "1" {
		problem(w, 503, "phone verification unavailable")
		return
	}
	allowed, err := a.redis.SetNX(ctx, "phone-code-limit:"+phone, "1", time.Minute).Result()
	if err != nil {
		a.internal(w, err)
		return
	}
	if !allowed {
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "try again in one minute")
		return
	}
	number, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		a.internal(w, err)
		return
	}
	code, challenge := fmt.Sprintf("%06d", number.Int64()), id()
	key := "phone-code:" + challenge
	_, err = a.redis.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, key, "phone", phone, "code", code, "attempts", 0)
		pipe.Expire(ctx, key, 5*time.Minute)
		return nil
	})
	if err != nil {
		a.internal(w, err)
		return
	}
	result := map[string]string{"id": challenge}
	if gateway == "" {
		result["demo_code"] = code
	} else if err := sendPhoneCode(ctx, gateway, phone, code); err != nil {
		a.redis.Del(ctx, key)
		a.internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, result)
}

func sendPhoneCode(ctx context.Context, gateway, phone, code string) error {
	body, err := json.Marshal(map[string]string{"phone": phone, "code": code})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway, bytes.NewReader(body))
	if err != nil || req.URL.Scheme != "https" {
		return errors.New("SMS_GATEWAY_URL must be an HTTPS URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("SMS_GATEWAY_TOKEN"))
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("SMS gateway unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SMS gateway HTTP %d", resp.StatusCode)
	}
	return nil
}

func (a *app) verifyPhoneCode(ctx context.Context, challenge, phone, code string) (bool, error) {
	if len(challenge) != 32 || !phonePattern.MatchString(phone) || !codePattern.MatchString(code) {
		return false, nil
	}
	const verify = `
		if redis.call('HGET', KEYS[1], 'phone') ~= ARGV[1] then return 0 end
		if redis.call('HGET', KEYS[1], 'code') == ARGV[2] then
			redis.call('DEL', KEYS[1])
			return 1
		end
		if redis.call('HINCRBY', KEYS[1], 'attempts', 1) >= 5 then redis.call('DEL', KEYS[1]) end
		return 0
	`
	result, err := a.redis.Eval(ctx, verify, []string{"phone-code:" + challenge}, phone, code).Int()
	return result == 1, err
}
