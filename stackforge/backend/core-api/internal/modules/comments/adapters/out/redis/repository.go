// Package redis — реализация commentsport.ReactionsRepository: реакции на
// комментарии живут в Redis, не в Postgres. Два Set на комментарий —
// «нравится» и «не нравится»: SADD/SREM на клик — дешёво и без похода в БД
// на каждую реакцию. Set — заодно и множество "кто отреагировал"
// (идемпотентная установка, SISMEMBER для "моя реакция"), и счётчик
// (SCARD). Redis в этом стеке настроен с --appendonly yes (см.
// infra/docker-compose.yml) — данные переживают рестарт контейнера.
//
// В Postgres (core.comments.like_count) число «нравится» зеркалируется
// отдельно, пачкой, раз в FlushLikeCounts — только как устойчивая резервная
// копия. Число «не нравится» наружу не отдаётся вообще и в Postgres не
// зеркалируется.
package redis

import (
	"context"
	"fmt"
	"strconv"

	goredis "github.com/redis/go-redis/v9"

	commentsport "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/application/port"
	commentsdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/comments/domain"
)

const dirtyLikesKey = "comments:likes:dirty"

type Repository struct {
	client *goredis.Client
}

func NewRepository(client *goredis.Client) *Repository {
	return &Repository{client: client}
}

var _ commentsport.ReactionsRepository = (*Repository)(nil)

func likesKey(commentID int64) string {
	return fmt.Sprintf("comments:%d:likes", commentID)
}

func dislikesKey(commentID int64) string {
	return fmt.Sprintf("comments:%d:dislikes", commentID)
}

// Set — одна транзакция MULTI/EXEC: добавить в свой Set и убрать из
// противоположного (или убрать из обоих) — взаимоисключение без окна, где
// пользователь числится в обоих. SADD/SREM идемпотентны сами по себе:
// повтор той же реакции ничего не меняет. Комментарий помечается к флашу,
// только если реально изменилось множество «нравится».
func (r *Repository) Set(ctx context.Context, commentID, userID int64, reaction commentsdomain.Reaction) error {
	var likeCmd *goredis.IntCmd
	_, err := r.client.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		switch reaction {
		case commentsdomain.ReactionLike:
			likeCmd = p.SAdd(ctx, likesKey(commentID), userID)
			p.SRem(ctx, dislikesKey(commentID), userID)
		case commentsdomain.ReactionDislike:
			likeCmd = p.SRem(ctx, likesKey(commentID), userID)
			p.SAdd(ctx, dislikesKey(commentID), userID)
		default:
			likeCmd = p.SRem(ctx, likesKey(commentID), userID)
			p.SRem(ctx, dislikesKey(commentID), userID)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("реакция на комментарий %d: %w", commentID, err)
	}
	if likeCmd.Val() > 0 {
		if err := r.client.SAdd(ctx, dirtyLikesKey, commentID).Err(); err != nil {
			return fmt.Errorf("пометка комментария %d к флашу: %w", commentID, err)
		}
	}
	return nil
}

func (r *Repository) LikeCount(ctx context.Context, commentID int64) (int, error) {
	n, err := r.client.SCard(ctx, likesKey(commentID)).Result()
	if err != nil {
		return 0, fmt.Errorf("подсчёт лайков комментария %d: %w", commentID, err)
	}
	return int(n), nil
}

// CountsPipelined — живые счётчики реакций сразу для всех комментариев
// списка, одним круговым походом в Redis (pipeline), а не по SCARD на
// комментарий.
func (r *Repository) CountsPipelined(ctx context.Context, commentIDs []int64) (map[int64]commentsdomain.ReactionCounts, error) {
	if len(commentIDs) == 0 {
		return map[int64]commentsdomain.ReactionCounts{}, nil
	}
	pipe := r.client.Pipeline()
	type pair struct{ likes, dislikes *goredis.IntCmd }
	cmds := make(map[int64]pair, len(commentIDs))
	for _, id := range commentIDs {
		cmds[id] = pair{likes: pipe.SCard(ctx, likesKey(id)), dislikes: pipe.SCard(ctx, dislikesKey(id))}
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("подсчёт реакций (pipeline): %w", err)
	}
	counts := make(map[int64]commentsdomain.ReactionCounts, len(commentIDs))
	for id, cmd := range cmds {
		counts[id] = commentsdomain.ReactionCounts{Likes: int(cmd.likes.Val()), Dislikes: int(cmd.dislikes.Val())}
	}
	return counts, nil
}

// MinePipelined — собственная реакция сразу для всех комментариев списка.
func (r *Repository) MinePipelined(ctx context.Context, commentIDs []int64, userID int64) (map[int64]commentsdomain.Reaction, error) {
	if len(commentIDs) == 0 {
		return map[int64]commentsdomain.Reaction{}, nil
	}
	pipe := r.client.Pipeline()
	likes := make(map[int64]*goredis.BoolCmd, len(commentIDs))
	dislikes := make(map[int64]*goredis.BoolCmd, len(commentIDs))
	for _, id := range commentIDs {
		likes[id] = pipe.SIsMember(ctx, likesKey(id), userID)
		dislikes[id] = pipe.SIsMember(ctx, dislikesKey(id), userID)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("проверка реакций (pipeline): %w", err)
	}
	mine := make(map[int64]commentsdomain.Reaction, len(commentIDs))
	for _, id := range commentIDs {
		switch {
		case likes[id].Val():
			mine[id] = commentsdomain.ReactionLike
		case dislikes[id].Val():
			mine[id] = commentsdomain.ReactionDislike
		}
	}
	return mine, nil
}

// PopDirty — атомарно забирает и очищает до limit id комментариев,
// изменившихся с прошлого флаша (см. application/command, FlushLikeCounts).
func (r *Repository) PopDirty(ctx context.Context, limit int64) ([]int64, error) {
	raw, err := r.client.SPopN(ctx, dirtyLikesKey, limit).Result()
	if err != nil {
		return nil, fmt.Errorf("выборка изменившихся комментариев: %w", err)
	}
	ids := make([]int64, 0, len(raw))
	for _, s := range raw {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			continue // не должно случаться — в dirty кладём только int64 id
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// Delete — чистит оба Set комментария при его удалении (см.
// application/command, Delete), чтобы в Redis не копился мусор.
func (r *Repository) Delete(ctx context.Context, commentID int64) error {
	if err := r.client.Del(ctx, likesKey(commentID), dislikesKey(commentID)).Err(); err != nil {
		return fmt.Errorf("удаление реакций комментария %d: %w", commentID, err)
	}
	return nil
}
