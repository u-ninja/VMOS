# VMOS

Turn any VM into a fast, browser-based desktop OS. One static Go binary, no build step for the UI, no database.

Open your VM in a browser and get windows, a taskbar, a real terminal, a file manager, an editor, a system monitor, and (when installed) GUIs for **Docker** and **PM2**.

## Apps

| App | What it does |
|---|---|
| Terminal | Full PTY shell over WebSocket (xterm.js) |
| Files | Browse, upload, download, rename, delete, create |
| Editor | Edit text files in place (Ctrl/Cmd+S) |
| Monitor | CPU, memory, disk, load, processes, kill |
| Docker | List/start/stop/restart/remove containers, logs, images (shown if Docker is reachable) |
| PM2 | List/start/stop/restart/delete processes, logs (shown if `pm2` is installed) |
| Settings | Theme, accent colour, sign out |

## Quick start

```sh
go build -o vmos ./cmd/vmos      # or: make build
./vmos -addr 127.0.0.1:8080
```

On first run an admin password is generated and printed **once**. Reset it with `./vmos -set-password 'a long new password'`.

Put it behind a TLS reverse proxy (Caddy, nginx, Cloudflare Tunnel). Example Caddy:

```
os.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

A systemd unit is in `deploy/vmos.service`.

## Security model, please read

VMOS gives whoever signs in a **shell as the user running it**. Treat it like SSH.

- Run it as an **unprivileged user**, not root.
- Anyone able to use Docker (the Docker app) effectively has root on the host. Only add the VMOS user to the `docker` group if you accept that.
- Always serve over HTTPS. Sessions are `HttpOnly`, `SameSite=Strict`, and `Secure` behind TLS; state-changing requests and WebSockets enforce same-origin.
- Passwords are bcrypt-hashed; login attempts are rate-limited per IP.
- Single-admin for now. Multi-user (PAM / per-user processes) is on the roadmap.

## Roadmap

- Multi-user accounts mapped to Linux users
- Docker: compose stacks, pull/run wizard, live stats and log streaming
- PM2 / systemd service manager, cron editor
- Live-streamed logs, port/firewall viewer, package manager
- Skins (macOS-, Windows-, GNOME-style shells), wallpapers, desktop widgets
- Plugin API so apps can be added as small Go + JS modules

## Layout

```
cmd/vmos        entrypoint
internal/auth   password + sessions
internal/term   PTY <-> WebSocket
internal/fsapi  file manager API
internal/sysinfo /proc stats
internal/svc    Docker + PM2 wrappers
web/            embedded desktop UI (vanilla JS)
```

MIT licensed. Contributions welcome.
