package domain

import (
	"strings"
	"testing"
	"time"
)

func TestBlock(t *testing.T) {
	now := time.Now()
	student := Hydrate(2, "s@x.test", "h", true, RoleStudent, "student", "", "", "", now, now)

	if err := student.Block(1, "  спам  ", now); err != nil || !student.Blocked() || student.BlockedReason() != "спам" {
		t.Fatalf("блокировка студента: err=%v blocked=%v reason=%q", err, student.Blocked(), student.BlockedReason())
	}
	first := *student.BlockedAt()
	if err := student.Block(1, "иначе", now.Add(time.Hour)); err != nil || !student.BlockedAt().Equal(first) {
		t.Errorf("повторная блокировка меняет только причину, момент остаётся: %v", err)
	}
	student.Unblock()
	if student.Blocked() || student.BlockedReason() != "" {
		t.Error("после Unblock аккаунт активен")
	}

	if err := student.Block(2, "", now); err == nil {
		t.Error("себя блокировать нельзя")
	}
	admin := Hydrate(3, "a@x.test", "h", true, RoleAdmin, "admin", "", "", "", now, now)
	if err := admin.Block(1, "", now); err == nil {
		t.Error("администратора блокировать нельзя")
	}
	if err := student.Block(1, strings.Repeat("я", MaxBlockReason+1), now); err == nil {
		t.Error("слишком длинная причина должна отвергаться")
	}
}
