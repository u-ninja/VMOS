// Package fsapi exposes a small file-manager API. It runs with the privileges
// of the VMOS process, so the OS enforces permissions.
package fsapi

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxEdit = 5 << 20 // 5 MiB for in-browser editing

type Entry struct {
	Name    string `json:"name"`
	Dir     bool   `json:"dir"`
	Link    bool   `json:"link,omitempty"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime int64  `json:"mtime"`
}

func resolve(p string) string {
	if p == "" {
		h, _ := os.UserHomeDir()
		return h
	}
	if strings.HasPrefix(p, "~") {
		h, _ := os.UserHomeDir()
		p = filepath.Join(h, p[1:])
	}
	return filepath.Clean(p)
}

func jerr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func jok(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func code(err error) int {
	switch {
	case os.IsNotExist(err):
		return http.StatusNotFound
	case os.IsPermission(err):
		return http.StatusForbidden
	case os.IsExist(err):
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

// Register mounts the API on mux under /api/fs/.
func Register(mux *http.ServeMux, protect func(http.Handler) http.Handler) {
	h := func(pattern string, f http.HandlerFunc) { mux.Handle(pattern, protect(f)) }

	h("GET /api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		dir := resolve(r.URL.Query().Get("path"))
		des, err := os.ReadDir(dir)
		if err != nil {
			jerr(w, code(err), err)
			return
		}
		out := make([]Entry, 0, len(des))
		for _, de := range des {
			fi, err := de.Info()
			if err != nil {
				continue
			}
			e := Entry{Name: de.Name(), Dir: de.IsDir(), Size: fi.Size(), Mode: fi.Mode().String(), ModTime: fi.ModTime().Unix()}
			if fi.Mode()&os.ModeSymlink != 0 {
				e.Link = true
				if t, err := os.Stat(filepath.Join(dir, de.Name())); err == nil {
					e.Dir = t.IsDir()
				}
			}
			out = append(out, e)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Dir != out[j].Dir {
				return out[i].Dir
			}
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
		jok(w, map[string]any{"path": dir, "entries": out})
	})

	h("GET /api/fs/read", func(w http.ResponseWriter, r *http.Request) {
		p := resolve(r.URL.Query().Get("path"))
		fi, err := os.Stat(p)
		if err != nil {
			jerr(w, code(err), err)
			return
		}
		if fi.IsDir() || fi.Size() > maxEdit {
			jerr(w, http.StatusBadRequest, os.ErrInvalid)
			return
		}
		b, err := os.ReadFile(p)
		if err != nil {
			jerr(w, code(err), err)
			return
		}
		jok(w, map[string]any{"path": p, "content": string(b)})
	})

	h("PUT /api/fs/write", func(w http.ResponseWriter, r *http.Request) {
		p := resolve(r.URL.Query().Get("path"))
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEdit))
		if err != nil {
			jerr(w, http.StatusRequestEntityTooLarge, err)
			return
		}
		mode := os.FileMode(0o644)
		if fi, err := os.Stat(p); err == nil {
			mode = fi.Mode().Perm()
		}
		if err := os.WriteFile(p, b, mode); err != nil {
			jerr(w, code(err), err)
			return
		}
		jok(w, map[string]bool{"ok": true})
	})

	h("GET /api/fs/download", func(w http.ResponseWriter, r *http.Request) {
		p := resolve(r.URL.Query().Get("path"))
		f, err := os.Open(p)
		if err != nil {
			jerr(w, code(err), err)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			jerr(w, http.StatusBadRequest, os.ErrInvalid)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(filepath.Base(p), `"`, "")+`"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
	})

	h("POST /api/fs/upload", func(w http.ResponseWriter, r *http.Request) {
		dir := resolve(r.URL.Query().Get("path"))
		mr, err := r.MultipartReader()
		if err != nil {
			jerr(w, http.StatusBadRequest, err)
			return
		}
		n := 0
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				jerr(w, http.StatusBadRequest, err)
				return
			}
			name := filepath.Base(part.FileName())
			if name == "" || name == "." || name == "/" {
				continue
			}
			f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
			if err != nil {
				jerr(w, code(err), err)
				return
			}
			_, err = io.Copy(f, part)
			f.Close()
			if err != nil {
				jerr(w, http.StatusInternalServerError, err)
				return
			}
			n++
		}
		jok(w, map[string]int{"uploaded": n})
	})

	type pathReq struct {
		Path string `json:"path"`
		From string `json:"from"`
		To   string `json:"to"`
	}
	post := func(pattern string, f func(q pathReq) error) {
		h("POST "+pattern, func(w http.ResponseWriter, r *http.Request) {
			var q pathReq
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q); err != nil {
				jerr(w, http.StatusBadRequest, err)
				return
			}
			if err := f(q); err != nil {
				jerr(w, code(err), err)
				return
			}
			jok(w, map[string]bool{"ok": true})
		})
	}
	post("/api/fs/mkdir", func(q pathReq) error { return os.Mkdir(resolve(q.Path), 0o755) })
	post("/api/fs/touch", func(q pathReq) error {
		f, err := os.OpenFile(resolve(q.Path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		return f.Close()
	})
	post("/api/fs/rename", func(q pathReq) error {
		to := resolve(q.To)
		if _, err := os.Lstat(to); err == nil {
			return os.ErrExist
		}
		return os.Rename(resolve(q.From), to)
	})
	post("/api/fs/delete", func(q pathReq) error {
		p := resolve(q.Path)
		if p == "/" || p == resolve("") {
			return os.ErrPermission // never delete / or $HOME wholesale
		}
		return os.RemoveAll(p)
	})
	_ = time.Now
}
