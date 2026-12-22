package queue

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
