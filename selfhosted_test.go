package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestInviteLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "state.json")
	a, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.lock.Close()
	if second, err := openStore(path); err == nil {
		second.lock.Close()
		t.Fatal("two writers")
	}
	now := time.Now().UTC()
	for _, ttl := range []time.Duration{59 * time.Second, 25 * time.Hour} {
		if _, _, err := a.invite(ttl, "", now); err == nil {
			t.Fatal(ttl)
		}
	}
	token, exp, err := a.invite(time.Minute, "Office", now)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.enroll("late", token, "", "", exp); ok {
		t.Fatal("expired invite")
	}
	enroll := func(id, invite string, want bool) {
		t.Helper()
		ok, err := a.enroll(id, invite, "", "", now)
		if err != nil || ok != want {
			t.Fatalf("%v: %v", ok, err)
		}
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), token) {
		t.Fatal("plaintext invite")
	}
	enroll("a", token, true)
	enroll("a", "", true)
	enroll("b", token, false)
	h := routes{admission: a}
	if err = h.revoke("a"); err != nil {
		t.Fatal(err)
	}
	enroll("a", token, false)
	fresh, _, err := a.invite(time.Minute, "", now)
	if err != nil {
		t.Fatal(err)
	}
	enroll("a", fresh, true)
}
func TestQuotaAndScopedCredential(t *testing.T) {
	c := coturnBroker{secret: []byte("independent key"), quotas: make(map[string]*quota)}
	now := time.Unix(1796807080, 0)
	a := c.account(now.Unix()+120, "selfcheck")
	mac := hmac.New(sha1.New, []byte("independent key"))
	mac.Write([]byte("1796807200:selfcheck"))
	if a.Username != "1796807200:selfcheck" || a.Credential != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal("invalid HMAC")
	}
	for i := 0; i < 32; i++ {
		if !c.allow("h", fmt.Sprint(i), now) {
			t.Fatal(i)
		}
	}
	if c.allow("h", "0", now) || c.allow("h", "new", now.Add(6*time.Second)) || !c.allow("h", "0", now.Add(6*time.Second)) || !c.allow("h", "new", now.Add(10*time.Minute)) {
		t.Fatal("quota window")
	}
}
func TestRevokeLiveTunnel(t *testing.T) {
	a, err := openStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.lock.Close()
	token := strings.Repeat("bc", 32)
	id := digest(token)[:32]
	h := routes{admission: a, hosts: make(map[string]*registration), turn: &coturnBroker{host: "example.org", tlsEnabled: true, ttl: 7200, quotas: make(map[string]*quota)}}
	mux := http.NewServeMux()
	h.install(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	header := http.Header{"Authorization": {"Bearer " + token}, "X-Pleat-Ice": {"3"}}
	dial := func(path string, headers http.Header, want int) *websocket.Conn {
		t.Helper()
		ws, r, _ := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, headers)
		if r == nil || r.StatusCode != want {
			t.Fatalf("handshake %s: %v", path, r)
		}
		return ws
	}
	dial("/r/register", header, 403)
	invite, _, _ := a.invite(time.Minute, "", time.Now())
	if ok, err := a.enroll(id, invite, "", "", time.Now()); !ok || err != nil {
		t.Fatal(err)
	}
	ctrl := dial("/r/register", header, 101)
	defer ctrl.Close()
	var ready map[string]string
	if ctrl.ReadJSON(&ready) != nil || ready["mode"] != "self-hosted" || ready["turn"] != "coturn" || ready["voice"] != "" {
		t.Fatal(ready)
	}
	req := httptest.NewRequest("POST", "/r/ice/host", nil)
	req.Header = header
	for i := 0; i <= 32; i++ {
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if i == 32 && out.Code != 429 || i < 32 && out.Code != 200 {
			t.Fatal(out.Code)
		}
	}
	phoneChan := make(chan *websocket.Conn, 1)
	go func() {
		ws, _, _ := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/r/"+id+"/connect/signal", nil)
		phoneChan <- ws
	}()
	_, raw, err := ctrl.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	var ticket map[string]string
	json.Unmarshal(raw, &ticket)
	header.Set("X-Pleat-Stream", ticket["open"])
	attached := dial("/r/attach", header, 101)
	defer attached.Close()
	phone := <-phoneChan
	if phone == nil {
		t.Fatal("phone failed")
	}
	defer phone.Close()
	deadline := time.Now().Add(time.Second)
	h.Lock()
	err = h.revoke(id)
	h.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, ws := range []*websocket.Conn{ctrl, attached, phone} {
		ws.SetReadDeadline(deadline)
		if _, _, err := ws.ReadMessage(); err == nil || time.Now().After(deadline) {
			t.Fatal("revoke did not disconnect", err)
		}
	}
	dial("/r/register", header, 403)
	dial("/r/attach", header, 403)
	for _, test := range []struct {
		method, path string
		code         int
	}{{"GET", "/r/update", 404}, {"POST", "/r/nonexistent", 404}, {"POST", "/r/ice/host", 403}, {"HEAD", "/r/" + id + "/connect/presence", 204}} {
		r := httptest.NewRequest(test.method, test.path, nil)
		r.Header = header
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		if out.Code != test.code || test.code == 204 && out.Header().Get("X-Pleat-Presence") != "offline" {
			t.Fatal(test, out.Code)
		}
	}
}

