// Package svc wraps service managers (Docker, PM2) behind a JSON API.
// It shells out to their CLIs so VMOS needs no heavy SDK dependencies and
// automatically supports whatever version is installed on the VM.
package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	idRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	imageRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/@-]{0,255}$`)
	portRe   = regexp.MustCompile(`^((\d{1,3}\.){3}\d{1,3}:)?\d{1,5}(:\d{1,5})?(/(tcp|udp))?$`)
	envRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=[^\n\r]*$`)
	scriptRe = regexp.MustCompile("^[A-Za-z0-9_./~][^\\s;&|<>$`\"'\\\\]{0,255}$")
	volRe    = regexp.MustCompile(`^[A-Za-z0-9_./~-][^:\n\r]*:/[^:\n\r]*(:(ro|rw))?$`)
)

func jsonOut(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil && errb.Len() > 0 {
		return out.String(), &cliErr{strings.TrimSpace(errb.String())}
	}
	return out.String() + errb.String(), err
}

type cliErr struct{ msg string }

func (e *cliErr) Error() string { return e.msg }

func have(bin string) bool { _, err := exec.LookPath(bin); return err == nil }

func clampTail(s string) string {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return "200"
	}
	if n > 2000 {
		n = 2000
	}
	return strconv.Itoa(n)
}

