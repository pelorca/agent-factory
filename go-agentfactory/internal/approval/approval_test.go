package approval

import (
	"testing"
	"time"
)

func TestAskDecideWait(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	if err := Ask("feature-x", "pr_creation", "Aprovar PR?"); err != nil {
		t.Fatal(err)
	}
	if err := Decide("feature-x", false, "eduardo", ""); err == nil {
		t.Fatal("rejeição sem comentário deveria falhar")
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		Decide("feature-x", true, "eduardo", "pode ir")
	}()
	req, err := Wait("feature-x", 5*time.Millisecond, 2*time.Second)
	if err != nil || req.Decision != "approved" || req.DecidedBy != "eduardo" {
		t.Fatalf("wait falhou: %+v %v", req, err)
	}
	if err := Decide("feature-x", true, "eduardo", "de novo"); err == nil {
		t.Fatal("decisão duplicada deveria falhar")
	}
}
