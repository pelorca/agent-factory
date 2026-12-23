package gatereport

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"agentfactory/internal/workspace"
)

func reportFixture(t *testing.T) (string, Report) {
	t.Helper()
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
	return repo, r
}

func TestWriteRequireFreshAndTamper(t *testing.T) {
	repo, r := reportFixture(t)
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

func TestRequireRejectsExpiredEvidence(t *testing.T) {
	repo, r := reportFixture(t)
	now := time.Now().UTC()
	r.StartedAt = now.Add(-26 * time.Hour).Format(time.RFC3339Nano)
	r.FinishedAt = now.Add(-25 * time.Hour).Format(time.RFC3339Nano)
	if err := Write(r); err != nil {
		t.Fatal(err)
	}
	got, err := Require(r.SpecID, r.PlanID, repo)
	if !errors.Is(err, ErrExpired) || got.Commit != r.Commit || got.Tree != r.Tree {
		t.Fatalf("relatório expirado: %+v, %v", got, err)
	}
	if ok, _ := Fresh(r.SpecID, repo); ok {
		t.Fatal("relatório expirado marcado como fresco")
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("outro candidato"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Require(r.SpecID, r.PlanID, repo); err == nil || errors.Is(err, ErrExpired) {
		t.Fatalf("árvore diferente não deve permitir renovação: %v", err)
	}
}
