package domain

import (
	"strings"
	"testing"
	"time"
)

func TestHashPasswordAndPasswordMatches(t *testing.T) {
	hash, err := HashPassword("supersecret1")
	if err != nil {
		t.Fatalf("HashPassword() вернул ошибку: %v", err)
	}
	if hash == "supersecret1" {
		t.Fatal("HashPassword() вернул пароль как есть, не хеш")
	}

	u := &User{passwordHash: hash}
	if !u.PasswordMatches("supersecret1") {
		t.Error("PasswordMatches() должен быть true для верного пароля")
	}
	if u.PasswordMatches("wrong-password") {
		t.Error("PasswordMatches() должен быть false для неверного пароля")
	}
}

func TestHashPasswordProducesDifferentHashesForSamePassword(t *testing.T) {
	a, err := HashPassword("supersecret1")
	if err != nil {
		t.Fatalf("HashPassword() вернул ошибку: %v", err)
	}
	b, err := HashPassword("supersecret1")
	if err != nil {
		t.Fatalf("HashPassword() вернул ошибку: %v", err)
	}
	// bcrypt подмешивает случайную соль — два хеша одного пароля не должны
	// совпадать, иначе соль не работает.
	if a == b {
		t.Error("два вызова HashPassword() с одним паролем дали одинаковый хеш")
	}
}

func TestDefaultNickname(t *testing.T) {
	cases := map[string]string{
		"student@example.com":                      "student",
		"Jane.Doe+test@x.com":                      "janedoetest",
		"@example.com":                             "voin_",
		"ab@example.com":                           "voin_ab",
		"student_42@example.com":                   "student_42",
		"aaaaaaaaaabbbbbbbbbbccccccccccdddd@x.com": "aaaaaaaaaabbbbbbbbbbcccccc",
	}
	for email, want := range cases {
		if got := DefaultNickname(email); got != want {
			t.Errorf("DefaultNickname(%q) = %q, ожидали %q", email, got, want)
		}
	}
}

// Ник по умолчанию из пустой локальной части — "voin_" — короче трёх
// символов быть не может и проходит правило.
func TestDefaultNicknameAlwaysValid(t *testing.T) {
	for _, email := range []string{"@x.com", "a@x.com", "Jane.Doe+t@x.com", "аня@x.com"} {
		if err := ValidateNickname(DefaultNickname(email)); err != nil {
			t.Errorf("DefaultNickname(%q) = %q не проходит правило: %v", email, DefaultNickname(email), err)
		}
	}
}

func TestValidateNickname(t *testing.T) {
	ok := []string{"demo_student", "Анна", "n1kolay", "a.b-c", "abc", "abcdefghijabcdefghijabcdefghij12"}
	bad := []string{"", "ab", "with space", "me@mail", "abcdefghijabcdefghijabcdefghij123", "эмодзи🙂"}
	for _, n := range ok {
		if err := ValidateNickname(n); err != nil {
			t.Errorf("ValidateNickname(%q) = %v, ожидали nil", n, err)
		}
	}
	for _, n := range bad {
		if err := ValidateNickname(n); err == nil {
			t.Errorf("ValidateNickname(%q) = nil, ожидали ошибку", n)
		}
	}
}

func TestNicknameWithSuffix(t *testing.T) {
	if got := NicknameWithSuffix("student", 4821); got != "student_4821" {
		t.Errorf("NicknameWithSuffix = %q", got)
	}
	long := "abcdefghijabcdefghijabcdefghij12"
	if got := NicknameWithSuffix(long, 4821); len([]rune(got)) != 32 || ValidateNickname(got) != nil {
		t.Errorf("NicknameWithSuffix(длинный) = %q — должен уложиться в 32 и пройти правило", got)
	}
}

// Прежний ник, заведённый до правила, можно не трогать при правке имени;
// новый — только по правилу.
func TestUpdateProfileNicknameRule(t *testing.T) {
	u := &User{nickname: "old nick"}
	if err := u.UpdateProfile(time.Now(), "old nick", "Имя", "Фамилия"); err != nil {
		t.Errorf("прежний ник не должен проверяться повторно: %v", err)
	}
	if err := u.UpdateProfile(time.Now(), "new@nick", "Имя", "Фамилия"); err == nil {
		t.Error("ник с '@' должен отклоняться")
	}
}

