package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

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

var (
	agentFactoryRoot string
	specsDir         string
	stateFile        string
)

func init() {
	agentFactoryRoot = os.Getenv("AGENTFACTORY_ROOT")
	if agentFactoryRoot == "" {
		exe, err := os.Executable()
		if err == nil {
			agentFactoryRoot = filepath.Dir(filepath.Dir(exe))
		}
	}
	specsDir = filepath.Join(agentFactoryRoot, "specs")
	stateFile = filepath.Join(agentFactoryRoot, "engine", "state.json")
}

func log(format string, args ...interface{}) {
	fmt.Printf(format+"\n", args...)
}

func notify(title, message string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		escaped := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "AgentFactory" subtitle "%s"`, escaped, escapedTitle))
	case "windows":
		escaped := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.BalloonTitle = "%s"; $n.BalloonText = "%s"; $n.BalloonTipIcon = "Info"; $n.Visible = $true; $n.ShowBalloonTip(5000)`, escapedTitle, escaped))
	default:
		if _, err := exec.LookPath("notify-send"); err == nil {
			cmd = exec.Command("notify-send", "-t", "5000", "-a", "AgentFactory", title, message)
		}
	}
	if cmd != nil {
		if err := cmd.Run(); err != nil {
			log("[notify] falhou: %v", err)
		}
	}
}

func notifyError(title, message string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		escaped := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "AgentFactory" subtitle "%s" sound name "Basso"`, escaped, escapedTitle))
	case "windows":
		escaped := strings.ReplaceAll(message, `"`, `\"`)
		escapedTitle := strings.ReplaceAll(title, `"`, `\"`)
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf(`Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Hand; $n.BalloonTitle = "%s"; $n.BalloonText = "%s"; $n.BalloonTipIcon = "Error"; $n.Visible = $true; $n.ShowBalloonTip(5000)`, escapedTitle, escaped))
	default:
		if _, err := exec.LookPath("notify-send"); err == nil {
			cmd = exec.Command("notify-send", "-t", "5000", "-u", "critical", "-a", "AgentFactory", title, message)
		}
	}
	if cmd != nil {
		if err := cmd.Run(); err != nil {
			log("[notify] falhou: %v", err)
		}
	}
}

func readState() State {
	var s State
	data, err := os.ReadFile(stateFile)
	if err != nil {
		return s
	}
	json.Unmarshal(data, &s)
	return s
}

func writeState(s State) {
	data, _ := json.MarshalIndent(s, "", "  ")
	os.WriteFile(stateFile, data, 0644)
}

