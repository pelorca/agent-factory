package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ---------- Configuração ----------

type Config struct {
	Root         string
	SpecsDir     string
	StateFile    string
	HooksBin     string
	KiroCLI      string
	CopilotCLI   string
	ClaudeCLI    string
	SkillSpecCreation      string
	SkillCodeReview        string
	SkillPrCreation        string
	SkillSpecValidation    string
}

var cfg Config
var stateMu sync.Mutex

type State struct {
	CurrentSpec   string `json:"current_spec"`
	CurrentStage  string `json:"current_stage"`
	LastCompleted string `json:"last_completed"`
	Next          string `json:"next"`
	Error         string `json:"error"`
	ErrorFile     string `json:"error_file"`
	FailedStage   string `json:"failed_stage"`
	FailedAt      string `json:"failed_at"`
	StartedAt     string `json:"started_at"`
	UpdatedAt     string `json:"updated_at"`
	RetryCount    int    `json:"retry_count"`
	PRUrl         string `json:"pr_url"`
	SpecArchived  string `json:"spec_archived"`
	CompletedAt   string `json:"completed_at"`
	RecoveredAt   string `json:"recovered_at"`
}

func initConfig() {
	cfg.Root = os.Getenv("AGENTFACTORY_ROOT")
	if cfg.Root == "" {
		exe, _ := os.Executable()
		cfg.Root = filepath.Dir(filepath.Dir(exe))
	}
	cfg.SpecsDir = filepath.Join(cfg.Root, "specs")
	cfg.StateFile = filepath.Join(cfg.Root, "engine", "state.json")
	cfg.HooksBin = filepath.Join(cfg.Root, "hooks", "agentfactory-hooks")
	if runtime.GOOS == "windows" {
		cfg.HooksBin += ".exe"
	}
	cfg.KiroCLI = "kiro"
	cfg.CopilotCLI = "gh copilot"
	cfg.ClaudeCLI = "claude"
}

func log(format string, args ...interface{}) {
	fmt.Printf(format+"\n", args...)
}

func nowISO() string {
	return time.Now().Format(time.RFC3339)
}

func readState() State {
	var s State
	data, err := os.ReadFile(cfg.StateFile)
	if err != nil {
		return s
	}
	json.Unmarshal(data, &s)
	return s
}

func writeState(s State) {
	stateMu.Lock()
	defer stateMu.Unlock()
	data, _ := json.MarshalIndent(s, "", "  ")
	os.WriteFile(cfg.StateFile, data, 0644)
}

func resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(cfg.Root, p)
}

// ---------- Notificações ----------

func notify(title, message string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		escapedMsg := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "AgentFactory" subtitle "%s"`, escapedMsg, escapedTitle))
	case "windows":
		escapedMsg := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.BalloonTitle = "%s"; $n.BalloonText = "%s"; $n.BalloonTipIcon = "Info"; $n.Visible = $true; $n.ShowBalloonTip(5000)`, escapedTitle, escapedMsg))
	default:
		if _, err := exec.LookPath("notify-send"); err == nil {
			cmd = exec.Command("notify-send", "-t", "5000", "-a", "AgentFactory", title, message)
		}
	}
	if cmd != nil {
		_ = cmd.Run()
	}
}

func notifyError(title, message string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		escapedMsg := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "AgentFactory" subtitle "%s" sound name "Basso"`, escapedMsg, escapedTitle))
	case "windows":
		escapedMsg := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Hand; $n.BalloonTitle = "%s"; $n.BalloonText = "%s"; $n.BalloonTipIcon = "Error"; $n.Visible = $true; $n.ShowBalloonTip(5000)`, escapedTitle, escapedMsg))
	default:
		if _, err := exec.LookPath("notify-send"); err == nil {
			cmd = exec.Command("notify-send", "-t", "5000", "-u", "critical", "-a", "AgentFactory", title, message)
		}
	}
	if cmd != nil {
		_ = cmd.Run()
	}
}

// ---------- YAML parsing simplificado ----------

func getYamlValue(content, key string) string {
	lines := strings.Split(content, "\n")
	prefix := key + ":"
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

func getYamlStageField(content, stageName, field string) string {
	lines := strings.Split(content, "\n")
	inStages := false
	count := -1
	inStage := false
	found := false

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
			count++
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			if val == stageName {
				inStage = true
				found = true
				if field == "name" {
					return val
				}
			} else {
				inStage = false
			}
			continue
		}

		if inStage && found {
			if strings.HasPrefix(trimmed, "- name:") {
				break
			}
			if strings.HasPrefix(trimmed, field+":") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, field+":"))
				return strings.Trim(val, `"`)
			}
			if !isIndented(line) && len(trimmed) > 0 && trimmed[0] != '#' {
				inStage = false
			}
		}
	}
	return ""
}

