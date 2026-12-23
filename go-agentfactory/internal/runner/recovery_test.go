package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentfactory/internal/approval"
	"agentfactory/internal/gatereport"
	"agentfactory/internal/pullrequest"
	"agentfactory/internal/state"
)

type recoveryFixture struct {
	r                            *Runner
	impl, gates, review, publish int
	failReview                   bool
}

func newRecoveryFixture(t *testing.T) *recoveryFixture {
	t.Helper()
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	dir, repo, _ := pilotRepo(t)
	r := New(dir, "", pilotSpec(repo))
	r.Options.QueueMode = true
	r.Options.LookPath = func(string) (string, error) { return "fixture", nil }
	f := &recoveryFixture{r: r}
	r.Options.RunCommand = func(_ context.Context, _ string, args []string, stdin string) (string, error) {
		switch {
		case strings.Contains(stdin, "Stage: backend_impl"):
			f.impl++
			return "", os.WriteFile(filepath.Join(r.Options.WorkDir, "App.java"), []byte("candidato\n"), 0600)
		case strings.Contains(strings.Join(args, " "), "maven-fixture"):
			f.gates++
			return "verde", nil
		case strings.Contains(stdin, "Stage: goldfish_review"):
			f.review++
			if f.failReview {
				return "", errors.New("review interrompido")
			}
			return `{"verdict":"approved","findings":[]}`, nil
		default:
			t.Fatalf("comando inesperado: %v", args)
			return "", nil
		}
	}
	r.Options.PublishPR = func(_ context.Context, req pullrequest.Request, _ pullrequest.Command) (pullrequest.Result, error) {
		f.publish++
		return pullrequest.Result{URL: "https://github.com/example/test/pull/12", Head: req.Commit}, nil
	}
	return f
}

func (f *recoveryFixture) expectPending(t *testing.T) approval.Request {
	t.Helper()
	if err := f.r.Run(); !errors.Is(err, ErrHeld) {
		t.Fatalf("esperava aprovação pendente: %v", err)
	}
	a, err := approval.Read(f.r.Spec.SpecID)
	if err != nil || a.Decision != "" || a.Stage != "pr_creation" {
		t.Fatalf("pedido pendente: %+v %v", a, err)
	}
	return a
}

func (f *recoveryFixture) ageEvidence(t *testing.T) {
	t.Helper()
	r := f.r
	id := r.Spec.SpecID
	report, err := gatereport.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	report.StartedAt = time.Now().Add(-26 * time.Hour).Format(time.RFC3339Nano)
	report.FinishedAt = time.Now().Add(-25 * time.Hour).Format(time.RFC3339Nano)
	if err := gatereport.Write(report); err != nil {
		t.Fatal(err)
	}
	report, err = gatereport.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	old, err := approval.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.StoreJSON(r.reviewPath(), reviewRecord{report.PlanID, report.Commit, report.Tree, report.Hash, old.Evidence.Review}); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredPRRetryRefreshesSameCandidateAndRequiresNewApproval(t *testing.T) {
	f := newRecoveryFixture(t)
	before := f.expectPending(t)
	id := f.r.Spec.SpecID
	if err := approval.Decide(id, before.ID, true, "fixture", ""); err != nil {
		t.Fatal(err)
	}
	f.ageEvidence(t)
	// An interruption after new gates must not turn the next retry into a
	// report/review mismatch or let it reuse the prior approval.
	f.failReview = true
	if err := f.r.Run(); err == nil || !strings.Contains(err.Error(), "review interrompido") {
		t.Fatalf("esperava interrupção: %v", err)
	}
	if f.publish != 0 || state.Read(id).RefreshCandidate == nil {
		t.Fatal("esperava candidato fixado, sem publicação")
	}
	if _, err := approval.Read(id); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("o pedido anterior não foi retirado: %v", err)
	}
	if err := state.Update(id, func(s *state.State) error { s.Status = ""; return nil }); err != nil {
		t.Fatal(err)
	}
	f.failReview = false
	after := f.expectPending(t)
	if after.ID == before.ID || after.Evidence.Revision != before.Evidence.Revision || after.Evidence.ReportDigest == before.Evidence.ReportDigest {
		t.Fatalf("esperava nova evidência para o mesmo candidato: %s -> %s", before.ID, after.ID)
	}
	if f.impl != 1 || f.gates != 3 || f.review != 3 || f.publish != 0 || state.Read(id).RefreshCandidate != nil {
		t.Fatalf("impl=%d gates=%d review=%d publish=%d", f.impl, f.gates, f.review, f.publish)
	}
	if err := approval.Decide(id, before.ID, true, "fixture", ""); err == nil {
		t.Fatal("aceitou aprovação antiga")
	}
	if err := approval.Decide(id, after.ID, true, "fixture", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.r.Run(); err != nil {
		t.Fatal(err)
	}
	if st := state.Read(id); f.publish != 1 || st.PRHead != after.Evidence.Revision.Head || st.Status != state.StatusCompleted {
		t.Fatalf("publicações=%d, estado=%+v", f.publish, st)
	}
}

func TestRejectionProducesNewPendingRequest(t *testing.T) {
	f := newRecoveryFixture(t)
	before := f.expectPending(t)
	id := f.r.Spec.SpecID
	if err := approval.Decide(id, before.ID, false, "fixture", "revise o critério"); err != nil {
		t.Fatal(err)
	}
	after := f.expectPending(t)
	if after.ID == before.ID || after.Evidence.PredecessorAttempt <= before.Evidence.PredecessorAttempt || f.publish != 0 {
		t.Fatalf("rejeição não produziu novo pedido: %s -> %s", before.ID, after.ID)
	}
	if err := approval.Decide(id, before.ID, true, "fixture", ""); err == nil {
		t.Fatal("aceitou decisão para o pedido rejeitado")
	}
}

func TestExpiredEvidenceForChangedCandidateDoesNotRefresh(t *testing.T) {
	f := newRecoveryFixture(t)
	pending := f.expectPending(t)
	id := f.r.Spec.SpecID
	f.ageEvidence(t)
	if err := approval.Decide(id, pending.ID, true, "fixture", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.r.Options.WorkDir, "App.java"), []byte("mudou\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.r.Run(); err == nil || !strings.Contains(err.Error(), "mudou depois dos gates") {
		t.Fatalf("esperava falha fechada: %v", err)
	}
	if f.gates != 1 || f.review != 1 || f.publish != 0 {
		t.Fatal("candidato diferente acionou renovação ou publicação")
	}
}
