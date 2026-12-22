// Package pullrequest publishes only the already-approved candidate. It uses the
// developer's existing Git and GitHub CLI configuration, with no stored token.
package pullrequest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"agentfactory/internal/workspace"
)

type Request struct{ Dir, SpecID, Title, Base, Head, Commit, Tree, Body string }
type Result struct {
	URL    string `json:"url"`
	Head   string `json:"headRefOid"`
	State  string `json:"state"`
	Base   string `json:"baseRefName"`
	Branch string `json:"headRefName"`
	Cross  bool   `json:"isCrossRepository"`
}
type Command func(context.Context, string, []string, io.Reader) (string, error)

var repoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)

func repository(remote string) (string, error) {
	remote = strings.TrimSpace(remote)
	var path string
	if strings.HasPrefix(remote, "git@github.com:") {
		path = strings.TrimPrefix(remote, "git@github.com:")
	} else {
		u, err := url.Parse(remote)
		if err != nil || (u.Scheme != "https" && u.Scheme != "ssh") || u.Host != "github.com" || (u.Scheme == "https" && u.User != nil) || u.RawQuery != "" || u.Fragment != "" {
			return "", fmt.Errorf("origin deve apontar para um repositório GitHub explícito")
		}
		path = strings.TrimPrefix(u.Path, "/")
	}
	path = strings.TrimSuffix(path, ".git")
	if !repoName.MatchString(path) {
		return "", fmt.Errorf("owner/repo inválido no origin")
	}
	return path, nil
}

func Publish(ctx context.Context, r Request, command Command) (Result, error) {
	if r.Commit == "" || r.Tree == "" || r.Head != workspace.BranchName(r.SpecID) || r.Base == "" || r.Base == r.Head {
		return Result{}, fmt.Errorf("revisão e branches explícitas obrigatórias para PR")
	}
	if command == nil {
		command = func(ctx context.Context, name string, args []string, stdin io.Reader) (string, error) {
			c := exec.CommandContext(ctx, name, args...)
			c.Dir = r.Dir
			c.Stdin = stdin
			c.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GIT_TERMINAL_PROMPT=0")
			b, err := c.Output()
			return strings.TrimSpace(string(b)), err
		}
	}
	git := func(args ...string) (string, error) { return command(ctx, "git", args, nil) }
	gh := func(stdin io.Reader, args ...string) (string, error) { return command(ctx, "gh", args, stdin) }
	fetch, err := git("remote", "get-url", "origin")
	if err != nil {
		return Result{}, fmt.Errorf("origin ausente: %w", err)
	}
	push, err := git("remote", "get-url", "--push", "origin")
	if err != nil {
		return Result{}, fmt.Errorf("destino de push não verificado: %w", err)
	}
	repo, err := repository(fetch)
	if err != nil {
		return Result{}, err
	}
	dest, err := repository(push)
	if err != nil || !strings.EqualFold(repo, dest) {
		return Result{}, fmt.Errorf("origem de leitura e destino de push divergem")
	}
	branch, err := git("branch", "--show-current")
	if err != nil || branch != r.Head {
		return Result{}, fmt.Errorf("a branch do worktree não corresponde à revisão candidata")
	}
	if _, err := gh(nil, "auth", "status", "--hostname", "github.com"); err != nil {
		return Result{}, fmt.Errorf("GitHub CLI não autenticado para github.com: %w", err)
	}
	find := func() (Result, bool, error) {
		var rows []Result
		data, err := gh(nil, "pr", "list", "--repo", repo, "--head", r.Head, "--state", "all", "--limit", "100", "--json", "url,headRefOid,state,baseRefName,headRefName,isCrossRepository")
		if err != nil {
			return Result{}, false, fmt.Errorf("não pude reconciliar PRs existentes: %w", err)
		}
		if err := json.Unmarshal([]byte(data), &rows); err != nil {
			return Result{}, false, err
		}
		for _, pr := range rows {
			if pr.Cross || pr.Branch != r.Head {
				continue
			}
			u, err := url.Parse(pr.URL)
			prefix := "/" + strings.ToLower(repo) + "/pull/"
			if err != nil || u.Scheme != "https" || u.Host != "github.com" || !strings.HasPrefix(strings.ToLower(u.Path), prefix) {
				return Result{}, false, fmt.Errorf("URL de PR não verificada")
			}
			if pr.Base != r.Base || pr.Head != r.Commit || (pr.State != "OPEN" && pr.State != "MERGED") {
				return Result{}, false, fmt.Errorf("já existe PR nesta branch com outra revisão, base ou estado; não abri duplicata")
			}
			return pr, true, nil
		}
		return Result{}, false, nil
	}
	if pr, found, err := find(); err != nil || found {
		return pr, err
	}
	// Send the exact verified commit, not the mutable local branch name.
	if _, err := git("push", "--porcelain", "origin", r.Commit+":refs/heads/"+r.Head); err != nil {
		return Result{}, fmt.Errorf("push do candidato falhou: %w", err)
	}
	_, createErr := gh(strings.NewReader(r.Body), "pr", "create", "--repo", repo, "--head", r.Head, "--base", r.Base, "--title", r.Title, "--body-file", "-")
	if pr, found, checkErr := find(); found {
		return pr, nil
	} else if checkErr != nil {
		return pr, errors.Join(createErr, checkErr)
	}
	return Result{}, errors.Join(fmt.Errorf("PR ainda não confirmado para a revisão %s; retome para reconciliar", r.Commit), createErr)
}
