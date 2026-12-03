package fixture

import (
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	srv := NewServer(DefaultConfig(), &Handlers{Repo: MemoryRepo{}})
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
	if rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
}
