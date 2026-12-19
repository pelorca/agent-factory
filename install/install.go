package main

import (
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

func compileAgentfactory() {
	agentSrc := filepath.Join(repoRoot, "go-agentfactory")
	if _, err := os.Stat(agentSrc); err != nil {
		log("⚠️  Código fonte Go não encontrado em %s", agentSrc)
		return
	}
	binName := "agentfactory"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	log("🔨 Compilando agentfactory Go...")
	cmd := exec.Command("go", "build", "-o", filepath.Join(agentFactoryRoot, "agentfactory"+getExeExt()), "./cmd/agentfactory")
	cmd.Dir = agentSrc
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log("⚠️  Falha ao compilar agentfactory Go: %v", err)
		return
	}
	log("✅ AgentFactory compilado")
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
	log("🚀 Instalando AgentFactory em %s", agentFactoryRoot)
	checkDeps()
	createDirs()
	copyFiles()
	compileAgentfactory()
	compileHooks()
	setupShell()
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