package domain

import (
	"fmt"
	"testing"
	"time"
)

func TestNewCommentTrimsAndLimitsText(t *testing.T) {
	c, err := NewComment(1, 2, 3, "  текст  ")
	if err != nil || c.Text() != "текст" {
		t.Fatalf("NewComment = %v, %v; ожидали обрезанный текст", c, err)
	}
	if _, err := NewComment(1, 2, 3, "   "); err == nil {
		t.Error("текст из одних пробелов должен отклоняться")
	}
	long := make([]rune, MaxTextLen+1)
	for i := range long {
		long[i] = 'я'
	}
	if _, err := NewComment(1, 2, 3, string(long)); err == nil {
		t.Error("слишком длинный комментарий должен отклоняться")
	}
}

// Ответ на ответ крепится к корню ветки и помнит, кому отвечали.
func TestNewReplyAttachesToRoot(t *testing.T) {
	root := Hydrate(10, 1, 100, 5, nil, nil, "корень", 0, nil, time.Now())
	reply, err := NewReply(root, 200, 6, "ответ")
	if err != nil {
		t.Fatal(err)
	}
	if *reply.ParentID() != 10 || *reply.ReplyToUserID() != 100 || reply.TaskID() != 1 {
		t.Fatalf("ответ на корень: parent=%v replyTo=%v task=%d", reply.ParentID(), reply.ReplyToUserID(), reply.TaskID())
	}
	reply.MarkPersisted(11, time.Now())

	nested, err := NewReply(reply, 300, 7, "ответ на ответ")
	if err != nil {
		t.Fatal(err)
	}
	if *nested.ParentID() != 10 || *nested.ReplyToUserID() != 200 {
		t.Fatalf("ответ на ответ должен крепиться к корню 10 и отвечать 200: parent=%d replyTo=%d", *nested.ParentID(), *nested.ReplyToUserID())
	}
}

func TestNewReplyToDeletedIsRejected(t *testing.T) {
	root := Hydrate(10, 1, 100, 5, nil, nil, "корень", 0, nil, time.Now())
	root.MarkDeleted(time.Now())
	if root.Text() != "" {
		t.Error("удаление должно стирать текст")
	}
	if _, err := NewReply(root, 200, 6, "ответ"); err == nil {
		t.Error("на удалённый комментарий отвечать нельзя")
	}
}

func TestParseReaction(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, c := range []struct {
		in      *string
		want    Reaction
		wantErr bool
	}{
		{nil, ReactionNone, false},
		{s(""), ReactionNone, false},
		{s("like"), ReactionLike, false},
		{s("dislike"), ReactionDislike, false},
		{s("love"), ReactionNone, true},
	} {
		got, err := ParseReaction(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParseReaction(%v) = %q, %v", c.in, got, err)
		}
	}
}

// threadsOf — весь путь выдачи обсуждения над плоским списком: головы с
// числом живых ответов (как их отдаёт хранилище), видимые, в порядке order,
// одной страницей со всеми ответами.
func threadsOf(list []*Comment, order ThreadSort) []Thread {
	live := map[int64]int{}
	for _, c := range list {
		if !c.IsRoot() && !c.IsDeleted() {
			live[*c.ParentID()]++
		}
	}
	var heads []ThreadHead
	for _, c := range list {
		if c.IsRoot() {
			heads = append(heads, ThreadHead{Root: c, ReplyCount: live[c.ID()]})
		}
	}
	heads = VisibleHeads(heads)
	SortHeads(heads, order)
	return AssembleThreads(heads, list)
}

