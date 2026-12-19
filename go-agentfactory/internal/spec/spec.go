package spec

import (
	"fmt"
	"os"
	"strings"
)

// Spec representa a definição de pipeline carregada de um YAML
type Spec struct {
	SpecID        string
	Title         string
	EntryPoint    string
	DefaultModel  string
	Stages        []Stage
	Skills        Skills
}

// Skills são os injection points de skills customizadas
type Skills struct {
	SpecCreation      string
	CodeReview        string
	PrCreation        string
	SpecValidation    string
}

// Stage representa um estágio do pipeline
type Stage struct {
	Name               string
	Harness            string
	Model              string
	MaxRetries         int
	Skill              string
	Input              string
	Output             string
	TriggerFile        string
	Next               string
	PauseBeforeNext    bool
}

// Parse lê um arquivo YAML de spec e retorna uma estrutura Spec
func Parse(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("não foi ler spec: %w", err)
	}
	content := string(data)

	s := &Spec{
		SpecID:       getValue(content, "spec_id"),
		Title:        getValue(content, "title"),
		EntryPoint:   getValue(content, "entry_point"),
		DefaultModel: getValue(content, "default_model"),
		Stages:       parseStages(content),
		Skills: Skills{
			SpecCreation:    getSkillValue(content, "spec_creation"),
			CodeReview:      getSkillValue(content, "code_review"),
			PrCreation:      getSkillValue(content, "pr_creation"),
			SpecValidation:  getSkillValue(content, "spec_validation"),
		},
	}

	if s.SpecID == "" || s.Title == "" || s.EntryPoint == "" || s.DefaultModel == "" {
		return nil, fmt.Errorf("spec incompleta: campos obrigatórios faltando")
	}

	return s, nil
}

func getValue(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+":") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

func getSkillValue(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+":") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

func parseStages(content string) []Stage {
	lines := strings.Split(content, "\n")
	var stages []Stage
	inStages := false
	current := Stage{}
	inStage := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "stages:") {
			inStages = true
			continue
		}
		if !inStages {
			continue
		}

		if strings.HasPrefix(trimmed, "- name:") {
			if current.Name != "" {
				stages = append(stages, current)
			}
			current = Stage{}
			current.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			inStage = true
			continue
		}

		if inStage {
			if strings.HasPrefix(trimmed, "- name:") {
				continue
			}
			for _, field := range []string{"harness", "model", "skill", "input", "output", "trigger_file", "next", "max_retries", "pause_before_next"} {
				if strings.HasPrefix(trimmed, field+":") {
					val := strings.TrimSpace(strings.TrimPrefix(trimmed, field+":"))
					switch field {
					case "harness": current.Harness = strings.Trim(val, `"`)
					case "model": current.Model = strings.Trim(val, `"`)
					case "skill": current.Skill = strings.Trim(val, `"`)
					case "input": current.Input = strings.Trim(val, `"`)
					case "output": current.Output = strings.Trim(val, `"`)
					case "trigger_file": current.TriggerFile = strings.Trim(val, `"`)
					case "next": current.Next = strings.Trim(val, `"`)
					case "max_retries": current.MaxRetries = parseInt(val)
					case "pause_before_next": current.PauseBeforeNext = strings.Trim(val, `"`) == "true"
					}
				}
			}
			if !isIndented(line) && len(trimmed) > 0 && trimmed[0] != '#' {
				if current.Name != "" {
					stages = append(stages, current)
				}
				current = Stage{}
				inStage = false
			}
		}
	}
	if current.Name != "" {
		stages = append(stages, current)
	}
	return stages
}

func isIndented(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

func parseInt(s string) int {
	n := 0
	_, _ = fmt.Sscanf(s, "%d", &n)
	return n
}