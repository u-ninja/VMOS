// VMOS turns a VM into a browser-based desktop OS.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/u-ninja/vmos/internal/auth"
	"github.com/u-ninja/vmos/internal/server"
	"github.com/u-ninja/vmos/internal/sysinfo"
	"github.com/u-ninja/vmos/web"
)

var version = "dev"

func main() {
	home, _ := os.UserHomeDir()
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	data := flag.String("data", filepath.Join(home, ".vmos"), "data directory")
	shell := flag.String("shell", envOr("SHELL", "/bin/bash"), "login shell for the terminal")
	setpw := flag.String("set-password", "", "set a new admin password and exit")
	ver := flag.Bool("version", false, "print version")
	flag.Parse()

	if *ver {
		fmt.Println("vmos", version)
		return
	}
	a, pw, err := auth.Load(*data)
	if err != nil {
		log.Fatal(err)
	}
	if *setpw != "" {
		if len(*setpw) < 10 {
			log.Fatal("password must be at least 10 characters")
		}
		if err := a.SetPassword(*data, *setpw); err != nil {
			log.Fatal(err)
		}
		fmt.Println("password updated")
		return
	}
	if pw != "" {
		fmt.Printf("\n  VMOS first run. Admin password (shown once):\n\n    %s\n\n", pw)
	}

	sysinfo.StartSampler()
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(server.Config{Shell: *shell, Auth: a, Web: web.FS()}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("VMOS %s listening on http://%s", version, *addr)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