func findSpecByTrigger(triggerFile string) string {
	patterns := []string{
		filepath.Join(specsDir, "pending", "*.yaml"),
		filepath.Join(specsDir, "approved", "*.yaml"),
		filepath.Join(specsDir, "done", "**", "*.yaml"),
		filepath.Join(specsDir, "review", "*.yaml"),
		filepath.Join(specsDir, "archive", "*.yaml"),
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

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(agentFactoryRoot, p)
}

func isIndented(line string) bool {
	return len(line) > 0 && (line[0] == ' ' || line[0] == '\t')
}

func cmdOnSpecApproved(args []string) {
	if len(args) < 1 {
		log("Uso: agentfactory-hooks on-spec-approved <spec-file>")
		os.Exit(1)
	}
	specFile := args[0]
	log("[hook:spec-approved] Spec aprovada: %s", specFile)

	notify("Spec Aprovada", filepath.Base(specFile))

	data, _ := os.ReadFile(specFile)
	content := string(data)

	firstStage := extractStageField(content, 0, "name")
	if firstStage == "" {
		log("[hook:spec-approved] AVISO: não foi possível encontrar o primeiro stage")
		os.Exit(1)
	}

	triggerFile := extractStageField(content, 0, "trigger_file")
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
		log("Uso: agentfactory-hooks on-stage-complete <trigger-file>")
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

	currentStage := extractStageNameByTrigger(strContent, triggerFile)
	nextStage := extractStageNext(strContent, currentStage)
	harness := extractStageHarness(strContent, currentStage)

	log("[hook:stage-complete] Stage atual: %s (%s), Próximo: %s", currentStage, harness, nextStage)

	notify("Stage Concluído", fmt.Sprintf("%s (%s) - %s", currentStage, harness, filepath.Base(specFile)))
}

func cmdOnStageError(args []string) {
	if len(args) < 3 {
		log("Uso: agentfactory-hooks on-stage-error <spec-file> <stage-name> <error-msg>")
		os.Exit(1)
	}
	specFile := args[0]
	stageName := args[1]
	errorMsg := args[2]

	log("[hook:stage-error] ERRO no stage: %s da spec: %s", stageName, specFile)
	log("[hook:stage-error] Mensagem: %s", errorMsg)

	errorDir := filepath.Join(specsDir, "error")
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
	s.FailedAt = time.Now().Format(time.RFC3339)
	writeState(s)

	notifyError("ERRO no Stage", fmt.Sprintf("%s - %s", stageName, filepath.Base(specFile)))

	log("[hook:stage-error] Spec copiada para: %s", errorFile)
	log("[hook:stage-error] Pipeline parado. Resolver manualmente ou corrigir e reexecutar.")
}

func cmdOnPrCreated(args []string) {
	if len(args) < 2 {
		log("Uso: agentfactory-hooks on-pr-created <pr-url> <spec-file> [repo-root]")
		os.Exit(1)
	}
	prUrl := args[0]
	specFile := args[1]

	repoRoot := filepath.Dir(agentFactoryRoot)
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
	archiveDir := filepath.Join(specsDir, "archive")
	os.MkdirAll(archiveDir, 0755)
	dest := filepath.Join(archiveDir, filepath.Base(specFile))
	os.Rename(specFile, dest)
	log("[hook:pr-created] Spec arquivada em: %s", dest)
}

func writeFinalState(prUrl, specFile string) {
	s := State{
		PRUrl:        prUrl,
		SpecArchived: specFile,
		CompletedAt:  time.Now().Format(time.RFC3339),
	}
	writeState(s)
}

// Extração de campos YAML (simplificada, sem dependência externa)
// Usa a linha original (sem trim) para detectar indentação e manter o contexto do stage

func extractStageField(content string, stageIndex int, field string) string {
	lines := strings.Split(content, "\n")
	inStages := false
	count := -1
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
			count++
			if count == stageIndex {
				inStage = true
				if field == "name" {
					return strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
				}
			} else {
				inStage = false
			}
			continue
		}

		if inStage {
			if strings.HasPrefix(trimmed, "- name:") {
				break
			}

			if strings.HasPrefix(trimmed, field+":") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, field+":"))
				return strings.Trim(val, `"`)
			}

			// Sai do stage apenas se a linha NÃO estiver indentada (não faz parte do stage)
			if !isIndented(line) && len(trimmed) > 0 {
				inStage = false
			}
		}
	}
	return ""
}

func extractStageNameByTrigger(content, triggerFile string) string {
	lines := strings.Split(content, "\n")
	inStages := false
	count := -1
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
			count++
			inStage = true
			continue
		}

		if inStage {
			if strings.HasPrefix(trimmed, "- name:") {
				break
			}

			if strings.HasPrefix(trimmed, "trigger_file:") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "trigger_file:"))
				val = strings.Trim(val, `"`)
				if val == triggerFile || strings.Contains(val, triggerFile) {
					return getStageNameAt(lines, count)
				}
			}

			if !isIndented(line) && len(trimmed) > 0 {
				inStage = false
			}
		}
	}
	return ""
}

func getStageNameAt(lines []string, index int) string {
	count := -1
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- name:") {
			count++
			if count == index {
				return strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			}
		}
	}
	return ""
}

func extractStageNext(content, stageName string) string {
	if stageName == "" {
		return ""
	}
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
			} else {
				inStage = false
			}
			continue
		}

		if inStage && found {
			if strings.HasPrefix(trimmed, "- name:") {
				break
			}

			if strings.HasPrefix(trimmed, "next:") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "next:"))
				return strings.Trim(val, `"`)
			}

			if !isIndented(line) && len(trimmed) > 0 {
				inStage = false
			}
		}
	}
	return ""
}

func extractStageHarness(content, stageName string) string {
	if stageName == "" {
		return ""
	}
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
			} else {
				inStage = false
			}
			continue
		}

		if inStage && found {
			if strings.HasPrefix(trimmed, "- name:") {
				break
			}

			if strings.HasPrefix(trimmed, "harness:") {
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "harness:"))
				return strings.Trim(val, `"`)
			}

			if !isIndented(line) && len(trimmed) > 0 {
				inStage = false
			}
		}
	}
	return ""
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: agentfactory-hooks <comando> [argumentos]")
		fmt.Println("")
		fmt.Println("Comandos disponíveis:")
		fmt.Println("  on-spec-approved <spec-file>")
		fmt.Println("  on-stage-complete <trigger-file>")
		fmt.Println("  on-stage-error <spec-file> <stage-name> <error-msg>")
		fmt.Println("  on-pr-created <pr-url> <spec-file> [repo-root]")
		os.Exit(1)
	}

	comando := os.Args[1]

	switch comando {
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