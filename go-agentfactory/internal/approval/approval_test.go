package approval

import (
	"testing"
	"time"
)

func TestAskDecideWait(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	req, err := Ensure("feature-x", "pr_creation", "Aprovar PR?", Evidence{PlanID: "plan"})
	if err != nil {
		t.Fatal(err)
	}
	if err := Decide("feature-x", req.ID, false, "eduardo", ""); err == nil {
		t.Fatal("rejeição sem comentário deveria falhar")
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		Decide("feature-x", req.ID, true, "eduardo", "pode ir")
	}()
	req, err = Wait("feature-x", req.ID, 5*time.Millisecond, 2*time.Second)
	if err != nil || req.Decision != "approved" || req.DecidedBy != "eduardo" {
		t.Fatalf("wait falhou: %+v %v", req, err)
	}
	if err := Decide("feature-x", req.ID, true, "eduardo", "de novo"); err == nil {
		t.Fatal("decisão duplicada deveria falhar")
	}
}

func TestChangingEvidenceRejectsStaleDecision(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	first, err := Ensure("one", "pr_creation", "ver?", Evidence{PlanID: "a"})
	if err != nil {
		t.Fatal(err)
	}
	current, err := Ensure("one", "pr_creation", "ver?", Evidence{PlanID: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == current.ID {
		t.Fatal("pedido não mudou ao mudar artefato")
	}
	if err := Decide("one", first.ID, true, "reviewer", ""); err == nil {
		t.Fatal("pedido antigo aceito")
	}
	if err := Decide("one", current.ID, true, "reviewer", ""); err != nil {
		t.Fatal(err)
	}
	same, err := Ensure("one", "pr_creation", "ver?", Evidence{PlanID: "b"})
	if err != nil || same.ID != current.ID || same.Decision != "approved" {
		t.Fatalf("retomada perdeu decisão: %+v %v", same, err)
	}
}
