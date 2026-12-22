package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"agentfactory/internal/approval"
	"agentfactory/internal/batch"
	"agentfactory/internal/gatereport"
	"agentfactory/internal/harness"
	"agentfactory/internal/learning"
	"agentfactory/internal/metrics"
	"agentfactory/internal/runner"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
	"agentfactory/internal/tray"
	"agentfactory/internal/ui"
	"agentfactory/internal/updater"
)

func main() {
	if len(os.Args) < 2 {
		// Duplo clique no Windows: sem argumentos, abre o PandaBot
		// em vez de imprimir uso e fechar a janela na hora.
		os.Args = append(os.Args, "ui")
	}
	if len(os.Args) < 2 {
		fmt.Println("Uso: agentfactory <comando> [argumentos]")
		fmt.Println("")
		fmt.Println("Comandos disponíveis:")
		fmt.Println("  run [--dry-run] <spec-file>")
		fmt.Println("  multi-run")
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
		args := os.Args[2:]
		dryRun := false
		if len(args) > 0 && args[0] == "--dry-run" {
			dryRun = true
			args = args[1:]
		}
		if len(args) < 1 {
			fmt.Println("Uso: agentfactory run [--dry-run] <spec-file>")
			os.Exit(1)
		}
		specFile := args[0]
		s, err := spec.Parse(specFile)
		if err != nil {
			fmt.Printf("Erro ao parsear spec: %v\n", err)
			os.Exit(1)
		}
		r := runner.New(".", "", s)
		r.Options.DryRun = dryRun
		if err := r.Run(); err != nil {
			fmt.Printf("Erro ao executar pipeline: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Pipeline concluído com sucesso!")

	case "validate":
		if len(os.Args) < 3 {
			fmt.Println("Uso: agentfactory validate <spec-file>")
			os.Exit(1)
		}
		s, err := spec.Parse(os.Args[2])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Spec válida: %s (%s)\n", s.SpecID, s.Title)

	case "approve", "reject":
		if len(os.Args) < 3 {
			fmt.Printf("Uso: agentfactory %s <spec_id> [--comment texto]\n", os.Args[1])
			os.Exit(1)
		}
		comment := ""
		for i := 3; i+1 < len(os.Args); i++ {
			if os.Args[i] == "--comment" {
				comment = os.Args[i+1]
			}
		}
		by := os.Getenv("USER")
		if by == "" {
			by = os.Getenv("USERNAME")
		}
		if err := approval.Decide(os.Args[2], os.Args[1] == "approve", by, comment); err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("✅ Decisão registrada para %s\n", os.Args[2])

	case "status":
		if len(os.Args) < 3 {
			fmt.Println("Uso: agentfactory status <spec_id>")
			os.Exit(1)
		}
		st := state.Read(os.Args[2])
		fmt.Printf("spec: %s\nstatus: %s\nstage: %s\núltimo concluído: %s\natualizado: %s\n",
			st.CurrentSpec, st.Status, st.CurrentStage, st.LastCompleted, st.UpdatedAt)
		if req, err := approval.Read(os.Args[2]); err == nil && req.Decision == "" {
			fmt.Printf("aprovação pendente: %s\n", req.Question)
		}

	case "batch":
		if len(os.Args) < 4 || os.Args[2] != "check" {
			fmt.Println("Uso: agentfactory batch check <diretorio-de-specs>")
			os.Exit(1)
		}
		r, err := batch.Analyze(os.Args[3])
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Specs no lote: %d\nOrdem de execução: %v\n", len(r.Specs), r.Order)
		for _, w := range r.Warnings {
			fmt.Printf("⚠️  %s\n", w)
		}
		for _, p := range r.Problems {
			fmt.Printf("❌ %s\n", p)
		}
		if !r.Ready() {
			fmt.Println("Lote NÃO liberado: resolva os problemas acima.")
			os.Exit(1)
		}
		fmt.Println("✅ Lote pronto para liberar a fila.")

	case "doctor":
		fmt.Println("Harnesses:")
		for _, rep := range harness.Doctor() {
			if rep.Found {
				fmt.Printf("  ✅ %s: %s (%s)\n", rep.Harness, rep.Binary, rep.Version)
			} else {
				fmt.Printf("  ❌ %s: %s não encontrado no PATH\n", rep.Harness, rep.Binary)
			}
		}

	case "learn":
		if len(os.Args) < 4 {
			fmt.Println("Uso: agentfactory learn report <spec_id> | learn approve <spec_id> <n> <arquivo>")
			os.Exit(1)
		}
		proposals := learning.Report(os.Args[3])
		if os.Args[2] == "report" {
			if len(proposals) == 0 {
				fmt.Println("Nenhum sinal de aprendizado nesta spec.")
			}
			for i, p := range proposals {
				fmt.Printf("[%d] (%s) %s\n    sinal: %s\n", i, p.Action, p.Text, p.Signal)
			}
			fmt.Println("Nada entra na base sem aprovação: learn approve <spec_id> <n> <arquivo>")
		} else if os.Args[2] == "approve" && len(os.Args) >= 6 {
			var n int
			fmt.Sscanf(os.Args[4], "%d", &n)
			if n < 0 || n >= len(proposals) {
				fmt.Println("Índice inválido")
				os.Exit(1)
			}
			if err := learning.Approve(proposals[n], os.Args[5]); err != nil {
				fmt.Printf("❌ %v\n", err)
				os.Exit(1)
			}
			fmt.Println("✅ Proposta promovida para", os.Args[5])
		}

	case "metrics":
		m := metrics.Collect()
		fmt.Printf("Specs: %d | concluídas: %d | falharam: %d | rodando: %d | aguardando aprovação: %d\n",
			m.Specs, m.Completed, m.Failed, m.Running, m.Waiting)
		fmt.Printf("Retries totais: %d | lead time médio (concluídas): %s\n", m.TotalRetries, m.AvgLeadTime)

	case "ui":
		server := ui.New("")
		url, err := server.Listen()
		if err != nil {
			fmt.Printf("❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Println("PandaBot em", url)
		fmt.Println("Fechar a aba não para a fábrica. Ctrl+C encerra só a UI.")
		openBrowser(url)
		select {}

	case "tray":
		if len(os.Args) >= 3 && os.Args[2] == "install-autostart" {
			exe, _ := os.Executable()
			path, err := tray.InstallAutostart(exe + " ui")
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				os.Exit(1)
			}
			fmt.Println("✅ Autostart registrado em", path)
		} else {
			fmt.Println("Uso: agentfactory tray install-autostart")
		}

	case "update":
		cur := updater.Current()
		fmt.Printf("Versões instaladas: skills=%s mcps=%s base=%s\n",
			cur.SkillsVersion, cur.MCPsVersion, cur.BaseVersion)
		if ok, reason := updater.CanApply(); ok {
			fmt.Println("✅ Seguro atualizar agora:", reason)
		} else {
			fmt.Println("⏳ Atualização adiada:", reason)
		}

	case "gates":
		if len(os.Args) < 4 {
			fmt.Println("Uso: agentfactory gates check <spec_id> [repo] | gates hook <repo> <spec_id>")
			os.Exit(1)
		}
		if os.Args[2] == "check" {
			dir := "."
			if len(os.Args) >= 5 {
				dir = os.Args[4]
			}
			ok, reason := gatereport.Fresh(os.Args[3], dir)
			if !ok {
				fmt.Println("❌", reason)
				os.Exit(1)
			}
			fmt.Println("✅", reason)
		} else if os.Args[2] == "hook" && len(os.Args) >= 5 {
			exe, _ := os.Executable()
			path, err := gatereport.InstallPrePush(os.Args[3], os.Args[4], exe)
			if err != nil {
				fmt.Printf("❌ %v\n", err)
				os.Exit(1)
			}
			fmt.Println("✅ Hook pre-push local instalado em", path)
		}

	case "multi-run":
		runMulti()

	case "test":
		runTest()

	default:
		fmt.Printf("Comando desconhecido: %s\n", comando)
		os.Exit(1)
	}
}

func runMulti() {
	fmt.Println("[multi-run] Iniciando execução de múltiplas specs...")

	pendingDir := filepath.Join("specs", "pending")
	files, err := os.ReadDir(pendingDir)
	if err != nil {
		fmt.Printf("[multi-run] ERRO ao ler specs/pending/: %v\n", err)
		os.Exit(1)
	}

	var specs []string
	for _, f := range files {
		if !f.IsDir() && filepath.Ext(f.Name()) == ".yaml" {
			specs = append(specs, filepath.Join(pendingDir, f.Name()))
		}
	}

	if len(specs) == 0 {
		fmt.Println("[multi-run] Nenhuma spec pendente encontrada.")
		return
	}

	fmt.Printf("[multi-run] Encontradas %d specs pendentes.\n", len(specs))

	var results = make(chan string, len(specs))
	var active = make(chan struct{}, 5) // máximo 5 execuções concorrentes

	for _, specFile := range specs {
		active <- struct{}{}
		go func(sf string) {
			defer func() { <-active }()
			s, err := spec.Parse(sf)
			if err != nil {
				results <- fmt.Sprintf("❌ %s: erro ao parsear: %v", filepath.Base(sf), err)
				return
			}
			r := runner.New(".", "", s)
			if err := r.Run(); err != nil {
				results <- fmt.Sprintf("❌ %s: erro no pipeline: %v", filepath.Base(sf), err)
				return
			}
			results <- fmt.Sprintf("✅ %s: concluído com sucesso", filepath.Base(sf))
		}(specFile)
	}

	for i := 0; i < len(specs); i++ {
		result := <-results
		fmt.Println(result)
	}

	fmt.Println("[multi-run] Todas as specs foram processadas.")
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

// openBrowser abre a URL no navegador padrão (Windows/macOS/Linux).
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
