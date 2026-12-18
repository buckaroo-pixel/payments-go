package bridge

import (
	"context"

	commentshttp "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/adapters/in/http"
	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	submissionsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/application/query"
	submissionsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/submissions/domain"
)

// SubmissionReader адаптирует submissions.query к порту потребителя: T —
// локальный тип сабмита потребителя.
type SubmissionReader[T any] struct {
	q    *submissionsquery.Service
	conv func(*submissionsdomain.Submission) T
}

// Submissions строит мост сабмитов для потребителя с локальным типом T.
func Submissions[T any](q *submissionsquery.Service, conv func(*submissionsdomain.Submission) T) *SubmissionReader[T] {
	return &SubmissionReader[T]{q: q, conv: conv}
}

func (r *SubmissionReader[T]) Get(ctx context.Context, id int64) (*T, error) {
	s, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := r.conv(s)
	return &v, nil
}

// CommentsSubmissions — мост submissions.query к commentsport.SubmissionReader:
// сабмит, которым подкреплён комментарий, и решил ли пользователь задачу
// (гейт «код чужих решений видят только решившие»).
type CommentsSubmissions struct {
	q *submissionsquery.Service
}

func NewCommentsSubmissions(q *submissionsquery.Service) *CommentsSubmissions {
	return &CommentsSubmissions{q: q}
}

func (r *CommentsSubmissions) Get(ctx context.Context, id int64) (*commentsport.Submission, error) {
	s, err := r.q.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	// Пробный запуск, даже прошедший все тесты, — не зачёт: комментировать
	// им нельзя (то же правило, что у «решил ли» — HasSolved).
	return &commentsport.Submission{TaskID: s.TaskID(), UserID: s.UserID(), Passed: s.Status() == submissionsdomain.StatusPassed && !s.DryRun()}, nil
}

func (r *CommentsSubmissions) HasSolved(ctx context.Context, userID, taskID int64) (bool, error) {
	return r.q.HasSolved(ctx, userID, taskID)
}

func CommentsHTTPSubmission(s *submissionsdomain.Submission) commentshttp.Submission {
	return commentshttp.Submission{Code: s.Code(), LanguageID: s.LanguageID(), Output: s.Output()}
}
