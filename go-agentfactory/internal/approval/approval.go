// Package approval implementa o gate humano real.
//
// Quando o pipeline chega num gate, o runner registra o pedido e espera
// a decisão — que pode vir do CLI hoje e da UI do PandaBot amanhã, pelo
// mesmo arquivo: specs/state/<spec_id>/approval.json. Toda decisão fica
// registrada com quem, quando e comentário.
package approval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"agentfactory/internal/state"
)

// Request é o pedido de aprovação pendente.
type Request struct {
	SpecID    string `json:"spec_id"`
	Stage     string `json:"stage"`
	Question  string `json:"question"`
	AskedAt   string `json:"asked_at"`
	Decision  string `json:"decision,omitempty"` // approved | rejected
	DecidedBy string `json:"decided_by,omitempty"`
	DecidedAt string `json:"decided_at,omitempty"`
	Comment   string `json:"comment,omitempty"`
}

func Path(specID string) string {
	return filepath.Join(state.Dir(specID), "approval.json")
}

// Ask registra o pedido (sem decisão) e marca a spec waiting_approval.
func Ask(specID, stage, question string) error {
	req := Request{SpecID: specID, Stage: stage, Question: question,
		AskedAt: time.Now().Format(time.RFC3339)}
	if err := write(req); err != nil {
		return err
	}
	st := state.Read(specID)
	state.TransitionTo(specID, st, state.StatusWaiting, stage, "sistema", question)
	return nil
}

// Decide registra a decisão do humano. Rejeição exige comentário.
func Decide(specID string, approved bool, by, comment string) error {
	req, err := Read(specID)
	if err != nil {
		return err
	}
	if req.Decision != "" {
		return fmt.Errorf("spec %s já foi decidida (%s)", specID, req.Decision)
	}
	if !approved && comment == "" {
		return fmt.Errorf("rejeição exige comentário (ele volta como instrução)")
	}
	if approved {
		req.Decision = "approved"
	} else {
		req.Decision = "rejected"
	}
	req.DecidedBy = by
	req.DecidedAt = time.Now().Format(time.RFC3339)
	req.Comment = comment
	if err := write(req); err != nil {
		return err
	}
	st := state.Read(specID)
	status := state.StatusRunning
	if !approved {
		status = state.StatusPaused
	}
	state.TransitionTo(specID, st, status, req.Stage, "humano",
		req.Decision+": "+comment)
	return nil
}

// Read lê o pedido atual.
func Read(specID string) (Request, error) {
	var req Request
	data, err := os.ReadFile(Path(specID))
	if err != nil {
		return req, fmt.Errorf("nenhuma aprovação pendente para %s", specID)
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return req, err
	}
	return req, nil
}

// Wait bloqueia até a decisão ou o timeout (0 = sem timeout).
func Wait(specID string, poll, timeout time.Duration) (Request, error) {
	if poll <= 0 {
		poll = 2 * time.Second
	}
	deadline := time.Time{}
	if timeout > 0 {
		deadline = time.Now().Add(timeout)
	}
	for {
		req, err := Read(specID)
		if err == nil && req.Decision != "" {
			return req, nil
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return req, fmt.Errorf("gate humano da spec %s sem decisão após %s", specID, timeout)
		}
		time.Sleep(poll)
	}
}

func write(req Request) error {
	if err := os.MkdirAll(state.Dir(req.SpecID), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return err
	}
	tmp := Path(req.SpecID) + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(req.SpecID))
}
