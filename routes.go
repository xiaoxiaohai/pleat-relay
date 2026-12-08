// Native clients carry pinned host TLS records on the signal channel.
// The host can attach only to a pending stream of its authenticated registration.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

var routeID = regexp.MustCompile("^[0-9a-f]{32}$")
var deviceID = regexp.MustCompile("^(host|[0-9a-f]{16})$")
var routeUpgrade = websocket.Upgrader{HandshakeTimeout: 5 * time.Second}

type registration struct {
	control   *websocket.Conn
	active    map[*websocket.Conn]struct{} // Shared across registrations while tunnels survive.
	connected time.Time
	bytes     *atomic.Int64
	evicted   bool
	offline   bool
	count     int // Includes tunnels established by previous registrations.
	ip        string
	opens     chan string
	done      chan struct{}
	streams   map[string]*invitation
}

func (s *registration) disconnect() {
	s.evicted = true
	if s.control != nil {
		s.control.Close()
	}
	for ws := range s.active {
		ws.Close()
	}
}

type invitation struct {
	attached chan *websocket.Conn
	finished chan struct{}
	claimed  bool
}
type routes struct {
	sync.Mutex
	hosts      map[string]*registration
	turn       turnBroker
	admission  *admissionStore
	closing    bool
	tlsConfig  *tls.Config
	listenAddr string
}

type turnBroker interface {
	provider(id string) string
	issue(http.ResponseWriter, *http.Request, string, string)
}

func (h *routes) clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); h.tlsConfig == nil && ip != "" {
		return ip
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}
func (h *routes) allowed(id string) bool {
	if h.admission == nil {
		return true
	}
	host, ok := h.admission.data.Hosts[id]
	return ok && !host.Revoked
}
func (h *routes) credentials(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := identity(r)
	device := r.PathValue("device")
	h.Lock()
	reg := h.hosts[id]
	allowed := ok && h.allowed(id) && reg != nil && !reg.offline && !reg.evicted && h.turn != nil && h.turn.provider(id) != "" && deviceID.MatchString(device)
	h.Unlock()
	if !allowed {
		http.Error(w, "not available", 403)
		return
	}
	h.turn.issue(w, r, id, device)
}

func identity(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw, err := hex.DecodeString(token)
	if !ok || err != nil || len(raw) != 32 || hex.EncodeToString(raw) != token {
		return "", false
	}
	id := sha256.Sum256([]byte(token))
	return hex.EncodeToString(id[:16]), true
}
func wsRequest(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" || !websocket.IsWebSocketUpgrade(r) {
		http.Error(w, "native WebSocket required", 400)
		return false
	}
	return true
}
func (h *routes) register(w http.ResponseWriter, r *http.Request) {
	if !wsRequest(w, r) {
		return
	}
	id, ok := identity(r)
	if !ok {
		http.Error(w, "invalid host identity", 401)
		return
	}
	s := &registration{
		ip: h.clientIP(r), connected: time.Now().UTC(),
		active: make(map[*websocket.Conn]struct{}), bytes: new(atomic.Int64),
		opens: make(chan string, 16), done: make(chan struct{}),
		streams: make(map[string]*invitation),
	}
	h.Lock()
	if h.closing {
		h.Unlock()
		http.Error(w, "shutting down", 503)
		return
	}
	if !h.allowed(id) {
		h.Unlock()
		http.Error(w, "not enrolled", 403)
		return
	}
	n := 0
	previous := h.hosts[id]
	for key, v := range h.hosts {
		if key != id && v.ip == s.ip {
			n++
		}
	}
	if (previous != nil && !previous.offline) || (previous == nil && len(h.hosts) >= 256) || n >= 32 {
		h.Unlock()
		http.Error(w, "registration busy", http.StatusConflict)
		return
	}
	if previous != nil {
		s.count = previous.count
		s.active = previous.active
		s.bytes = previous.bytes
	}
	if h.admission != nil {
		if err := h.admission.seen(id, s.ip, s.connected); err != nil {
			h.Unlock()
			http.Error(w, "state unavailable", 503)
			return
		}
	}
	h.hosts[id] = s
	h.Unlock()
	defer func() {
		h.Lock()
		s.offline = true
		s.control = nil
		if h.admission != nil && !s.evicted && !h.closing {
			if err := h.admission.seen(id, s.ip, time.Now().UTC()); err != nil {
				log.Printf("record disconnect: %v", err)
			}
		}
		if s.count == 0 {
			delete(h.hosts, id)
		}
		close(s.done)
		h.Unlock()
	}()
	ws, err := routeUpgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	h.Lock()
	if s.evicted {
		h.Unlock()
		return
	}
	s.control = ws
	h.Unlock()
	ws.SetReadLimit(512)
	ws.SetReadDeadline(time.Now().Add(65 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(65 * time.Second)) })
	lost := make(chan struct{})
	go func() { defer close(lost); ws.ReadMessage() }() // only ping/pong/close frames are expected
	ready := map[string]string{"ready": id}
	if version := r.Header.Get("X-Pleat-ICE"); h.turn != nil && (version == "2" || version == "3") && h.turn.provider(id) != "" {
		ready["turn"] = h.turn.provider(id)
	}
	if h.admission != nil {
		ready["mode"] = "self-hosted"
	}
	if voiceEligible(id) {
		ready["voice"] = "1"
	}
	if ws.WriteJSON(ready) != nil {
		return
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-lost:
			return
		case <-ping.C:
			if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		case ticket := <-s.opens:
			ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if ws.WriteJSON(map[string]string{"open": ticket}) != nil {
				return
			}
		}
	}
}

