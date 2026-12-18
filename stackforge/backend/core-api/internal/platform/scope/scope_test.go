package scope

import (
	"context"
	"testing"
)

// Без ограничения проходят все; с ограничением — только из набора, пустой
// набор не пускает никого.
func TestFilter(t *testing.T) {
	if !From(context.Background()).Allows(7) {
		t.Fatal("контекст без ограничения должен пускать всех")
	}
	ctx := With(context.Background(), []int64{1, 2})
	f := From(ctx)
	if !f.Restrict || !f.Allows(2) || f.Allows(3) {
		t.Fatalf("набор {1,2}: %+v", f)
	}
	if From(With(context.Background(), nil)).Allows(1) {
		t.Fatal("пустой набор не должен пускать никого")
	}
}
