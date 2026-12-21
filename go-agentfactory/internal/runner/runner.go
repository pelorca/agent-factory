package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"agentfactory/internal/approval"
	"agentfactory/internal/audit"
	"agentfactory/internal/gatereport"
	"agentfactory/internal/harness"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
	"agentfactory/internal/workspace"
)

// Options controla a execução do pipeline.
type Options struct {
	// DryRun escreve o prompt de cada stage sem executar o harness,
	// sem criar trigger e sem avançar o estado como concluído.
	DryRun bool
	// LogDir é a raiz dos logs por spec/stage. Vazio usa "logs".
	LogDir string
	// StageTimeout sobrescreve o timeout do stage (testes/ajuste fino).
	StageTimeout time.Duration
	// WorkDir é o diretório de execução dos harnesses (worktree da spec).
	WorkDir string
	// NoIsolation executa no diretório corrente (somente testes/dry-run).
	NoIsolation bool
	// ProfilesDir é onde vivem os perfis (vazio: profiles).
	ProfilesDir string
	// GatePoll/GateTimeout controlam a espera do gate humano.
	GatePoll    time.Duration
	GateTimeout time.Duration
	// LookPath e RunCommand são injetáveis para testes.
	LookPath   func(string) (string, error)
	RunCommand func(ctx context.Context, name string, args []string, stdin string) (string, error)
}

// Runner executa um pipeline de stages definido em uma spec.
type Runner struct {
	Spec     *spec.Spec
	Root     string
	HooksBin string
	Options  Options
	profile  *spec.Profile
	feedback string
}

func New(root, hooksBin string, s *spec.Spec) *Runner {
	return &Runner{Spec: s, Root: root, HooksBin: hooksBin}
}

func (r *Runner) lookPath() func(string) (string, error) {
	if r.Options.LookPath != nil {
		return r.Options.LookPath
	}
	return exec.LookPath
}

func (r *Runner) logDir() string {
	if r.Options.LogDir != "" {
		return r.Options.LogDir
	}
	return "logs"
}

// Run executa todo o pipeline da spec.
func (r *Runner) Run() error {
	stages, profile, err := spec.ResolveStages(r.Spec, r.Options.ProfilesDir)
	if err != nil {
		return err
	}
	r.Spec.Stages = stages
	r.profile = profile
	if prev, recovered := state.Recover(r.Spec.SpecID); recovered {
		fmt.Printf("[runner] Estado anterior recuperado (stage %s); retomando do início do pipeline\n", prev.CurrentStage)
	}
	if !r.Options.NoIsolation && !r.Options.DryRun {
		ws, err := workspace.Prepare(r.Spec.Target.Repo, r.Spec.Target.BaseBranch, r.Spec.SpecID, "")
		if err != nil {
			return err
		}
		r.Options.WorkDir = ws.Dir
		fmt.Printf("[runner] Worktree isolado: %s (branch %s)\n", ws.Dir, ws.Branch)
		audit.Log(r.Spec.SpecID, "sistema", "worktree "+ws.Dir+" branch "+ws.Branch)
	}
	state.Write(r.Spec.SpecID, state.New(r.Spec.SpecID, r.Spec.Stages[0].Name))
	err = r.executePipeline(r.Spec.Stages[0].Name)
	if err == nil && !r.Options.DryRun {
		st := state.Read(r.Spec.SpecID)
		st.CompletedAt = st.UpdatedAt
		state.TransitionTo(r.Spec.SpecID, st, state.StatusCompleted, "", "sistema", "pipeline concluído")
	}
	return err
}

