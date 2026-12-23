// Package ui serve a interface do PandaBot embutida no binário.
//
// Aprovação e visualização de um processo que sempre roda em segundo
// plano: fechar a aba não para nada; pause é manual, por card.
// Somente 127.0.0.1, com token na URL.
package ui

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"agentfactory/internal/approval"
	"agentfactory/internal/queue"
	"agentfactory/internal/spec"
	"agentfactory/internal/state"
)

//go:embed index.html
var indexHTML []byte

//go:embed review.js
var reviewJS []byte

// Serve the static script inline to keep the UI a single token-protected page.
var pageHTML = bytes.Replace(indexHTML, []byte("/* APPROVAL_REVIEW_JS */"), reviewJS, 1)

// Server é a UI local do PandaBot.
type Server struct {
	Token     string
	UploadDir string // pasta de entrada das specs (a fábrica executa specs; não recebe PRD)
}

// New cria o servidor com token aleatório.
func New(uploadDir string) *Server {
	if uploadDir == "" {
		uploadDir = filepath.Join("specs", "inbox")
	}
	buf := make([]byte, 16)
	rand.Read(buf)
	return &Server{Token: hex.EncodeToString(buf), UploadDir: uploadDir}
}

// Handler monta as rotas (testável sem abrir porta).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(pageHTML)
	}))
	mux.HandleFunc("/api/specs", s.auth(s.specs))
	mux.HandleFunc("/api/specs/", s.auth(s.specAction))
	mux.HandleFunc("/api/approvals", s.auth(s.approvals))
	mux.HandleFunc("/api/upload", s.auth(s.upload))
	mux.HandleFunc("/api/queue", s.auth(s.queue))
	mux.HandleFunc("/api/draft", s.auth(s.draft))
	s.chatRoutes(mux)
	return mux
}

// Listen sobe em 127.0.0.1 numa porta livre e devolve a URL com token.
func (s *Server) Listen() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go queue.Start(context.Background(), func(err error) { log.Printf("fila local: %v", err) })
	go http.Serve(ln, s.Handler())
	return fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), s.Token), nil
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != s.Token && r.Header.Get("X-Panda-Token") != s.Token {
			http.Error(w, "token inválido", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) specs(w http.ResponseWriter, r *http.Request) {
	root := state.Root()
	entries, _ := os.ReadDir(root)
	var out []state.State
	for _, e := range entries {
		if e.IsDir() {
			if st := state.Read(e.Name()); st.CurrentSpec != "" {
				out = append(out, st)
			}
		}
	}
	writeJSON(w, out)
}

// /api/specs/{id}/pause | /resume | /retry
func (s *Server) specAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id, action := parts[2], parts[3]
	if !spec.ValidID(id) {
		http.Error(w, "ID de spec inválido", 400)
		return
	}
	var err error
	switch action {
	case "pause":
		err = state.Pause(id)
	case "resume":
		err = state.Resume(id)
	case "retry":
		err = queue.Retry(id)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	writeJSON(w, state.Read(id))
}

func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			SpecID    string `json:"spec_id"`
			RequestID string `json:"request_id"`
			Approved  bool   `json:"approved"`
			Comment   string `json:"comment"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !spec.ValidID(body.SpecID) {
			http.Error(w, "ID de spec inválido", 400)
			return
		}
		if err := approval.Decide(body.SpecID, body.RequestID, body.Approved, "pandabot-ui", body.Comment); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"status": "decisão registrada"})
		return
	}
	root := state.Root()
	entries, _ := os.ReadDir(root)
	var out []approval.Request
	for _, e := range entries {
		if e.IsDir() {
			if req, err := approval.Read(e.Name()); err == nil && req.Decision == "" && req.ID != "" && (state.Read(e.Name()).Status == state.StatusWaiting || state.IsPaused(e.Name())) {
				out = append(out, req)
			}
		}
	}
	writeJSON(w, out)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST esperado", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	defer r.MultipartForm.RemoveAll()
	// Validate the entire selection before writing any draft to the inbox.
	pending := map[string][]byte{}
	for _, parts := range r.MultipartForm.File {
		for _, f := range parts {
			name := filepath.Base(f.Filename)
			ext := filepath.Ext(name)
			if (ext != ".yaml" && ext != ".yml") || name == "template.yaml" {
				http.Error(w, "envie apenas specs YAML", 400)
				return
			}
			if _, exists := pending[name]; exists {
				http.Error(w, "dois arquivos têm o mesmo nome", 400)
				return
			}
			src, err := f.Open()
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			b, err := io.ReadAll(src)
			_ = src.Close()
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if _, err := spec.ParseBytes(b); err != nil {
				http.Error(w, fmt.Sprintf("%s: %v", name, err), 400)
				return
			}
			pending[name] = b
		}
	}
	if len(pending) == 0 {
		http.Error(w, "nenhuma spec para salvar", 400)
		return
	}
	release, err := state.Lease(filepath.Join(state.Root(), "inbox.lock"))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer release()
	for name, b := range pending {
		if err := state.Store(filepath.Join(s.UploadDir, name), b); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	writeJSON(w, map[string]int{"saved": len(pending)})
}

func (s *Server) draft(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET esperado", 405)
		return
	}
	release, err := state.Lease(filepath.Join(state.Root(), "inbox.lock"))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer release()
	draft, err := queue.Review(s.UploadDir)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	writeJSON(w, draft)
}

func (s *Server) queue(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		jobs, err := queue.Views()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, jobs)
	case http.MethodPost:
		var body struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		release, err := state.Lease(filepath.Join(state.Root(), "inbox.lock"))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer release()
		if err := queue.Enqueue(s.UploadDir, body.ID); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		writeJSON(w, map[string]string{"status": "enfileirado"})
	default:
		http.Error(w, "método não suportado", 405)
	}
}
