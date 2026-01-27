package server

import (
	"embed"
	"encoding/json"
	"html/template"
	"log"
	"net"
	"net/http"
	"strings"

	"tuk-tuk/config"
	"tuk-tuk/manager"
)

//go:embed templates/*
var templatesFS embed.FS

type Server struct {
	cfg     *config.Config
	manager *manager.Manager
	logger  *log.Logger
	tmpl    *template.Template
}

type checkRequest struct {
	Word1 string `json:"word1"`
	Word2 string `json:"word2"`
}

type checkResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

func New(cfg *config.Config, mgr *manager.Manager, logger *log.Logger) (*Server, error) {
	tmpl, err := template.ParseFS(templatesFS, "templates/*.html")
	if err != nil {
		return nil, err
	}

	return &Server{
		cfg:     cfg,
		manager: mgr,
		logger:  logger,
		tmpl:    tmpl,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/check", s.handleCheck)
	mux.HandleFunc("/health", s.handleHealth)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.tmpl.ExecuteTemplate(w, "index.html", nil)
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req checkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.jsonResponse(w, checkResponse{OK: false, Message: "Invalid request"})
		return
	}

	ip := s.getClientIP(r)
	ok, err := s.manager.CheckAccess(ip, req.Word1, req.Word2)
	if err != nil {
		s.logger.Printf("[ERROR] CheckAccess: %v", err)
		s.jsonResponse(w, checkResponse{OK: false, Message: "Internal error"})
		return
	}

	s.jsonResponse(w, checkResponse{OK: ok})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ip := s.getClientIP(r)

	if !s.isLocalNetwork(ip) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) getClientIP(r *http.Request) string {
	// X-Forwarded-For
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}

	// X-Real-IP
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// RemoteAddr
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

func (s *Server) isLocalNetwork(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	for _, cidr := range s.cfg.LocalNetworks {
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		if network.Contains(parsedIP) {
			return true
		}
	}

	return false
}

func (s *Server) jsonResponse(w http.ResponseWriter, resp checkResponse) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