// Register mounts /api/apps, /api/docker/* and /api/pm2/*.
func Register(mux *http.ServeMux, protect func(http.Handler) http.Handler) {
	h := func(p string, f http.HandlerFunc) { mux.Handle(p, protect(f)) }

	h("GET /api/apps", func(w http.ResponseWriter, r *http.Request) {
		_, derr := run(5*time.Second, "docker", "info", "--format", "{{.ServerVersion}}")
		jsonOut(w, 200, map[string]bool{
			"docker": have("docker") && derr == nil,
			"pm2":    have("pm2"),
		})
	})

	// ---- Docker ----
	lines := func(s string) []json.RawMessage {
		var out []json.RawMessage
		for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
			if strings.HasPrefix(l, "{") {
				out = append(out, json.RawMessage(l))
			}
		}
		if out == nil {
			out = []json.RawMessage{}
		}
		return out
	}
	h("GET /api/docker/containers", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(15*time.Second, "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, lines(o))
	})
	h("GET /api/docker/images", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(15*time.Second, "docker", "images", "--format", "{{json .}}")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, lines(o))
	})
	h("GET /api/docker/stats", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(20*time.Second, "docker", "stats", "--no-stream", "--format", "{{json .}}")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, lines(o))
	})
	h("GET /api/docker/logs", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if !idRe.MatchString(id) {
			jsonOut(w, 400, map[string]string{"error": "bad id"})
			return
		}
		o, err := run(15*time.Second, "docker", "logs", "--tail", clampTail(r.URL.Query().Get("tail")), "--timestamps", id)
		if err != nil && o == "" {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"logs": o})
	})
	h("POST /api/docker/action", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ ID, Action string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || !idRe.MatchString(q.ID) {
			jsonOut(w, 400, map[string]string{"error": "bad request"})
			return
		}
		var args []string
		switch q.Action {
		case "start", "stop", "restart", "pause", "unpause", "kill":
			args = []string{q.Action, q.ID}
		case "remove":
			args = []string{"rm", "-f", q.ID}
		default:
			jsonOut(w, 400, map[string]string{"error": "unknown action"})
			return
		}
		if _, err := run(60*time.Second, "docker", args...); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})

	h("GET /api/docker/volumes", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(15*time.Second, "docker", "volume", "ls", "--format", "{{json .}}")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, lines(o))
	})
	h("GET /api/docker/networks", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(15*time.Second, "docker", "network", "ls", "--format", "{{json .}}")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, lines(o))
	})
	h("GET /api/docker/inspect", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if !idRe.MatchString(id) {
			jsonOut(w, 400, map[string]string{"error": "bad id"})
			return
		}
		o, err := run(15*time.Second, "docker", "inspect", id)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"inspect": o})
	})
	h("POST /api/docker/pull", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Image string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || !imageRe.MatchString(q.Image) {
			jsonOut(w, 400, map[string]string{"error": "bad image reference"})
			return
		}
		o, err := run(10*time.Minute, "docker", "pull", q.Image)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"output": o})
	})
	h("POST /api/docker/rmi", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ ID string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || !imageRe.MatchString(q.ID) {
			jsonOut(w, 400, map[string]string{"error": "bad image"})
			return
		}
		if _, err := run(60*time.Second, "docker", "rmi", q.ID); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	// Run wizard: every field is validated and passed as a separate argv
	// element (no shell), so values cannot inject extra docker flags.
	h("POST /api/docker/run", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Image, Name, Restart string
			Ports, Env, Volumes  []string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q) != nil || !imageRe.MatchString(q.Image) {
			jsonOut(w, 400, map[string]string{"error": "bad image reference"})
			return
		}
		args := []string{"run", "-d"}
		if q.Name != "" {
			if !idRe.MatchString(q.Name) {
				jsonOut(w, 400, map[string]string{"error": "bad container name"})
				return
			}
			args = append(args, "--name", q.Name)
		}
		switch q.Restart {
		case "", "no":
		case "always", "unless-stopped", "on-failure":
			args = append(args, "--restart", q.Restart)
		default:
			jsonOut(w, 400, map[string]string{"error": "bad restart policy"})
			return
		}
		for _, p := range q.Ports {
			if !portRe.MatchString(p) {
				jsonOut(w, 400, map[string]string{"error": "bad port mapping: " + p})
				return
			}
			args = append(args, "-p", p)
		}
		for _, e := range q.Env {
			if !envRe.MatchString(e) {
				jsonOut(w, 400, map[string]string{"error": "bad env var (use KEY=value)"})
				return
			}
			args = append(args, "-e", e)
		}
		for _, v := range q.Volumes {
			if !volRe.MatchString(v) {
				jsonOut(w, 400, map[string]string{"error": "bad volume: " + v})
				return
			}
			args = append(args, "-v", v)
		}
		args = append(args, "--", q.Image)
		o, err := run(10*time.Minute, "docker", args...)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"id": strings.TrimSpace(o)})
	})

	// ---- PM2 ----
	h("GET /api/pm2/list", func(w http.ResponseWriter, r *http.Request) {
		o, err := run(15*time.Second, "pm2", "jlist")
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		// pm2 may print banners before the JSON array.
		if i := strings.Index(o, "["); i >= 0 {
			o = o[i:]
		}
		var raw []map[string]any
		if json.Unmarshal([]byte(o), &raw) != nil {
			raw = []map[string]any{}
		}
		type P struct {
			ID       any     `json:"id"`
			Name     string  `json:"name"`
			Status   string  `json:"status"`
			CPU      float64 `json:"cpu"`
			Mem      float64 `json:"mem"`
			Restarts float64 `json:"restarts"`
			Uptime   float64 `json:"uptime"`
			PID      float64 `json:"pid"`
		}
		out := make([]P, 0, len(raw))
		for _, p := range raw {
			e, _ := p["pm2_env"].(map[string]any)
			m, _ := p["monit"].(map[string]any)
			x := P{ID: p["pm_id"], PID: num(p["pid"])}
			x.Name, _ = p["name"].(string)
			x.Status, _ = e["status"].(string)
			x.Restarts = num(e["restart_time"])
			x.Uptime = num(e["pm_uptime"])
			x.CPU, x.Mem = num(m["cpu"]), num(m["memory"])
			out = append(out, x)
		}
		jsonOut(w, 200, out)
	})
	h("GET /api/pm2/logs", func(w http.ResponseWriter, r *http.Request) {
		n := r.URL.Query().Get("name")
		if !idRe.MatchString(n) {
			jsonOut(w, 400, map[string]string{"error": "bad name"})
			return
		}
		o, err := run(15*time.Second, "pm2", "logs", n, "--nostream", "--lines", clampTail(r.URL.Query().Get("tail")), "--raw")
		if err != nil && o == "" {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"logs": o})
	})
	h("POST /api/pm2/action", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name, Action string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || !idRe.MatchString(q.Name) {
			jsonOut(w, 400, map[string]string{"error": "bad request"})
			return
		}
		switch q.Action {
		case "start", "stop", "restart", "reload", "delete":
		default:
			jsonOut(w, 400, map[string]string{"error": "unknown action"})
			return
		}
		if _, err := run(60*time.Second, "pm2", q.Action, q.Name); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	h("GET /api/pm2/describe", func(w http.ResponseWriter, r *http.Request) {
		n := r.URL.Query().Get("name")
		if !idRe.MatchString(n) {
			jsonOut(w, 400, map[string]string{"error": "bad name"})
			return
		}
		o, err := run(15*time.Second, "pm2", "describe", n, "--no-color")
		if err != nil && o == "" {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"describe": o})
	})
	h("POST /api/pm2/save", func(w http.ResponseWriter, r *http.Request) {
		if _, err := run(30*time.Second, "pm2", "save"); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	h("POST /api/pm2/flush", func(w http.ResponseWriter, r *http.Request) {
		if _, err := run(30*time.Second, "pm2", "flush"); err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	})
	// Start wizard: argv only, no shell. Args are split on whitespace.
	h("POST /api/pm2/start", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name, Script, Cwd, Args string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&q) != nil {
			jsonOut(w, 400, map[string]string{"error": "bad request"})
			return
		}
		bad := func(m string) { jsonOut(w, 400, map[string]string{"error": m}) }
		if !scriptRe.MatchString(q.Script) {
			bad("script must be a command or file path, e.g. npm or /srv/app/server.js")
			return
		}
		args := []string{"start", q.Script}
		if q.Name != "" {
			if !idRe.MatchString(q.Name) {
				bad("bad name")
				return
			}
			args = append(args, "--name", q.Name)
		}
		if q.Cwd != "" {
			if !strings.HasPrefix(q.Cwd, "/") || strings.ContainsAny(q.Cwd, "\n\r") {
				bad("working directory must be an absolute path")
				return
			}
			args = append(args, "--cwd", q.Cwd)
		}
		if f := strings.Fields(q.Args); len(f) > 0 {
			args = append(append(args, "--"), f...)
		}
		o, err := run(60*time.Second, "pm2", args...)
		if err != nil {
			jsonOut(w, 500, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]string{"output": o})
	})
}

func num(v any) float64 { f, _ := v.(float64); return f }
