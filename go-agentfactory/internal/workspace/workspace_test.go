package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-b", "main")
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("oi"), 0o644)
	run("add", ".")
	run("commit", "-m", "init")
	return dir
}

func TestPrepareIsolaEReutiliza(t *testing.T) {
	repo := gitRepo(t)
	ws, err := Prepare(repo, "main", "feature-x", "")
	if err != nil {
		t.Fatal(err)
	}
	if ws.Branch != "spec/feature-x" {
		t.Fatal(ws.Branch)
	}
	if _, err := os.Stat(filepath.Join(ws.Dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	// escrita no worktree não aparece no checkout principal
	os.WriteFile(filepath.Join(ws.Dir, "novo.txt"), []byte("x"), 0o644)
	if _, err := os.Stat(filepath.Join(repo, "novo.txt")); !os.IsNotExist(err) {
		t.Fatal("worktree vazou para o checkout principal")
	}
	again, err := Prepare(repo, "main", "feature-x", "")
	if err != nil || again.Dir != ws.Dir {
		t.Fatalf("reutilização falhou: %v %+v", err, again)
	}
	if err := ws.Cleanup(); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareExigeRepoGit(t *testing.T) {
	if _, err := Prepare(t.TempDir(), "main", "x", ""); err == nil {
		t.Fatal("esperava erro para diretório sem .git")
	}
	if _, err := Prepare("", "main", "x", ""); err == nil {
		t.Fatal("esperava erro para repo vazio")
	}
}
