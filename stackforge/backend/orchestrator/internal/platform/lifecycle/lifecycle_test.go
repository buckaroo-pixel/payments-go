package lifecycle

import "testing"

// До начала остановки Draining ложно, после — истинно, Done закрыт; повтор безвреден.
func TestBeginShutdown(t *testing.T) {
	if Draining() {
		t.Fatal("остановка не начата, а Draining истинно")
	}
	BeginShutdown()
	BeginShutdown()
	if !Draining() {
		t.Fatal("после BeginShutdown Draining должно быть истинно")
	}
	select {
	case <-Done():
	default:
		t.Fatal("Done должен быть закрыт")
	}
}
