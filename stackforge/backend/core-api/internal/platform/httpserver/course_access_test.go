package httpserver

import "testing"

// Гейт содержимого курса срабатывает ровно на путях с материалами и не
// трогает остальное (каталог, теги, свои сабмиты, действия преподавателя).
func TestCourseAccessPaths(t *testing.T) {
	gated := []string{
		"/tasks/5", "/tasks/5/test-cases", "/tasks/5/comments", "/tasks/5/reaction",
		"/tasks/5/submissions/code", "/tasks/5/submissions/check", "/tasks/5/submissions/manual", "/tasks/5/sandbox",
	}
	for _, p := range gated {
		if !taskPathRe.MatchString(p) {
			t.Errorf("%s должен проходить через гейт", p)
		}
	}
	open := []string{
		"/tasks", "/tasks/tags", "/tasks/5/similar", "/tasks/5/languages", "/tasks/5/submissions/mine",
		"/tasks/5/submissions", "/tasks/5/verify", "/tasks/abc", "/tasks/5/test-cases/../x",
	}
	for _, p := range open {
		if taskPathRe.MatchString(p) {
			t.Errorf("%s не должен проходить через гейт", p)
		}
	}
	if !lessonPathRe.MatchString("/lessons/7") || lessonPathRe.MatchString("/lessons/7/x") {
		t.Error("lessonPathRe")
	}
	if !courseTasksPathRe.MatchString("/courses/3/tasks") || courseTasksPathRe.MatchString("/courses/3/lessons") {
		t.Error("courseTasksPathRe")
	}
}