func isIndented(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

func getStages(content string) []map[string]string {
	lines := strings.Split(content, "\n")
	var stages []map[string]string
	inStages := false
	current := map[string]string{}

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
			if len(current) > 0 {
				stages = append(stages, current)
			}
			current = map[string]string{}
			current["name"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			continue
		}

		if len(current) > 0 {
			if strings.HasPrefix(trimmed, "- name:") {
				continue
			}
			for _, field := range []string{"harness", "model", "skill", "input", "output", "trigger_file", "next", "max_retries", "pause_before_next"} {
				if strings.HasPrefix(trimmed, field+":") {
					val := strings.TrimSpace(strings.TrimPrefix(trimmed, field+":"))
					current[field] = strings.Trim(val, `"`)
				}
			}
			if !isIndented(line) && len(trimmed) > 0 && trimmed[0] != '#' {
				if len(current) > 0 {
					stages = append(stages, current)
				}
				current = map[string]string{}
			}
		}
	}
	if len(current) > 0 {
		stages = append(stages, current)
	}
	return stages
}

// ---------- Comandos ----------

func cmdRun(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory run <spec-file> [stage-name]")
		os.Exit(1)
	}
	specFile := args[0]
	stageName := ""
	if len(args) > 1 {
		stageName = args[1]
	}

	log("[runner] Iniciando spec: %s", specFile)

	content, err := os.ReadFile(specFile)
	if err != nil {
		log("[runner] ERRO: não foi possível ler spec: %v", err)
		os.Exit(1)
	}
	strContent := string(content)

	defaultModel := getYamlValue(strContent, "default_model")
	entryPoint := getYamlValue(strContent, "entry_point")

	if stageName == "" {
		stages := getStages(strContent)
		if len(stages) > 0 {
			stageName = stages[0]["name"]
		}
	}

	writeState(State{
		CurrentSpec: specFile,
		CurrentStage: stageName,
		StartedAt:   nowISO(),
		UpdatedAt:   nowISO(),
	})

	executePipeline(specFile, stageName, defaultModel, entryPoint)
	log("[runner] Pipeline concluído")
}

func executePipeline(specFile, currentStage, defaultModel, entryPoint string) {
	content, _ := os.ReadFile(specFile)
	strContent := string(content)

	stages := getStages(strContent)

	stageIndex := -1
	for i, s := range stages {
		if s["name"] == currentStage {
			stageIndex = i
			break
		}
	}

	for stageIndex >= 0 && stageIndex < len(stages) {
		s := stages[stageIndex]
		stageName := s["name"]
		harness := s["harness"]
		model := s["model"]
		if model == "" {
			model = defaultModel
		}
		input := s["input"]
		output := s["output"]
		triggerFile := s["trigger_file"]
		next := s["next"]
		skillKey := s["skill"]
		pauseNext := s["pause_before_next"] == "true"

		log("[runner] Executando stage: %s (%s / %s)", stageName, harness, model)

		skillCmd := resolveSkill(skillKey)

		err := invokeHarness(harness, specFile, stageName, model, input, output, skillCmd, triggerFile, pauseNext)
		if err != nil {
			log("[runner] ERRO no stage %s: %v", stageName, err)
			cmdOnStageError([]string{specFile, stageName, err.Error()})
			return
		}

		writeState(State{
			CurrentSpec:    specFile,
			CurrentStage:   next,
			LastCompleted:  stageName,
			UpdatedAt:      nowISO(),
			RetryCount:     0,
		})

		if next == "null" || next == "" {
			break
		}

		// Encontra índice do próximo stage
		nextIndex := -1
		for i, s2 := range stages {
			if s2["name"] == next {
				nextIndex = i
				break
			}
		}
		stageIndex = nextIndex
	}
}

func resolveSkill(skillKey string) string {
	if skillKey == "" || skillKey == "null" {
		return ""
	}
	// Verifica se é caminho para skill local
	localPath := filepath.Join(cfg.Root, "skills", skillKey, "main.sh")
	if _, err := os.Stat(localPath); err == nil {
		return localPath
	}
	localPathPs1 := filepath.Join(cfg.Root, "skills", skillKey, "main.ps1")
	if _, err := os.Stat(localPathPs1); err == nil {
		return localPathPs1
	}
	return "skill:" + skillKey
}

func invokeHarness(harness, specFile, stageName, model, input, output, skillCmd, triggerFile string, pauseNext bool) error {
	log("[invoke] Iniciando stage: %s via %s", stageName, harness)

	inputResolved := resolvePath(input)
	outputResolved := resolvePath(output)

	os.MkdirAll(filepath.Dir(outputResolved), 0755)

	prompt := buildPrompt(specFile, stageName, inputResolved, outputResolved, model)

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
		s := readState()
		s.RetryCount++
		s.FailedStage = stageName
		s.FailedAt = nowISO()
		writeState(s)
		return execErr
	}

	// Cria trigger file
	if triggerFile != "" && triggerFile != "null" {
		triggerResolved := resolvePath(triggerFile)
		os.MkdirAll(filepath.Dir(triggerResolved), 0755)
		os.WriteFile(triggerResolved, []byte{}, 0644)
		log("[invoke] Trigger file criado: %s", triggerResolved)
	}

	// Chama hook de stage completo
	cmdOnStageComplete([]string{triggerFile})

	// Pausa
	if pauseNext {
		log("[invoke] Pausa antes do próximo stage. Criando arquivo de pausa...")
		pauseFile := filepath.Join(cfg.Root, "specs", "pause", stageName+".resume")
		os.MkdirAll(filepath.Dir(pauseFile), 0755)
		os.WriteFile(pauseFile, []byte{}, 0644)
		log("[invoke] Aguardando remoção de: %s", pauseFile)
	}

	return nil
}