func (r *Runner) executePipeline(currentStage string) error {
	byName := map[string]spec.Stage{}
	order := []string{}
	for _, s := range r.Spec.Stages {
		byName[s.Name] = s
		order = append(order, s.Name)
	}
	attempts := map[string]int{}
	for currentStage != "" && currentStage != "null" {
		s, ok := byName[currentStage]
		if !ok {
			return fmt.Errorf("stage %q não existe", currentStage)
		}
		// Pause manual por spec: espera entre stages, sem matar o processo.
		for state.IsPaused(r.Spec.SpecID) && !r.Options.DryRun {
			fmt.Printf("[runner] Spec %s pausada; aguardando retomada\n", r.Spec.SpecID)
			time.Sleep(2 * time.Second)
		}
		if r.needsHumanGate(s) && !r.Options.DryRun {
			if err := r.waitHumanGate(s); err != nil {
				return err
			}
		}
		maxAttempts := s.MaxRetries
		if maxAttempts <= 0 {
			maxAttempts = 1
		}
		var err error
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			attempts[s.Name]++
			fmt.Printf("[runner] Executando stage: %s (%s / %s) tentativa %d/%d\n",
				s.Name, s.Harness, s.Model, attempt, maxAttempts)
			err = r.invokeHarness(s)
			if err == nil {
				break
			}
			r.feedback = fmt.Sprintf("O stage %s falhou: %v", s.Name, err)
			fmt.Printf("[runner] Stage %s falhou (tentativa %d/%d): %v\n", s.Name, attempt, maxAttempts, err)
		}
		if err != nil {
			st := state.Read(r.Spec.SpecID)
			st.CurrentSpec = r.Spec.SpecID
			st.FailedStage = s.Name
			st.Error = err.Error()
			st.RetryCount = attempts[s.Name]
			state.TransitionTo(r.Spec.SpecID, st, state.StatusFailed, s.Name, "sistema",
				fmt.Sprintf("esgotadas %d tentativas: %v", maxAttempts, err))
			return err
		}
		// Veredito estruturado do review: changes_requested volta ao
		// stage de implementação anterior com os achados como feedback.
		if s.Verdict == "structured" && !r.Options.DryRun {
			verdict, findings, verr := r.readVerdict(s)
			if verr != nil {
				return verr
			}
			if verdict == "changes_requested" {
				prev := previousAgentStage(order, byName, s.Name)
				if prev == "" {
					return fmt.Errorf("review pediu mudanças mas não há stage de implementação anterior")
				}
				if attempts[prev] >= maxCorrectionRounds(r) {
					return fmt.Errorf("loop de correção esgotado (%d voltas) no review %s", attempts[prev], s.Name)
				}
				r.feedback = "O review (goldfish) pediu mudanças:\n" + findings
				fmt.Printf("[runner] Review pediu mudanças; voltando para %s\n", prev)
				currentStage = prev
				continue
			}
		}
		r.feedback = ""
		if !r.Options.DryRun {
			st := state.Read(r.Spec.SpecID)
			st.CurrentSpec = r.Spec.SpecID
			st.CurrentStage = s.Next
			st.LastCompleted = s.Name
			st.Error = ""
			st.FailedStage = ""
			state.Write(r.Spec.SpecID, st)
		}
		currentStage = s.Next
	}
	return nil
}

func maxCorrectionRounds(r *Runner) int {
	if r.profile != nil && r.profile.Limits.MaxAttemptsPerSpec > 0 {
		return r.profile.Limits.MaxAttemptsPerSpec
	}
	return 3
}

func previousAgentStage(order []string, byName map[string]spec.Stage, current string) string {
	prev := ""
	for _, name := range order {
		if name == current {
			return prev
		}
		if byName[name].Type != "deterministic" {
			prev = name
		}
	}
	return ""
}

