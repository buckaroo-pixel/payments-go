package domain

import (
	"encoding/base64"
	"sort"
	"strconv"
	"strings"

	"gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"
)

// Reaction — реакция пользователя на комментарий: «нравится», «не
// нравится» или ничего. Взаимоисключающие: новая заменяет прежнюю. Наружу
// уходит только число «нравится» и собственная реакция — число «не
// нравится» не показывается нигде (и порядок ветки от него не зависит).
type Reaction string

const (
	ReactionNone    Reaction = ""
	ReactionLike    Reaction = "like"
	ReactionDislike Reaction = "dislike"
)

// ParseReaction — null/пусто снимает реакцию; остальное — like/dislike.
func ParseReaction(v *string) (Reaction, error) {
	if v == nil || *v == "" {
		return ReactionNone, nil
	}
	switch r := Reaction(*v); r {
	case ReactionLike, ReactionDislike:
		return r, nil
	default:
		return ReactionNone, apperr.Invalid("реакция должна быть like, dislike или null")
	}
}

// ThreadSort — порядок веток обсуждения:
//   - best («Лучшие») — по оценке: «нравится» минус «не нравится», при
//     равенстве больше «нравится», затем старше;
//   - popular («Популярные») — по вовлечённости: все реакции плюс ответы в
//     ветке, при равенстве новее;
//   - new («Новые») — сначала свежие.
//
// Число «не нравится» наружу по-прежнему не отдаётся — оно только влияет на
// порядок «Лучших».
type ThreadSort string

const (
	SortBest    ThreadSort = "best"
	SortPopular ThreadSort = "popular"
	SortNew     ThreadSort = "new"
)

// ParseThreadSort — пусто означает «Лучшие».
func ParseThreadSort(v string) (ThreadSort, error) {
	switch s := ThreadSort(v); s {
	case "":
		return SortBest, nil
	case SortBest, SortPopular, SortNew:
		return s, nil
	default:
		return "", apperr.Invalid("сортировка должна быть best, popular или new")
	}
}

// ReactionCounts — живые счётчики реакций комментария (Redis).
type ReactionCounts struct {
	Likes    int
	Dislikes int
}

// Thread — корневой комментарий и ответы на него.
type Thread struct {
	Root    *Comment
	Replies []*Comment
}

// ThreadHead — корень ветки и число живых (не удалённых) ответов в ней.
// Порядок веток и страницы считаются по головам, без самих ответов: ответы
// и авторов подгружают только для веток выданной страницы.
type ThreadHead struct {
	Root       *Comment
	ReplyCount int
}

// VisibleHeads — головы веток, которые видны в обсуждении: удалённый корень
// остаётся заглушкой, только если у него есть живые ответы, иначе ветка
// исчезает целиком. Удалённые ответы в ReplyCount не входят (их отбрасывает
// хранилище).
func VisibleHeads(heads []ThreadHead) []ThreadHead {
	out := make([]ThreadHead, 0, len(heads))
	for _, h := range heads {
		if h.Root.IsDeleted() && h.ReplyCount == 0 {
			continue
		}
		out = append(out, h)
	}
	return out
}

// SortHeads — головы веток в порядке order (см. ThreadSort). Для best и
// popular у корней должны быть проставлены живые счётчики реакций
// (SetReactionCounts), для new они не нужны.
func SortHeads(heads []ThreadHead, order ThreadSort) {
	sort.SliceStable(heads, func(i, j int) bool {
		return threadLess(heads[i], heads[j], order)
	})
}

// CommentCount — сколько живых комментариев в обсуждении: корни без
// заглушек плюс живые ответы («Дискуссия · N» — по всем веткам, а не по
// загруженной странице).
func CommentCount(heads []ThreadHead) int {
	n := 0
	for _, h := range heads {
		if !h.Root.IsDeleted() {
			n++
		}
		n += h.ReplyCount
	}
	return n
}

// PageHeads — страница веток: limit голов начиная с offset (в уже
// отсортированном списке). next — offset следующей страницы, more — есть ли
// она вообще.
func PageHeads(heads []ThreadHead, offset, limit int) (page []ThreadHead, next int, more bool) {
	if offset >= len(heads) {
		return []ThreadHead{}, len(heads), false
	}
	end := offset + limit
	if end >= len(heads) {
		return heads[offset:], len(heads), false
	}
	return heads[offset:end], end, true
}