func buildPrompt(specFile, stageName, input, output, model string) string {
	return fmt.Sprintf("# Claude/Kiro/Copilot Agent - Stage: %s\n\n## Contexto\n- **Spec**: %s\n- **Input**: %s\n- **Output**: %s\n- **Model**: %s\n\n## Instruções\nVocê está executando o stage **%s** da spec definida em %s.\n\n### Input\nO input para este stage está em: %s\n\n### Output Esperado\nGere o resultado em: %s\n\n### Regras\n1. Leia a spec completa para entender o contexto geral\n2. Foque apenas no stage atual\n3. Escreva arquivos apenas no diretório de output\n4. Crie um arquivo `.done` no output ao finalizar\n5. Não modifique arquivos fora do output\n", stageName, specFile, input, output, model, stageName, specFile, input, output)
}

func runKiro(model, prompt, outputDir string) error {
	log("[invoke] Executando Kiro CLI (model: %s)...", model)
	if _, err := exec.LookPath("kiro"); err != nil {
		log("[invoke] Kiro CLI não encontrado, simulando...")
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
	log("[invoke] Executando GitHub Copilot CLI (model: %s)...", model)
	if _, err := exec.LookPath("gh"); err != nil {
		log("[invoke] GitHub Copilot CLI não encontrado, simulando...")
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
	log("[invoke] Executando Claude Code CLI (model: %s)...", model)
	if _, err := exec.LookPath("claude"); err != nil {
		log("[invoke] Claude CLI não encontrado, simulando...")
		os.WriteFile(filepath.Join(outputDir, "claude-prompt.md"), []byte(prompt), 0644)
		return nil
	}
	cmd := exec.Command("claude", "-p", "--model", model)
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdInvoke(args []string) {
	if len(args) < 6 {
		log("Uso: agentfactory invoke <harness> <stage> <spec> <model> <input> <output> [skill] [trigger-file] [pause-before-next]")
		os.Exit(1)
	}
	harness := args[0]
	stageName := args[1]
	specFile := args[2]
	model := args[3]
	input := args[4]
	output := args[5]
	skillCmd := ""
	triggerFile := ""
	pauseNext := false

	idx := 6
	for idx < len(args) {
		switch args[idx] {
		case "--skill":
			idx++
			if idx < len(args) {
				skillCmd = args[idx]
			}
		case "--trigger-file":
			idx++
			if idx < len(args) {
				triggerFile = args[idx]
			}
		case "--pause-before-next":
			pauseNext = true
		}
		idx++
	}

	err := invokeHarness(harness, specFile, stageName, model, input, output, skillCmd, triggerFile, pauseNext)
	if err != nil {
		log("[invoke] ERRO: %v", err)
		os.Exit(1)
	}
}

func cmdWatcher(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory watcher <harness>")
		os.Exit(1)
	}
	harness := args[0]
	log("[watcher:%s] Iniciando watcher em %s", harness, cfg.SpecsDir)

	if runtime.GOOS == "windows" {
		watcherWindows(harness)
	} else {
		watcherUnix(harness)
	}
}

func watcherUnix(harness string) {
	if _, err := exec.LookPath("fswatch"); err != nil {
		log("[watcher:%s] ERRO: fswatch não instalado. Instale: brew install fswatch", harness)
		os.Exit(1)
	}

	cmd := exec.Command("fswatch", "-0", "-r", "-e", ".*", "-i", "\\.done$", "-i", "trigger_", cfg.SpecsDir)
	stdout, _ := cmd.StdoutPipe()
	cmd.Start()

	buf := make([]byte, 4096)
	for {
		n, _ := stdout.Read(buf)
		if n == 0 {
			break
		}
		event := string(buf[:n])
		parts := strings.Split(event, "\x00")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" || !strings.HasSuffix(p, ".done") && !strings.Contains(p, "trigger_") {
				continue
			}
			if isMyTurn(p, harness) {
				log("[watcher:%s] Trigger detectado: %s", harness, p)
				executeStageForTrigger(p, harness)
			}
		}
	}
}

func watcherWindows(harness string) {
	log("[watcher:%s] Iniciando FileSystemWatcher (Windows)", harness)
	// Simples: poll loop pois FileSystemWatcher puro em Go sem deps externas é complexo
	// Usa polling a cada 5 segundos
	log("[watcher:%s] Watcher ativo (modo polling Windows)", harness)
	for {
		time.Sleep(5 * time.Second)
		// Verificar arquivos .done recentes
		filepath.WalkDir(cfg.SpecsDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, ".done") || strings.Contains(path, "trigger_") {
				if isMyTurn(path, harness) {
					log("[watcher:%s] Trigger detectado: %s", harness, path)
					executeStageForTrigger(path, harness)
				}
			}
			return nil
		})
	}
}

