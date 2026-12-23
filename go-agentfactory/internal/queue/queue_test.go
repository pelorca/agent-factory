package queue

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentfactory/internal/runner"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
)

func draftFile(t *testing.T, dir, id, dep, title string) {
	t.Helper()
	deps := "[]"
	if dep != "" {
		deps = "[" + dep + "]"
	}
	b := fmt.Sprintf("spec_id: %s\ntitle: %s\ntarget: {repo: /local/sample}\ndepends_on: %s\nstages: [{name: impl, harness: claude}]\n", id, title, deps)
	if err := os.WriteFile(filepath.Join(dir, id+".yaml"), []byte(b), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestQueueApprovesExactBatchAndHonorsDependencies(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	draftFile(t, dir, "child", "parent", "Dois")
	draftFile(t, dir, "parent", "", "Um")
	d, err := Review(dir)
	if err != nil || d.ID == "" {
		t.Fatalf("%+v %v", d, err)
	}
	draftFile(t, dir, "child", "parent", "Editado")
	if err := Enqueue(dir, d.ID); err == nil {
		t.Fatal("lote alterado aceito")
	}
	d, err = Review(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(dir, d.ID); err != nil {
		t.Fatal(err)
	}
	draftFile(t, dir, "child", "parent", "Alterado depois da fila")
	calls := []string{}
	run := func(s *spec.Spec) error {
		calls = append(calls, s.SpecID)
		if s.SpecID == "child" && s.Title != "Editado" {
			t.Fatalf("spec rodou conteúdo não aprovado: %s", s.Title)
		}
		st := state.New(s.SpecID, "impl")
		st.Status = state.StatusCompleted
		return state.Write(s.SpecID, st)
	}
	for i := 0; i < 2; i++ {
		worked, err := Step(run)
		if err != nil || !worked {
			t.Fatalf("%v %v", worked, err)
		}
	}
	if strings.Join(calls, ",") != "parent,child" {
		t.Fatal(calls)
	}
	if worked, err := Step(run); worked || err != nil {
		t.Fatalf("executou novamente: %v %v", worked, err)
	}
}

func TestViewsReportWaitingPositionsAndPersistedStageOrder(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	draftFile(t, dir, "a", "", "Ativa")
	draftFile(t, dir, "b", "a", "Depende de a")
	draftFile(t, dir, "c", "", "Independente")
	d, err := Review(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Enqueue(dir, d.ID); err != nil {
		t.Fatal(err)
	}
	active := state.New("a", "gates")
	active.StageOrder = []string{"dev", "gates"}
	if err := state.Write("a", active); err != nil {
		t.Fatal(err)
	}
	rows, err := Views()
	if err != nil || len(rows) != 3 {
		t.Fatalf("%+v %v", rows, err)
	}
	if got := rows[0]; got.Status != state.StatusRunning || got.Position != 0 || strings.Join(got.StageOrder, ",") != "dev,gates" {
		t.Fatalf("active: %+v", got)
	}
	if got := rows[1]; got.Position != 1 || len(got.Depends) != 1 || strings.Join(got.StageOrder, ",") != "impl" {
		t.Fatalf("next: %+v", got)
	}
	if rows[2].Position != 2 {
		t.Fatalf("third: %+v", rows[2])
	}
	stamp, err := time.Parse(time.RFC3339Nano, rows[0].EnqueuedAt)
	if err != nil || stamp.After(time.Now()) || rows[1].EnqueuedAt != rows[0].EnqueuedAt || rows[2].EnqueuedAt != rows[0].EnqueuedAt {
		t.Fatalf("want one timestamp for the approved batch, got %+v (%v)", rows, err)
	}
	active.Status = state.StatusFailed
	if err := state.Write("a", active); err != nil {
		t.Fatal(err)
	}
	rows, err = Views()
	if err != nil || len(rows) != 3 || rows[1].Status != "blocked" || rows[1].Position != 0 || rows[2].Position != 1 {
		t.Fatalf("after failed dependency: %+v %v", rows, err)
	}
}

func TestLegacyQueueKeepsPositionWithoutInventingEntryTime(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	if err := state.StoreJSON(path(), []Job{{ID: "legacy", Title: "Legacy queue item"}}); err != nil {
		t.Fatal(err)
	}
	rows, err := Views()
	if err != nil || len(rows) != 1 || rows[0].Position != 1 || rows[0].EnqueuedAt != "" {
		t.Fatalf("legacy queue: %+v, %v", rows, err)
	}
}

func TestRetryFailedJob(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	draftFile(t, dir, "a", "", "A")
	draft, err := Review(dir)
	if err != nil || draft.ID == "" {
		t.Fatalf("Review: %+v %v", draft, err)
	}
	if err := Enqueue(dir, draft.ID); err != nil {
		t.Fatal(err)
	}
	if err := Retry("a"); err == nil {
		t.Fatal("Retry deveria recusar job que não falhou")
	}
	state.Update("a", func(s *state.State) error {
		s.CurrentSpec = "a"
		s.Status = state.StatusFailed
		s.Error = "harness caiu"
		return nil
	})
	if err := Retry("a"); err != nil {
		t.Fatal(err)
	}
	if st := state.Read("a"); st.Status == state.StatusFailed || st.Error != "" {
		t.Fatalf("estado após retry: %+v", st)
	}
	if err := Retry("inexistente"); err == nil {
		t.Fatal("Retry deveria recusar spec fora da fila")
	}
}

func TestRetryAfterFailureBeforeCheckpoint(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	source := fmt.Sprintf("spec_id: a\ntitle: A\ntarget: {repo: %q}\nstages: [{name: impl, harness: claude}]\n", filepath.ToSlash(target))
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	draft, err := Review(dir)
	if err != nil || draft.ID == "" {
		t.Fatalf("lote: %+v %v", draft, err)
	}
	if err := Enqueue(dir, draft.ID); err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := func(s *spec.Spec) error {
		r := runner.New(dir, "", s)
		r.Options.QueueMode = true
		r.Options.LogDir = filepath.Join(dir, "logs")
		r.Options.LookPath = func(string) (string, error) { return "fixture", nil }
		r.Options.RunCommand = func(context.Context, string, []string, string) (string, error) { calls++; return "OK", nil }
		return r.Run()
	}
	if worked, err := Step(run); !worked || err == nil || !strings.Contains(err.Error(), "não é um repositório git") {
		t.Fatalf("falha inicial: %v %v", worked, err)
	}
	if st := state.Read("a"); st.Status != state.StatusFailed || st.PlanID != "" || calls != 0 {
		t.Fatalf("esperava falha sem checkpoint: %+v; calls=%d", st, calls)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", target}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := Retry("a"); err != nil {
		t.Fatal(err)
	}
	if worked, err := Step(run); !worked || err != nil {
		t.Fatalf("retomada: %v %v", worked, err)
	}
	if st := state.Read("a"); st.Status != state.StatusCompleted || st.PlanID == "" || st.RetryBeforeCheckpoint || calls != 1 {
		t.Fatalf("esperava execução nova concluída: %+v; calls=%d", st, calls)
	}
}
