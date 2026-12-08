// The gateway forwards pinned host TLS records over its signaling routes.
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h := &routes{hosts: make(map[string]*registration)}
	cleanup, err := configure(h, os.Args[1:])
	if err != nil || cleanup == nil {
		return err
	}
	defer cleanup()
	mux := http.NewServeMux()
	h.install(mux)
	addr := setting("PLEAT_LISTEN_ADDR", defaultAddr)
	if h.listenAddr != "" {
		addr = h.listenAddr
	}
	server := http.Server{Addr: addr, Handler: mux, TLSConfig: h.tlsConfig, ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
	if h.tlsConfig != nil && strings.HasSuffix(addr, ":0") {
		// An ephemeral bind has a different local healthcheck port from the public authority.
		server.BaseContext = func(ln net.Listener) context.Context {
			h.Lock()
			h.listenAddr = ln.Addr().String()
			h.Unlock()
			return context.Background()
		}
	}
	done := make(chan error, 1)
	go func() {
		if server.TLSConfig != nil {
			done <- server.ListenAndServeTLS("", "")
		} else {
			done <- server.ListenAndServe()
		}
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		h.Lock()
		h.closing = true
		for _, registration := range h.hosts {
			registration.disconnect()
		}
		h.Unlock()
		drain, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(drain)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
