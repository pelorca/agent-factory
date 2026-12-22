package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var agentFactoryRoot string
var repoRoot string

func init() {
	agentFactoryRoot = os.Getenv("AGENTFACTORY_ROOT")
	if agentFactoryRoot == "" {
		if runtime.GOOS == "windows" {
			agentFactoryRoot = filepath.Join(os.Getenv("USERPROFILE"), "AgentFactory")
		} else {
			agentFactoryRoot = filepath.Join(os.Getenv("HOME"), "AgentFactory")
		}
	}
	exe, _ := os.Executable()
	repoRoot = filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if runtime.GOOS == "windows" {
		if source := os.Getenv("AGENTFACTORY_REPO_ROOT"); source != "" {
			repoRoot = source
		} else if cwd, err := os.Getwd(); err == nil {
			// Keep direct `go run` from install/ usable without the wrapper.
			for _, candidate := range []string{cwd, filepath.Dir(cwd), filepath.Dir(exe)} {
				if _, err := os.Stat(filepath.Join(candidate, "go-agentfactory", "go.mod")); err == nil {
					repoRoot = candidate
					break
				}
			}
		}
	}

}

func log(format string, args ...interface{}) {
	fmt.Printf(format+"\n", args...)
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func hasCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func createDirs() {
	dirs := []string{
		"engine", "harnesses/kiro", "harnesses/copilot", "harnesses/claude",
		"hooks", "specs/pending", "specs/approved", "specs/done", "specs/review",
		"specs/archive", "specs/pause", "specs/error", "skills", "logs",
	}
	for _, d := range dirs {
		os.MkdirAll(filepath.Join(agentFactoryRoot, d), 0755)
		log("📁 %s", d)
	}
}

func copyFiles() {
	copyRecursive(filepath.Join(repoRoot, "engine"), filepath.Join(agentFactoryRoot, "engine"))
	copyRecursive(filepath.Join(repoRoot, "harnesses"), filepath.Join(agentFactoryRoot, "harnesses"))
	copyRecursive(filepath.Join(repoRoot, "hooks"), filepath.Join(agentFactoryRoot, "hooks"))
	copyFile(filepath.Join(repoRoot, "config.yaml"), filepath.Join(agentFactoryRoot, "config.yaml"))
	log("📄 Arquivos copiados")
}

func copyRecursive(src, dst string) {
	os.MkdirAll(dst, 0755)
	filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			os.MkdirAll(filepath.Join(dst, path[len(src):]), 0755)
			return nil
		}
		return copyFile(path, filepath.Join(dst, path[len(src):]))
	})
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func compileHooks() {
	hooksSrc := filepath.Join(repoRoot, "go-agentfactory")
	if _, err := os.Stat(hooksSrc); err != nil {
		log("⚠️  Código fonte Go não encontrado em %s", hooksSrc)
		return
	}
	binName := "agentfactory-hooks"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	log("🔨 Compilando hooks Go...")
	cmd := exec.Command("go", "build", "-o", filepath.Join(agentFactoryRoot, "hooks", binName), "./cmd/agentfactory")
	cmd.Dir = hooksSrc
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log("⚠️  Falha ao compilar hooks Go: %v", err)
		log("   Compile manualmente: cd %s && go build -o %s/hooks/%s ./cmd/agentfactory", hooksSrc, agentFactoryRoot, binName)
		return
	}
	log("✅ Hooks Go compilados")
}

func compileAgentfactory() error {
	agentSrc := filepath.Join(repoRoot, "go-agentfactory")
	log("🔨 Compilando agentfactory Go...")
	cmd := exec.Command("go", "build", "-o", filepath.Join(agentFactoryRoot, "agentfactory"+getExeExt()), "./cmd/agentfactory")
	cmd.Dir = agentSrc
	if err := runInstallerCommand(cmd); err != nil {
		return fmt.Errorf("compilar agentfactory: %w", err)
	}
	log("✅ AgentFactory compilado")
	return nil
}

