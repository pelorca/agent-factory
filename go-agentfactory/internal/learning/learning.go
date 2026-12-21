// Package learning fecha o loop de aprendizado: sinais da execução
// viram propostas de conhecimento, sempre com triagem humana.
//
// Nada entra na base sozinho: o relatório propõe, o dev aprova, e só
// então a proposta é anexada ao arquivo de conhecimento do time.
package learning

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentfactory/internal/state"
)

// Proposal é uma proposta de aprendizado aguardando triagem.
type Proposal struct {
	SpecID string
	Signal string // o que aconteceu (evidência)
	Action string // onde promover: base | skill | template | checklist
	Text   string
}

// Report gera propostas a partir do estado/histórico de uma spec.
func Report(specID string) []Proposal {
	st := state.Read(specID)
	var proposals []Proposal
	for _, tr := range st.History {
		switch {
		case tr.Status == state.StatusFailed:
			proposals = append(proposals, Proposal{specID,
				"stage " + tr.Stage + " falhou: " + tr.Note, "base",
				"Registrar causa e correção do erro recorrente no stage " + tr.Stage})
		case strings.Contains(tr.Note, "rejected"):
			proposals = append(proposals, Proposal{specID,
				"gate humano rejeitou: " + tr.Note, "checklist",
				"Adicionar critério cobrado na rejeição ao checklist do goldfish"})
		}
	}
	if st.RetryCount > 1 {
		proposals = append(proposals, Proposal{specID,
			fmt.Sprintf("%d tentativas até concluir", st.RetryCount), "skill",
			"Revisar skill/prompt do stage com mais retrabalho"})
	}
	return proposals
}

// Approve anexa a proposta aprovada ao arquivo de conhecimento,
// com data e origem. É a única escrita — e exige ação explícita.
func Approve(p Proposal, knowledgeFile string) error {
	if err := os.MkdirAll(filepath.Dir(knowledgeFile), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(knowledgeFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "\n- [%s] (%s, spec %s) %s — sinal: %s\n",
		time.Now().Format("2006-01-02"), p.Action, p.SpecID, p.Text, p.Signal)
	return err
}
