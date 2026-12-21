// Package audit mantém a trilha de auditoria local e mascara segredos
// em logs/prompts antes de qualquer gravação.
package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"agentfactory/internal/state"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(api[_-]?key|token|password|secret|authorization)\s*[:=]\s*\S+`),
	regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{16,}|ghp_[A-Za-z0-9]{20,}|nvapi-[A-Za-z0-9_-]{16,})\b`),
	regexp.MustCompile(`\b\d{3}\.\d{3}\.\d{3}-\d{2}\b`), // CPF
}

// Redact mascara segredos conhecidos em texto livre.
func Redact(text string) string {
	for _, re := range secretPatterns {
		text = re.ReplaceAllString(text, "[REDACTED]")
	}
	return text
}

// Log anexa um evento à trilha da spec (specs/state/<id>/audit.log).
func Log(specID, actor, event string) {
	dir := state.Dir(specID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "audit.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t%s\n", time.Now().Format(time.RFC3339), actor, Redact(event))
}
