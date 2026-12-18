package domain

import "testing"

func TestResolveLanguage(t *testing.T) {
	ptr := func(v int) *int { return &v }
	cases := []struct {
		name      string
		task      int
		requested *int
		want      int
		wantErr   bool
	}{
		{"без языка — язык задачи", 71, nil, 71, false},
		{"язык задачи вне белого списка", 999, ptr(999), 999, false},
		{"из белого списка", 71, ptr(62), 62, false},
		{"не из белого списка", 71, ptr(999), 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ResolveLanguage(c.task, c.requested)
			if (err != nil) != c.wantErr {
				t.Fatalf("ошибка %v, ожидали ошибку=%v", err, c.wantErr)
			}
			if got != c.want {
				t.Fatalf("язык %d, ожидали %d", got, c.want)
			}
		})
	}
}

func TestLanguagesForPutsTaskLanguageFirstOnce(t *testing.T) {
	list := LanguagesFor(62)
	if list[0].ID != 62 || list[0].Name != "Java" {
		t.Fatalf("первым должен идти язык задачи, получили %+v", list[0])
	}
	if len(list) != len(Languages) {
		t.Fatalf("язык задачи из белого списка не должен повторяться: %d языков", len(list))
	}

	custom := LanguagesFor(999)
	if custom[0].ID != 999 || len(custom) != len(Languages)+1 {
		t.Fatalf("язык задачи вне белого списка идёт первым сверх списка, получили %+v", custom)
	}
}
