package domain

import "testing"

func TestNewSubmissionStartsPending(t *testing.T) {
	code := "print(1)"
	s := NewSubmission(1, 2, &code, false)
	if s.Status() != StatusPending {
		t.Errorf("Status() = %v, ожидали pending для нового сабмита", s.Status())
	}
	if s.Code() == nil || *s.Code() != code {
		t.Errorf("Code() = %v, ожидали %q", s.Code(), code)
	}
}

func TestCompleteSetsStatusAndOutput(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	s.Complete(StatusPassed, "3/3 тестов пройдено")
	if s.Status() != StatusPassed {
		t.Errorf("Status() = %v, ожидали passed", s.Status())
	}
	if s.Output() == nil || *s.Output() != "3/3 тестов пройдено" {
		t.Errorf("Output() = %v", s.Output())
	}
}

func TestRecordDiagnosticRequiresManualReview(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	if err := s.RecordDiagnostic("вывод диагностики"); err == nil {
		t.Error("RecordDiagnostic на pending-сабмите должен быть отклонён")
	}

	s.status = StatusManualReview
	if err := s.RecordDiagnostic("вывод диагностики"); err != nil {
		t.Fatalf("RecordDiagnostic() вернул ошибку: %v", err)
	}
	if s.Output() == nil || *s.Output() != "вывод диагностики" {
		t.Errorf("Output() = %v", s.Output())
	}
	// В отличие от Complete — статус не меняется.
	if s.Status() != StatusManualReview {
		t.Errorf("Status() = %v, RecordDiagnostic не должен менять статус", s.Status())
	}
}

func TestGradeRequiresManualReview(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	if err := s.Grade(99, true, nil); err == nil {
		t.Error("Grade на pending-сабмите должен быть отклонён")
	}
}

func TestGradePassed(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	s.status = StatusManualReview
	if err := s.Grade(99, true, nil); err != nil {
		t.Fatalf("Grade() вернул ошибку: %v", err)
	}
	if s.Status() != StatusPassed {
		t.Errorf("Status() = %v, ожидали passed", s.Status())
	}
	if s.GradedBy() == nil || *s.GradedBy() != 99 {
		t.Errorf("GradedBy() = %v, ожидали 99", s.GradedBy())
	}
}

func TestGradeFailedRequiresComment(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	s.status = StatusManualReview
	if err := s.Grade(99, false, nil); err == nil {
		t.Error("отклонение без комментария должно быть отклонено")
	}
	empty := ""
	if err := s.Grade(99, false, &empty); err == nil {
		t.Error("отклонение с пустым комментарием должно быть отклонено")
	}
}

func TestGradeFailed(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	s.status = StatusManualReview
	comment := "не хватает прав на /var/log, см. вывод"
	if err := s.Grade(99, false, &comment); err != nil {
		t.Fatalf("Grade() вернул ошибку: %v", err)
	}
	if s.Status() != StatusFailed {
		t.Errorf("Status() = %v, ожидали failed", s.Status())
	}
	if s.GradeComment() == nil || *s.GradeComment() != comment {
		t.Errorf("GradeComment() = %v, ожидали %q", s.GradeComment(), comment)
	}
}

func TestGradeRejectsAlreadyGraded(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	s.status = StatusManualReview
	if err := s.Grade(99, true, nil); err != nil {
		t.Fatalf("Grade() вернул ошибку: %v", err)
	}
	if err := s.Grade(100, false, nil); err == nil {
		t.Error("повторный Grade на уже оценённом сабмите должен быть отклонён")
	}
}

func TestMarkControlRunRequiresDryRun(t *testing.T) {
	s := NewSubmission(1, 2, nil, false)
	if err := s.MarkControlRun(ControlRunReference); err == nil {
		t.Error("MarkControlRun на обычном (не dry-run) сабмите должен быть отклонён")
	}
}

func TestMarkControlRunRejectsInvalidKind(t *testing.T) {
	s := NewSubmission(1, 2, nil, true)
	if err := s.MarkControlRun(ControlRunKind("bogus")); err == nil {
		t.Error("MarkControlRun с невалидным kind должен быть отклонён")
	}
}

func TestMarkControlRunSetsKind(t *testing.T) {
	s := NewSubmission(1, 2, nil, true)
	if err := s.MarkControlRun(ControlRunBypass); err != nil {
		t.Fatalf("MarkControlRun() вернул ошибку: %v", err)
	}
	if s.ControlRunKind() == nil || *s.ControlRunKind() != ControlRunBypass {
		t.Errorf("ControlRunKind() = %v, ожидали bypass", s.ControlRunKind())
	}
}
