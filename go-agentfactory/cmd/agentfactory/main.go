package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"agentfactory/internal/runner"
	"agentfactory/internal/spec"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: agentfactory <comando> [argumentos]")
		fmt.Println("")
		fmt.Println("Comandos disponíveis:")
		fmt.Println("  run <spec-file>")
		fmt.Println("  test")
		os.Exit(1)
	}

	comando := os.Args[1]

	switch comando {
	case "run":
		if len(os.Args) < 3 {
			fmt.Println("Uso: agentfactory run <spec-file>")
			os.Exit(1)
		}
		specFile := os.Args[2]
		s, err := spec.Parse(specFile)
		if err != nil {
			fmt.Printf("Erro ao parsear spec: %v\n", err)
			os.Exit(1)
		}
		r := runner.New(".", "", s)
		if err := r.Run(); err != nil {
			fmt.Printf("Erro ao executar pipeline: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Pipeline concluído com sucesso!")

	case "test":
		runTest()

	default:
		fmt.Printf("Comando desconhecido: %s\n", comando)
		os.Exit(1)
	}
}

func runTest() {
	pass := 0
	fail := 0

	ok := func(msg string) { fmt.Println("✅ " + msg); pass++ }
	failFn := func(msg string) { fmt.Println("❌ " + msg); fail++ }
	info := func(msg string) { fmt.Println("ℹ️  " + msg) }

	root := "."

	fmt.Println("")
	fmt.Println("=========================================")
	fmt.Println("  AgentFactory - Self Check")
	fmt.Println("=========================================")
	fmt.Println("")

	dirs := []string{
		"engine", "harnesses/kiro", "harnesses/copilot", "harnesses/claude",
		"hooks", "specs/pending", "specs/approved", "specs/done", "specs/review",
		"specs/archive", "specs/pause", "specs/error", "skills", "logs",
	}
	info("Verificando estrutura de diretórios...")
	for _, dir := range dirs {
		if info, err := os.Stat(filepath.Join(root, dir)); err == nil && info.IsDir() {
			ok("Diretório: " + dir)
		} else {
			failFn("Diretório ausente: " + dir)
		}
	}
	fmt.Println("")

	files := []string{
		"config.yaml",
		"hooks/agentfactory-hooks",
	}
	info("Verificando arquivos essenciais...")
	for _, f := range files {
		if runtime.GOOS == "windows" && f == "hooks/agentfactory-hooks" {
			f = "hooks/agentfactory-hooks.exe"
		}
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			ok("Arquivo: " + f)
		} else {
			failFn("Arquivo ausente: " + f)
		}
	}
	fmt.Println("")

	harnesses := []string{"kiro", "copilot", "claude"}
	info("Verificando harnesses...")
	for _, h := range harnesses {
		if _, err := os.Stat(filepath.Join(root, "harnesses", h, "prompt-template.md")); err == nil {
			ok("Harness " + h + ": prompt-template.md")
		} else {
			failFn("Harness " + h + ": prompt-template.md ausente")
		}
	}
	fmt.Println("")

	info("Validando spec de exemplo...")
	if _, err := os.Stat(filepath.Join("specs", "pending", "example-feature.yaml")); err == nil {
		if _, err := spec.Parse(filepath.Join("specs", "pending", "example-feature.yaml")); err == nil {
			ok("Spec de exemplo válida")
		} else {
			failFn("Spec de exemplo inválida: " + err.Error())
		}
	} else {
		failFn("Spec de exemplo não encontrada")
	}
	fmt.Println("")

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
	fmt.Println("")

	fmt.Println("=========================================")
	fmt.Printf("  Resultado: %d aprovados, %d falhas\n", pass, fail)
	fmt.Println("=========================================")

	if fail > 0 {
		os.Exit(1)
	}
}

var _ = runner.New