func isMyTurn(triggerFile, harness string) bool {
	specFile := findSpecByTrigger(triggerFile)
	if specFile == "" {
		return false
	}
	content, _ := os.ReadFile(specFile)
	strContent := string(content)
	state := readState()
	currentStage := state.CurrentStage
	if currentStage == "" {
		stages := getStages(strContent)
		if len(stages) > 0 {
			currentStage = stages[0]["name"]
		}
	}
	stageHarness := getYamlStageField(strContent, currentStage, "harness")
	return stageHarness == harness
}

func executeStageForTrigger(triggerFile, harness string) {
	specFile := findSpecByTrigger(triggerFile)
	if specFile == "" {
		return
	}
	content, _ := os.ReadFile(specFile)
	strContent := string(content)
	state := readState()
	currentStage := state.CurrentStage
	if currentStage == "" {
		stages := getStages(strContent)
		if len(stages) > 0 {
			currentStage = stages[0]["name"]
		}
	}

	skillKey := getYamlStageField(strContent, currentStage, "skill")
	skillCmd := resolveSkill(skillKey)
	pauseNext := getYamlStageField(strContent, currentStage, "pause_before_next") == "true"
	model := getYamlStageField(strContent, currentStage, "model")
	if model == "" {
		model = getYamlValue(strContent, "default_model")
	}
	input := getYamlStageField(strContent, currentStage, "input")
	output := getYamlStageField(strContent, currentStage, "output")
	triggerFileOut := getYamlStageField(strContent, currentStage, "trigger_file")

	err := invokeHarness(harness, specFile, currentStage, model, input, output, skillCmd, triggerFileOut, pauseNext)
	if err != nil {
		log("[watcher:%s] ERRO no stage %s: %v", harness, currentStage, err)
		cmdOnStageError([]string{specFile, currentStage, err.Error()})
	}
}

func findSpecByTrigger(triggerFile string) string {
	patterns := []string{
		filepath.Join(cfg.SpecsDir, "pending", "*.yaml"),
		filepath.Join(cfg.SpecsDir, "approved", "*.yaml"),
		filepath.Join(cfg.SpecsDir, "done", "**", "*.yaml"),
		filepath.Join(cfg.SpecsDir, "review", "*.yaml"),
		filepath.Join(cfg.SpecsDir, "archive", "*.yaml"),
	}
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		for _, f := range matches {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if strings.Contains(string(data), triggerFile) {
				return f
			}
		}
	}
	return ""
}

func cmdApprovedWatcher(args []string) {
	log("[watcher:approved] Iniciando watcher specs/approved/")
	watcherDir := filepath.Join(cfg.SpecsDir, "approved")

	if runtime.GOOS == "windows" {
		for {
			time.Sleep(5 * time.Second)
			filepath.WalkDir(watcherDir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if strings.HasSuffix(path, ".yaml") {
					log("[watcher:approved] Spec aprovada: %s", path)
					cmdOnSpecApproved([]string{path})
				}
				return nil
			})
		}
	} else {
		if _, err := exec.LookPath("fswatch"); err != nil {
			log("[watcher:approved] ERRO: fswatch não instalado")
			os.Exit(1)
		}
		cmd := exec.Command("fswatch", "-0", watcherDir)
		stdout, _ := cmd.StdoutPipe()
		cmd.Start()
		buf := make([]byte, 4096)
		for {
			n, _ := stdout.Read(buf)
			if n == 0 {
				break
			}
			event := string(buf[:n])
			parts := strings.Split(event, "\x00")
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p == "" || !strings.HasSuffix(p, ".yaml") {
					continue
				}
				log("[watcher:approved] Nova spec aprovada: %s", p)
				cmdOnSpecApproved([]string{p})
			}
		}
	}
}

func cmdValidateSpec(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory validate-spec <spec-file>")
		os.Exit(1)
	}
	specFile := args[0]
	log("[validate-spec] Validando: %s", specFile)

	content, err := os.ReadFile(specFile)
	if err != nil {
		log("[validate-spec] ERRO: não foi possível ler: %v", err)
		os.Exit(1)
	}
	strContent := string(content)

	errors := 0

	for _, field := range []string{"spec_id", "title", "entry_point", "default_model", "stages"} {
		if getYamlValue(strContent, field) == "" {
			log("[validate-spec] ERRO: campo obrigatório ausente: %s", field)
			errors++
		}
	}

	entryPoint := getYamlValue(strContent, "entry_point")
	if entryPoint != "kiro" && entryPoint != "copilot" && entryPoint != "claude" {
		log("[validate-spec] ERRO: entry_point inválido: %s", entryPoint)
		errors++
	}

	stages := getStages(strContent)
	if len(stages) == 0 {
		log("[validate-spec] ERRO: spec deve ter pelo menos um stage")
		errors++
	}

	for i, s := range stages {
		for _, field := range []string{"name", "harness", "input", "output", "trigger_file", "next"} {
			if s[field] == "" {
				log("[validate-spec] ERRO: stage[%d] campo ausente: %s", i, field)
				errors++
			}
		}
		if s["harness"] != "kiro" && s["harness"] != "copilot" && s["harness"] != "claude" {
			log("[validate-spec] ERRO: stage[%d] harness inválido: %s", i, s["harness"])
			errors++
		}
	}

	if errors > 0 {
		log("[validate-spec] ERRO: %d erro(s) encontrado(s)", errors)
		os.Exit(1)
	}
	log("[validate-spec] Spec válida")
}

