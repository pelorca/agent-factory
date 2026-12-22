package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	DryRun    bool
	QueueMode bool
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
	planID   string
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
	if len(stages) == 0 {
		return fmt.Errorf("spec sem stages")
	}
	r.Spec.Stages, r.profile = stages, profile
	data, err := json.Marshal(struct {
		Spec    *spec.Spec
		Profile *spec.Profile
	}{r.Spec, profile})
	if err != nil {
		return err
	}
	r.planID = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if r.Options.DryRun {
		for _, s := range stages {
			if err := r.invokeHarness(s); err != nil {
				return err
			}
		}
		return nil
	}
	release, ok, err := state.TryLease(filepath.Join(state.Root(), "executor.lock"))
	if err != nil {
		return err
	}
	if !ok {
		return ErrBusy
	}
	defer release()
	id := r.Spec.SpecID
	for _, dep := range r.Spec.DependsOn {
		if state.Read(dep).Status != state.StatusCompleted {
			return fmt.Errorf("dependência %s não concluída", dep)
		}
	}
	st, loadErr := state.Load(id)
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return loadErr
	}
	if loadErr == nil && st.PlanID != r.planID {
		return fmt.Errorf("a spec ou o perfil mudou desde o checkpoint; revise e use um novo spec_id")
	}
	if st.Status == state.StatusCompleted {
		return nil
	}
	if st.Status == state.StatusFailed {
		return fmt.Errorf("spec %s falhou em %s: %s", id, st.FailedStage, st.Error)
	}
	if !r.Options.NoIsolation {
		ws, err := workspace.Prepare(r.Spec.Target.Repo, r.Spec.Target.BaseBranch, id, "")
		if err != nil {
			return err
		}
		r.Options.WorkDir = ws.Dir
		fmt.Printf("[runner] Worktree isolado: %s (branch %s)\n", ws.Dir, ws.Branch)
	}
	if errors.Is(loadErr, os.ErrNotExist) {
		st = state.New(id, stages[0].Name)
		st.PlanID = r.planID
		if err := state.Write(id, st); err != nil {
			return err
		}
	}
	r.feedback = st.Feedback
	return r.executePipeline(st.CurrentStage)
}

var ErrBusy = errors.New("a fábrica já está executando uma spec")
var ErrHeld = errors.New("spec aguardando decisão ou retomada")

func (r *Runner) executePipeline(currentStage string) error {
	byName := map[string]spec.Stage{}
	order := []string{}
	for _, s := range r.Spec.Stages {
		byName[s.Name] = s
		order = append(order, s.Name)
	}
	id := r.Spec.SpecID
	for currentStage != "" && currentStage != "null" {
		s, ok := byName[currentStage]
		if !ok {
			return r.fail(currentStage, fmt.Errorf("stage %q não existe", currentStage))
		}
		for state.IsPaused(id) {
			if r.Options.QueueMode {
				return ErrHeld
			}
			time.Sleep(r.poll())
		}
		if r.needsHumanGate(s) {
			req, err := r.waitHumanGate(s)
			if err != nil {
				return err
			}
			if req.Decision == "rejected" {
				prev := previousAgentStage(order, byName, s.Name)
				if prev == "" || state.Read(id).Attempts[prev] >= maxCorrectionRounds(r) {
					return r.fail(s.Name, fmt.Errorf("gate rejeitado; limite ou ausência de stage de correção: %s", req.Comment))
				}
				r.feedback = "Rejeição humana: " + req.Comment
				if err := r.checkpoint(prev, "", r.feedback); err != nil {
					return err
				}
				currentStage = prev
				continue
			}
		}
		maxAttempts := s.MaxRetries
		if maxAttempts <= 0 {
			maxAttempts = 1
		}
		var runErr error
		for attempt := 1; attempt <= maxAttempts; attempt++ {
			for state.IsPaused(id) {
				if r.Options.QueueMode {
					return ErrHeld
				}
				time.Sleep(r.poll())
			}
			if err := state.Update(id, func(st *state.State) error {
				if st.Status != state.StatusPaused {
					st.Status = state.StatusRunning
				}
				if st.Attempts == nil {
					st.Attempts = map[string]int{}
				}
				st.Attempts[s.Name]++
				if attempt > 1 {
					st.RetryCount++
				}
				st.History = append(st.History, state.Transition{At: time.Now().Format(time.RFC3339Nano), Status: st.Status, Stage: s.Name, Actor: "sistema", Note: fmt.Sprintf("tentativa %d", st.Attempts[s.Name])})
				return nil
			}); err != nil {
				return err
			}
			runErr = r.invokeHarness(s)
			if runErr == nil {
				break
			}
			r.feedback = fmt.Sprintf("O stage %s falhou: %v", s.Name, runErr)
		}
		if runErr != nil {
			return r.fail(s.Name, runErr)
		}
		if s.Verdict == "structured" {
			verdict, findings, err := r.readVerdict(s)
			if err != nil {
				return r.fail(s.Name, err)
			}
			if verdict == "changes_requested" {
				prev := previousAgentStage(order, byName, s.Name)
				if prev == "" || state.Read(id).Attempts[prev] >= maxCorrectionRounds(r) {
					return r.fail(s.Name, fmt.Errorf("loop de correção esgotado no review %s", s.Name))
				}
				r.feedback = "O review (goldfish) pediu mudanças:\n" + findings
				if err := r.checkpoint(prev, "", r.feedback); err != nil {
					return err
				}
				currentStage = prev
				continue
			}
		}
		r.feedback = ""
		if err := r.checkpoint(s.Next, s.Name, ""); err != nil {
			return err
		}
		currentStage = s.Next
	}
	return nil
}

