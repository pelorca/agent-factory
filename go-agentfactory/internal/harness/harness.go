// Package harness define as invocações verificadas de cada CLI.
//
// Cada harness tem comando padrão conhecido e pode ser sobrescrito por
// variável de ambiente (AGENTFACTORY_<HARNESS>_CMD), porque a forma de
// invocar muda entre versões — o `doctor` confere o que está instalado.
package harness

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Command é a invocação de um harness.
type Command struct {
	Binary string
	Args   []string // {model} e {prompt} são substituídos
	Stdin  bool     // prompt via stdin quando true
}

var defaults = map[string]Command{
	// Claude Code headless: claude -p --model <model> (prompt no stdin)
	"claude": {Binary: "claude", Args: []string{"-p", "--model", "{model}"}, Stdin: true},
	// Kiro CLI headless
	"kiro": {Binary: "kiro-cli", Args: []string{"chat", "--no-interactive", "--model", "{model}", "{prompt}"}},
	// Copilot CLI standalone (não o `gh copilot suggest`, que é interativo)
	"copilot": {Binary: "copilot", Args: []string{"-p", "{prompt}", "--model", "{model}"}},
}

// Resolve devolve a invocação do harness com modelo/prompt aplicados.
func Resolve(name, model, prompt string) (string, []string, bool, error) {
	cmd, ok := defaults[name]
	if !ok {
		return "", nil, false, fmt.Errorf("harness desconhecido: %s", name)
	}
	if override := os.Getenv("AGENTFACTORY_" + strings.ToUpper(name) + "_CMD"); override != "" {
		parts := strings.Fields(override)
		cmd = Command{Binary: parts[0], Args: parts[1:], Stdin: true}
	}
	args := make([]string, len(cmd.Args))
	for i, a := range cmd.Args {
		a = strings.ReplaceAll(a, "{model}", model)
		a = strings.ReplaceAll(a, "{prompt}", prompt)
		args[i] = a
	}
	return cmd.Binary, args, cmd.Stdin, nil
}

// DoctorReport é o diagnóstico de um harness.
type DoctorReport struct {
	Harness string
	Binary  string
	Found   bool
	Version string
}

// Doctor confere quais CLIs estão instaladas e suas versões.
func Doctor() []DoctorReport {
	var reports []DoctorReport
	for _, name := range []string{"claude", "kiro", "copilot"} {
		bin, _, _, _ := Resolve(name, "modelo", "")
		rep := DoctorReport{Harness: name, Binary: bin}
		if path, err := exec.LookPath(bin); err == nil {
			rep.Found = true
			rep.Binary = path
			out, err := exec.Command(bin, "--version").CombinedOutput()
			if err == nil {
				rep.Version = strings.TrimSpace(strings.Split(string(out), "\n")[0])
			}
		}
		reports = append(reports, rep)
	}
	return reports
}
