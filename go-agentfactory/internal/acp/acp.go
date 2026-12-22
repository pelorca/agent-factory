// Package acp é um cliente do Agent Client Protocol (ACP): JSON-RPC 2.0
// sobre stdio com agentes de código. Copilot e Kiro falam ACP nativo;
// o Claude entra pelo adaptador claude-agent-acp. Um protocolo só.
package acp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// Agent é um harness acessível via ACP.
type Agent struct {
	Name string
	Cmd  []string
}

// Agents devolve os harnesses conhecidos; cada um pode ser sobrescrito
// por AGENTFACTORY_ACP_<NOME>_CMD (ex.: caminho do binário instalado
// pelo panda-cli).
func Agents() map[string]Agent {
	defs := map[string][]string{
		"claude":  {"claude-agent-acp"},
		"copilot": {"copilot", "--acp"},
		"kiro":    {"kiro-cli", "acp"},
	}
	out := map[string]Agent{}
	for name, cmd := range defs {
		if override := os.Getenv("AGENTFACTORY_ACP_" + strings.ToUpper(name) + "_CMD"); override != "" {
			cmd = strings.Fields(override)
		}
		out[name] = Agent{Name: name, Cmd: cmd}
	}
	return out
}

// Event é uma atualização da sessão (session/update) ou um pedido de
// permissão (session/request_permission) vindo do agente.
type Event struct {
	Kind    string          `json:"kind"` // update | permission
	Update  json.RawMessage `json:"update,omitempty"`
	PermID  string          `json:"permId,omitempty"`
	Options json.RawMessage `json:"options,omitempty"`
	Tool    json.RawMessage `json:"toolCall,omitempty"`
}

// Client é uma sessão ACP com um agente.
type Client struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	mu        sync.Mutex
	nextID    int
	pending   map[int]chan json.RawMessage
	permChans map[string]chan string
	Events    chan Event
	SessionID string
}

// Start sobe o agente, faz initialize e abre a sessão no diretório dado.
func Start(agent Agent, cwd string) (*Client, error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	cmd := exec.Command(agent.Cmd[0], agent.Cmd[1:]...)
	cmd.Dir = cwd
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("subir %s (%s): %w", agent.Name, strings.Join(agent.Cmd, " "), err)
	}
	c := &Client{cmd: cmd, stdin: stdin, pending: map[int]chan json.RawMessage{},
		permChans: map[string]chan string{}, Events: make(chan Event, 64)}
	go c.readLoop(stdout)
	if _, err := c.call("initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{"fs": map[string]any{"readTextFile": true, "writeTextFile": true}},
		"clientInfo":         map[string]any{"name": "pandabot", "version": "0.1.0"},
	}); err != nil {
		c.Close()
		return nil, fmt.Errorf("initialize ACP: %w", err)
	}
	res, err := c.call("session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("session/new ACP: %w", err)
	}
	var sess struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(res, &sess); err != nil || sess.SessionID == "" {
		c.Close()
		return nil, fmt.Errorf("session/new sem sessionId: %s", string(res))
	}
	c.SessionID = sess.SessionID
	return c, nil
}

// Prompt envia uma mensagem e espera o turno terminar; as atualizações
// chegam em Events durante a execução.
func (c *Client) Prompt(text string) (string, error) {
	res, err := c.call("session/prompt", map[string]any{
		"sessionId": c.SessionID,
		"prompt":    []map[string]any{{"type": "text", "text": text}},
	})
	if err != nil {
		return "", err
	}
	var out struct {
		StopReason string `json:"stopReason"`
	}
	json.Unmarshal(res, &out)
	return out.StopReason, nil
}

// DecidePermission responde a um pedido de permissão pendente com o
// optionId escolhido ("allow_once", "reject_once", ...). Vazio cancela.
func (c *Client) DecidePermission(permID, optionID string) {
	c.mu.Lock()
	ch := c.permChans[permID]
	delete(c.permChans, permID)
	c.mu.Unlock()
	if ch != nil {
		ch <- optionID
	}
}

// Close encerra o agente.
func (c *Client) Close() {
	if c.stdin != nil {
		c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
}

func (c *Client) call(method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan json.RawMessage, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if _, err := c.stdin.Write(append(msg, '\n')); err != nil {
		return nil, err
	}
	res := <-ch
	var rpcErr struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	json.Unmarshal(res, &rpcErr)
	if rpcErr.Error != nil {
		return nil, fmt.Errorf("%s: %s", method, rpcErr.Error.Message)
	}
	return rpcErr.Result, nil
}

func (c *Client) reply(id json.RawMessage, result any) {
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "result": result})
	c.stdin.Write(append(msg, '\n'))
}

func (c *Client) readLoop(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		switch {
		case msg.Method == "session/update":
			var p struct {
				Update json.RawMessage `json:"update"`
			}
			json.Unmarshal(msg.Params, &p)
			c.Events <- Event{Kind: "update", Update: p.Update}
		case msg.Method == "session/request_permission":
			var p struct {
				Options  json.RawMessage `json:"options"`
				ToolCall json.RawMessage `json:"toolCall"`
			}
			json.Unmarshal(msg.Params, &p)
			permID := string(msg.ID)
			ch := make(chan string, 1)
			c.mu.Lock()
			c.permChans[permID] = ch
			c.mu.Unlock()
			c.Events <- Event{Kind: "permission", PermID: permID, Options: p.Options, Tool: p.ToolCall}
			go func(id json.RawMessage, ch chan string) {
				option := <-ch
				if option == "" {
					c.reply(id, map[string]any{"outcome": map[string]any{"outcome": "cancelled"}})
				} else {
					c.reply(id, map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option}})
				}
			}(msg.ID, ch)
		case msg.Method != "" && len(msg.ID) > 0:
			// fs/read_text_file, fs/write_text_file, terminal/*: fora do
			// protótipo — responde método não suportado.
			errMsg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(msg.ID),
				"error": map[string]any{"code": -32601, "message": "não suportado pelo PandaBot (protótipo)"}})
			c.stdin.Write(append(errMsg, '\n'))
		case len(msg.ID) > 0:
			var id int
			json.Unmarshal(msg.ID, &id)
			c.mu.Lock()
			ch := c.pending[id]
			delete(c.pending, id)
			c.mu.Unlock()
			if ch != nil {
				ch <- append(json.RawMessage{}, sc.Bytes()...)
			}
		}
	}
}
