package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSetupRouterHealth(t *testing.T) {
	r := SetupRouter(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/health, got %d: %s", rec.Code, rec.Body.String())
	}
}
