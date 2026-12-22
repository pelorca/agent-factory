// PandaBot: app de bandeja (sem terminal). Sobe a UI embutida em
// segundo plano, fica no ícone da bandeja e abre o navegador sob demanda.
// Build Windows sem console: go build -ldflags "-H windowsgui" ./cmd/pandabot
package main

import (
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"runtime"

	"github.com/energye/systray"

	"agentfactory/internal/ui"
)

//go:embed icon.ico.b64.txt
var iconICOB64 string

//go:embed icon.png.b64.txt
var iconPNGB64 string

func main() {
	// Processo filho só da janela: fechar o detalhe/janela nunca trava
	// o processo da bandeja (loops de mensagem separados).
	if len(os.Args) >= 3 && os.Args[1] == "--window" {
		if !openWindow(os.Args[2]) {
			openBrowser(os.Args[2])
		}
		return
	}
	server := ui.New("")
	url, err := server.Listen()
	if err != nil {
		return
	}
	systray.Run(func() {
		if runtime.GOOS == "windows" {
			icon, _ := base64.StdEncoding.DecodeString(iconICOB64)
			systray.SetIcon(icon)
		} else {
			icon, _ := base64.StdEncoding.DecodeString(iconPNGB64)
			systray.SetIcon(icon)
		}
		systray.SetTitle("PandaBot")
		systray.SetTooltip("PandaBot — fábrica rodando em segundo plano")
		open := systray.AddMenuItem("Abrir PandaBot", "Abre a fila de specs no navegador")
		systray.AddSeparator()
		quit := systray.AddMenuItem("Sair", "Encerra o PandaBot (a fábrica para)")
		open.Click(func() { show(url) })
		quit.Click(func() { systray.Quit() })
		systray.SetOnClick(func(menu systray.IMenu) { show(url) })
		show(url)
	}, func() {})
}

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

// show abre a janela nativa do app; se indisponível, usa o navegador.
var windowCmd *exec.Cmd

// show abre a janela uma única vez: cliques seguintes no ícone da
// bandeja não criam novas instâncias enquanto a janela estiver aberta.
func show(url string) {
	if windowCmd != nil && windowCmd.Process != nil &&
		windowCmd.ProcessState == nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		openBrowser(url)
		return
	}
	windowCmd = exec.Command(exe, "--window", url)
	if err := windowCmd.Start(); err != nil {
		openBrowser(url)
		return
	}
	go func(cmd *exec.Cmd) { _ = cmd.Wait() }(windowCmd)
}
