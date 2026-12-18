package http

import (
	"net/http/httptest"
	"testing"
)

// Браузер шлёт Origin сайта, а Host у orchestrator — внутренний адрес:
// апгрейд не должен отклоняться по Origin (доступ проверяет terminal-proxy).
func TestUpgraderAcceptsForeignOrigin(t *testing.T) {
	r := httptest.NewRequest("GET", "http://orchestrator:8081/sandboxes/x/terminal", nil)
	r.Header.Set("Origin", "https://stage.stackforge.su")
	if upgrader.CheckOrigin == nil || !upgrader.CheckOrigin(r) {
		t.Fatal("апгрейд с Origin сайта отклоняется — терминал получит 403")
	}
}