func TestSetBio(t *testing.T) {
	u := Hydrate(1, "u@x.test", "", false, RoleStudent, "u", "", "", "", time.Now(), time.Now())
	if err := u.SetBio("\r\n  Пишу на **Go**\r\n\r\n\r\n\r\n- и Python  \n"); err != nil {
		t.Fatalf("SetBio: %v", err)
	}
	if u.Bio() != "Пишу на **Go**\n\n- и Python" {
		t.Errorf("Bio() = %q, ожидали нормализованные переводы строк и один пустой абзац между блоками", u.Bio())
	}
	if err := u.SetBio(strings.Repeat("я", MaxBioLength)); err != nil {
		t.Errorf("ровно %d символов кириллицей — допустимо: %v", MaxBioLength, err)
	}
	if err := u.SetBio(strings.Repeat("я", MaxBioLength+1)); err == nil {
		t.Errorf("больше %d символов должно отклоняться", MaxBioLength)
	}
}

// Имя и фамилия обязательны: пустые или из одних пробелов отклоняются, лишние
// пробелы по краям обрезаются.
func TestNameRequired(t *testing.T) {
	u := &User{nickname: "neo"}
	for _, c := range [][2]string{{"", "Иванов"}, {"Иван", ""}, {"  ", "Иванов"}, {"Иван", "   "}} {
		if err := u.UpdateProfile(time.Now(), "neo", c[0], c[1]); err == nil {
			t.Errorf("UpdateProfile(%q, %q) должен отклоняться", c[0], c[1])
		}
		if err := u.SetName(c[0], c[1]); err == nil {
			t.Errorf("SetName(%q, %q) должен отклоняться", c[0], c[1])
		}
	}
	if err := u.SetName("  Иван ", " Иванов  "); err != nil {
		t.Fatal(err)
	}
	if u.FirstName() != "Иван" || u.LastName() != "Иванов" {
		t.Errorf("имя не обрезано: %q %q", u.FirstName(), u.LastName())
	}
	long := strings.Repeat("я", 65)
	if err := u.SetName(long, "Иванов"); err == nil {
		t.Error("слишком длинное имя должно отклоняться")
	}
}

// Ник меняется раз в 30 дней: первая смена свободна, повторная до срока — 409,
// после срока — снова можно; правка имени срок не трогает.
func TestNicknameChangeLimit(t *testing.T) {
	now := time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
	u := &User{nickname: "neo"}
	if err := u.UpdateProfile(now, "trinity", "Имя", "Фамилия"); err != nil {
		t.Fatalf("первая смена должна быть свободной: %v", err)
	}
	if err := u.UpdateProfile(now.Add(24*time.Hour), "trinity", "Другое", "Фамилия"); err != nil {
		t.Fatalf("правка имени без смены ника не ограничивается: %v", err)
	}
	if err := u.UpdateProfile(now.Add(24*time.Hour), "morpheus", "Имя", "Фамилия"); err == nil {
		t.Fatal("вторая смена за сутки должна отклоняться")
	}
	if next := u.NicknameChangeableAt(now.Add(24 * time.Hour)); next == nil || !next.Equal(now.Add(NicknameChangeInterval)) {
		t.Fatalf("NicknameChangeableAt = %v", next)
	}
	if err := u.UpdateProfile(now.Add(NicknameChangeInterval), "morpheus", "Имя", "Фамилия"); err != nil {
		t.Fatalf("через 30 дней смена снова доступна: %v", err)
	}
}

func TestRandomNicknameValid(t *testing.T) {
	i := 0
	for range 50 {
		n := RandomNickname(func(n int) int { i++; return i % n })
		if err := ValidateNickname(n); err != nil {
			t.Fatalf("%q: %v", n, err)
		}
	}
}
