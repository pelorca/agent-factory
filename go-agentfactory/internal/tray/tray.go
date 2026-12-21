// Package tray cuida da presença permanente do PandaBot na máquina
// do dev: autostart registrado pelo instalador e notificação somente
// quando há decisão pendente.
//
// O ícone nativo de bandeja (systray com CGO) entra no panda-cli, que
// já é o instalador do time; aqui ficam autostart e notificação
// multiplataforma sem dependência nativa.
package tray

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// InstallAutostart registra o comando para subir no login do dev.
func InstallAutostart(command string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		dir := filepath.Join(home, "Library", "LaunchAgents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		path := filepath.Join(dir, "com.pandabot.agentfactory.plist")
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.pandabot.agentfactory</string>
<key>ProgramArguments</key><array><string>/bin/sh</string><string>-c</string><string>%s</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`, command)
		return path, os.WriteFile(path, []byte(plist), 0o644)
	case "windows":
		dir := filepath.Join(home, "AppData", "Roaming", "Microsoft", "Windows",
			"Start Menu", "Programs", "Startup")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		path := filepath.Join(dir, "pandabot.cmd")
		return path, os.WriteFile(path, []byte("@echo off\r\nstart /min "+command+"\r\n"), 0o644)
	default:
		dir := filepath.Join(home, ".config", "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		path := filepath.Join(dir, "pandabot.desktop")
		return path, os.WriteFile(path,
			[]byte("[Desktop Entry]\nType=Application\nName=PandaBot\nExec="+command+"\n"), 0o644)
	}
}

// Notify dispara notificação do sistema. Só para decisão pendente:
// stage concluído não interrompe o dev.
func Notify(title, message string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("osascript", "-e",
			fmt.Sprintf("display notification %q with title %q", message, title)).Run()
	case "windows":
		exec.Command("powershell", "-Command",
			fmt.Sprintf("[reflection.assembly]::loadwithpartialname('System.Windows.Forms');"+
				"$n=New-Object System.Windows.Forms.NotifyIcon;$n.Icon=[System.Drawing.SystemIcons]::Information;"+
				"$n.Visible=$true;$n.ShowBalloonTip(5000,%q,%q,[System.Windows.Forms.ToolTipIcon]::Info)", title, message)).Run()
	default:
		exec.Command("notify-send", title, message).Run()
	}
}
