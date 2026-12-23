// Package queue manages an immutable, reviewed local batch and serial execution.
package queue

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"agentfactory/internal/approval"
	"agentfactory/internal/batch"
	"agentfactory/internal/runner"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
)

type Draft struct {
	ID       string      `json:"id"`
	Specs    []DraftSpec `json:"specs"`
	Problems []string    `json:"problems"`
	Warnings []string    `json:"warnings"`
}

type DraftSpec struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Target  string   `json:"target"`
	Depends []string `json:"depends_on,omitempty"`
	YAML    string   `json:"yaml"`
}

type Job struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Depends    []string `json:"depends_on,omitempty"`
	YAML       []byte   `json:"yaml"`
	EnqueuedAt string   `json:"enqueued_at,omitempty"`
}

type JobView struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Depends    []string `json:"depends_on,omitempty"`
	Status     string   `json:"status"`
	StageOrder []string `json:"stage_order,omitempty"`
	Position   int      `json:"position,omitempty"`
	EnqueuedAt string   `json:"enqueued_at,omitempty"`
}

func path() string { return filepath.Join(state.Root(), "queue.json") }

func Review(dir string) (Draft, error) {
	jobs, err := load()
	if err != nil {
		return Draft{}, err
	}
	done := map[string][]byte{}
	for _, j := range jobs {
		done[j.ID] = j.YAML
	}
	r, err := batch.AnalyzeWithFilter(dir, func(id string, b []byte) bool { return bytes.Equal(done[id], b) })
	if errors.Is(err, os.ErrNotExist) {
		return Draft{}, nil
	}
	if err != nil {
		return Draft{}, err
	}
	d := Draft{Warnings: r.Warnings, Problems: r.Problems}
	for _, id := range r.Order {
		s := r.Specs[id]
		if _, exists := done[id]; exists {
			d.Problems = append(d.Problems, id+": spec_id já enfileirado; use outro ID para uma revisão nova")
		}
		if len(s.OpenQuestions) > 0 {
			d.Problems = append(d.Problems, id+": resolva open_questions antes de enfileirar")
		}
		if s.Target.Repo == "" {
			d.Problems = append(d.Problems, id+": informe target.repo para execução")
		}
		if _, _, err := spec.ResolveStages(s, ""); err != nil {
			d.Problems = append(d.Problems, fmt.Sprintf("%s: %v", id, err))
		}
		d.Specs = append(d.Specs, DraftSpec{ID: id, Title: s.Title, Target: s.Target.Repo, Depends: s.DependsOn, YAML: string(r.Sources[id])})
	}
	sort.Strings(d.Warnings)
	sort.Strings(d.Problems)
	if len(d.Problems) == 0 && len(d.Specs) > 0 {
		b, err := json.Marshal(d)
		if err != nil {
			return d, err
		}
		d.ID = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	return d, nil
}

func load() ([]Job, error) {
	b, err := os.ReadFile(path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var jobs []Job
	err = json.Unmarshal(b, &jobs)
	return jobs, err
}

func Views() ([]JobView, error) {
	jobs, err := load()
	if err != nil {
		return nil, err
	}
	rows := make([]JobView, 0, len(jobs))
	position := 0
	for _, job := range jobs {
		st := state.Read(job.ID)
		row := JobView{ID: job.ID, Title: job.Title, Depends: job.Depends, Status: st.Status, StageOrder: st.StageOrder, EnqueuedAt: job.EnqueuedAt}
		if row.Status == "" {
			row.Status = "queued"
			for _, id := range job.Depends {
				if state.Read(id).Status == state.StatusFailed {
					row.Status = "blocked"
					break
				}
			}
			if s, err := spec.ParseBytes(job.YAML); err == nil {
				if stages, _, err := spec.ResolveStages(s, ""); err == nil {
					row.StageOrder = spec.StageOrder(stages)
				}
			}
		}
		if row.Status == "queued" {
			position++
			row.Position = position
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func Enqueue(dir, approvedID string) error {
	release, err := state.Lease(filepath.Join(state.Root(), "queue.lock"))
	if err != nil {
		return err
	}
	defer release()
	draft, err := Review(dir)
	if err != nil {
		return err
	}
	if draft.ID == "" || approvedID != draft.ID {
		return fmt.Errorf("lote inválido ou mudou; revise o YAML e a ordem atual antes de enfileirar")
	}
	jobs, err := load()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, j := range jobs {
		seen[j.ID] = true
	}
	enqueuedAt := time.Now().UTC().Format(time.RFC3339Nano)
	for _, s := range draft.Specs {
		if seen[s.ID] || state.Read(s.ID).CurrentSpec != "" {
			return fmt.Errorf("spec_id %s já usado; não substituí o lote anterior", s.ID)
		}
		jobs = append(jobs, Job{ID: s.ID, Title: s.Title, Depends: s.Depends, YAML: []byte(s.YAML), EnqueuedAt: enqueuedAt})
	}
	return state.StoreJSON(path(), jobs)
}

// Step runs at most one ready job. Dependents can never bypass the check;
// a paused job or a pending human decision does not hold the serial worker.
func Step(run func(*spec.Spec) error) (bool, error) {
	release, ok, err := state.TryLease(filepath.Join(state.Root(), "queue-worker.lock"))
	if err != nil || !ok {
		return false, err
	}
	defer release()
	jobs, err := load()
	if err != nil {
		return false, err
	}
	for _, j := range jobs {
		st := state.Read(j.ID)
		switch st.Status {
		case state.StatusPaused, state.StatusCompleted, state.StatusFailed:
			continue
		case state.StatusWaiting:
			req, err := approval.Read(j.ID)
			if err == nil && req.Decision == "" {
				continue
			}
		}
		ready := true
		for _, dep := range j.Depends {
			if state.Read(dep).Status != state.StatusCompleted {
				ready = false
				break
			}
		}
		if !ready {
			continue
		}
		s, err := spec.ParseBytes(j.YAML)
		if err == nil {
			err = run(s)
		}
		if errors.Is(err, runner.ErrBusy) {
			return false, nil
		}
		if errors.Is(err, runner.ErrHeld) {
			return true, nil
		}
		if err != nil {
			if stErr := state.Update(j.ID, func(s *state.State) error { s.Status = state.StatusFailed; s.Error = err.Error(); return nil }); stErr != nil {
				return true, errors.Join(err, stErr)
			}
		}
		return true, err
	}
	return false, nil
}

func Start(ctx context.Context, logError func(error)) {
	for {
		if ctx.Err() != nil {
			return
		}
		worked, err := Step(func(s *spec.Spec) error { r := runner.New(".", "", s); r.Options.QueueMode = true; return r.Run() })
		if err != nil && logError != nil {
			logError(err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Retry devolve um job falhado para a fila: limpa o estado terminal e
// o worker volta a executá-lo (dependentes bloqueados destravam quando
// ele concluir). Spec concluída ou em execução não pode ser refeita.
func Retry(id string) error {
	release, err := state.Lease(filepath.Join(state.Root(), "queue.lock"))
	if err != nil {
		return err
	}
	defer release()
	jobs, err := load()
	if err != nil {
		return err
	}
	found := false
	for _, j := range jobs {
		if j.ID == id {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("spec %s não está na fila", id)
	}
	return state.Update(id, func(s *state.State) error {
		if s.Status != state.StatusFailed {
			return fmt.Errorf("spec %s não está falhada (status %q); só job falhado pode ser refeito", id, s.Status)
		}
		// O worker pode ter gravado a falha antes de existir um checkpoint.
		s.RetryBeforeCheckpoint = s.PlanID == "" && s.StartedAt == "" && s.CurrentStage == "" && s.LastCompleted == ""
		s.Status = ""
		s.Error = ""
		s.FailedStage = ""
		s.FailedAt = ""
		return nil
	})
}
