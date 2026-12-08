// Package term bridges a PTY shell to a WebSocket.
package term

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
)

type resizeMsg struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// Handler serves one shell session per WebSocket connection.
// Binary frames carry terminal data; text frames carry JSON control messages.
func Handler(shell string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil) // same-origin enforced by Accept
		if err != nil {
			return
		}
		defer c.CloseNow()
		c.SetReadLimit(1 << 20)

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		cmd := exec.Command(shell, "-l")
		cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "VMOS=1")
		if home, err := os.UserHomeDir(); err == nil {
			cmd.Dir = home
		}
		ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
		if err != nil {
			c.Close(websocket.StatusInternalError, "cannot start shell")
			return
		}
		defer func() {
			_ = ptmx.Close()
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}()

		// pty -> ws
		go func() {
			defer cancel()
			buf := make([]byte, 32*1024)
			for {
				n, err := ptmx.Read(buf)
				if n > 0 {
					wctx, wc := context.WithTimeout(ctx, 10*time.Second)
					werr := c.Write(wctx, websocket.MessageBinary, buf[:n])
					wc()
					if werr != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		}()

		// keepalive
		go func() {
			t := time.NewTicker(25 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					pctx, pc := context.WithTimeout(ctx, 10*time.Second)
					err := c.Ping(pctx)
					pc()
					if err != nil {
						cancel()
						return
					}
				}
			}
		}()

		// ws -> pty
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				var m resizeMsg
				if json.Unmarshal(data, &m) == nil && m.Type == "resize" && m.Cols > 0 && m.Rows > 0 {
					_ = pty.Setsize(ptmx, &pty.Winsize{Rows: m.Rows, Cols: m.Cols})
				}
				continue
			}
			if _, err := ptmx.Write(data); err != nil {
				return
			}
		}
	}
}
