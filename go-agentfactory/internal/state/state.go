package state

import (
	"encoding/json"
	"os"
	"sync"
)

var mu sync.Mutex

// State representa o estado atual de execução de uma spec
type State struct {
	CurrentSpec   string `json:"current_spec"`
	CurrentStage  string `json:"current_stage"`
	LastCompleted string `json:"last_completed"`
	Next          string `json:"next"`
	Error         string `json:"error"`
	ErrorFile     string `json:"error_file"`
	FailedStage   string `json:"failed_stage"`
	FailedAt      string `json:"failed_at"`
	StartedAt     string `json:"started_at"`
	UpdatedAt     string `json:"updated_at"`
	RetryCount    int    `json:"retry_count"`
	PRUrl         string `json:"pr_url"`
	SpecArchived  string `json:"spec_archived"`
	CompletedAt   string `json:"completed_at"`
	RecoveredAt   string `json:"recovered_at"`
}

// Path retorna o caminho do arquivo de estado para uma spec
func Path(specFile string) string {
	return specFile + ".state.json"
}

// Read lê o estado de uma spec
func Read(specFile string) State {
	var s State
	data, err := os.ReadFile(Path(specFile))
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	return s
}

// Write grava o estado de uma spec
func Write(specFile string, s State) error {
	mu.Lock()
	defer mu.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Path(specFile), data, 0644)
}

// New cria um estado inicial para uma spec
func New(specFile, stageName string) State {
	return State{
		CurrentSpec:  specFile,
		CurrentStage: stageName,
		StartedAt:    nowISO(),
		UpdatedAt:    nowISO(),
	}
}

func nowISO() string {
	return "placeholder" // será sobrescrito pelo pacote que usa
}
