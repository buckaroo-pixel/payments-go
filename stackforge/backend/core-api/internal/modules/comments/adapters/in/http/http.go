package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/auth"
	commentscommand "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/command"
	commentsquery "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/query"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/pagination"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/httpx"
)

// User — то, что HTTP-слой знает о пользователе: имя и ник для выдачи.
type User struct {
	DisplayName string
	Nickname    string
}

// UserReader и SubmissionReader — узкие порты только для этого HTTP-слоя
// (автор и решение в выдаче) — не часть доменного Service: это забота
// представления, а не бизнес-правило.
type UserReader interface {
	GetByID(ctx context.Context, id int64) (*User, error)
}

// Submission — решение автора для выдачи: код, язык и вывод проверки.
type Submission struct {
	Code       *string
	LanguageID *int
	Output     *string
}

type SubmissionReader interface {
	Get(ctx context.Context, id int64) (*Submission, error)
}

// RegisterRoutes монтирует HTTP-адаптер модуля.
func RegisterRoutes(r chi.Router, cmd *commentscommand.Service, qry *commentsquery.Service, users UserReader, submissions SubmissionReader) {
	v := &viewer{users: users, submissions: submissions}
	r.Get("/tasks/{id}/comments", handleList(qry, v))
	r.Post("/tasks/{id}/comments", handleCreate(cmd, qry, v))
	r.Delete("/comments/{id}", handleDelete(cmd))
	// Реакция — своя, без ролевого гейта; «нравится» поднимает комментарий
	// в ветке обсуждения.
	r.Put("/comments/{id}/reaction", handleReact(cmd))
}

// isStaff — teacher/admin модерируют чужие комментарии и видят код решений
// без собственного зачёта.
func isStaff(r *http.Request) bool {
	claims, ok := auth.ClaimsFromContext(r.Context())
	return ok && (claims.HasRole("teacher") || claims.HasRole("admin"))
}

// CommentDTO — комментарий в выдаче. Имя и ник автора подмешивает этот
// адаптер (не часть агрегата). У удалённого корня (заглушка ветки) автора и
// текста нет, deleted=true. Число «не нравится» не отдаётся никогда —
// только собственная реакция (disliked_by_me).
type CommentDTO struct {
	ID              int64     `json:"id"`
	TaskID          int64     `json:"task_id"`
	UserID          int64     `json:"user_id"`
	ParentID        *int64    `json:"parent_id,omitempty"`
	AuthorName      string    `json:"author_name"`
	AuthorNickname  string    `json:"author_nickname"`
	ReplyToNickname *string   `json:"reply_to_nickname,omitempty"`
	Text            string    `json:"text"`
	Deleted         bool      `json:"deleted"`
	LikeCount       int       `json:"like_count"`
	LikedByMe       bool      `json:"liked_by_me"`
	DislikedByMe    bool      `json:"disliked_by_me"`
	CreatedAt       time.Time `json:"created_at"`
}

// ThreadDTO — корень ветки с ответами (ответы — всегда массив, у ветки без
// ответов []) и решением автора: has_solution — к комментарию приложен код
// зачтённого решения; сам код (code/language_id/output) — только если
// зрителю можно его видеть (can_see_solutions в ответе списка).
type ThreadDTO struct {
	CommentDTO
	SubmissionID int64        `json:"submission_id"`
	HasSolution  bool         `json:"has_solution"`
	Code         *string      `json:"code,omitempty"`
	LanguageID   *int         `json:"language_id,omitempty"`
	Output       *string      `json:"output,omitempty"`
	Replies      []CommentDTO `json:"replies"`
}

// ListDTO — ответ GET /tasks/{id}/comments?sort=&limit=&cursor= — страница
// веток. can_see_solutions — зритель решил задачу (или staff): код чужих
// решений ему виден, вкладка «Решения» открыта. total_count — видимых веток
// во всём обсуждении, comment_count — живых комментариев в нём («Дискуссия ·
// N»); next_cursor нет — страница последняя.
type ListDTO struct {
	CanSeeSolutions bool        `json:"can_see_solutions"`
	Threads         []ThreadDTO `json:"threads"`
	Limit           int         `json:"limit"`
	NextCursor      string      `json:"next_cursor,omitempty"`
	TotalCount      int         `json:"total_count"`
	CommentCount    int         `json:"comment_count"`
}

// ReactionDTO — ответ PUT /comments/{id}/reaction.
type ReactionDTO struct {
	ID           int64 `json:"id"`
	LikeCount    int   `json:"like_count"`
	LikedByMe    bool  `json:"liked_by_me"`
	DislikedByMe bool  `json:"disliked_by_me"`
}

// viewer — сборщик DTO для одного запроса: авторы и решения часто
// повторяются в обсуждении одной задачи — не резолвим одно и то же дважды.
type viewer struct {
	users       UserReader
	submissions SubmissionReader
}

type requestCache struct {
	v         *viewer
	ctx       context.Context
	users     map[int64]User
	solutions map[int64]Submission
}

func (v *viewer) cache(ctx context.Context) *requestCache {
	return &requestCache{v: v, ctx: ctx, users: map[int64]User{}, solutions: map[int64]Submission{}}
}

func (c *requestCache) user(id int64) User {
	if u, ok := c.users[id]; ok {
		return u
	}
	u := User{DisplayName: fmt.Sprintf("#%d", id)}
	if got, err := c.v.users.GetByID(c.ctx, id); err == nil && got != nil {
		u = *got
	}
	c.users[id] = u
	return u
}

