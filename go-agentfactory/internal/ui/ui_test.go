package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentfactory/internal/state"
)

func TestUIExigeTokenEPauseFunciona(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	state.Write("feature-x", state.New("feature-x", "impl"))
	s := New(t.TempDir())
	h := s.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/specs", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem token deveria ser 401, veio %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/specs/feature-x/pause?token="+s.Token, nil))
	if rec.Code != http.StatusOK || !state.IsPaused("feature-x") {
		t.Fatalf("pause falhou: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/?token="+s.Token, nil))
	if !strings.Contains(rec.Body.String(), "Panda") {
		t.Fatal("UI embutida não serviu")
	}
}