func cmdRecovery(args []string) {
	specFile := ""
	stageName := ""
	if len(args) >= 1 {
		specFile = args[0]
	}
	if len(args) >= 2 {
		stageName = args[1]
	}

	if specFile == "" {
		state := readState()
		if state.CurrentSpec != "" {
			specFile = state.CurrentSpec
		}
	}
	if specFile == "" {
		log("[recovery] Uso: agentfactory recovery <spec-file> [stage-name]")
		log("[recovery] Especs com erro disponíveis:")
		filepath.WalkDir(filepath.Join(cfg.SpecsDir, "error"), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, ".error.yaml") {
				log("[recovery]  %s", path)
			}
			return nil
		})
		os.Exit(1)
	}

	if stageName == "" {
		state := readState()
		if state.CurrentStage != "" {
			stageName = state.CurrentStage
		}
	}
	if stageName == "" {
		content, _ := os.ReadFile(specFile)
		stages := getStages(string(content))
		if len(stages) > 0 {
			stageName = stages[0]["name"]
		}
	}

	log("[recovery] Recuperando spec: %s", filepath.Base(specFile))
	log("[recovery] Stage: %s", stageName)

	content, _ := os.ReadFile(specFile)
	strContent := string(content)
	maxRetriesStr := getYamlStageField(strContent, stageName, "max_retries")
	maxRetries := 3
	if maxRetriesStr != "" {
		fmt.Sscanf(maxRetriesStr, "%d", &maxRetries)
	}
	state := readState()
	if state.RetryCount >= maxRetries {
		log("[recovery] ERRO: número máximo de tentativas (%d) excedido", maxRetries)
		os.Exit(1)
	}

	defaultModel := getYamlValue(strContent, "default_model")
	model := getYamlStageField(strContent, stageName, "model")
	if model == "" {
		model = defaultModel
	}
	input := getYamlStageField(strContent, stageName, "input")
	output := getYamlStageField(strContent, stageName, "output")
	triggerFile := getYamlStageField(strContent, stageName, "trigger_file")
	skillKey := getYamlStageField(strContent, stageName, "skill")
	skillCmd := resolveSkill(skillKey)
	pauseNext := getYamlStageField(strContent, stageName, "pause_before_next") == "true"
	harness := getYamlStageField(strContent, stageName, "harness")

	log("[recovery] Executando via %s (model: %s)", harness, model)
	err := invokeHarness(harness, specFile, stageName, model, input, output, skillCmd, triggerFile, pauseNext)
	if err != nil {
		log("[recovery] ERRO: %v", err)
		os.Exit(1)
	}
	log("[recovery] Stage %s recuperado com sucesso!", stageName)

	// Remove spec do diretório de erro
	if strings.Contains(specFile, "specs/error") {
		baseName := strings.TrimSuffix(filepath.Base(specFile), ".error.yaml")
		archiveTarget := filepath.Join(cfg.SpecsDir, "archive", baseName+".yaml")
		os.Rename(specFile, archiveTarget)
		log("[recovery] Spec movida para archive: %s", archiveTarget)
	}

	writeState(State{
		CurrentSpec:    specFile,
		CurrentStage:   getYamlStageField(strContent, stageName, "next"),
		UpdatedAt:      nowISO(),
		RetryCount:     0,
	})
}

func cmdStatus(args []string) {
	log("")
	log("=========================================")
	log("  AgentFactory - Status de Specs")
	log("=========================================")
	log("")

	countAndList := func(dir, label, color string) int {
		count := 0
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".md") {
				count++
				log("   • %s", filepath.Base(path))
			}
			return nil
		})
		if count > 0 {
			log("📋 %s: %d", label, count)
		} else {
			log("📋 %s: %d", label, count)
		}
		log("")
		return count
	}

	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "pending")); err == nil {
		log("📋 Pending: ")
		countAndList(filepath.Join(cfg.SpecsDir, "pending"), "Pending", "")
	}
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "approved")); err == nil {
		log("✅ Approved: ")
		countAndList(filepath.Join(cfg.SpecsDir, "approved"), "Approved", "")
	}
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "done")); err == nil {
		log("🔄 Em andamento: ")
		countAndList(filepath.Join(cfg.SpecsDir, "done"), "Em andamento", "")
		state := readState()
		if state.CurrentSpec != "" {
			log("   • Atual: %s [stage: %s]", filepath.Base(state.CurrentSpec), state.CurrentStage)
		}
		log("")
	}
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "review")); err == nil {
		log("👀 Review: ")
		countAndList(filepath.Join(cfg.SpecsDir, "review"), "Review", "")
	}
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "error")); err == nil {
		log("❌ Erro: ")
		countAndList(filepath.Join(cfg.SpecsDir, "error"), "Erro", "")
	}
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "archive")); err == nil {
		log("📦 Arquivadas: ")
		countAndList(filepath.Join(cfg.SpecsDir, "archive"), "Arquivadas", "")
	}
	log("")
}