// PageFromSnapshot — страница по снимку порядка (ids — корни в порядке
// первой страницы): limit id начиная с offset, в порядке снимка, только те,
// что видны сейчас (ветку могли удалить после снимка — тогда страница
// короче). next — смещение следующей страницы в снимке.
func PageFromSnapshot(heads []ThreadHead, ids []int64, offset, limit int) (page []ThreadHead, next int, more bool) {
	page = []ThreadHead{}
	if offset >= len(ids) {
		return page, len(ids), false
	}
	end := min(offset+limit, len(ids))
	byID := make(map[int64]ThreadHead, len(heads))
	for _, h := range heads {
		byID[h.Root.ID()] = h
	}
	for _, id := range ids[offset:end] {
		if h, ok := byID[id]; ok {
			page = append(page, h)
		}
	}
	return page, end, end < len(ids)
}

// AssembleThreads — ветки страницы: головы в их порядке и ответы к ним.
// Удалённые ответы в выдачу не попадают; ответы внутри ветки — по времени,
// как разговор, при любой сортировке; у ветки без ответов — [] (не nil).
func AssembleThreads(heads []ThreadHead, replies []*Comment) []Thread {
	byRoot := make(map[int64][]*Comment, len(heads))
	for _, c := range replies {
		if c.IsRoot() || c.IsDeleted() {
			continue
		}
		byRoot[*c.parentID] = append(byRoot[*c.parentID], c)
	}
	threads := make([]Thread, 0, len(heads))
	for _, h := range heads {
		rs := byRoot[h.Root.id]
		sort.SliceStable(rs, func(i, j int) bool {
			if !rs[i].createdAt.Equal(rs[j].createdAt) {
				return rs[i].createdAt.Before(rs[j].createdAt)
			}
			return rs[i].id < rs[j].id
		})
		if rs == nil {
			rs = []*Comment{}
		}
		threads = append(threads, Thread{Root: h.Root, Replies: rs})
	}
	return threads
}

// ThreadCursor — позиция следующей страницы обсуждения: снимок порядка
// веток (см. commentsport.OrderSnapshots), сделанный на первой странице, и
// смещение в нём. Сортировка — в курсоре, чтобы курсор одной сортировки не
// приняли за другую.
type ThreadCursor struct {
	Order    ThreadSort
	Snapshot string
	Offset   int
}

// EncodeThreadCursor — непрозрачный курсор следующей страницы.
func EncodeThreadCursor(c ThreadCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(string(c.Order) + ":" + c.Snapshot + ":" + strconv.Itoa(c.Offset)))
}

// ParseThreadCursor — курсор из запроса; пусто — первая страница (ok=false).
// Курсор другой сортировки не принимается.
func ParseThreadCursor(cursor string, order ThreadSort) (c ThreadCursor, ok bool, err error) {
	if cursor == "" {
		return ThreadCursor{}, false, nil
	}
	invalid := apperr.Invalid("невалидный курсор обсуждения")
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return ThreadCursor{}, false, invalid
	}
	parts := strings.Split(string(raw), ":")
	if len(parts) != 3 || parts[1] == "" {
		return ThreadCursor{}, false, invalid
	}
	if ThreadSort(parts[0]) != order {
		return ThreadCursor{}, false, apperr.Invalid("курсор обсуждения выдан для другой сортировки")
	}
	offset, err := strconv.Atoi(parts[2])
	if err != nil || offset < 0 {
		return ThreadCursor{}, false, invalid
	}
	return ThreadCursor{Order: order, Snapshot: parts[1], Offset: offset}, true, nil
}

// threadLess — стоит ли ветка a выше ветки b при сортировке order.
func threadLess(a, b ThreadHead, order ThreadSort) bool {
	ra, rb := a.Root, b.Root
	newer := func() bool {
		if !ra.createdAt.Equal(rb.createdAt) {
			return ra.createdAt.After(rb.createdAt)
		}
		return ra.id > rb.id
	}
	switch order {
	case SortNew:
		return newer()
	case SortPopular:
		ea := ra.likeCount + ra.dislikeCount + a.ReplyCount
		eb := rb.likeCount + rb.dislikeCount + b.ReplyCount
		if ea != eb {
			return ea > eb
		}
		return newer()
	default:
		sa, sb := ra.likeCount-ra.dislikeCount, rb.likeCount-rb.dislikeCount
		if sa != sb {
			return sa > sb
		}
		if ra.likeCount != rb.likeCount {
			return ra.likeCount > rb.likeCount
		}
		if !ra.createdAt.Equal(rb.createdAt) {
			return ra.createdAt.Before(rb.createdAt)
		}
		return ra.id < rb.id
	}
}
