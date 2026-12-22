package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
