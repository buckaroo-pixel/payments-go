package command

import (
	"context"
	"testing"

	groupsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/groups/application/port"
)

type fakeCourseReader struct {
	course *groupsport.Course
	err    error
}

func (f *fakeCourseReader) Get(context.Context, int64) (*groupsport.Course, error) {
	return f.course, f.err
}

// TestCreateRejectsArchivedCourse — новый поток нельзя завести на архивном
// курсе (см. Волна 2, Блок 2); уже идущие потоки архивация не трогает, это
// правило только про создание нового. Проверяется без tx/repo — отказ
// наступает раньше, чем Create успевает их коснуться.
func TestCreateRejectsArchivedCourse(t *testing.T) {
	s := &Service{courses: &fakeCourseReader{course: &groupsport.Course{ID: 1, Title: "Python", State: "archived"}}}
	if _, err := s.Create(context.Background(), "поток", "МГТУ", "2026", 1, 2); err == nil {
		t.Error("Create() на архивном курсе должен вернуть ошибку")
	}
}
