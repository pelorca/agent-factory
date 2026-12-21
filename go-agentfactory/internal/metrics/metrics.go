// Package metrics agrega os estados locais: a fábrica se mede pelo
// que entrega, não pelo que promete.
package metrics

import (
	"os"
	"path/filepath"
	"time"

	"agentfactory/internal/state"
)

// Summary é o resumo das execuções locais.
type Summary struct {
	Specs        int
	Completed    int
	Failed       int
	Running      int
	Waiting      int
	TotalRetries int
	AvgLeadTime  time.Duration
}

// Collect lê todos os estados em specs/state (ou AGENTFACTORY_STATE_DIR).
func Collect() Summary {
	root := os.Getenv("AGENTFACTORY_STATE_DIR")
	if root == "" {
		root = filepath.Join("specs", "state")
	}
	entries, _ := os.ReadDir(root)
	var s Summary
	var leadTotal time.Duration
	var leadCount int
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		st := state.Read(e.Name())
		if st.CurrentSpec == "" {
			continue
		}
		s.Specs++
		s.TotalRetries += st.RetryCount
		switch st.Status {
		case state.StatusCompleted:
			s.Completed++
			start, err1 := time.Parse(time.RFC3339, st.StartedAt)
			end, err2 := time.Parse(time.RFC3339, st.UpdatedAt)
			if err1 == nil && err2 == nil {
				leadTotal += end.Sub(start)
				leadCount++
			}
		case state.StatusFailed:
			s.Failed++
		case state.StatusRunning:
			s.Running++
		case state.StatusWaiting:
			s.Waiting++
		}
	}
	if leadCount > 0 {
		s.AvgLeadTime = leadTotal / time.Duration(leadCount)
	}
	return s
}
