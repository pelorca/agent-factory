package gatereport

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"agentfactory/internal/workspace"
)

func TestWriteRequireFreshAndTamper(t *testing.T) {
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.email", "t@t")
	run("config", "user.name", "t")
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644)
	run("add", ".")
	run("commit", "-qm", "init")
	rev, err := workspace.Snapshot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	r := Report{SpecID: "s1", PlanID: "plan-1", Commit: rev.Head, Tree: rev.Tree,
		StartedAt:  now.Add(-time.Minute).Format(time.RFC3339Nano),
		FinishedAt: now.Format(time.RFC3339Nano),
		Entries:    []Entry{{Command: "go test ./...", ExitOK: true}}}
	if err := Write(r); err != nil {
		t.Fatal(err)
	}
	if _, err := Require("s1", "plan-1", repo); err != nil {
		t.Fatalf("Require válido: %v", err)
	}
	if ok, _ := Fresh("s1", repo); !ok {
		t.Fatal("Fresh deveria ser verdadeiro")
	}
	if _, err := Require("s1", "outro-plano", repo); err == nil {
		t.Fatal("Require deveria rejeitar plano diferente")
	}
	// Árvore mudou depois dos gates: evidência não vale mais.
	os.WriteFile(filepath.Join(repo, "a.txt"), []byte("b"), 0o644)
	if _, err := Require("s1", "plan-1", repo); err == nil {
		t.Fatal("Require deveria rejeitar árvore alterada")
	}
	// Relatório adulterado: hash não bate.
	os.WriteFile(Path("s1"), []byte(`{"spec_id":"s1","plan_id":"plan-1","hash":"sha256:x"}`), 0o644)
	if _, err := Require("s1", "plan-1", repo); err == nil {
		t.Fatal("Require deveria rejeitar hash inválido")
	}
}