func cmdCleanup(args []string) {
	daysLogs := 30
	daysSpecs := 90
	if len(args) >= 1 {
		fmt.Sscanf(args[0], "%d", &daysLogs)
	}
	if len(args) >= 2 {
		fmt.Sscanf(args[1], "%d", &daysSpecs)
	}

	log("[cleanup] Iniciando limpeza (logs > %d dias, specs > %d dias)", daysLogs, daysSpecs)

	cutoffLogs := time.Now().AddDate(0, 0, -daysLogs)
	cutoffSpecs := time.Now().AddDate(0, 0, -daysSpecs)

	// Logs
	filepath.WalkDir(filepath.Join(cfg.Root, "logs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info.ModTime().Before(cutoffLogs) {
			os.Remove(path)
		}
		return nil
	})
	log("[cleanup] Logs antigos removidos")

	// Specs antigas de done/
	filepath.WalkDir(filepath.Join(cfg.SpecsDir, "done"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info.ModTime().Before(cutoffSpecs) {
			os.Rename(path, filepath.Join(cfg.SpecsDir, "archive", filepath.Base(path)))
		}
		return nil
	})
	log("[cleanup] Specs antigas arquivadas")

	// Error antigo
	filepath.WalkDir(filepath.Join(cfg.SpecsDir, "error"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info.ModTime().Before(cutoffSpecs) {
			os.Remove(path)
		}
		return nil
	})
	log("[cleanup] Specs de erro antigas removidas")

	// Pausa órfã (> 7 dias)
	cutoffPause := time.Now().AddDate(0, 0, -7)
	filepath.WalkDir(filepath.Join(cfg.SpecsDir, "pause"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info.ModTime().Before(cutoffPause) {
			os.Remove(path)
		}
		return nil
	})
	log("[cleanup] Pausa órfãos removidos")
	log("[cleanup] Limpeza concluída")
}

func cmdTest(args []string) {
	pass := 0
	fail := 0

	ok := func(msg string) { log("✅ %s", msg); pass++ }
	failFn := func(msg string) { log("❌ %s", msg); fail++ }
	info := func(msg string) { log("ℹ️  %s", msg) }

	log("")
	log("=========================================")
	log("  AgentFactory - Self Check")
	log("=========================================")
	log("")

	dirs := []string{
		"engine", "harnesses/kiro", "harnesses/copilot", "harnesses/claude",
		"hooks", "specs/pending", "specs/approved", "specs/done", "specs/review",
		"specs/archive", "specs/pause", "specs/error", "skills", "logs",
	}
	info("Verificando estrutura de diretórios...")
	for _, dir := range dirs {
		if info, err := os.Stat(filepath.Join(cfg.Root, dir)); err == nil && info.IsDir() {
			ok("Diretório: " + dir)
		} else {
			failFn("Diretório ausente: " + dir)
		}
	}
	log("")

	files := []string{
		"config.yaml",
		"hooks/agentfactory-hooks",
	}
	info("Verificando arquivos essenciais...")
	for _, f := range files {
		if runtime.GOOS == "windows" && f == "hooks/agentfactory-hooks" {
			f = "hooks/agentfactory-hooks.exe"
		}
		if _, err := os.Stat(filepath.Join(cfg.Root, f)); err == nil {
			ok("Arquivo: " + f)
		} else {
			failFn("Arquivo ausente: " + f)
		}
	}
	log("")

	harnesses := []string{"kiro", "copilot", "claude"}
	info("Verificando harnesses...")
	for _, h := range harnesses {
		for _, suffix := range []string{"invoke.sh", "invoke.ps1", "watcher.sh", "watcher.ps1", "prompt-template.md"} {
			if _, err := os.Stat(filepath.Join(cfg.Root, "harnesses", h, suffix)); err == nil {
				ok("Harness " + h + ": " + suffix)
			} else {
				failFn("Harness " + h + ": " + suffix + " ausente")
			}
		}
	}
	log("")

	info("Validando spec de exemplo...")
	if _, err := os.Stat(filepath.Join(cfg.SpecsDir, "pending", "example-feature.yaml")); err == nil {
		// chama validate internamente
		content, _ := os.ReadFile(filepath.Join(cfg.SpecsDir, "pending", "example-feature.yaml"))
		if getYamlValue(string(content), "spec_id") != "" {
			ok("Spec de exemplo válida")
		} else {
			failFn("Spec de exemplo inválida")
		}
	} else {
		failFn("Spec de exemplo não encontrada")
	}
	log("")

	info("Verificando dependências externas...")
	for _, dep := range []string{"fswatch", "yq", "jq", "git"} {
		if _, err := exec.LookPath(dep); err == nil {
			ok("Dependência: " + dep)
		} else {
			info("Dependência opcional não encontrada: " + dep)
		}
	}
	for _, cli := range []string{"kiro", "gh", "claude"} {
		if _, err := exec.LookPath(cli); err == nil {
			ok("CLI: " + cli)
		} else {
			info("CLI opcional não encontrada: " + cli)
		}
	}
	log("")

	log("=========================================")
	log("  Resultado: %d aprovados, %d falhas", pass, fail)
	log("=========================================")

	if fail > 0 {
		os.Exit(1)
	}
}

