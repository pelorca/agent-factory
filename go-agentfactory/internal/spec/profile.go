package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Profile é o COMO da execução: stages, gates, harness e modelo.
// A spec referencia o perfil pelo nome; o arquivo vive em
// profiles/<nome>.yaml.
type Profile struct {
	Name      string `yaml:"profile"`
	Version   string `yaml:"version"`
	Knowledge struct {
		Base   string `yaml:"base"`
		Skills Skills `yaml:"skills"`
	} `yaml:"knowledge"`
	Stages     []Stage `yaml:"stages"`
	HumanGates struct {
		AfterSpecBatch bool `yaml:"after_spec_batch"`
		BeforePR       bool `yaml:"before_pr"`
	} `yaml:"human_gates"`
	Limits struct {
		MaxParallelSpecs   int `yaml:"max_parallel_specs"`
		MaxAttemptsPerSpec int `yaml:"max_attempts_per_spec"`
	} `yaml:"limits"`
}

// LoadProfile lê profiles/<nome>.yaml a partir de dir (vazio: "profiles").
func LoadProfile(dir, name string) (*Profile, error) {
	if dir == "" {
		dir = "profiles"
	}
	path := filepath.Join(dir, name+".yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("perfil %q não encontrado em %s: %w", name, path, err)
	}
	var p Profile
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("perfil %s inválido: %w", path, err)
	}
	if len(p.Stages) == 0 {
		return nil, fmt.Errorf("perfil %s sem stages", path)
	}
	// Encadeia next quando o perfil não declara (ordem da lista).
	for i := range p.Stages {
		if p.Stages[i].Next == "" && i+1 < len(p.Stages) {
			p.Stages[i].Next = p.Stages[i+1].Name
		}
	}
	probe := &Spec{SpecID: "profile", Title: "profile", Stages: p.Stages}
	if err := probe.Validate(); err != nil {
		return nil, fmt.Errorf("perfil %s: %w", path, err)
	}
	return &p, nil
}

// ResolveStages devolve os stages efetivos: inline da spec ou do perfil.
func ResolveStages(s *Spec, profilesDir string) ([]Stage, *Profile, error) {
	if len(s.Stages) > 0 {
		return s.Stages, nil, nil
	}
	if s.Profile == "" {
		return nil, nil, fmt.Errorf("spec %s sem stages e sem profile", s.SpecID)
	}
	p, err := LoadProfile(profilesDir, s.Profile)
	if err != nil {
		return nil, nil, err
	}
	return p.Stages, p, nil
}

// StageOrder follows the runner's next links, not the declaration order.
func StageOrder(stages []Stage) []string {
	if len(stages) == 0 {
		return nil
	}
	nextByName := make(map[string]string, len(stages))
	for _, stage := range stages {
		nextByName[stage.Name] = stage.Next
	}
	order := make([]string, 0, len(stages))
	for name := stages[0].Name; name != "" && name != "null"; {
		next, ok := nextByName[name]
		if !ok {
			return nil
		} // Unknown stage or cycle: can't report meaningful progress.
		order = append(order, name)
		delete(nextByName, name)
		name = next
	}
	return order
}