// A saved, unguessable route URL grants visibility of registration only.
func (h *routes) presence(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	w.Header().Set("Cache-Control", "no-store")
	if !routeID.MatchString(id) || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
		http.NotFound(w, r)
		return
	}
	h.Lock()
	s := h.hosts[id]
	online := s != nil && !s.offline && !s.evicted
	h.Unlock()
	state := "offline"
	if online {
		state = "online"
	}
	w.Header().Set("X-Pleat-Presence", state)
	w.WriteHeader(http.StatusNoContent)
}
func (h *routes) signal(w http.ResponseWriter, r *http.Request) {
	if !wsRequest(w, r) {
		return
	}
	id := r.PathValue("id")
	h.Lock()
	s := h.hosts[id]
	if s == nil || s.offline || s.evicted {
		h.Unlock()
		http.Error(w, "host offline", 503)
		return
	}
	if s.count >= 16 {
		h.Unlock()
		http.Error(w, "host busy", 429)
		return
	}
	var nonce [24]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		h.Unlock()
		http.Error(w, "unavailable", 503)
		return
	}
	token := hex.EncodeToString(nonce[:])
	p := &invitation{attached: make(chan *websocket.Conn), finished: make(chan struct{})}
	s.count++
	s.streams[token] = p
	h.Unlock()
	defer func() {
		h.Lock()
		current := h.hosts[id]
		current.count--
		if current.offline && current.count == 0 {
			delete(h.hosts, id)
		}
		delete(s.streams, token)
		close(p.finished)
		h.Unlock()
	}()
	select {
	case s.opens <- token:
	default:
		http.Error(w, "busy", 503)
		return
	}
	select {
	case host := <-p.attached:
		defer host.Close()
		phone, err := routeUpgrade.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer phone.Close()
		h.Lock()
		if s.evicted || !h.allowed(id) {
			h.Unlock()
			return
		}
		s.active[phone] = struct{}{}
		h.Unlock()
		defer func() { h.Lock(); delete(s.active, phone); h.Unlock() }()
		finished := make(chan struct{}, 2)
		copyRecords := func(dst, src *websocket.Conn) {
			defer func() { finished <- struct{}{} }()
			src.SetReadLimit(128 << 10)
			for {
				src.SetReadDeadline(time.Now().Add(120 * time.Second))
				kind, data, err := src.ReadMessage()
				if err != nil || kind != websocket.BinaryMessage {
					return
				}
				dst.SetWriteDeadline(time.Now().Add(15 * time.Second))
				if dst.WriteMessage(kind, data) != nil {
					return
				}
				s.bytes.Add(int64(len(data)))
			}
		}
		go copyRecords(host, phone)
		go copyRecords(phone, host)
		<-finished
	case <-time.After(8 * time.Second):
		http.Error(w, "host timeout", 503)
	case <-s.done:
		http.Error(w, "host offline", 503)
	case <-r.Context().Done():
	}
}
func (h *routes) attach(w http.ResponseWriter, r *http.Request) {
	if !wsRequest(w, r) {
		return
	}
	id, ok := identity(r)
	if !ok {
		http.Error(w, "unauthorized", 401)
		return
	}
	h.Lock()
	s := h.hosts[id]
	if !h.allowed(id) {
		h.Unlock()
		http.Error(w, "not enrolled", 403)
		return
	}
	var p *invitation
	if s != nil && !s.offline && !s.evicted {
		p = s.streams[r.Header.Get("X-Pleat-Stream")]
	}
	if p == nil || p.claimed {
		h.Unlock()
		http.Error(w, "no pending stream", 404)
		return
	}
	p.claimed = true
	h.Unlock()
	ws, err := routeUpgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	h.Lock()
	if s.evicted || !h.allowed(id) {
		h.Unlock()
		return
	}
	s.active[ws] = struct{}{}
	h.Unlock()
	defer func() { h.Lock(); delete(s.active, ws); h.Unlock() }()
	select {
	case p.attached <- ws:
		<-p.finished
	case <-p.finished:
	case <-s.done:
	}
}
func (h *routes) install(mux *http.ServeMux) {
	h.installMode(mux)
	mux.HandleFunc("POST /r/ice/{device}", h.credentials)
	mux.HandleFunc("/r/register", h.register)
	mux.HandleFunc("/r/attach", h.attach)
	mux.HandleFunc("HEAD /r/{id}/connect/presence", h.presence)
	mux.HandleFunc("/r/{id}/connect/signal", h.signal)
	mux.HandleFunc("/r/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
}
