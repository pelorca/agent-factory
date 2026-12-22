// Package workspace isola cada spec em um git worktree próprio.
//
// Specs em paralelo nunca dividem a mesma árvore de trabalho: cada uma
// ganha branch spec/<spec_id> e diretório .worktrees/<spec_id> a partir
// da branch base do repo-alvo. O checkout principal do dev não é tocado.
package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Workspace é a área isolada de uma spec.
type Workspace struct {
	SpecID string
	Repo   string // repo-alvo (checkout principal)
	Branch string // spec/<spec_id>
	Dir    string // diretório do worktree
}

// BranchName retorna a branch da spec.
func BranchName(specID string) string { return "spec/" + specID }

// Prepare cria (ou reutiliza) o worktree da spec a partir de baseBranch.
// root é onde ficam os worktrees; vazio usa <repo>/.worktrees.
func Prepare(repo, baseBranch, specID, root string) (*Workspace, error) {
	if repo == "" {
		return nil, fmt.Errorf("target.repo é obrigatório para executar com isolamento")
	}
	if baseBranch == "" {
		baseBranch = "main"
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(abs, ".git")); err != nil {
		return nil, fmt.Errorf("target.repo %s não é um repositório git", repo)
	}
	if root == "" {
		root = filepath.Join(abs, ".worktrees")
	}
	ws := &Workspace{SpecID: specID, Repo: abs, Branch: BranchName(specID),
		Dir: filepath.Join(root, specID)}
	if _, err := os.Stat(filepath.Join(ws.Dir, ".git")); err == nil {
		branch, err := exec.Command("git", "-C", ws.Dir, "branch", "--show-current").Output()
		if err != nil || strings.TrimSpace(string(branch)) != ws.Branch {
			return nil, fmt.Errorf("worktree existente não corresponde à branch %s", ws.Branch)
		}
		common := func(dir string) (string, error) {
			b, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
			return filepath.Clean(strings.TrimSpace(string(b))), err
		}
		source, err := common(abs)
		if err != nil {
			return nil, err
		}
		existing, err := common(ws.Dir)
		if err != nil || source != existing {
			return nil, fmt.Errorf("worktree existente aponta para outro repositório")
		}
		return ws, nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	args := []string{"-C", abs, "worktree", "add", "-b", ws.Branch, ws.Dir, baseBranch}
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		// Branch já existe (retomada após limpeza do diretório): anexa.
		args = []string{"-C", abs, "worktree", "add", ws.Dir, ws.Branch}
		out2, err2 := exec.Command("git", args...).CombinedOutput()
		if err2 != nil {
			return nil, fmt.Errorf("git worktree add falhou: %s / %s",
				strings.TrimSpace(string(out)), strings.TrimSpace(string(out2)))
		}
	}
	return ws, nil
}

// Cleanup remove o worktree (a branch spec/<id> é preservada para o PR).
func (w *Workspace) Cleanup() error {
	out, err := exec.Command("git", "-C", w.Repo, "worktree", "remove", "--force", w.Dir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree remove falhou: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