func TestThreads(t *testing.T) {
	t0 := time.Now()
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	id := func(v int64) *int64 { return &v }
	deleted := at(100)

	popular := Hydrate(1, 9, 100, 1, nil, nil, "популярный", 5, nil, at(3))
	old := Hydrate(2, 9, 101, 2, nil, nil, "старый", 0, nil, at(1))
	young := Hydrate(3, 9, 102, 3, nil, nil, "новый", 0, nil, at(2))
	deletedWithReplies := Hydrate(4, 9, 103, 4, nil, nil, "", 9, &deleted, at(0))
	deletedAlone := Hydrate(5, 9, 104, 5, nil, nil, "", 0, &deleted, at(0))
	lateReply := Hydrate(6, 9, 105, 6, id(1), id(100), "поздний ответ", 0, nil, at(10))
	earlyReply := Hydrate(7, 9, 106, 7, id(1), id(100), "ранний ответ", 3, nil, at(5))
	deletedReply := Hydrate(8, 9, 107, 8, id(2), id(101), "", 0, &deleted, at(6))
	replyToDeleted := Hydrate(9, 9, 108, 9, id(4), id(103), "ответ удалённому", 0, nil, at(7))

	threads := threadsOf([]*Comment{popular, old, young, deletedWithReplies, deletedAlone, lateReply, earlyReply, deletedReply, replyToDeleted}, SortBest)

	var order []int64
	for _, th := range threads {
		order = append(order, th.Root.ID())
	}
	want := []int64{4, 1, 2, 3}
	if len(order) != len(want) {
		t.Fatalf("корни %v, ожидали %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("корни %v, ожидали %v", order, want)
		}
	}
	if r := threads[1].Replies; len(r) != 2 || r[0].ID() != 7 || r[1].ID() != 6 {
		t.Fatalf("ответы ветки 1 должны идти по времени: %v", r)
	}
	if r := threads[2].Replies; r == nil || len(r) != 0 {
		t.Fatalf("удалённый ответ не должен попадать в выдачу, а пустые ответы — []: %v", r)
	}
}

// TestThreadsSort — три порядка веток: «Лучшие» учитывают «не
// нравится», «Популярные» — все реакции и ответы, «Новые» — время.
func TestThreadsSort(t *testing.T) {
	t0 := time.Now()
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	id := func(v int64) *int64 { return &v }

	// 1: 5 «нравится», 4 «не нравится» — спорный; 2: 3 «нравится» — хороший;
	// 3: без реакций, но с тремя ответами — обсуждаемый, самый свежий корень.
	disputed := Hydrate(1, 9, 100, 1, nil, nil, "спорный", 0, nil, at(1))
	disputed.SetReactionCounts(ReactionCounts{Likes: 5, Dislikes: 4})
	good := Hydrate(2, 9, 101, 2, nil, nil, "хороший", 0, nil, at(2))
	good.SetReactionCounts(ReactionCounts{Likes: 3})
	discussed := Hydrate(3, 9, 102, 3, nil, nil, "обсуждаемый", 0, nil, at(3))
	list := []*Comment{disputed, good, discussed}
	for i := int64(0); i < 3; i++ {
		list = append(list, Hydrate(10+i, 9, 110+i, 10+i, id(3), id(102), "ответ", 0, nil, at(10+int(i))))
	}

	cases := []struct {
		order ThreadSort
		want  []int64
	}{
		{SortBest, []int64{2, 1, 3}},    // оценка 3, 1, 0
		{SortPopular, []int64{1, 3, 2}}, // вовлечённость 9, 3, 3 — при равенстве выше свежий корень
		{SortNew, []int64{3, 2, 1}},
	}
	for _, tc := range cases {
		var got []int64
		for _, th := range threadsOf(list, tc.order) {
			got = append(got, th.Root.ID())
		}
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s: %v, ожидали %v", tc.order, got, tc.want)
		}
	}
}