// readVerdict lê <output>/verdict.json do stage de review, resolvendo
// o caminho relativo dentro do worktree da spec.
func (r *Runner) readVerdict(s spec.Stage) (string, string, error) {
	out := s.Output.First()
	if !filepath.IsAbs(out) && r.Options.WorkDir != "" {
		out = filepath.Join(r.Options.WorkDir, out)
	}
	path := filepath.Join(out, "verdict.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("review %s sem veredito estruturado em %s", s.Name, path)
	}
	var v struct {
		Verdict  string   `json:"verdict"`
		Findings []string `json:"findings"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return "", "", fmt.Errorf("veredito inválido em %s: %w", path, err)
	}
	if v.Verdict != "approved" && v.Verdict != "changes_requested" {
		return "", "", fmt.Errorf("veredito desconhecido %q em %s", v.Verdict, path)
	}
	return v.Verdict, strings.Join(v.Findings, "\n"), nil
}

func (r *Runner) invokeHarness(s spec.Stage) error {
	input := s.Input.First()
	output := s.Output.First()
	if output != "" {
		if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
			return err
		}
	}
	prompt := buildPrompt(s.Name, input, output, s.Model)
	if r.feedback != "" {
		prompt += "\n\n## Correção solicitada (tentativa anterior)\n" + r.feedback + "\nCorrija os pontos acima sem regredir o que já passava.\n"
	}
	if s.Skill != "" {
		prompt += "\n\nUse a skill: " + strings.TrimPrefix(s.Skill, "skill:")
	}

	if s.Type == "deterministic" {
		return r.runGates(s)
	}
	name, args, useStdin, err := harness.Resolve(s.Harness, s.Model, prompt)
	if err != nil {
		return err
	}
	stdin := ""
	if useStdin {
		stdin = prompt
	}

	start := time.Now()
	var outputText string
	var runErr error
	if r.Options.DryRun {
		outputText = "[dry-run] harness não executado"
		if output != "" {
			_ = os.MkdirAll(output, 0o755)
			_ = os.WriteFile(filepath.Join(output, s.Harness+"-prompt.md"), []byte(prompt), 0o644)
		}
	} else {
		if _, err := r.lookPath()(name); err != nil {
			// Falso verde nunca: CLI ausente é falha do stage.
			runErr = fmt.Errorf("CLI do harness %s (%s) não encontrado no PATH; stage não executado", s.Harness, name)
		} else {
			timeout := time.Duration(s.TimeoutMinutes) * time.Minute
			if r.Options.StageTimeout > 0 {
				timeout = r.Options.StageTimeout
			}
			ctx := context.Background()
			cancel := func() {}
			if timeout > 0 {
				ctx, cancel = context.WithTimeout(ctx, timeout)
			}
			outputText, runErr = r.runCommand(ctx, name, args, stdin)
			cancel()
			if ctx.Err() == context.DeadlineExceeded {
				runErr = fmt.Errorf("stage %s excedeu o timeout de %s", s.Name, timeout)
			}
		}
	}

	r.writeLog(s, prompt, outputText, runErr, time.Since(start))
	if runErr != nil {
		return runErr
	}
	if r.Options.DryRun {
		return nil // dry-run não cria trigger nem avança como concluído
	}
	if s.TriggerFile != "" && s.TriggerFile != "null" {
		if err := os.MkdirAll(filepath.Dir(s.TriggerFile), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(s.TriggerFile, []byte{}, 0o644); err != nil {
			return err
		}
	}

	return nil
}

func (r *Runner) runCommand(ctx context.Context, name string, args []string, stdin string) (string, error) {
	if r.Options.RunCommand != nil {
		return r.Options.RunCommand(ctx, name, args, stdin)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	if r.Options.WorkDir != "" {
		cmd.Dir = r.Options.WorkDir
	}
	cmd.Stdin = strings.NewReader(stdin)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stdout, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	err := cmd.Run()
	return buf.String(), err
}

func (r *Runner) writeLog(s spec.Stage, prompt, output string, runErr error, dur time.Duration) {
	dir := filepath.Join(r.logDir(), r.Spec.SpecID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	status := "ok"
	if runErr != nil {
		status = "erro: " + runErr.Error()
	}
	content := audit.Redact(fmt.Sprintf("spec: %s\nstage: %s\nharness: %s\nmodel: %s\ndry_run: %v\nduracao: %s\nstatus: %s\n\n--- prompt ---\n%s\n\n--- saida ---\n%s\n",
		r.Spec.SpecID, s.Name, s.Harness, s.Model, r.Options.DryRun, dur.Round(time.Millisecond), status, prompt, output))
	_ = os.WriteFile(filepath.Join(dir, s.Name+".log"), []byte(content), 0o644)
}

func buildPrompt(stageName, input, output, model string) string {
	return "# Agent - Stage: " + stageName + "\n\n## Contexto\n- **Input**: " + input + "\n- **Output**: " + output + "\n- **Model**: " + model + "\n\n## Instruções\nVocê está executando o stage **" + stageName + "**.\n\n### Regras\n1. Leia a spec completa para entender o contexto geral\n2. Foque apenas no stage atual\n3. Escreva arquivos apenas no diretório de output\n4. Crie um arquivo `.done` no output ao finalizar\n5. Não modifique arquivos fora do output\n"
}

// runGates executa os comandos determinísticos do stage no worktree.
// Gate vermelho bloqueia o pipeline: é o juiz objetivo entre o agente
// que implementa e o que revisa.
func (r *Runner) runGates(s spec.Stage) error {
	start := time.Now()
	var out strings.Builder
	report := gatereport.Report{SpecID: r.Spec.SpecID, Commit: gatereport.HeadCommit(r.Options.WorkDir), StartedAt: start.Format(time.RFC3339)}
	for _, command := range s.Commands {
		fmt.Printf("[gates] %s\n", command)
		if r.Options.DryRun {
			out.WriteString("[dry-run] " + command + "\n")
			continue
		}
		name, args := shellCommand(command)
		timeout := time.Duration(s.TimeoutMinutes) * time.Minute
		if r.Options.StageTimeout > 0 {
			timeout = r.Options.StageTimeout
		}
		ctx := context.Background()
		cancel := func() {}
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, timeout)
		}
		cmdStart := time.Now()
		text, err := r.runCommand(ctx, name, args, "")
		cancel()
		report.Entries = append(report.Entries, gatereport.Entry{
			Command: command, ExitOK: err == nil,
			DurationMs: time.Since(cmdStart).Milliseconds()})
		out.WriteString("$ " + command + "\n" + text + "\n")
		if err != nil {
			runErr := fmt.Errorf("gate falhou: %s (%v)", command, err)
			gatereport.Write(report)
			r.writeLog(s, strings.Join(s.Commands, "\n"), out.String(), runErr, time.Since(start))
			return runErr
		}
	}
	gatereport.Write(report)
	r.writeLog(s, strings.Join(s.Commands, "\n"), out.String(), nil, time.Since(start))
	return nil
}

// needsHumanGate: gate declarado no stage, ou before_pr do perfil,
// ou spec de risco alto antes do PR.
func (r *Runner) needsHumanGate(s spec.Stage) bool {
	if s.HumanGate || s.PauseBeforeNext {
		return true
	}
	if s.Name == "pr_creation" {
		if r.Spec.Overrides.HumanGateBeforePR != nil {
			return *r.Spec.Overrides.HumanGateBeforePR
		}
		if r.Spec.Risk == "high" {
			return true
		}
		if r.profile != nil && r.profile.HumanGates.BeforePR {
			return true
		}
	}
	return false
}

func (r *Runner) waitHumanGate(s spec.Stage) error {
	question := fmt.Sprintf("Aprovar a execução do stage %s da spec %s?", s.Name, r.Spec.SpecID)
	if err := approval.Ask(r.Spec.SpecID, s.Name, question); err != nil {
		return err
	}
	fmt.Printf("[gate] Aguardando aprovação humana: agentfactory approve %s | reject %s --comment \"...\"\n",
		r.Spec.SpecID, r.Spec.SpecID)
	req, err := approval.Wait(r.Spec.SpecID, r.Options.GatePoll, r.Options.GateTimeout)
	if err != nil {
		return err
	}
	if req.Decision != "approved" {
		return fmt.Errorf("gate humano rejeitou o stage %s: %s", s.Name, req.Comment)
	}
	return nil
}
