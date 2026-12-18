package http

import (
	"bytes"
	"strings"
	"testing"
	"time"

	groupsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/query"
	groupsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/domain"
)

func TestWriteJournalCSV(t *testing.T) {
	lesson := int64(1)
	passedAt := time.Date(2026, 9, 12, 22, 30, 0, 0, time.UTC) // в Москве уже 13-е
	j := groupsdomain.BuildJournal(
		[]groupsdomain.JournalLesson{{ID: 1, Title: "Циклы"}},
		[]groupsdomain.JournalTask{{ID: 10, Title: "FizzBuzz", LessonID: &lesson, Points: 2}, {ID: 11, Title: "Сумма", LessonID: &lesson, Points: 3}},
		[]groupsdomain.Student{{UserID: 1, Nickname: "ivan", FirstName: "Иван", LastName: "Егоров"}, {UserID: 2, Nickname: "zed"}},
		[]groupsdomain.CellInput{
			{UserID: 1, TaskID: 10, Attempts: 2, AttemptsToPass: 2, FirstAttemptAt: passedAt, FirstPassedAt: &passedAt},
			{UserID: 1, TaskID: 11, Attempts: 3, FirstAttemptAt: passedAt},
			{UserID: 2, TaskID: 10, Attempts: 1, FirstAttemptAt: passedAt, InReview: true},
		},
		map[int64]int{1: 50}, nil, time.Time{},
	)
	v := &groupsquery.JournalView{
		Group:       groupsdomain.Hydrate(7, "ИВТ-21", "МГТУ", "осень 2026", 3, 1, time.Now()),
		CourseTitle: "Python",
		Journal:     j,
	}
	msk, _ := time.LoadLocation("Europe/Moscow")
	var buf bytes.Buffer
	if err := writeJournalCSV(&buf, v, time.Date(2026, 10, 1, 12, 0, 0, 0, msk), msk); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []string{
		"Ведомость;МГТУ · ИВТ-21 · осень 2026;Курс: Python;Выгружено: 01.10.2026 12:00",
		"",
		"№;Студент;Ник;Циклы / FizzBuzz (2 очк.);Циклы / Сумма (3 очк.);Решено (из 2);Очки (из 5);Прогресс, %",
		"1;Егоров Иван;ivan;зачтено 13.09.2026;не зачтено (3 попытки);1;2;50",
		"2;;zed;на проверке;;0;0;0",
	}
	if len(lines) != len(want) {
		t.Fatalf("строк %d, want %d:\n%s", len(lines), len(want), buf.String())
	}
	for i := range want {
		if strings.TrimRight(lines[i], "\r") != want[i] {
			t.Errorf("строка %d:\n got %q\nwant %q", i, lines[i], want[i])
		}
	}
}