func runInstallerCommand(cmd *exec.Cmd) error {
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// Pass the destination as data, not as part of the PowerShell program.
const pandaBotShortcutScript = `
$ErrorActionPreference = 'Stop'
$root = $env:AGENTFACTORY_SHORTCUT_ROOT
$programs = [Environment]::GetFolderPath('Programs')
if ([string]::IsNullOrWhiteSpace($programs)) { throw 'Menu Iniciar do usuário indisponível.' }
$null = New-Item -ItemType Directory -Path $programs -Force
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut((Join-Path $programs 'PandaBot.lnk'))
$link.TargetPath = Join-Path $root 'pandabot.exe'
$link.WorkingDirectory = $root
$link.Description = 'PandaBot - AgentFactory'
$link.Save()
`

func installPandaBot(sourceRoot, installRoot string, run func(*exec.Cmd) error) error {
	root, err := filepath.Abs(installRoot)
	if err != nil {
		return fmt.Errorf("resolver destino do PandaBot: %w", err)
	}
	build := exec.Command("go", "build", "-ldflags=-H=windowsgui", "-o", filepath.Join(root, "pandabot.exe"), "./cmd/pandabot")
	build.Dir = filepath.Join(sourceRoot, "go-agentfactory")
	if err := run(build); err != nil {
		return fmt.Errorf("compilar pandabot.exe: %w", err)
	}
	shortcut := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", pandaBotShortcutScript)
	shortcut.Env = append(shortcut.Environ(), "AGENTFACTORY_SHORTCUT_ROOT="+root)
	if err := run(shortcut); err != nil {
		return fmt.Errorf("criar atalho do PandaBot no menu Iniciar: %w", err)
	}
	return nil
}

func getExeExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func setupShell() {
	if runtime.GOOS == "windows" {
		profile := os.Getenv("USERPROFILE") + "\\Documents\\PowerShell\\Microsoft.PowerShell_profile.ps1"
		if _, err := os.Stat(profile); err == nil {
			content, _ := os.ReadFile(profile)
			if !strings.Contains(string(content), "AGENTFACTORY_ROOT") {
				os.WriteFile(profile, append(content, []byte(fmt.Sprintf("\n$env:AGENTFACTORY_ROOT = \"%s\"\n", agentFactoryRoot))...), 0644)
				log("✅ AGENTFACTORY_ROOT adicionado ao PowerShell profile")
			}
		}
	} else {
		for _, rc := range []string{os.Getenv("HOME") + "/.zshrc", os.Getenv("HOME") + "/.bashrc"} {
			if _, err := os.Stat(rc); err == nil {
				content, _ := os.ReadFile(rc)
				if !strings.Contains(string(content), "AGENTFACTORY_ROOT") {
					os.WriteFile(rc, append(content, []byte(fmt.Sprintf("\nexport AGENTFACTORY_ROOT=\"%s\"\n", agentFactoryRoot))...), 0644)
					log("✅ AGENTFACTORY_ROOT adicionado ao %s", rc)
				}
			}
		}
	}
}

func checkDeps() {
	deps := []string{"git"}
	missing := []string{}
	for _, dep := range deps {
		if !hasCmd(dep) {
			missing = append(missing, dep)
		}
	}
	if len(missing) > 0 {
		log("⚠️  Dependências faltando: %s", strings.Join(missing, ", "))
	}
	for _, cli := range []string{"kiro", "gh", "claude"} {
		if !hasCmd(cli) {
			log("⚠️  CLI opcional não encontrada: %s", cli)
		}
	}
}

func createLaunchAgents() {
	if runtime.GOOS != "darwin" {
		return
	}
	plistDir := os.Getenv("HOME") + "/Library/LaunchAgents"
	os.MkdirAll(plistDir, 0755)

	harnesses := []string{"kiro", "copilot", "claude"}
	for _, h := range harnesses {
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.agentfactory.%s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s/harnesses/%s/watcher.sh</string>
    </array>
    <key>RunAtLoad</key><true/>
    <key>KeepAlive</key><true/>
    <key>EnvironmentVariables</key>
    <dict>
        <key>AGENTFACTORY_ROOT</key><string>%s</string>
    </dict>
    <key>StandardOutPath</key><string>%s/logs/%s.log</string>
    <key>StandardErrorPath</key><string>%s/logs/%s.error.log</string>
</dict>
</plist>`, h, agentFactoryRoot, h, agentFactoryRoot, agentFactoryRoot, h, agentFactoryRoot, h)
		os.WriteFile(filepath.Join(plistDir, fmt.Sprintf("com.agentfactory.%s.plist", h)), []byte(plist), 0644)
	}

	// Approved watcher
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.agentfactory.approved-watcher</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s/hooks/on-spec-approved-watcher.sh</string>
    </array>
    <key>RunAtLoad</key><true/>
    <key>KeepAlive</key><true/>
    <key>EnvironmentVariables</key>
    <dict>
        <key>AGENTFACTORY_ROOT</key><string>%s</string>
    </dict>
    <key>StandardOutPath</key><string>%s/logs/approved-watcher.log</string>
    <key>StandardErrorPath</key><string>%s/logs/approved-watcher.error.log</string>
</dict>
</plist>`, agentFactoryRoot, agentFactoryRoot, agentFactoryRoot, agentFactoryRoot)
	os.WriteFile(filepath.Join(plistDir, "com.agentfactory.approved-watcher.plist"), []byte(plist), 0644)
	log("🚀 LaunchAgents criados")
}

func main() {
	if runtime.GOOS == "windows" {
		root, err := filepath.Abs(agentFactoryRoot)
		if err != nil {
			log("❌ Pasta de instalação inválida: %v", err)
			os.Exit(1)
		}
		if _, err := os.Stat(filepath.Join(repoRoot, "go-agentfactory", "go.mod")); err != nil {
			log("❌ Código fonte do AgentFactory não encontrado: %v", err)
			os.Exit(1)
		}
		agentFactoryRoot = root
	}
	log("🚀 Instalando AgentFactory em %s", agentFactoryRoot)
	checkDeps()
	createDirs()
	copyFiles()
	cliErr := compileAgentfactory()
	if cliErr != nil {
		log("⚠️  %v", cliErr)
	}
	compileHooks()
	setupShell()
	if runtime.GOOS == "windows" {
		log("🔨 Compilando PandaBot e criando atalho no menu Iniciar...")
		pandaErr := installPandaBot(repoRoot, agentFactoryRoot, runInstallerCommand)
		if err := errors.Join(cliErr, pandaErr); err != nil {
			log("❌ Instalação incompleta: %v", err)
			os.Exit(1)
		}
		log("✅ PandaBot instalado: %s (atalho PandaBot no menu Iniciar)", filepath.Join(agentFactoryRoot, "pandabot.exe"))
	}
	if runtime.GOOS == "darwin" {
		createLaunchAgents()
	}
	log("")
	log("✅ Instalação completa!")
	log("📁 Specs em: %s/specs/pending/", agentFactoryRoot)
	log("🔧 Binário: %s/agentfactory%s", agentFactoryRoot, getExeExt())
	log("🪝 Hooks: %s/hooks/agentfactory-hooks%s", agentFactoryRoot, getExeExt())
	log("")
	log("🚀 Para testar:")
	log("   cp sua-spec.yaml %s/specs/pending/", agentFactoryRoot)
	log("   mv %s/specs/pending/sua-spec.yaml %s/specs/approved/", agentFactoryRoot, agentFactoryRoot)
}
