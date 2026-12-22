package acp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Agente ACP falso: responde initialize/session/new, pede permissão no
// prompt e só conclui depois da decisão.
const fakeAgent = `#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"initialize"'*) echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}' ;;
    *'"session/new"'*) echo '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s1"}}' ;;
    *'"session/prompt"'*)
      echo '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"oi"}}}}'
      echo '{"jsonrpc":"2.0","id":99,"method":"session/request_permission","params":{"sessionId":"s1","toolCall":{"title":"editar arquivo"},"options":[{"optionId":"allow_once","name":"Permitir"},{"optionId":"reject_once","name":"Rejeitar"}]}}'
      ;;
    *'"allow_once"'*) echo '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}' ;;
  esac
done
`

func TestClientPromptWithPermission(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-acp.sh")
	os.WriteFile(script, []byte(fakeAgent), 0o755)
	c, err := Start(Agent{Name: "fake", Cmd: []string{script}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.SessionID != "s1" {
		t.Fatalf("sessionId = %q", c.SessionID)
	}
	done := make(chan string, 1)
	go func() {
		stop, err := c.Prompt("oi")
		if err != nil {
			t.Error(err)
		}
		done <- stop
	}()
	deadline := time.After(5 * time.Second)
	sawUpdate := false
	for {
		select {
		case ev := <-c.Events:
			if ev.Kind == "update" {
				sawUpdate = true
			}
			if ev.Kind == "permission" {
				c.DecidePermission(ev.PermID, "allow_once")
			}
		case stop := <-done:
			if stop != "end_turn" || !sawUpdate {
				t.Fatalf("stop=%q update=%v", stop, sawUpdate)
			}
			return
		case <-deadline:
			t.Fatal("timeout esperando o turno ACP")
		}
	}
}
