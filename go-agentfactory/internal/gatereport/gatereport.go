// Package gatereport registra a evidência dos gates determinísticos.
//
// Estratégia sem .github/workflows: onde o time não pode mexer no CI
// do repo, o juiz local é a fábrica — gates rodam na máquina do dev,
// o relatório (com hash e commit) vai anexado ao PR e um hook de
// pre-push local impede subir código sem gate verde recente.
// O pipeline corporativo existente continua sendo o juiz final.
package gatereport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentfactory/internal/state"
)

// Entry é um comando de gate executado.
type Entry struct {
	Command    string `json:"command"`
	ExitOK     bool   `json:"exit_ok"`
	DurationMs int64  `json:"duration_ms"`
}

// Report é a evidência completa de uma rodada de gates.
type Report struct {
	SpecID    string  `json:"spec_id"`
	Commit    string  `json:"commit"`
	StartedAt string  `json:"started_at"`
	Entries   []Entry `json:"entries"`
	AllGreen  bool    `json:"all_green"`
	Hash      string  `json:"hash"`
}

func Path(specID string) string {
	return filepath.Join(state.Dir(specID), "gates-report.json")
}

// Write grava o relatório com hash do conteúdo.
func Write(r Report) error {
	r.AllGreen = true
	for _, e := range r.Entries {
		if !e.ExitOK {
			r.AllGreen = false
		}
	}
	data, _ := json.Marshal(r)
	sum := sha256.Sum256(data)
	r.Hash = "sha256:" + hex.EncodeToString(sum[:])
	if err := os.MkdirAll(state.Dir(r.SpecID), 0o755); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(r, "", "  ")
	tmp := Path(r.SpecID) + ".tmp"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(r.SpecID))
}

// Read lê o relatório da spec.
func Read(specID string) (Report, error) {
	var r Report
	data, err := os.ReadFile(Path(specID))
	if err != nil {
		return r, fmt.Errorf("sem relatório de gates para %s", specID)
	}
	err = json.Unmarshal(data, &r)
	return r, err
}

// HeadCommit devolve o HEAD do repo/worktree.
func HeadCommit(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Fresh diz se o relatório é verde e do commit atual.
func Fresh(specID, dir string) (bool, string) {
	r, err := Read(specID)
	if err != nil {
		return false, err.Error()
	}
	if !r.AllGreen {
		return false, "última rodada de gates não foi verde"
	}
	if head := HeadCommit(dir); head != "" && r.Commit != "" && head != r.Commit {
		return false, "código mudou depois dos gates; rode os gates de novo"
	}
	started, err := time.Parse(time.RFC3339, r.StartedAt)
	if err == nil && time.Since(started) > 24*time.Hour {
		return false, "relatório de gates com mais de 24h"
	}
	return true, "gates verdes e recentes"
}

// InstallPrePush instala hook local (só na máquina do dev, nada no repo
// compartilhado) que bloqueia push sem relatório verde e recente.
func InstallPrePush(repoDir, specID, binary string) (string, error) {
	hooksDir := filepath.Join(repoDir, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(hooksDir, "pre-push")
	script := fmt.Sprintf("#!/bin/sh\n# AgentFactory: push só com gates verdes recentes\n%s gates check %s . || exit 1\n",
		binary, specID)
	return path, os.WriteFile(path, []byte(script), 0o755)
}
