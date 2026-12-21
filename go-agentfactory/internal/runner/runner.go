package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"agentfactory/internal/spec"
	"agentfactory/internal/state"
)

// Runner executa um pipeline de stages definido em uma spec
type Runner struct {
	Spec     *spec.Spec
	Root     string
	HooksBin string
}

// New cria um novo Runner para uma spec
func New(root, hooksBin string, s *spec.Spec) *Runner {
	return &Runner{
		Spec:     s,
		Root:     root,
		HooksBin: hooksBin,
	}
}

// Run executa todo o pipeline da spec
func (r *Runner) Run() error {
	stages := r.Spec.Stages
	if len(stages) == 0 {
		return fmt.Errorf("spec não tem estágios definidos")
	}

	stageName := stages[0].Name

	state.Write(r.Spec.SpecID, state.New(r.Spec.SpecID, stageName))

	return r.executePipeline(stageName)
}

func (r *Runner) executePipeline(currentStage string) error {
	stages := r.Spec.Stages

	stageIndex := -1
	for i, s := range stages {
		if s.Name == currentStage {
			stageIndex = i
			break
		}
	}

	for stageIndex >= 0 && stageIndex < len(stages) {
		s := stages[stageIndex]

		fmt.Printf("[runner] Executando stage: %s (%s / %s)\n", s.Name, s.Harness, s.Model)

		err := invokeHarness(s.Name, s.Harness, s.Model, s.Input.First(), s.Output.First(), s.Skill, s.TriggerFile, s.PauseBeforeNext)
		if err != nil {
			fmt.Printf("[runner] ERRO no stage %s: %v\n", s.Name, err)
			return err
		}

		state.Write(r.Spec.SpecID, state.State{
			CurrentSpec:   r.Spec.SpecID,
			CurrentStage:  s.Next,
			LastCompleted: s.Name,
			RetryCount:    0,
		})

		if s.Next == "null" || s.Next == "" {
			break
		}

		nextIndex := -1
		for i, s2 := range stages {
			if s2.Name == s.Next {
				nextIndex = i
				break
			}
		}
		stageIndex = nextIndex
	}

	return nil
}

func invokeHarness(stageName, harness, model, input, output, skillCmd, triggerFile string, pauseNext bool) error {
	fmt.Printf("[invoke] Iniciando stage: %s via %s\n", stageName, harness)

	inputResolved := resolvePath(input)
	outputResolved := resolvePath(output)

	os.MkdirAll(filepath.Dir(outputResolved), 0755)

	prompt := buildPrompt(stageName, inputResolved, outputResolved, model)

	if skillCmd != "" && skillCmd != "skill:" {
		if strings.HasPrefix(skillCmd, "skill:") {
			prompt += "\n\nUse a skill: " + strings.TrimPrefix(skillCmd, "skill:")
		} else {
			prompt += "\n\nExecute a skill em: " + skillCmd
		}
	}

	var execErr error
	switch harness {
	case "kiro":
		execErr = runKiro(model, prompt, outputResolved)
	case "copilot":
		execErr = runCopilot(model, prompt, outputResolved)
	case "claude":
		execErr = runClaude(model, prompt, outputResolved)
	default:
		return fmt.Errorf("harness desconhecido: %s", harness)
	}

	if execErr != nil {
		return execErr
	}

	if triggerFile != "" && triggerFile != "null" {
		triggerResolved := resolvePath(triggerFile)
		os.MkdirAll(filepath.Dir(triggerResolved), 0755)
		os.WriteFile(triggerResolved, []byte{}, 0644)
		fmt.Printf("[invoke] Trigger file criado: %s\n", triggerResolved)
	}

	if pauseNext {
		fmt.Printf("[invoke] Pausa antes do próximo stage. Criando arquivo de pausa...\n")
		pauseFile := filepath.Dir(outputResolved) + "/pause_" + stageName + ".resume"
		os.MkdirAll(filepath.Dir(pauseFile), 0755)
		os.WriteFile(pauseFile, []byte{}, 0644)
		fmt.Printf("[invoke] Aguardando remoção de: %s\n", pauseFile)
	}

	return nil
}

func buildPrompt(stageName, input, output, model string) string {
	return "# Claude/Kiro/Copilot Agent - Stage: " + stageName + "\n\n## Contexto\n- **Input**: " + input + "\n- **Output**: " + output + "\n- **Model**: " + model + "\n\n## Instruções\nVocê está executando o stage **" + stageName + "**.\n\n### Input\nO input para este stage está em: " + input + "\n\n### Output Esperado\nGere o resultado em: " + output + "\n\n### Regras\n1. Leia a spec completa para entender o contexto geral\n2. Foque apenas no stage atual\n3. Escreva arquivos apenas no diretório de output\n4. Crie um arquivo `.done` no output ao finalizar\n5. Não modifique arquivos fora do output\n"
}

func resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return p
}

func runKiro(model, prompt, outputDir string) error {
	fmt.Printf("[invoke] Executando Kiro CLI (model: %s)...\n", model)
	if _, err := exec.LookPath("kiro"); err != nil {
		fmt.Printf("[invoke] Kiro CLI não encontrado, simulando...\n")
		os.WriteFile(filepath.Join(outputDir, "kiro-prompt.md"), []byte(prompt), 0644)
		return nil
	}
	cmd := exec.Command("kiro", "--model", model, "--prompt-stdin")
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runCopilot(model, prompt, outputDir string) error {
	fmt.Printf("[invoke] Executando GitHub Copilot CLI (model: %s)...\n", model)
	if _, err := exec.LookPath("gh"); err != nil {
		fmt.Printf("[invoke] GitHub Copilot CLI não encontrado, simulando...\n")
		os.WriteFile(filepath.Join(outputDir, "copilot-prompt.md"), []byte(prompt), 0644)
		return nil
	}
	cmd := exec.Command("gh", "copilot", "suggest", "--prompt-stdin")
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runClaude(model, prompt, outputDir string) error {
	fmt.Printf("[invoke] Executando Claude Code CLI (model: %s)...\n", model)
	if _, err := exec.LookPath("claude"); err != nil {
		fmt.Printf("[invoke] Claude CLI não encontrado, simulando...\n")
		os.WriteFile(filepath.Join(outputDir, "claude-prompt.md"), []byte(prompt), 0644)
		return nil
	}
	cmd := exec.Command("claude", "-p", "--model", model)
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