func (c *requestCache) solution(submissionID int64) Submission {
	if s, ok := c.solutions[submissionID]; ok {
		return s
	}
	var s Submission
	if got, err := c.v.submissions.Get(c.ctx, submissionID); err == nil && got != nil {
		s = *got
	}
	c.solutions[submissionID] = s
	return s
}

func (c *requestCache) comment(cm *commentsdomain.Comment, mine commentsdomain.Reaction) CommentDTO {
	dto := CommentDTO{
		ID: cm.ID(), TaskID: cm.TaskID(), UserID: cm.UserID(), ParentID: cm.ParentID(),
		Text: cm.Text(), Deleted: cm.IsDeleted(), LikeCount: cm.LikeCount(),
		LikedByMe: mine == commentsdomain.ReactionLike, DislikedByMe: mine == commentsdomain.ReactionDislike,
		CreatedAt: cm.CreatedAt(),
	}
	if cm.IsDeleted() {
		dto.UserID = 0
		return dto
	}
	author := c.user(cm.UserID())
	dto.AuthorName, dto.AuthorNickname = author.DisplayName, author.Nickname
	if to := cm.ReplyToUserID(); to != nil && !cm.IsRoot() {
		nick := c.user(*to).Nickname
		dto.ReplyToNickname = &nick
	}
	return dto
}

func (c *requestCache) thread(th commentsdomain.Thread, mine map[int64]commentsdomain.Reaction, canSeeSolutions bool) ThreadDTO {
	root := th.Root
	dto := ThreadDTO{CommentDTO: c.comment(root, mine[root.ID()]), Replies: make([]CommentDTO, len(th.Replies))}
	if !root.IsDeleted() {
		dto.SubmissionID = root.SubmissionID()
		sol := c.solution(root.SubmissionID())
		dto.HasSolution = sol.Code != nil
		if canSeeSolutions {
			dto.Code, dto.LanguageID, dto.Output = sol.Code, sol.LanguageID, sol.Output
		}
	}
	for i, reply := range th.Replies {
		dto.Replies[i] = c.comment(reply, mine[reply.ID()])
	}
	return dto
}

func handleList(qry *commentsquery.Service, v *viewer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		order, err := commentsdomain.ParseThreadSort(r.URL.Query().Get("sort"))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Лимит — как у остальных списков (pagination): по умолчанию 20, не
		// больше 100, опечатка — тихий дефолт. Курсор — непрозрачная строка
		// (см. commentsdomain.EncodeThreadCursor), битый — 400.
		limit := pagination.ParseParams(r).Limit
		res, err := qry.ListThreads(r.Context(), taskID, order, r.URL.Query().Get("cursor"), limit)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		threads := res.Threads
		ids := make([]int64, 0, len(threads))
		for _, th := range threads {
			ids = append(ids, th.Root.ID())
			for _, reply := range th.Replies {
				ids = append(ids, reply.ID())
			}
		}
		mine, err := qry.MyReactions(r.Context(), ids, userID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		canSee, err := qry.CanSeeSolutions(r.Context(), taskID, userID, isStaff(r))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		c := v.cache(r.Context())
		out := ListDTO{
			CanSeeSolutions: canSee, Threads: make([]ThreadDTO, len(threads)),
			Limit: res.Limit, NextCursor: res.NextCursor, TotalCount: res.TotalCount, CommentCount: res.CommentCount,
		}
		for i, th := range threads {
			out.Threads[i] = c.thread(th, mine, canSee)
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// createRequest — ParentID задан у ответа (на корень или на ответ — ответ
// на ответ крепится к корню ветки).
type createRequest struct {
	SubmissionID int64  `json:"submission_id"`
	Text         string `json:"text"`
	ParentID     *int64 `json:"parent_id"`
}

// handleCreate — отдаёт созданный комментарий в том же виде, что и список:
// корень — ThreadDTO (с пустыми ответами), ответ — CommentDTO.
func handleCreate(cmd *commentscommand.Service, qry *commentsquery.Service, v *viewer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		taskID, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		cm, err := cmd.Create(r.Context(), taskID, userID, req.SubmissionID, req.Text, req.ParentID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		c := v.cache(r.Context())
		if !cm.IsRoot() {
			httpx.WriteJSON(w, http.StatusCreated, c.comment(cm, commentsdomain.ReactionNone))
			return
		}
		canSee, err := qry.CanSeeSolutions(r.Context(), taskID, userID, isStaff(r))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, c.thread(commentsdomain.Thread{Root: cm, Replies: []*commentsdomain.Comment{}}, nil, canSee))
	}
}

func handleDelete(cmd *commentscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}

		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		if err := cmd.Delete(r.Context(), userID, isStaff(r), id); err != nil {
			httpx.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// reactionRequest — {"value": "like" | "dislike" | null}: PUT задаёт
// итоговое состояние, а не переключает — повтор запроса ничего не меняет.
type reactionRequest struct {
	Value *string `json:"value"`
}

func handleReact(cmd *commentscommand.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.ParseIDParam(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req reactionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, apperr.Invalid("невалидный JSON"))
			return
		}
		reaction, err := commentsdomain.ParseReaction(req.Value)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		userID, ok := httpx.RequireCurrentUserID(w, r)
		if !ok {
			return
		}

		c, err := cmd.React(r.Context(), id, userID, reaction)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, ReactionDTO{
			ID: c.ID(), LikeCount: c.LikeCount(),
			LikedByMe: reaction == commentsdomain.ReactionLike, DislikedByMe: reaction == commentsdomain.ReactionDislike,
		})
	}
}
