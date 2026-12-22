package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"agentfactory/internal/acp"
)

// Chat ACP embutido: uma sessão por agente, eventos via SSE, permissão
// do agente cai no popup de aprovação da UI.
type chatState struct {
	mu      sync.Mutex
	clients map[string]*acp.Client
	subs    map[chan acp.Event]bool
}

var chat = &chatState{clients: map[string]*acp.Client{}, subs: map[chan acp.Event]bool{}}

func (s *Server) chatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/chat/agents", s.auth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, acp.Agents())
	}))
	mux.HandleFunc("/api/chat/prompt", s.auth(s.chatPrompt))
	mux.HandleFunc("/api/chat/events", s.auth(s.chatEvents))
	mux.HandleFunc("/api/chat/permission", s.auth(s.chatPermission))
}

func (s *Server) clientFor(agentName string) (*acp.Client, error) {
	chat.mu.Lock()
	defer chat.mu.Unlock()
	if c := chat.clients[agentName]; c != nil {
		return c, nil
	}
	agent, ok := acp.Agents()[agentName]
	if !ok {
		return nil, fmt.Errorf("agente desconhecido: %s", agentName)
	}
	c, err := acp.Start(agent, "")
	if err != nil {
		return nil, err
	}
	chat.clients[agentName] = c
	go func() {
		for ev := range c.Events {
			chat.mu.Lock()
			for sub := range chat.subs {
				select {
				case sub <- ev:
				default:
				}
			}
			chat.mu.Unlock()
		}
	}()
	return c, nil
}

func (s *Server) chatPrompt(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Agent  string `json:"agent"`
		Prompt string `json:"prompt"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if body.Agent == "" {
		body.Agent = "claude"
	}
	c, err := s.clientFor(body.Agent)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	go c.Prompt(body.Prompt)
	writeJSON(w, map[string]any{"ok": true, "sessionId": c.SessionID})
}

func (s *Server) chatEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "sem streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan acp.Event, 64)
	chat.mu.Lock()
	chat.subs[ch] = true
	chat.mu.Unlock()
	defer func() {
		chat.mu.Lock()
		delete(chat.subs, ch)
		chat.mu.Unlock()
	}()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			data, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", data)
			fl.Flush()
		}
	}
}

func (s *Server) chatPermission(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Agent    string `json:"agent"`
		PermID   string `json:"permId"`
		OptionID string `json:"optionId"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	chat.mu.Lock()
	c := chat.clients[body.Agent]
	chat.mu.Unlock()
	if c == nil {
		http.Error(w, "sem sessão para o agente", http.StatusNotFound)
		return
	}
	c.DecidePermission(body.PermID, body.OptionID)
	writeJSON(w, map[string]any{"ok": true})
}
