package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInstallPandaBotBuildAndShortcut(t *testing.T) {
	t.Setenv("AGENTFACTORY_SHORTCUT_ROOT", "old-value")
	source := filepath.Join(t.TempDir(), "checkout with spaces")
	dest := filepath.Join(t.TempDir(), "pasta d'instalação com espaços")
	var commands []*exec.Cmd
	if err := installPandaBot(source, dest, func(c *exec.Cmd) error {
		commands = append(commands, c)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(commands) != 2 {
		t.Fatalf("commands = %v", commands)
	}
	want := []string{"go", "build", "-ldflags=-H=windowsgui", "-o", filepath.Join(dest, "pandabot.exe"), "./cmd/pandabot"}
	if build := commands[0]; !reflect.DeepEqual(build.Args, want) || build.Dir != filepath.Join(source, "go-agentfactory") {
		t.Fatalf("unexpected build: %v in %s", build.Args, build.Dir)
	}
	shortcut := commands[1]
	if shortcut.Args[0] != "powershell.exe" || shortcut.Args[len(shortcut.Args)-1] != pandaBotShortcutScript || strings.Contains(pandaBotShortcutScript, dest) {
		t.Fatalf("unexpected shortcut: %v", shortcut.Args)
	}
	found := false
	for _, env := range shortcut.Environ() {
		if env == "AGENTFACTORY_SHORTCUT_ROOT="+dest {
			found = true
		}
	}
	if !found {
		t.Fatal("shortcut did not receive the installation root")
	}
	for _, token := range []string{"GetFolderPath('Programs')", "PandaBot.lnk", "$link.TargetPath = Join-Path $root 'pandabot.exe'", "$link.WorkingDirectory = $root", "$link.Save()"} {
		if !strings.Contains(pandaBotShortcutScript, token) {
			t.Fatalf("shortcut script missing %q", token)
		}
	}
}

func TestInstallPandaBotReportsFailedSteps(t *testing.T) {
	for _, tc := range []struct {
		fail int
		want string
	}{{1, "compilar pandabot.exe"}, {2, "criar atalho"}} {
		t.Run(tc.want, func(t *testing.T) {
			fail := errors.New("command failed")
			calls := 0
			err := installPandaBot(t.TempDir(), t.TempDir(), func(*exec.Cmd) error {
				calls++
				if calls == tc.fail {
					return fail
				}
				return nil
			})
			if !errors.Is(err, fail) || !strings.Contains(err.Error(), tc.want) || calls != tc.fail {
				t.Fatalf("after %d calls: %v", calls, err)
			}
		})
	}
}