func (r *Runner) poll() time.Duration {
	if r.Options.GatePoll > 0 {
		return r.Options.GatePoll
	}
	return 250 * time.Millisecond
}

func (r *Runner) checkpoint(next, completed, feedback string) error {
	return state.Update(r.Spec.SpecID, func(st *state.State) error {
		st.CurrentStage = next
		st.Feedback = feedback
		if completed != "" {
			st.LastCompleted = completed
		}
		if next == "" || next == "null" {
			st.Status = state.StatusCompleted
			st.CompletedAt = time.Now().Format(time.RFC3339Nano)
		} else if st.Status != state.StatusPaused {
			st.Status = state.StatusRunning
		}
		st.History = append(st.History, state.Transition{At: time.Now().Format(time.RFC3339Nano), Status: st.Status, Stage: next, Actor: "sistema", Note: "checkpoint"})
		return nil
	})
}

func (r *Runner) fail(stage string, cause error) error {
	err := state.Update(r.Spec.SpecID, func(st *state.State) error {
		st.Status = state.StatusFailed
		st.Error = cause.Error()
		st.FailedStage = stage
		st.FailedAt = time.Now().Format(time.RFC3339Nano)
		st.History = append(st.History, state.Transition{At: st.FailedAt, Status: st.Status, Stage: stage, Actor: "sistema", Note: cause.Error()})
		return nil
	})
	return errors.Join(cause, err)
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
	if !r.Options.DryRun {
		gatereport.Write(report)
	}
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
		if r.Spec.Risk == "high" {
			return true
		}
		if r.profile != nil && r.profile.HumanGates.BeforePR {
			return true
		}
		return r.Spec.Overrides.HumanGateBeforePR != nil && *r.Spec.Overrides.HumanGateBeforePR
	}
	return false
}

func (r *Runner) gateEvidence(s spec.Stage) (approval.Evidence, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rev, err := workspace.Snapshot(ctx, r.Options.WorkDir)
	if err != nil {
		return approval.Evidence{}, err
	}
	st, err := state.Load(r.Spec.SpecID)
	if err != nil {
		return approval.Evidence{}, err
	}
	e := approval.Evidence{PlanID: r.planID, Revision: rev, PredecessorAttempt: st.Attempts[st.LastCompleted]}
	if b, err := os.ReadFile(gatereport.Path(r.Spec.SpecID)); err == nil {
		e.Report = string(b)
		e.ReportDigest = fmt.Sprintf("sha256:%x", sha256.Sum256(b))
	} else if !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	return e, nil
}

func (r *Runner) waitHumanGate(s spec.Stage) (approval.Request, error) {
	for {
		evidence, err := r.gateEvidence(s)
		if err != nil {
			return approval.Request{}, r.fail(s.Name, err)
		}
		req, err := approval.Ensure(r.Spec.SpecID, s.Name, "Aprovar esta revisão para "+s.Name+"?", evidence)
		if err != nil {
			return req, err
		}
		if err := state.Update(r.Spec.SpecID, func(st *state.State) error {
			if st.Status != state.StatusPaused {
				st.Status = state.StatusWaiting
			}
			return nil
		}); err != nil {
			return req, err
		}
		if r.Options.QueueMode && (req.Decision == "" || state.IsPaused(r.Spec.SpecID)) {
			return req, ErrHeld
		}
		req, err = approval.Wait(r.Spec.SpecID, req.ID, r.poll(), r.Options.GateTimeout)
		if err != nil {
			return req, err
		}
		now, err := r.gateEvidence(s)
		if err != nil {
			return req, err
		}
		if now == req.Evidence {
			return req, nil
		}
	}
}