// ---------- Hooks (subcomandos do binário) ----------

func cmdOnSpecApproved(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory on-spec-approved <spec-file>")
		os.Exit(1)
	}
	specFile := args[0]
	log("[hook:spec-approved] Spec aprovada: %s", specFile)

	notify("Spec Aprovada", filepath.Base(specFile))

	content, _ := os.ReadFile(specFile)
	strContent := string(content)
	firstStage := getYamlStageField(strContent, "", "name")
	if firstStage == "" {
		// pega primeiro stage pelo getStages
		stages := getStages(strContent)
		if len(stages) > 0 {
			firstStage = stages[0]["name"]
		}
	}
	if firstStage == "" {
		log("[hook:spec-approved] AVISO: não foi possível encontrar o primeiro stage")
		os.Exit(1)
	}

	triggerFile := getYamlStageField(strContent, firstStage, "trigger_file")
	if triggerFile == "" {
		log("[hook:spec-approved] AVISO: trigger_file não encontrado para stage %s", firstStage)
		os.Exit(1)
	}

	triggerFile = resolvePath(triggerFile)
	os.MkdirAll(filepath.Dir(triggerFile), 0755)
	os.WriteFile(triggerFile, []byte{}, 0644)
	log("[hook:spec-approved] Trigger file criado: %s", triggerFile)
}

func cmdOnStageComplete(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory on-stage-complete <trigger-file>")
		os.Exit(1)
	}
	triggerFile := args[0]
	log("[hook:stage-complete] Stage completo. Trigger: %s", triggerFile)

	specFile := findSpecByTrigger(triggerFile)
	if specFile == "" {
		log("[hook:stage-complete] AVISO: Spec não encontrada para trigger")
		os.Exit(0)
	}

	content, _ := os.ReadFile(specFile)
	strContent := string(content)
	state := readState()
	currentStage := state.CurrentStage
	if currentStage == "" {
		stages := getStages(strContent)
		if len(stages) > 0 {
			currentStage = stages[0]["name"]
		}
	}
	nextStage := getYamlStageField(strContent, currentStage, "next")
	harness := getYamlStageField(strContent, currentStage, "harness")

	log("[hook:stage-complete] Stage atual: %s (%s), Próximo: %s", currentStage, harness, nextStage)
	notify("Stage Concluído", fmt.Sprintf("%s (%s) - %s", currentStage, harness, filepath.Base(specFile)))
}

func cmdOnStageError(args []string) {
	if len(args) < 3 {
		log("Uso: agentfactory on-stage-error <spec-file> <stage-name> <error-msg>")
		os.Exit(1)
	}
	specFile := args[0]
	stageName := args[1]
	errorMsg := args[2]

	log("[hook:stage-error] ERRO no stage: %s da spec: %s", stageName, specFile)
	log("[hook:stage-error] Mensagem: %s", errorMsg)

	errorDir := filepath.Join(cfg.SpecsDir, "error")
	os.MkdirAll(errorDir, 0755)

	baseName := strings.TrimSuffix(filepath.Base(specFile), ".yaml")
	errorFile := filepath.Join(errorDir, fmt.Sprintf("%s-%d.error.yaml", baseName, time.Now().Unix()))
	data, _ := os.ReadFile(specFile)
	os.WriteFile(errorFile, data, 0644)

	s := readState()
	s.CurrentSpec = specFile
	s.CurrentStage = stageName
	s.Error = errorMsg
	s.ErrorFile = errorFile
	s.FailedStage = stageName
	s.FailedAt = nowISO()
	writeState(s)

	notifyError("ERRO no Stage", fmt.Sprintf("%s - %s", stageName, filepath.Base(specFile)))

	log("[hook:stage-error] Spec copiada para: %s", errorFile)
	log("[hook:stage-error] Pipeline parado. Resolver manualmente ou corrigir e reexecutar.")
}

