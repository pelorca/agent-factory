//go:build !windows

package runner

func shellCommand(command string) (string, []string) {
	return "sh", []string{"-c", command}
}
