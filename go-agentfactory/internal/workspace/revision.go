package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Revision struct {
	Head string `json:"head"`
	Tree string `json:"tree"`
	Diff string `json:"diff"`
}

// Snapshot resolves the tracked and non-ignored worktree contents without
// altering the developer's index. The full diff is bound by the Git tree ID.
func Snapshot(ctx context.Context, dir string) (Revision, error) {
	tmp, err := os.MkdirTemp("", "agentfactory-index-*")
	if err != nil {
		return Revision{}, err
	}
	defer os.RemoveAll(tmp)
	env := []string{}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_INDEX_FILE=") {
			env = append(env, v)
		}
	}
	env = append(env, "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s no worktree: %w", args[0], err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	head, err := git("rev-parse", "--verify", "HEAD")
	if err != nil {
		return Revision{}, err
	}
	if _, err = git("read-tree", head); err != nil {
		return Revision{}, err
	}
	if _, err = git("add", "-A", "--", "."); err != nil {
		return Revision{}, err
	}
	tree, err := git("write-tree")
	if err != nil {
		return Revision{}, err
	}
	diff, err := git("diff", "--no-ext-diff", "--no-textconv", "--no-color", "--stat", head, tree, "--")
	if err != nil {
		return Revision{}, err
	}
	return Revision{Head: head, Tree: tree, Diff: diff}, nil
}

// CommitCandidate captures a stable review candidate on the spec branch.
// Gates must not be tied to the branch's old HEAD when there are edits.
func CommitCandidate(ctx context.Context, dir, specID string) (Revision, error) {
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		b, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(b)))
		}
		return strings.TrimSpace(string(b)), nil
	}
	branch, err := git("branch", "--show-current")
	if err != nil {
		return Revision{}, err
	}
	if branch != BranchName(specID) {
		return Revision{}, fmt.Errorf("worktree está na branch %q, esperada %q", branch, BranchName(specID))
	}
	rev, err := Snapshot(ctx, dir)
	if err != nil {
		return rev, err
	}
	headTree, err := git("rev-parse", "HEAD^{tree}")
	if err != nil {
		return rev, err
	}
	if headTree != rev.Tree {
		if _, err = git("add", "-A", "--", "."); err != nil {
			return rev, err
		}
		if _, err = git("commit", "-m", "AgentFactory: candidato "+specID); err != nil {
			return rev, err
		}
	}
	actual, err := Snapshot(ctx, dir)
	if err != nil {
		return rev, err
	}
	headTree, err = git("rev-parse", "HEAD^{tree}")
	if err != nil {
		return rev, err
	}
	if headTree != actual.Tree || actual.Tree != rev.Tree {
		return actual, fmt.Errorf("worktree mudou ao gravar candidato; gates ainda não foram executados")
	}
	return actual, nil
}

// ReviewDiff shows changes from the base merge point to the approved commit.
func ReviewDiff(ctx context.Context, dir, base, head string) (string, error) {
	if base == "" {
		base = "main"
	}
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("branch base %q não encontrada: %w", base, err)
	}
	cmd = exec.CommandContext(ctx, "git", "diff", "--no-ext-diff", "--no-textconv", "--no-color", strings.TrimSpace(string(b))+"..."+head, "--")
	cmd.Dir = dir
	b, err = cmd.Output()
	if err != nil {
		return "", fmt.Errorf("diff do candidato: %w", err)
	}
	if len(b) > 64<<10 {
		b = append(b[:64<<10], []byte("\n[Prévia limitada. Abra o diff completo localmente para revisar esta árvore.]\n")...)
	}
	return string(b), nil
}

// GateCheckout creates an isolated detached checkout of the exact candidate.
// Ignored output from a previous Maven run cannot influence the clean checkout.
func GateCheckout(ctx context.Context, dir, commit string) (string, func() error, error) {
	root, err := os.MkdirTemp("", "agentfactory-gates-*")
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(root, "candidate")
	cmd := exec.CommandContext(ctx, "git", "worktree", "add", "--detach", path, commit)
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(root)
		return "", nil, fmt.Errorf("checkout dos gates: %w: %s", err, b)
	}
	return path, func() error {
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cleanup, "git", "worktree", "remove", "--force", path)
		cmd.Dir = dir
		b, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("limpeza do checkout dos gates: %w: %s", err, b)
		}
		return os.RemoveAll(root)
	}, nil
}
