//go:build windows

package runner

func shellCommand(command string) (string, []string) {
	return "cmd", []string{"/C", command}
}
