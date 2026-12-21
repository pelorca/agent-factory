// Package state persiste o estado de execução de cada spec.
//
// Um diretório por spec (specs/state/<spec_id>/state.json), escrita
// atômica (temporário + rename), timestamps reais e histórico de
// transições. Estado é artefato local do dev: nunca vai para o git.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var mu sync.Mutex

// Status possíveis de uma spec.
const (
	StatusRunning   = "running"
	StatusPaused    = "paused"
	StatusWaiting   = "waiting_approval"
	StatusFailed    = "failed"
	StatusCompleted = "completed"
	StatusRecovered = "recovered"
)

// Transition é um evento na linha do tempo da spec.
type Transition struct {
	At     string `json:"at"`
	Status string `json:"status"`
	Stage  string `json:"stage,omitempty"`
	Actor  string `json:"actor,omitempty"` // agente, humano ou sistema
	Note   string `json:"note,omitempty"`
}

// State representa o estado atual de execução de uma spec.
type State struct {
	CurrentSpec   string       `json:"current_spec"`
	Status        string       `json:"status"`
	CurrentStage  string       `json:"current_stage"`
	LastCompleted string       `json:"last_completed"`
	Next          string       `json:"next"`
	Error         string       `json:"error"`
	FailedStage   string       `json:"failed_stage"`
	FailedAt      string       `json:"failed_at"`
	StartedAt     string       `json:"started_at"`
	UpdatedAt     string       `json:"updated_at"`
	RetryCount    int          `json:"retry_count"`
	PRUrl         string       `json:"pr_url"`
	CompletedAt   string       `json:"completed_at"`
	RecoveredAt   string       `json:"recovered_at"`
	History       []Transition `json:"history,omitempty"`
}

// Dir retorna o diretório de estado da spec.
// AGENTFACTORY_STATE_DIR sobrescreve a raiz (testes/uso avançado).
func Dir(specID string) string {
	root := os.Getenv("AGENTFACTORY_STATE_DIR")
	if root == "" {
		root = filepath.Join("specs", "state")
	}
	return filepath.Join(root, sanitize(specID))
}

// Path retorna o caminho do arquivo de estado da spec.
func Path(specID string) string {
	return filepath.Join(Dir(specID), "state.json")
}

func sanitize(id string) string {
	id = filepath.Base(strings.TrimSpace(id))
	id = strings.TrimSuffix(id, ".yaml")
	id = strings.TrimSuffix(id, ".yml")
	if id == "" || id == "." {
		return "spec"
	}
	return id
}

// Read lê o estado da spec; inexistente retorna estado vazio.
func Read(specID string) State {
	var s State
	data, err := os.ReadFile(Path(specID))
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	return s
}

// Write grava o estado atomicamente (temporário no mesmo diretório + rename),
// atualizando UpdatedAt. Funciona em macOS e Windows.
func Write(specID string, s State) error {
	mu.Lock()
	defer mu.Unlock()
	s.UpdatedAt = nowISO()
	if s.CurrentSpec == "" {
		s.CurrentSpec = sanitize(specID)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := Dir(specID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, Path(specID))
}

// New cria o estado inicial de uma execução.
func New(specID, stageName string) State {
	now := nowISO()
	return State{
		CurrentSpec:  sanitize(specID),
		Status:       StatusRunning,
		CurrentStage: stageName,
		StartedAt:    now,
		UpdatedAt:    now,
		History:      []Transition{{At: now, Status: StatusRunning, Stage: stageName, Actor: "sistema", Note: "execução iniciada"}},
	}
}

// Transition registra uma mudança de status/stage no histórico e persiste.
func TransitionTo(specID string, s State, status, stage, actor, note string) State {
	s.Status = status
	if stage != "" {
		s.CurrentStage = stage
	}
	s.History = append(s.History, Transition{At: nowISO(), Status: status, Stage: s.CurrentStage, Actor: actor, Note: note})
	_ = Write(specID, s)
	return Read(specID)
}

// Recover reconcilia estado órfão: spec marcada running sem processo
// (queda/reinício) vira recovered, pronta para retomada explícita,
// em vez de parecer que ainda está executando.
func Recover(specID string) (State, bool) {
	s := Read(specID)
	if s.Status != StatusRunning {
		return s, false
	}
	s.RecoveredAt = nowISO()
	s = TransitionTo(specID, s, StatusRecovered, s.CurrentStage, "sistema",
		"processo anterior não encontrado; aguardando retomada")
	return s, true
}

func nowISO() string {
	return time.Now().Format(time.RFC3339)
}

// Pause marca a spec como pausada manualmente (por card/UI ou CLI).
func Pause(specID string) {
	st := Read(specID)
	TransitionTo(specID, st, StatusPaused, st.CurrentStage, "humano", "pause manual")
}

// Resume retoma uma spec pausada.
func Resume(specID string) {
	st := Read(specID)
	TransitionTo(specID, st, StatusRunning, st.CurrentStage, "humano", "retomada manual")
}

// IsPaused diz se a spec está pausada.
func IsPaused(specID string) bool { return Read(specID).Status == StatusPaused }
