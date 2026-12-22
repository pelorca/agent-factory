// Package approval persists revision-bound human gate requests and decisions.
package approval

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentfactory/internal/state"
	"agentfactory/internal/workspace"
)

type Evidence struct {
	PlanID             string             `json:"plan_id"`
	Revision           workspace.Revision `json:"revision"`
	Report             string             `json:"gates_report,omitempty"`
	ReportDigest       string             `json:"gates_digest,omitempty"`
	Review             string             `json:"review,omitempty"`
	ReviewDigest       string             `json:"review_digest,omitempty"`
	PredecessorAttempt int                `json:"predecessor_attempt,omitempty"`
}

type Request struct {
	ID        string   `json:"request_id"`
	SpecID    string   `json:"spec_id"`
	Stage     string   `json:"stage"`
	Question  string   `json:"question"`
	Evidence  Evidence `json:"evidence"`
	AskedAt   string   `json:"asked_at"`
	Decision  string   `json:"decision,omitempty"`
	DecidedBy string   `json:"decided_by,omitempty"`
	DecidedAt string   `json:"decided_at,omitempty"`
	Comment   string   `json:"comment,omitempty"`
}

func Path(id string) string { return filepath.Join(state.Dir(id), "approval.json") }

// Ensure keeps a request, including its decision, only for the same artifact.
// A failed/reworked attempt must explicitly retire its request.
func Ensure(id, stage, question string, evidence Evidence) (Request, error) {
	release, err := state.Lease(filepath.Join(state.Dir(id), "approval.lock"))
	if err != nil {
		return Request{}, err
	}
	defer release()
	old, err := Read(id)
	if err == nil && old.ID != "" && old.Stage == stage && old.Evidence == evidence {
		return old, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Request{}, err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Request{}, err
	}
	req := Request{ID: hex.EncodeToString(nonce[:]), SpecID: id, Stage: stage, Question: question, Evidence: evidence, AskedAt: time.Now().Format(time.RFC3339Nano)}
	return req, state.StoreJSON(Path(id), req)
}

func Decide(id, requestID string, approved bool, by, comment string) error {
	release, err := state.Lease(filepath.Join(state.Dir(id), "approval.lock"))
	if err != nil {
		return err
	}
	defer release()
	req, err := Read(id)
	if err != nil {
		return err
	}
	if requestID == "" || req.ID != requestID {
		return fmt.Errorf("pedido de aprovação desatualizado; atualize os dados antes de decidir")
	}
	if req.Decision != "" {
		return fmt.Errorf("pedido já decidido (%s)", req.Decision)
	}
	req.Decision = "approved"
	if !approved {
		if strings.TrimSpace(comment) == "" {
			return fmt.Errorf("rejeição exige comentário")
		}
		req.Decision = "rejected"
	}
	req.DecidedAt = time.Now().Format(time.RFC3339Nano)
	req.DecidedBy = by
	req.Comment = comment
	if err := state.StoreJSON(filepath.Join(state.Dir(id), "decisions", req.ID+".json"), req); err != nil {
		return err
	}
	return state.StoreJSON(Path(id), req)
}

func Retire(id, requestID string) error {
	release, err := state.Lease(filepath.Join(state.Dir(id), "approval.lock"))
	if err != nil {
		return err
	}
	defer release()
	req, err := Read(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if req.ID != requestID {
		return fmt.Errorf("pedido de aprovação mudou")
	}
	return os.Remove(Path(id))
}

func Read(id string) (Request, error) {
	var req Request
	b, err := os.ReadFile(Path(id))
	if err != nil {
		return req, err
	}
	return req, json.Unmarshal(b, &req)
}

func Wait(id, requestID string, poll, timeout time.Duration) (Request, error) {
	if poll <= 0 {
		poll = 2 * time.Second
	}
	start := time.Now()
	for {
		req, err := Read(id)
		if err != nil {
			return req, err
		}
		if req.ID != requestID {
			return req, fmt.Errorf("pedido de aprovação mudou enquanto a spec aguardava")
		}
		if req.Decision != "" && !state.IsPaused(id) {
			return req, nil
		}
		if timeout > 0 && time.Since(start) > timeout {
			return req, fmt.Errorf("gate humano da spec %s sem decisão após %s", id, timeout)
		}
		time.Sleep(poll)
	}
}