func TestParseThreadSort(t *testing.T) {
	for in, want := range map[string]ThreadSort{"": SortBest, "best": SortBest, "popular": SortPopular, "new": SortNew} {
		if got, err := ParseThreadSort(in); err != nil || got != want {
			t.Errorf("ParseThreadSort(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseThreadSort("top"); err == nil {
		t.Error("неизвестная сортировка принята")
	}
}

func headsN(n int) []ThreadHead {
	heads := make([]ThreadHead, n)
	for i := range heads {
		heads[i] = ThreadHead{Root: Hydrate(int64(i+1), 9, 100, 1, nil, nil, "корень", 0, nil, time.Now())}
	}
	return heads
}

func rootIDs(heads []ThreadHead) []int64 {
	ids := make([]int64, len(heads))
	for i, h := range heads {
		ids[i] = h.Root.ID()
	}
	return ids
}

// TestPageHeads — страницы идут подряд без пропусков и повторов, последняя
// короче лимита и без следующей, смещение за концом — пустая страница.
func TestPageHeads(t *testing.T) {
	heads := headsN(5)

	page, next, more := PageHeads(heads, 0, 2)
	if fmt.Sprint(rootIDs(page)) != "[1 2]" || next != 2 || !more {
		t.Fatalf("первая страница %v next=%d more=%v", rootIDs(page), next, more)
	}
	page, next, more = PageHeads(heads, next, 2)
	if fmt.Sprint(rootIDs(page)) != "[3 4]" || next != 4 || !more {
		t.Fatalf("вторая страница %v next=%d more=%v", rootIDs(page), next, more)
	}
	page, _, more = PageHeads(heads, next, 2)
	if fmt.Sprint(rootIDs(page)) != "[5]" || more {
		t.Fatalf("последняя страница %v more=%v", rootIDs(page), more)
	}

	// Ровно на границе — следующей страницы нет.
	if page, _, more = PageHeads(heads, 3, 2); len(page) != 2 || more {
		t.Fatalf("страница до конца %v more=%v", rootIDs(page), more)
	}
	if page, _, more = PageHeads(heads, 10, 2); page == nil || len(page) != 0 || more {
		t.Fatalf("смещение за концом: %v more=%v (ожидали [] без следующей)", page, more)
	}
	if page, _, more = PageHeads(nil, 0, 20); page == nil || len(page) != 0 || more {
		t.Fatalf("пустое обсуждение: %v more=%v", page, more)
	}
}

// TestCommentCount — заглушка удалённого корня не считается, её живые
// ответы — считаются.
func TestCommentCount(t *testing.T) {
	deleted := time.Now()
	heads := []ThreadHead{
		{Root: Hydrate(1, 9, 100, 1, nil, nil, "корень", 0, nil, time.Now()), ReplyCount: 2},
		{Root: Hydrate(2, 9, 100, 1, nil, nil, "", 0, &deleted, time.Now()), ReplyCount: 1},
		{Root: Hydrate(3, 9, 100, 1, nil, nil, "", 0, &deleted, time.Now())},
	}
	visible := VisibleHeads(heads)
	if len(visible) != 2 {
		t.Fatalf("видимых веток %d, ожидали 2: удалённый корень без ответов исчезает", len(visible))
	}
	if n := CommentCount(visible); n != 4 {
		t.Fatalf("комментариев %d, ожидали 4 (корень, два ответа, ответ заглушке)", n)
	}
}

func TestThreadCursor(t *testing.T) {
	want := ThreadCursor{Order: SortPopular, Snapshot: "ab12", Offset: 40}
	c := EncodeThreadCursor(want)
	if got, ok, err := ParseThreadCursor(c, SortPopular); err != nil || !ok || got != want {
		t.Fatalf("курсор туда-обратно: %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := ParseThreadCursor("", SortBest); err != nil || ok {
		t.Fatalf("пустой курсор — первая страница: %v, %v", ok, err)
	}
	if _, _, err := ParseThreadCursor(c, SortNew); err == nil {
		t.Error("курсор другой сортировки принят")
	}
	bad := []string{"%%%", "NDA", EncodeThreadCursor(ThreadCursor{Order: SortBest, Snapshot: "x", Offset: -1}),
		EncodeThreadCursor(ThreadCursor{Order: SortBest, Offset: 5}), "YmVzdDp4"}
	for _, b := range bad {
		if _, _, err := ParseThreadCursor(b, SortBest); err == nil {
			t.Errorf("невалидный курсор %q принят", b)
		}
	}
}

// TestPageFromSnapshot — страница по снимку порядка: порядок снимка, а не
// текущий; удалённая после снимка ветка просто пропадает из страницы.
func TestPageFromSnapshot(t *testing.T) {
	head := func(id int64) ThreadHead {
		return ThreadHead{Root: Hydrate(id, 9, 100, id, nil, nil, "т", 0, nil, time.Now())}
	}
	heads := []ThreadHead{head(1), head(2), head(3), head(5)} // 4 удалили после снимка
	ids := []int64{5, 4, 3, 2, 1}
	page, next, more := PageFromSnapshot(heads, ids, 0, 2)
	if len(page) != 1 || page[0].Root.ID() != 5 || next != 2 || !more {
		t.Fatalf("первая страница: %v %d %v", page, next, more)
	}
	page, next, more = PageFromSnapshot(heads, ids, 2, 2)
	if len(page) != 2 || page[0].Root.ID() != 3 || page[1].Root.ID() != 2 || next != 4 || !more {
		t.Fatalf("вторая страница: %v %d %v", page, next, more)
	}
	page, _, more = PageFromSnapshot(heads, ids, 4, 2)
	if len(page) != 1 || page[0].Root.ID() != 1 || more {
		t.Fatalf("последняя страница: %v %v", page, more)
	}
	if page, _, more := PageFromSnapshot(heads, ids, 10, 2); page == nil || len(page) != 0 || more {
		t.Fatalf("за концом: %v %v", page, more)
	}
}
