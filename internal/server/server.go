package server

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"github.com/soyacen/cas/internal/store"
)

// Server is the CAS authentication server.
type Server struct {
	cfg       *Config
	store     *store.Store
	templates *template.Template
	mux       *http.ServeMux
}

// New creates a new CAS server, initializes the store, parses templates, and registers routes.
func New(cfg *Config) (*Server, error) {
	s, err := store.New(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("init store: %w", err)
	}

	tmpl, err := template.ParseGlob(filepath.Join("templates", "cas", "*.html"))
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	srv := &Server{
		cfg:       cfg,
		store:     s,
		templates: tmpl,
		mux:       http.NewServeMux(),
	}

	srv.registerRoutes()

	// Start expired ticket cleanup goroutine
	go srv.cleanupLoop()

	return srv, nil
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/", s.rootHandler)
	s.mux.HandleFunc("/login", s.loginHandler)
	s.mux.HandleFunc("/logout", s.logoutHandler)
	s.mux.HandleFunc("/validate", s.validateHandler)
	s.mux.HandleFunc("/serviceValidate", s.serviceValidateHandler)
	s.mux.HandleFunc("/proxy", s.proxyHandler)
	s.mux.HandleFunc("/proxyValidate", s.proxyValidateHandler)
}

func (s *Server) rootHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

// ListenAndServe starts the CAS server.
func (s *Server) ListenAndServe() error {
	log.Printf("CAS server listening on %s (domain: %s)", s.cfg.Addr, s.cfg.Domain)
	return http.ListenAndServe(s.cfg.Addr, s.mux)
}

// Store returns the underlying store (for seeding data in main).
func (s *Server) Store() *store.Store {
	return s.store
}

func (s *Server) cleanupLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if err := s.store.CleanExpiredTickets(); err != nil {
			log.Printf("clean expired tickets: %v", err)
		}
	}
}
