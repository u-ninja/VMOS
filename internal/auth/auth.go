// Package auth implements single-admin password auth with cookie sessions.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	CookieName = "vmos_session"
	sessionTTL = 12 * time.Hour
)

type Auth struct {
	hash []byte

	mu       sync.Mutex
	sessions map[string]time.Time
	fails    map[string]*failure
}

type failure struct {
	n     int
	until time.Time
}

// Load reads the password hash from dataDir/password.hash. If it does not
// exist, a random password is generated, its hash stored, and the plaintext
// returned (shown to the operator exactly once).
func Load(dataDir string) (*Auth, string, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, "", err
	}
	path := filepath.Join(dataDir, "password.hash")
	a := &Auth{sessions: map[string]time.Time{}, fails: map[string]*failure{}}

	if b, err := os.ReadFile(path); err == nil {
		a.hash = []byte(strings.TrimSpace(string(b)))
		return a, "", nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	pw := randomString(18)
	if err := a.SetPassword(dataDir, pw); err != nil {
		return nil, "", err
	}
	return a, pw, nil
}

// SetPassword replaces the stored password.
func (a *Auth) SetPassword(dataDir, pw string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dataDir, "password.hash"), h, 0o600); err != nil {
		return err
	}
	a.mu.Lock()
	a.hash = h
	a.sessions = map[string]time.Time{} // invalidate all sessions
	a.mu.Unlock()
	return nil
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}

func clientIP(r *http.Request) string {
	// Trust X-Forwarded-For only when the direct peer is loopback/private
	// (i.e. our reverse proxy).
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	if ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			return strings.TrimSpace(strings.Split(xf, ",")[0])
		}
	}
	return host
}

// Login verifies the password and returns a new session token.
func (a *Auth) Login(r *http.Request, pw string) (string, error) {
	ip := clientIP(r)
	a.mu.Lock()
	f := a.fails[ip]
	if f != nil && time.Now().Before(f.until) {
		a.mu.Unlock()
		return "", errors.New("too many attempts, try again later")
	}
	a.mu.Unlock()

	ok := bcrypt.CompareHashAndPassword(a.hash, []byte(pw)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if !ok {
		if f == nil {
			f = &failure{}
			a.fails[ip] = f
		}
		f.n++
		if f.n >= 5 {
			f.until = time.Now().Add(time.Duration(f.n-4) * 30 * time.Second)
		}
		return "", errors.New("invalid password")
	}
	delete(a.fails, ip)
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	tok := hex.EncodeToString(raw)
	a.sessions[tok] = time.Now().Add(sessionTTL)
	return tok, nil
}

func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	delete(a.sessions, tok)
	a.mu.Unlock()
}

// Valid reports whether the request carries a live session.
func (a *Auth) Valid(r *http.Request) bool {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[c.Value]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(a.sessions, c.Value)
		return false
	}
	return true
}

// SetCookie writes the session cookie.
func SetCookie(w http.ResponseWriter, r *http.Request, tok string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: tok, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

// SameOrigin rejects cross-site state-changing requests / websocket upgrades.
func SameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // non-browser client; cookie is still required
	}
	i := strings.Index(o, "://")
	if i < 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(o[i+3:]), []byte(r.Host)) == 1
}

// Middleware protects handlers behind a valid session.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Valid(r) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !SameOrigin(r) {
			http.Error(w, `{"error":"bad origin"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
