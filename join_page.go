package main

import (
	_ "embed"
	"net/http"
	"strconv"
)

//go:embed join_page.html
var joinPage []byte

func serveJoinPage(w http.ResponseWriter, r *http.Request) {
	// ServeMux treats the trailing-slash pattern as a subtree.
	if r.URL.Path != "/" && r.URL.Path != "/join" && r.URL.Path != "/join/" {
		http.NotFound(w, r)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(joinPage)))
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src 'self' data:; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	header.Set("X-Frame-Options", "DENY")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	if r.Method != http.MethodHead {
		w.Write(joinPage)
	}
}
