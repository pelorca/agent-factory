package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"agentfactory/internal/approval"
	"agentfactory/internal/gatereport"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
	"agentfactory/internal/workspace"
)

func (r *Runner) requireCandidate(ctx context.Context, pinned *state.Candidate) (workspace.Revision, error) {
	rev, err := workspace.Snapshot(ctx, r.Options.WorkDir)
	if err != nil {
		return rev, err
	}
	if rev.Head != pinned.Commit || rev.Tree != pinned.Tree {
		return rev, fmt.Errorf("candidato mudou durante a renovação das evidências")
	}
	return rev, nil
}

func (r *Runner) preparePR(stages map[string]spec.Stage) error {
	id := r.Spec.SpecID
	st, err := state.Load(id)
	if err != nil {
		return err
	}
	pinned := st.RefreshCandidate
	if pinned == nil {
		report, err := r.readyForPR()
		if !errors.Is(err, gatereport.ErrExpired) {
			return err // verde ainda vale; outras falhas continuam fechadas
		}
		pinned = &state.Candidate{Commit: report.Commit, Tree: report.Tree}
	}
	gates, haveGates := stages["gates"]
	review, haveReview := stages["goldfish_review"]
	if !haveGates || !haveReview || gates.Type != "deterministic" || gates.Next != review.Name ||
		review.Verdict != "structured" || review.Next != "pr_creation" || r.needsHumanGate(gates) || r.needsHumanGate(review) {
		return fmt.Errorf("plano não permite renovar gates e revisão sem voltar a outros stages")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	_, err = r.requireCandidate(ctx, pinned)
	cancel()
	if err != nil {
		return err
	}
	// Fixe o candidato antes de substituir arquivos. Se cair entre gates e
	// review, a próxima execução pode recomeçar a renovação, sem trocar o SHA.
	if err := state.Update(id, func(s *state.State) error { s.RefreshCandidate = pinned; return nil }); err != nil {
		return err
	}
	if old, err := approval.Read(id); err == nil {
		if err := approval.Retire(id, old.ID); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := r.runGatesFor(gates, pinned); err != nil {
		return err
	}
	// Exija um veredito novo no stdout, sem ler um artefato da rodada antiga.
	review.Output, review.TriggerFile = nil, ""
	r.feedback = ""
	if err := r.invokeHarness(review); err != nil {
		return err
	}
	if err := r.bindReview(review); err != nil {
		return err
	}
	report, err := r.readyForPR()
	if err != nil {
		return err
	}
	if report.Commit != pinned.Commit || report.Tree != pinned.Tree {
		return fmt.Errorf("evidências renovadas não correspondem ao candidato fixado")
	}
	return state.Update(id, func(s *state.State) error { s.RefreshCandidate = nil; return nil })
}
