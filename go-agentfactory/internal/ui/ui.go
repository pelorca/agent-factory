// Package ui serve a interface do PandaBot embutida no binário.
//
// Aprovação e visualização de um processo que sempre roda em segundo
// plano: fechar a aba não para nada; pause é manual, por card.
// Somente 127.0.0.1, com token na URL.
package ui

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"agentfactory/internal/approval"
	"agentfactory/internal/state"
)

//go:embed index.html
var indexHTML []byte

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
		w.Write(indexHTML)
	}))
	mux.HandleFunc("/api/specs", s.auth(s.specs))
	mux.HandleFunc("/api/specs/", s.auth(s.specAction))
	mux.HandleFunc("/api/approvals", s.auth(s.approvals))
	mux.HandleFunc("/api/upload", s.auth(s.upload))
	s.chatRoutes(mux)
	return mux
}

// Listen sobe em 127.0.0.1 numa porta livre e devolve a URL com token.
func (s *Server) Listen() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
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
	root := os.Getenv("AGENTFACTORY_STATE_DIR")
	if root == "" {
		root = filepath.Join("specs", "state")
	}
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

// /api/specs/{id}/pause | /resume
func (s *Server) specAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	id, action := parts[2], parts[3]
	switch action {
	case "pause":
		state.Pause(id)
	case "resume":
		state.Resume(id)
	default:
		http.NotFound(w, r)
		return
	}
	writeJSON(w, state.Read(id))
}

func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			SpecID   string `json:"spec_id"`
			Approved bool   `json:"approved"`
			Comment  string `json:"comment"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := approval.Decide(body.SpecID, body.Approved, "pandabot-ui", body.Comment); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]string{"status": "decisão registrada"})
		return
	}
	root := os.Getenv("AGENTFACTORY_STATE_DIR")
	if root == "" {
		root = filepath.Join("specs", "state")
	}
	entries, _ := os.ReadDir(root)
	var out []approval.Request
	for _, e := range entries {
		if e.IsDir() {
			if req, err := approval.Read(e.Name()); err == nil && req.Decision == "" {
				out = append(out, req)
			}
		}
	}
	writeJSON(w, out)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST esperado", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(s.UploadDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var saved []string
	for _, files := range r.MultipartForm.File {
		for _, fh := range files {
			name := filepath.Base(fh.Filename)
			if !(strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml")) {
				continue
			}
			src, err := fh.Open()
			if err != nil {
				continue
			}
			dst, err := os.Create(filepath.Join(s.UploadDir, name))
			if err == nil {
				io.Copy(dst, src)
				dst.Close()
				saved = append(saved, name)
			}
			src.Close()
		}
	}
	writeJSON(w, map[string]any{"saved": saved, "inbox": s.UploadDir})
}
