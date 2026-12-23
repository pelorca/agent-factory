// Package gatereport keeps local gate evidence for one Git commit and tree.
// The corporate CI remains authoritative. This file is not a signed attestation.
package gatereport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentfactory/internal/state"
	"agentfactory/internal/workspace"
)

type Entry struct {
	Command    string `json:"command"`
	ExitOK     bool   `json:"exit_ok"`
	DurationMs int64  `json:"duration_ms"`
	Diagnostic string `json:"diagnostic,omitempty"`
}

type Report struct {
	SpecID     string  `json:"spec_id"`
	PlanID     string  `json:"plan_id"`
	Commit     string  `json:"commit"`
	Tree       string  `json:"tree"`
	StartedAt  string  `json:"started_at"`
	FinishedAt string  `json:"finished_at"`
	Entries    []Entry `json:"entries"`
	Error      string  `json:"error,omitempty"`
	AllGreen   bool    `json:"all_green"`
	Hash       string  `json:"hash"`
}

func Path(id string) string { return filepath.Join(state.Dir(id), "gates-report.json") }
func checksum(r Report) string {
	r.Hash = ""
	b, _ := json.Marshal(r)
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}
func Write(r Report) error {
	r.AllGreen = len(r.Entries) > 0 && r.Error == "" && r.Commit != "" && r.Tree != "" && r.PlanID != ""
	for _, e := range r.Entries {
		if !e.ExitOK {
			r.AllGreen = false
		}
	}
	r.Hash = checksum(r)
	return state.StoreJSON(Path(r.SpecID), r)
}
func Read(id string) (Report, error) {
	var r Report
	b, err := os.ReadFile(Path(id))
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	return r, err
}
func HeadCommit(dir string) string {
	b, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

var ErrExpired = errors.New("relatório de gates expirado")

func Require(id, plan, dir string) (Report, error) {
	r, err := Read(id)
	if err != nil {
		return r, fmt.Errorf("sem relatório de gates para %s: %w", id, err)
	}
	if r.SpecID != id || r.PlanID == "" || (plan != "" && r.PlanID != plan) || r.Hash != checksum(r) {
		return r, fmt.Errorf("relatório não corresponde à spec/plano ou está incompleto")
	}
	if !r.AllGreen || r.Commit == "" || r.Tree == "" || len(r.Entries) == 0 {
		return r, fmt.Errorf("última rodada de gates não foi verde para uma revisão verificável")
	}
	for _, e := range r.Entries {
		if !e.ExitOK {
			return r, fmt.Errorf("relatório contém gate reprovado")
		}
	}
	started, startErr := time.Parse(time.RFC3339Nano, r.StartedAt)
	finished, finishErr := time.Parse(time.RFC3339Nano, r.FinishedAt)
	now := time.Now()
	if startErr != nil || finishErr != nil || finished.Before(started) || finished.After(now) {
		return r, fmt.Errorf("data dos gates inválida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rev, err := workspace.Snapshot(ctx, dir)
	if err != nil {
		return r, err
	}
	if rev.Head != r.Commit || rev.Tree != r.Tree {
		return r, fmt.Errorf("commit ou árvore mudou depois dos gates")
	}
	// A expiração só é recuperável se o relatório e a revisão forem válidos.
	if now.Sub(finished) > 24*time.Hour {
		return r, ErrExpired
	}
	return r, nil
}
func Fresh(id, dir string) (bool, string) {
	if _, err := Require(id, "", dir); err != nil {
		return false, err.Error()
	}
	return true, "gates verdes para o commit e a árvore atuais"
}

// InstallPrePush refuses to overwrite an unrelated local hook.
func InstallPrePush(repoDir, specID, binary string) (string, error) {
	b, err := exec.Command("git", "-C", repoDir, "rev-parse", "--git-path", "hooks/pre-push").Output()
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(string(b))
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoDir, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	root, err := filepath.Abs(state.Root())
	if err != nil {
		return "", err
	}
	hook := fmt.Sprintf("#!/bin/sh\n# AgentFactory: relatório para a ponta enviada da spec\nwhile read -r local_ref local_oid remote_ref remote_oid; do\n  if [ \"$remote_ref\" = %s ] && [ \"$local_ref\" != \"(delete)\" ]; then\n    [ \"$(git rev-parse HEAD)\" = \"$local_oid\" ] && AGENTFACTORY_STATE_DIR=%s %s gates check %s . || exit 1\n  fi\ndone\n", quote("refs/heads/"+workspace.BranchName(specID)), quote(root), quote(binary), quote(specID))
	existing, err := os.ReadFile(path)
	if err == nil {
		if string(existing) == hook {
			return path, nil
		}
		return "", fmt.Errorf("pre-push existente preservado; integre a checagem manualmente")
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(hook); err != nil {
		_ = f.Close()
		return "", err
	}
	return path, f.Close()
}
