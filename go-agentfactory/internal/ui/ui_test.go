package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentfactory/internal/approval"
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
	if page := rec.Body.String(); !strings.Contains(page, "Panda") || !strings.Contains(page, "function reviewRenderDiff(") || strings.Contains(page, "/* APPROVAL_REVIEW_JS */") {
		t.Fatal("UI embutida não serviu")
	}
}

func TestApprovalRequiresDisplayedRequestID(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	s := New(t.TempDir())
	h := s.Handler()
	req, err := approval.Ensure("feature-x", "pr_creation", "aprovar?", approval.Evidence{PlanID: "test-plan"})
	if err != nil {
		t.Fatal(err)
	}
	act := func(id string) int {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/approvals", strings.NewReader(fmt.Sprintf(`{"spec_id":"feature-x","request_id":%q,"approved":true}`, id)))
		r.Header.Set("X-Panda-Token", s.Token)
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	if act("stale") == http.StatusOK {
		t.Fatal("aprovação antiga aceita")
	}
	if act(req.ID) != http.StatusOK {
		t.Fatal("aprovação do pedido exibido rejeitada")
	}
}
