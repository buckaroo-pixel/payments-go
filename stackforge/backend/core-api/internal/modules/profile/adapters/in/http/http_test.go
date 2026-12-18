package http

import (
	"encoding/json"
	"testing"
	"time"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/avatar"
)

// Контракт /me: плоские поля пользователя + roles + rank + duel_rating +
// опциональный dan.
func TestMeResponseJSONContract(t *testing.T) {
	raw, err := json.Marshal(meResponse{
		userDTO:    userDTO{ID: 1, Email: "a@b.c", CreatedAt: time.Unix(0, 0).UTC(), UpdatedAt: time.Unix(0, 0).UTC()},
		Roles:      []string{"student"},
		Rank:       rankDTO{Kyu: 9, Points: 5, Virtue: "v"},
		DuelRating: 1200,
		DuelWins:   3,
		DuelLosses: 1,
		Dan:        &danDTO{Dan: 2, Virtue: "Makoto II"},
		Avatar:     avatarDTO{Choice: avatar.Choice{Background: "sky", Helmet: "crimson", Lower: "none", Crest: "none"}, Belt: "makoto"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "email", "email_verified", "role", "nickname", "first_name", "last_name", "display_name", "created_at", "updated_at", "roles", "rank", "duel_rating", "duel_wins", "duel_losses", "dan", "avatar"} {
		if _, ok := got[key]; !ok {
			t.Errorf("в ответе /me нет поля %q: %s", key, raw)
		}
	}
	rank := got["rank"].(map[string]any)
	for _, key := range []string{"kyu", "points", "virtue"} {
		if _, ok := rank[key]; !ok {
			t.Errorf("в rank нет поля %q", key)
		}
	}
	if _, ok := rank["next_threshold"]; ok {
		t.Error("next_threshold с нулём должен опускаться (omitempty)")
	}
	dan := got["dan"].(map[string]any)
	for _, key := range []string{"dan", "virtue"} {
		if _, ok := dan[key]; !ok {
			t.Errorf("в dan нет поля %q", key)
		}
	}
}

// Без дана (ниже 1-го дана) поле dan должно отсутствовать целиком, а не
// приходить как null — фронтенд проверяет именно наличие поля.
func TestMeResponseJSONContractNoDan(t *testing.T) {
	raw, err := json.Marshal(meResponse{
		userDTO: userDTO{ID: 1, Email: "a@b.c"},
		Rank:    rankDTO{Kyu: 9, Points: 5, Virtue: "v"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["dan"]; ok {
		t.Error("dan должен отсутствовать в ответе, если пользователь ещё не получил дан")
	}
}
