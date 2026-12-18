package domain

import "testing"

func TestNewCommentRequiresText(t *testing.T) {
	if _, err := NewComment(1, 2, 3, ""); err == nil {
		t.Error("NewComment с пустым текстом должен вернуть ошибку")
	}
}

func TestNewCommentHappyPath(t *testing.T) {
	c, err := NewComment(1, 2, 3, "чистое решение за O(n)")
	if err != nil {
		t.Fatalf("NewComment() вернул ошибку: %v", err)
	}
	if c.TaskID() != 1 || c.UserID() != 2 || c.SubmissionID() != 3 {
		t.Errorf("comment = %+v, поля не соответствуют переданным", c)
	}
	if c.Text() != "чистое решение за O(n)" {
		t.Errorf("Text() = %q", c.Text())
	}
	if c.LikeCount() != 0 {
		t.Errorf("LikeCount() = %d, ожидали 0 у нового комментария", c.LikeCount())
	}
}

func TestSetLikeCountOverwritesFromRedis(t *testing.T) {
	c, err := NewComment(1, 2, 3, "текст")
	if err != nil {
		t.Fatalf("NewComment() вернул ошибку: %v", err)
	}
	c.SetLikeCount(12)
	if c.LikeCount() != 12 {
		t.Errorf("LikeCount() = %d, ожидали 12 после SetLikeCount", c.LikeCount())
	}
	// Повторный вызов с другим значением — не аккумулирует, а замещает
	// (Redis — источник истины для live-счётчика, не Postgres-дельта).
	c.SetLikeCount(3)
	if c.LikeCount() != 3 {
		t.Errorf("LikeCount() = %d, ожидали 3 после повторного SetLikeCount", c.LikeCount())
	}
}
