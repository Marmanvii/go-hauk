package api

import (
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/parkan/go-hauk/auth"
	"github.com/parkan/go-hauk/config"
	"github.com/parkan/go-hauk/frontend"
	"github.com/parkan/go-hauk/linkgen"
	"github.com/parkan/go-hauk/ratelimit"
	"github.com/parkan/go-hauk/store"
)

const (
	backendVersion = "1.6.2-go"

	// Mirrors the page CSP (frontend/index.html) and adds framing/base-uri
	// restrictions that meta tags cannot express.
	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src * data:; connect-src 'self'; font-src 'none'; object-src 'none'; media-src 'none'; frame-src 'none'; form-action 'none'; worker-src 'none'; manifest-src 'none'; frame-ancestors 'none'; base-uri 'none'"

	// API forms are tiny; reject oversized request bodies before parsing.
	maxBodyBytes = 64 << 10
)

type Server struct {
	mux         *http.ServeMux
	cfg         *config.Config
	store       store.Store
	auth        auth.Authenticator
	linkgen     *linkgen.Generator
	rlAuth      *ratelimit.Limiter
	rlAdopt     *ratelimit.Limiter
}

func NewServer(cfg *config.Config, s store.Store) *Server {
	srv := &Server{
		mux:     http.NewServeMux(),
		cfg:     cfg,
		store:   s,
		linkgen: linkgen.New(s, cfg.LinkStyle),
		rlAuth:  ratelimit.New(cfg.RateLimitAuth, time.Minute, cfg.TrustProxy, cfg.TrustedProxies),
		rlAdopt: ratelimit.New(cfg.RateLimitAdopt, time.Minute, cfg.TrustProxy, cfg.TrustedProxies),
	}

	switch cfg.AuthMethod {
	case config.AuthHtpasswd:
		srv.auth = auth.NewHtpasswdAuth(cfg.HtpasswdPath)
	case config.AuthLDAP:
		srv.auth = auth.NewLDAPAuth(
			cfg.LDAPUri, cfg.LDAPBaseDN, cfg.LDAPBindDN,
			cfg.LDAPBindPass, cfg.LDAPUserFilter, cfg.LDAPStartTLS,
		)
	default:
		srv.auth = auth.NewPasswordAuth(cfg.PasswordHash)
	}

	srv.mux.HandleFunc("POST /api/create.php", srv.rlAuth.WrapFunc(srv.handleCreate))
	srv.mux.HandleFunc("POST /api/post.php", srv.handlePost)
	srv.mux.HandleFunc("GET /api/fetch.php", srv.handleFetch)
	srv.mux.HandleFunc("POST /api/stop.php", srv.handleStop)
	srv.mux.HandleFunc("POST /api/adopt.php", srv.rlAdopt.WrapFunc(srv.handleAdopt))
	srv.mux.HandleFunc("POST /api/new-link.php", srv.handleNewLink)
	srv.mux.HandleFunc("GET /dynamic.js.php", srv.handleDynamic)
	srv.mux.HandleFunc("GET /healthz", srv.handleHealth)

	staticFS, _ := fs.Sub(frontend.Files, ".")
	srv.mux.Handle("/", http.FileServer(http.FS(staticFS)))

	return srv
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("OK\n"))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Hauk-Version", backendVersion)
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Permissions-Policy", "geolocation=(self), camera=(), microphone=()")

	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") || path == "/dynamic.js.php" {
		// Location data and share links must never be stored by caches.
		w.Header().Set("Cache-Control", "no-store")
	} else if path == "/" || strings.HasSuffix(path, ".html") {
		w.Header().Set("Cache-Control", "no-cache")
	}

	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	}
	s.mux.ServeHTTP(w, r)
}