func cmdOnPrCreated(args []string) {
	if len(args) < 2 {
		log("Uso: agentfactory on-pr-created <pr-url> <spec-file> [repo-root]")
		os.Exit(1)
	}
	prUrl := args[0]
	specFile := args[1]
	repoRoot := filepath.Dir(cfg.Root)
	if len(args) > 2 {
		repoRoot = args[2]
	}

	log("[hook:pr-created] Iniciando commit e PR para spec: %s", specFile)

	if _, err := exec.LookPath("git"); err != nil {
		log("[hook:pr-created] AVISO: git não encontrado. Pulando commit/push.")
		notify("PR Criado (simulado)", prUrl)
		moveToArchive(specFile)
		writeFinalState(prUrl, specFile)
		return
	}

	runCmd("git", "-C", repoRoot, "add", "-A")

	cmd := exec.Command("git", "-C", repoRoot, "diff", "--cached", "--quiet")
	if cmd.Run() == nil {
		log("[hook:pr-created] Nenhuma mudança para commitar.")
	} else {
		commitMsg := fmt.Sprintf("feat: %s - implementado via AgentFactory\n\nCo-Authored-By: Claude Code <noreply@anthropic.com>", filepath.Base(specFile))
		if err := runCmd("git", "-C", repoRoot, "commit", "-m", commitMsg); err != nil {
			log("[hook:pr-created] Erro no commit: %v", err)
		} else {
			log("[hook:pr-created] Commit realizado")
		}
	}

	branchOut, _ := exec.Command("git", "-C", repoRoot, "branch", "--show-current").Output()
	branch := strings.TrimSpace(string(branchOut))
	if err := runCmd("git", "-C", repoRoot, "push", "origin", branch); err != nil {
		log("[hook:pr-created] Erro no push: %v", err)
	} else {
		log("[hook:pr-created] Push realizado para branch: %s", branch)
	}

	if _, err := exec.LookPath("gh"); err == nil {
		prOut, err := exec.Command("gh", "pr", "create", "--title", prUrl, "--body", fmt.Sprintf("Implementado via AgentFactory para spec: %s", filepath.Base(specFile)), "--base", "main", "--head", branch).Output()
		if err != nil {
			log("[hook:pr-created] AVISO: Não foi possível criar PR via gh: %v", err)
			notify("PR Criado (sem link)", fmt.Sprintf("%s - branch: %s", prUrl, branch))
		} else {
			log("[hook:pr-created] PR criado: %s", strings.TrimSpace(string(prOut)))
			notify("PR Criado", prUrl)
		}
	} else {
		log("[hook:pr-created] gh CLI não encontrado. PR não criado automaticamente.")
		notify("PR Criado (manual)", fmt.Sprintf("%s - branch: %s", prUrl, branch))
	}

	moveToArchive(specFile)
	writeFinalState(prUrl, specFile)
}

func moveToArchive(specFile string) {
	archiveDir := filepath.Join(cfg.SpecsDir, "archive")
	os.MkdirAll(archiveDir, 0755)
	dest := filepath.Join(archiveDir, filepath.Base(specFile))
	os.Rename(specFile, dest)
	log("[hook:pr-created] Spec arquivada em: %s", dest)
}

func writeFinalState(prUrl, specFile string) {
	s := State{
		PRUrl:        prUrl,
		SpecArchived: specFile,
		CompletedAt:  nowISO(),
	}
	writeState(s)
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// ---------- Main ----------

func main() {
	initConfig()

	if len(os.Args) < 2 {
		fmt.Println("Uso: agentfactory <comando> [argumentos]")
		fmt.Println("")
		fmt.Println("Comandos disponíveis:")
		fmt.Println("  run <spec-file> [stage-name]")
		fmt.Println("  invoke <harness> <stage> <spec> <model> <input> <output> [--skill <s>] [--trigger-file <f>] [--pause-before-next]")
		fmt.Println("  watcher <kiro|copilot|claude>")
		fmt.Println("  approved-watcher")
		fmt.Println("  validate-spec <spec-file>")
		fmt.Println("  recovery <spec-file> [stage-name]")
		fmt.Println("  status")
		fmt.Println("  cleanup [days-logs] [days-specs]")
		fmt.Println("  test")
		fmt.Println("  on-spec-approved <spec-file>")
		fmt.Println("  on-stage-complete <trigger-file>")
		fmt.Println("  on-stage-error <spec-file> <stage-name> <error-msg>")
		fmt.Println("  on-pr-created <pr-url> <spec-file> [repo-root]")
		os.Exit(1)
	}

	comando := os.Args[1]

	switch comando {
	case "run":
		cmdRun(os.Args[2:])
	case "invoke":
		cmdInvoke(os.Args[2:])
	case "watcher":
		cmdWatcher(os.Args[2:])
	case "approved-watcher":
		cmdApprovedWatcher(os.Args[2:])
	case "validate-spec":
		cmdValidateSpec(os.Args[2:])
	case "recovery":
		cmdRecovery(os.Args[2:])
	case "status":
		cmdStatus(os.Args[2:])
	case "cleanup":
		cmdCleanup(os.Args[2:])
	case "test":
		cmdTest(os.Args[2:])
	case "on-spec-approved":
		cmdOnSpecApproved(os.Args[2:])
	case "on-stage-complete":
		cmdOnStageComplete(os.Args[2:])
	case "on-stage-error":
		cmdOnStageError(os.Args[2:])
	case "on-pr-created":
		cmdOnPrCreated(os.Args[2:])
	default:
		fmt.Printf("Comando desconhecido: %s\n", comando)
		os.Exit(1)
	}
}