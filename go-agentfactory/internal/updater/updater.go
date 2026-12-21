// Package updater trata a atualização de skills/MCPs/base sem quebrar
// execução em andamento: atualização só aplica com a fábrica ociosa
// ou a partir da próxima spec, e a versão usada fica registrada.
package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"agentfactory/internal/metrics"
)

// Manifest descreve as versões instaladas pelo panda-cli.
type Manifest struct {
	SkillsVersion string `json:"skills_version"`
	MCPsVersion   string `json:"mcps_version"`
	BaseVersion   string `json:"base_version"`
}

func manifestPath() string {
	if p := os.Getenv("AGENTFACTORY_MANIFEST"); p != "" {
		return p
	}
	return filepath.Join("specs", "state", "installed-versions.json")
}

// Current lê as versões instaladas.
func Current() Manifest {
	var m Manifest
	data, err := os.ReadFile(manifestPath())
	if err == nil {
		json.Unmarshal(data, &m)
	}
	return m
}

// CanApply diz se é seguro aplicar atualização agora.
func CanApply() (bool, string) {
	m := metrics.Collect()
	if m.Running > 0 {
		return false, fmt.Sprintf("%d spec(s) em execução; atualização vale para a próxima", m.Running)
	}
	return true, "fábrica ociosa"
}

// Apply registra as novas versões (o download/instalação é do panda-cli).
func Apply(next Manifest) error {
	if ok, reason := CanApply(); !ok {
		return fmt.Errorf("atualização adiada: %s", reason)
	}
	if err := os.MkdirAll(filepath.Dir(manifestPath()), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(next, "", "  ")
	tmp := manifestPath() + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, manifestPath())
}
