// Package spec carrega e valida specs YAML do AgentFactory.
//
// A spec declara O QUÊ será entregue; o COMO (stages, gates, harness,
// modelo) pode vir de um perfil referenciado em `profile:` (ver
// profiles/backend-java.yaml). Specs antigas, com stages inline,
// continuam válidas.
package spec

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Spec é a definição de uma entrega, gerada pela skill PRD -> spec
// ou escrita à mão a partir de specs/template.yaml.
type Spec struct {
	SpecID        string      `yaml:"spec_id"`
	Title         string      `yaml:"title"`
	Profile       string      `yaml:"profile"`
	EntryPoint    string      `yaml:"entry_point"`
	DefaultModel  string      `yaml:"default_model"`
	GeneratedBy   GeneratedBy `yaml:"generated_by"`
	Source        Source      `yaml:"source"`
	Target        Target      `yaml:"target"`
	Scope         Scope       `yaml:"scope"`
	Criteria      []Criterion `yaml:"acceptance_criteria"`
	DependsOn     []string    `yaml:"depends_on"`
	Risk          string      `yaml:"risk"`
	OpenQuestions []string    `yaml:"open_questions"`
	Skills        Skills      `yaml:"skills"`
	Stages        []Stage     `yaml:"stages"`
	Overrides     Overrides   `yaml:"overrides"`
}

type GeneratedBy struct {
	Skill        string `yaml:"skill"`
	SkillVersion string `yaml:"skill_version"`
	GeneratedAt  string `yaml:"generated_at"`
}

type Source struct {
	PRD     string `yaml:"prd"`
	PRDHash string `yaml:"prd_hash"`
}

type Target struct {
	Repo       string   `yaml:"repo"`
	BaseBranch string   `yaml:"base_branch"`
	Modules    []string `yaml:"modules"`
}

type Scope struct {
	In  []string `yaml:"in"`
	Out []string `yaml:"out"`
}

type Criterion struct {
	ID     string `yaml:"id"`
	Text   string `yaml:"text"`
	PRDRef string `yaml:"prd_ref"`
}

type Overrides struct {
	HumanGateBeforePR *bool `yaml:"human_gate_before_pr"`
}

// Skills são os injection points de skills customizadas do time.
type Skills struct {
	SpecCreation   string `yaml:"spec_creation"`
	CodeReview     string `yaml:"code_review"`
	PrCreation     string `yaml:"pr_creation"`
	SpecValidation string `yaml:"spec_validation"`
}

// StringList aceita um escalar ou uma lista no YAML (input/output
// aparecem das duas formas nas specs existentes).
type StringList []string

func (s *StringList) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		if value.Tag == "!!null" {
			*s = nil
			return nil
		}
		*s = []string{value.Value}
		return nil
	}
	var list []string
	if err := value.Decode(&list); err != nil {
		return err
	}
	*s = list
	return nil
}

// First retorna o primeiro item ou "".
func (s StringList) First() string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// Stage é um estágio do pipeline.
type Stage struct {
	Name            string     `yaml:"name"`
	Harness         string     `yaml:"harness"`
	Model           string     `yaml:"model"`
	MaxRetries      int        `yaml:"max_retries"`
	TimeoutMinutes  int        `yaml:"timeout_minutes"`
	Skill           string     `yaml:"skill"`
	Input           StringList `yaml:"input"`
	Output          StringList `yaml:"output"`
	TriggerFile     string     `yaml:"trigger_file"`
	Next            string     `yaml:"next"`
	PauseBeforeNext bool       `yaml:"pause_before_next"`
	HumanGate       bool       `yaml:"human_gate"`
	// Type: "" ou "agent" (harness) | "deterministic" (comandos do runner).
	Type     string   `yaml:"type"`
	Commands []string `yaml:"commands"`
	Verdict  string   `yaml:"verdict"`
}

var knownHarnesses = map[string]bool{"kiro": true, "copilot": true, "claude": true}
var specIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func ValidID(id string) bool { return specIDPattern.MatchString(id) }

// Parse lê e valida um arquivo YAML de spec.
func Parse(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler spec %s: %w", path, err)
	}
	return ParseBytes(data)
}

// ParseBytes faz o parsing estrito (campo desconhecido é erro) e valida.
func ParseBytes(data []byte) (*Spec, error) {
	var s Spec
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("YAML inválido: %w", err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Validate confere o schema e as referências internas da spec.
func (s *Spec) Validate() error {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	if s.SpecID == "" {
		add("spec_id: obrigatório")
	} else if !specIDPattern.MatchString(s.SpecID) {
		add("spec_id: %q deve ser kebab-case", s.SpecID)
	}
	if strings.TrimSpace(s.Title) == "" {
		add("title: obrigatório")
	}
	if s.Profile == "" && len(s.Stages) == 0 {
		add("profile/stages: informe um profile ou stages inline")
	}
	if s.EntryPoint != "" && !knownHarnesses[s.EntryPoint] {
		add("entry_point: %q desconhecido (use kiro, copilot ou claude)", s.EntryPoint)
	}
	switch s.Risk {
	case "", "low", "medium", "high":
	default:
		add("risk: %q inválido (use low, medium ou high)", s.Risk)
	}
	for _, dep := range s.DependsOn {
		if dep == s.SpecID {
			add("depends_on: spec não pode depender de si mesma")
		}
	}
	seenCriteria := map[string]bool{}
	for i, c := range s.Criteria {
		if c.ID == "" {
			add("acceptance_criteria[%d].id: obrigatório", i)
		} else if seenCriteria[c.ID] {
			add("acceptance_criteria: id %q duplicado", c.ID)
		}
		seenCriteria[c.ID] = true
		if strings.TrimSpace(c.Text) == "" {
			add("acceptance_criteria[%d].text: obrigatório", i)
		}
	}
	stageNames := map[string]bool{}
	for i, st := range s.Stages {
		if st.Name == "" {
			add("stages[%d].name: obrigatório", i)
			continue
		}
		if stageNames[st.Name] {
			add("stages: nome %q duplicado", st.Name)
		}
		stageNames[st.Name] = true
		if st.Type == "deterministic" && len(st.Commands) == 0 {
			add("stages[%d] (%s).commands: stage determinístico exige comandos", i, st.Name)
		}
		if st.Harness != "" && !knownHarnesses[st.Harness] {
			add("stages[%d] (%s).harness: %q desconhecido", i, st.Name, st.Harness)
		}
		if st.MaxRetries < 0 {
			add("stages[%d] (%s).max_retries: não pode ser negativo", i, st.Name)
		}
		if st.TimeoutMinutes < 0 {
			add("stages[%d] (%s).timeout_minutes: não pode ser negativo", i, st.Name)
		}
	}
	for _, st := range s.Stages {
		if st.Next != "" && st.Next != "null" && !stageNames[st.Next] {
			add("stage %s.next: %q não existe nos stages", st.Name, st.Next)
		}
	}
	if cycle := findStageCycle(s.Stages); cycle != "" {
		add("stages: ciclo detectado envolvendo %q", cycle)
	}
	if len(problems) > 0 {
		return fmt.Errorf("spec inválida:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

func findStageCycle(stages []Stage) string {
	next := map[string]string{}
	for _, st := range stages {
		if st.Next != "" && st.Next != "null" {
			next[st.Name] = st.Next
		}
	}
	for start := range next {
		seen := map[string]bool{}
		cur := start
		for {
			n, ok := next[cur]
			if !ok {
				break
			}
			if seen[n] {
				return n
			}
			seen[cur] = true
			cur = n
		}
	}
	return ""
}
