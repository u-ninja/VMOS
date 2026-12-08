package server

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/u-ninja/vmos/internal/auth"
	"github.com/u-ninja/vmos/web"
)

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	a, pw, err := auth.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(Config{Shell: "/bin/sh", Auth: a, Web: web.FS()})), pw
}

func login(t *testing.T, ts *httptest.Server, pw string) *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	r, err := c.Post(ts.URL+"/api/login", "application/json", strings.NewReader(`{"password":"`+pw+`"}`))
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("login failed: %v %v", err, r)
	}
	return c
}

func TestAuthRequired(t *testing.T) {
	ts, _ := setup(t)
	defer ts.Close()
	for _, p := range []string{"/api/sys/stats", "/api/fs/list", "/api/docker/containers", "/ws/term"} {
		r, _ := http.Get(ts.URL + p)
		if r.StatusCode != 401 {
			t.Errorf("%s: want 401, got %d", p, r.StatusCode)
		}
	}
}

func TestCrossOriginWriteBlocked(t *testing.T) {
	ts, pw := setup(t)
	defer ts.Close()
	c := login(t, ts, pw)
	req, _ := http.NewRequest("POST", ts.URL+"/api/fs/mkdir", strings.NewReader(`{"path":"/tmp/nope"}`))
	req.Header.Set("Origin", "https://evil.example")
	r, _ := c.Do(req)
	io.Copy(io.Discard, r.Body)
	if r.StatusCode != 403 {
		t.Fatalf("want 403, got %d", r.StatusCode)
	}
}

func TestTerminalRoundTrip(t *testing.T) {
	ts, pw := setup(t)
	defer ts.Close()
	c := login(t, ts, pw)
	u, _ := url.Parse(ts.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+"/ws/term", &websocket.DialOptions{HTTPClient: c, HTTPHeader: http.Header{"Origin": {u.Scheme + "://" + u.Host}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if err := ws.Write(ctx, websocket.MessageBinary, []byte("echo $((6*7))_vmos\n")); err != nil {
		t.Fatal(err)
	}
	var out string
	for !strings.Contains(strings.ReplaceAll(out, "echo $((6*7))_vmos", ""), "42_vmos") {
		_, b, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v (got %q)", err, out)
		}
		out += string(b)
	}
}
