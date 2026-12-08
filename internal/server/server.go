// Package server wires the VMOS HTTP API and embedded desktop UI together.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/u-ninja/vmos/internal/auth"
	"github.com/u-ninja/vmos/internal/fsapi"
	"github.com/u-ninja/vmos/internal/svc"
	"github.com/u-ninja/vmos/internal/sysinfo"
	"github.com/u-ninja/vmos/internal/term"
)

type Config struct {
	Shell string
	Auth  *auth.Auth
	Web   fs.FS
}

func New(c Config) http.Handler {
	mux := http.NewServeMux()
	protect := c.Auth.Middleware

	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		if !auth.SameOrigin(r) {
			http.Error(w, `{"error":"bad origin"}`, http.StatusForbidden)
			return
		}
		var q struct{ Password string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		tok, err := c.Auth.Login(r, q.Password)
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		auth.SetCookie(w, r, tok, 12*3600)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.Handle("POST /api/logout", protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ck, err := r.Cookie(auth.CookieName); err == nil {
			c.Auth.Logout(ck.Value)
		}
		auth.SetCookie(w, r, "", -1)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})))
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"authenticated":` + strconv.FormatBool(c.Auth.Valid(r)) + `}`))
	})

	mux.Handle("GET /api/sys/stats", protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sysinfo.Read())
	})))
	mux.Handle("GET /api/sys/procs", protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps := sysinfo.Procs()
		if len(ps) > 300 {
			ps = ps[:300]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ps)
	})))
	mux.Handle("POST /api/sys/kill", protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			PID    int
			Signal string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil || q.PID <= 1 || q.PID == os.Getpid() {
			http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
			return
		}
		sig := syscall.SIGTERM
		if q.Signal == "KILL" {
			sig = syscall.SIGKILL
		}
		if err := syscall.Kill(q.PID, sig); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})))

	mux.Handle("GET /ws/term", protect(term.Handler(c.Shell)))
	fsapi.Register(mux, protect)
	svc.Register(mux, protect)

	static := http.FileServer(http.FS(c.Web))
	mux.Handle("/", static)

	return secure(mux)
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'")
		switch {
		case r.URL.Path == "/" || r.URL.Path == "/index.html" || strings.HasPrefix(r.URL.Path, "/api/"):
			h.Set("Cache-Control", "no-store")
		case strings.HasPrefix(r.URL.Path, "/vendor/"):
			h.Set("Cache-Control", "public, max-age=86400") // third-party libs, rarely change
		default:
			// App JS/CSS: always revalidate so deploys show up immediately, even
			// behind CDNs (Cloudflare would otherwise cache them for hours).
			h.Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

var _ = time.Second
