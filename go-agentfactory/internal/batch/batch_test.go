package batch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSpec(t *testing.T, dir, id, extra string) {
	t.Helper()
	content := "spec_id: " + id + "\ntitle: " + id + "\nprofile: backend-java\n" + extra
	if err := os.WriteFile(filepath.Join(dir, id+".yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeDAGConflitoEOpenQuestion(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "base", "target:\n  modules: [pix]\n")
	writeSpec(t, dir, "dependente", "depends_on: [base]\ntarget:\n  modules: [pix]\nopen_questions:\n  - \"qual timeout?\"\n")
	r, err := Analyze(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Ready() {
		t.Fatalf("lote deveria estar pronto: %v", r.Problems)
	}
	if strings.Join(r.Order, ",") != "base,dependente" {
		t.Fatalf("ordem DAG errada: %v", r.Order)
	}
	if len(r.Conflicts["pix"]) != 2 {
		t.Fatalf("conflito de módulo não detectado: %v", r.Conflicts)
	}
	found := false
	for _, w := range r.Warnings {
		if strings.Contains(w, "open_question") {
			found = true
		}
	}
	if !found {
		t.Fatalf("open_question não reportada: %v", r.Warnings)
	}
}

func TestAnalyzeCicloBloqueia(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "a", "depends_on: [b]\n")
	writeSpec(t, dir, "b", "depends_on: [a]\n")
	r, _ := Analyze(dir)
	if r.Ready() {
		t.Fatal("ciclo deveria bloquear o lote")
	}
}
