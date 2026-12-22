// Package batch analisa o lote de specs gerado pela skill PRD -> spec
// antes de liberar a fila: validação, ordem por dependências (DAG),
// conflitos prováveis de módulo, open_questions e PRD desatualizado.
package batch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"agentfactory/internal/spec"
)

// Report é o resultado da análise do lote.
type Report struct {
	Order     []string // spec_ids em ordem de execução (DAG)
	Specs     map[string]*spec.Spec
	Sources   map[string][]byte   `json:"-"`
	Problems  []string            // bloqueiam a liberação
	Warnings  []string            // dev decide
	Conflicts map[string][]string // módulo -> specs que o tocam
}

// Analyze lê todos os .yaml de dir e analisa o lote.
func Analyze(dir string) (*Report, error) { return AnalyzeWithFilter(dir, nil) }

// AnalyzeWithFilter excludes exact snapshots already approved and enqueued.
func AnalyzeWithFilter(dir string, exclude func(string, []byte) bool) (*Report, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	r := &Report{Specs: map[string]*spec.Spec{}, Sources: map[string][]byte{}, Conflicts: map[string][]string{}}
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml")) {
			continue
		}
		if e.Name() == "template.yaml" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			r.Problems = append(r.Problems, fmt.Sprintf("%s: %v", e.Name(), err))
			continue
		}
		s, err := spec.ParseBytes(b)
		if err != nil {
			r.Problems = append(r.Problems, fmt.Sprintf("%s: %v", e.Name(), err))
			continue
		}
		if exclude != nil && exclude(s.SpecID, b) {
			continue
		}
		if _, dup := r.Specs[s.SpecID]; dup {
			r.Problems = append(r.Problems, fmt.Sprintf("spec_id duplicado no lote: %s", s.SpecID))
			continue
		}
		r.Specs[s.SpecID] = s
		r.Sources[s.SpecID] = b
		for _, q := range s.OpenQuestions {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s: open_question: %s", s.SpecID, q))
		}
		if s.Source.PRD != "" && s.Source.PRDHash != "" {
			if data, err := os.ReadFile(s.Source.PRD); err == nil {
				sum := sha256.Sum256(data)
				if "sha256:"+hex.EncodeToString(sum[:]) != s.Source.PRDHash {
					r.Warnings = append(r.Warnings,
						fmt.Sprintf("%s: PRD mudou depois da geração da spec (hash diverge)", s.SpecID))
				}
			}
		}
		for _, m := range s.Target.Modules {
			r.Conflicts[m] = append(r.Conflicts[m], s.SpecID)
		}
	}
	for m, ids := range r.Conflicts {
		if len(ids) < 2 {
			delete(r.Conflicts, m)
		} else {
			sort.Strings(ids)
			r.Warnings = append(r.Warnings,
				fmt.Sprintf("módulo %s tocado por %s — revisar ordem/conflito", m, strings.Join(ids, ", ")))
		}
	}
	order, err := topoSort(r.Specs)
	if err != nil {
		r.Problems = append(r.Problems, err.Error())
	} else {
		r.Order = order
	}
	return r, nil
}

// Ready diz se o lote pode ser liberado (sem problemas bloqueantes).
func (r *Report) Ready() bool { return len(r.Problems) == 0 && len(r.Specs) > 0 }

func topoSort(specs map[string]*spec.Spec) ([]string, error) {
	var order []string
	done := map[string]bool{}
	visiting := map[string]bool{}
	var visit func(id string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("ciclo de dependências envolvendo %s", id)
		}
		s, ok := specs[id]
		if !ok {
			return fmt.Errorf("dependência %s não está no lote", id)
		}
		visiting[id] = true
		for _, dep := range s.DependsOn {
			if err := visit(dep); err != nil {
				return err
			}
		}
		visiting[id] = false
		done[id] = true
		order = append(order, id)
		return nil
	}
	ids := make([]string, 0, len(specs))
	for id := range specs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return order, nil
}