func TestGatewayIdentity(t *testing.T) {
	dir := t.TempDir()
	ip := net.ParseIP("203.0.113.5")
	first, pin, err := ensureGatewayTLS(dir, ip)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(first.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(leaf.Raw)
	key, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() || leaf.IsCA || leaf.VerifyHostname(ip.String()) != nil || pin != hex.EncodeToString(want[:]) {
		t.Fatal("unexpected gateway identity")
	}
	for _, name := range []string{"gateway-tls.key", "gateway-tls.crt"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, _, err := ensureGatewayTLS(dir, net.ParseIP("203.0.113.6")); err == nil {
		t.Fatal("changed IP accepted")
	}
	_, same, err := ensureGatewayTLS(dir, ip)
	if err != nil || same != pin {
		t.Fatal("gateway identity changed", err)
	}
	if err := os.Remove(filepath.Join(dir, "gateway-tls.crt")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ensureGatewayTLS(dir, ip); err == nil {
		t.Fatal("silently replaced incomplete pair")
	}
}

func TestGatewayModes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PLEAT_STATE_FILE", filepath.Join(dir, "state.json"))
	t.Setenv("PLEAT_ADMIN_SOCKET", filepath.Join(dir, "admin.sock"))
	t.Setenv("PLEAT_TURN_SECRET_FILE", filepath.Join(dir, "secret"))
	if err := os.WriteFile(filepath.Join(dir, "secret"), []byte(strings.Repeat("ab", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLEAT_PUBLIC_IP", "203.0.113.5")
	for _, row := range []struct {
		mode, domain, port, listen, wantAddr, authority string
		valid                                           bool
	}{
		{"", "", "", "", "0.0.0.0:8443", "203.0.113.5:8443", true},
		{"self-signed", "", "443", "127.0.0.1:0", "127.0.0.1:0", "203.0.113.5", true},
		{"external", "example.org", "", "", "", "example.org", true},
		{"", "example.org:8448", "", "", "", "example.org:8448", true},
		{"external", "", "", "", "", "", false}, {"self-signed", "example.org", "", "", "", "", false},
		{"other", "", "", "", "", "", false}, {"", "", "65536", "", "", "", false},
	} {
		t.Run(fmt.Sprintf("%s-%s-%s", row.mode, row.domain, row.port), func(t *testing.T) {
			t.Setenv("PLEAT_TLS_MODE", row.mode)
			t.Setenv("PLEAT_PUBLIC_DOMAIN", row.domain)
			t.Setenv("PLEAT_PUBLIC_PORT", row.port)
			t.Setenv("PLEAT_LISTEN_ADDR", row.listen)
			h := &routes{hosts: make(map[string]*registration)}
			cleanup, err := configure(h, nil)
			if !row.valid {
				if err == nil {
					cleanup()
					t.Fatal("invalid configuration accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if h.listenAddr != row.wantAddr || (h.tlsConfig != nil) != (row.domain == "") {
				t.Fatal("incorrect listener", h.listenAddr)
			}
			command := func(args ...string) (int, string) {
				t.Helper()
				transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var dialer net.Dialer
					return dialer.DialContext(ctx, "unix", os.Getenv("PLEAT_ADMIN_SOCKET"))
				}}
				defer transport.CloseIdleConnections()
				body, err := json.Marshal(args)
				if err != nil {
					t.Fatal(err)
				}
				client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
				reply, err := client.Post("http://unix/command", "application/json", bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				defer reply.Body.Close()
				result, err := io.ReadAll(reply.Body)
				if err != nil {
					t.Fatal(err)
				}
				return reply.StatusCode, strings.TrimSpace(string(result))
			}
			status, pin := command("gateway-pin")
			suffix := ""
			if row.domain == "" {
				sum := sha256.Sum256(h.tlsConfig.Certificates[0].Certificate[0])
				if status != 200 || pin != hex.EncodeToString(sum[:]) {
					t.Fatal("pin does not match served leaf")
				}
				suffix = "&gwpin=" + pin
			} else if status != 400 || pin != "gateway-pin is only available in self-signed IP mode" {
				t.Fatal("unexpected gateway-pin result", status, pin)
			}
			status, invite := command("invite", "create")
			pattern := "^" + regexp.QuoteMeta("https://"+row.authority+"/#invite=") + "[A-Za-z0-9_-]{43}" + suffix + "$"
			first, _, _ := strings.Cut(invite, "\n")
			if status != 200 || !regexp.MustCompile(pattern).MatchString(first) {
				t.Fatal("incorrect invite authority, token or fingerprint")
			}
			req := httptest.NewRequest("POST", "/r/ice/host", nil)
			req.Header.Set("X-Real-IP", "192.0.2.15")
			req.RemoteAddr = "198.51.100.2:7890"
			wantIP, tcp := "192.0.2.15", "turns:example.org:5349?transport=tcp"
			if row.domain == "" {
				wantIP, tcp = "198.51.100.2", "turn:203.0.113.5:3478?transport=tcp"
			}
			if h.clientIP(req) != wantIP {
				t.Fatal("incorrect registration source")
			}
			token := strings.Repeat("ef", 32)
			req.Header.Set("Authorization", "Bearer "+token)
			id := digest(token)[:32]
			h.hosts[id] = &registration{}
			h.admission.data.Hosts[id] = hostRecord{Route: id}
			mux := http.NewServeMux()
			h.install(mux)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			var ice struct {
				Servers []struct {
					URLs []string `json:"urls"`
				} `json:"iceServers"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &ice); err != nil {
				t.Fatal(err)
			}
			host := h.turn.(*coturnBroker).host
			if len(ice.Servers) != 2 || !slices.Equal(ice.Servers[0].URLs, []string{"stun:" + host + ":3478"}) ||
				!slices.Equal(ice.Servers[1].URLs, []string{"turn:" + host + ":3478?transport=udp", tcp}) {
				t.Fatal(ice)
			}

		})
	}
}

func TestPinnedHealthcheck(t *testing.T) {
	cert, pin, err := ensureGatewayTLS(t.TempDir(), net.ParseIP("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	h := &routes{tlsConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	mux := http.NewServeMux()
	h.install(mux)
	s := httptest.NewUnstartedServer(mux)
	s.TLS = h.tlsConfig.Clone()
	s.StartTLS()
	defer s.Close()
	h.listenAddr = s.Listener.Addr().String()
	a := admin{h: h, gwpin: pin}
	if err := a.command(&bytes.Buffer{}, []string{"healthcheck"}); err != nil {
		t.Fatal(err)
	}
	a.gwpin = strings.Repeat("00", 32)
	if err := a.command(&bytes.Buffer{}, []string{"healthcheck"}); err == nil {
		t.Fatal("incorrect pin accepted")
	}
}
