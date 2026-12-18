package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultAddr = "0.0.0.0:39876"

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func voiceEligible(string) bool { return false }
func (h *routes) installMode(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", serveJoinPage)
	mux.HandleFunc("GET /join", serveJoinPage)
	mux.HandleFunc("GET /join/", serveJoinPage)
	if h.admission != nil {
		mux.HandleFunc("POST /r/enroll", h.enroll)
	}
}

func configure(h *routes, args []string) (func(), error) {
	path := setting("PLEAT_STATE_FILE", "/var/lib/pleat-routed/state.json")
	sock := setting("PLEAT_ADMIN_SOCKET", "/var/lib/pleat-routed/admin.sock")
	if len(args) > 0 {
		if handled, err := remoteCommand(sock, args); handled {
			return nil, err
		}
	}
	domain := strings.ToLower(os.Getenv("PLEAT_PUBLIC_DOMAIN"))
	publicIP := net.ParseIP(os.Getenv("PLEAT_PUBLIC_IP")).To4()
	if publicIP == nil {
		return nil, errors.New("set PLEAT_PUBLIC_IP to the relay IPv4 address")
	}
	mode := os.Getenv("PLEAT_TLS_MODE")
	if mode != "" && mode != "self-signed" && mode != "external" {
		return nil, errors.New("PLEAT_TLS_MODE must be external or self-signed")
	}
	selfSigned := mode == "self-signed" || (mode == "" && domain == "")
	if selfSigned {
		if domain != "" {
			return nil, errors.New("PLEAT_PUBLIC_DOMAIN must be empty in self-signed IP mode")
		}
		port, err := strconv.Atoi(setting("PLEAT_PUBLIC_PORT", "8443"))
		if err != nil || port < 1 || port > 65535 {
			return nil, errors.New("invalid PLEAT_PUBLIC_PORT")
		}
		domain = publicIP.String()
		if port != 443 {
			domain = net.JoinHostPort(domain, strconv.Itoa(port))
		}
		h.listenAddr = setting("PLEAT_LISTEN_ADDR", net.JoinHostPort("0.0.0.0", strconv.Itoa(port)))
	}
	u, err := url.Parse("https://" + domain)
	if err != nil || u.User != nil || u.Host != domain || strings.HasSuffix(domain, ":") || !domainName.MatchString(u.Hostname()) {
		return nil, errors.New("invalid PLEAT_PUBLIC_DOMAIN")
	}
	if p := u.Port(); p != "" {
		v, err := strconv.Atoi(p)
		if err != nil || v < 1 || v > 65535 {
			return nil, errors.New("invalid gateway port")
		}
	}
	ttl, err := strconv.ParseInt(setting("PLEAT_TURN_TTL", "7200"), 10, 64)
	if err != nil || ttl < 60 || ttl > 86400 {
		return nil, errors.New("PLEAT_TURN_TTL must be 60..86400")
	}
	secret, err := os.ReadFile(setting("PLEAT_TURN_SECRET_FILE", "/run/secrets/turn_secret"))
	if err != nil {
		return nil, err
	}
	secret = bytes.TrimSpace(secret)
	if raw, err := hex.DecodeString(string(secret)); err != nil || len(raw) != 32 {
		return nil, errors.New("turn_secret must contain 32 hex-encoded bytes")
	}
	c := &coturnBroker{host: u.Hostname(), tlsEnabled: !selfSigned, secret: secret, ttl: ttl, quotas: make(map[string]*quota)}
	h.turn = c
	store, err := openStore(path)
	if err != nil {
		return nil, err
	}
	h.admission = store
	a := admin{h: h, domain: domain, turn: c}
	if selfSigned {
		cert, pin, err := ensureGatewayTLS(filepath.Dir(path), publicIP)
		if err != nil {
			store.lock.Close()
			return nil, err
		}
		a.gwpin = pin
		h.tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}}
		if len(args) == 0 {
			log.Printf("self-signed TLS gateway ready addr=%s gwpin=%s", h.listenAddr, pin)
		}
	}
	if len(args) > 0 {
		defer store.lock.Close()
		return nil, a.command(os.Stdout, args)
	}
	if info, err := os.Lstat(sock); err == nil && info.Mode()&os.ModeSocket != 0 {
		os.Remove(sock)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		store.lock.Close()
		return nil, err
	}
	if err = os.Chmod(sock, 0600); err != nil {
		ln.Close()
		store.lock.Close()
		return nil, err
	}
	server := http.Server{Handler: &a, ReadHeaderTimeout: 5 * time.Second}
	go server.Serve(ln)
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(ctx)
		h.Lock()
		defer h.Unlock()
		store.lock.Close()
	}, nil
}

// The state lock serializes certificate creation with offline administrative commands.
func ensureGatewayTLS(dir string, ip net.IP) (tls.Certificate, string, error) {
	crt, key := filepath.Join(dir, "gateway-tls.crt"), filepath.Join(dir, "gateway-tls.key")
	_, crtErr := os.Lstat(crt)
	_, keyErr := os.Lstat(key)
	var empty tls.Certificate
	if errors.Is(crtErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return empty, "", err
		}
		limit := new(big.Int).Lsh(big.NewInt(1), 128)
		serial, err := rand.Int(rand.Reader, limit.Sub(limit, big.NewInt(1)))
		if err != nil {
			return empty, "", err
		}
		now := time.Now()
		leaf := &x509.Certificate{
			SerialNumber:          serial.Add(serial, big.NewInt(1)),
			Subject:               pkix.Name{CommonName: ip.String()},
			NotBefore:             now.Add(-24 * time.Hour),
			NotAfter:              now.AddDate(10, 0, 0),
			KeyUsage:              x509.KeyUsageDigitalSignature,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			BasicConstraintsValid: true,
			IPAddresses:           []net.IP{ip},
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &private.PublicKey, private)
		if err != nil {
			return empty, "", err
		}
		keyDER, err := x509.MarshalECPrivateKey(private)
		if err != nil {
			return empty, "", err
		}
		if err := writePEM(key, "EC PRIVATE KEY", keyDER); err != nil {
			return empty, "", err
		}
		if err := writePEM(crt, "CERTIFICATE", der); err != nil {
			return empty, "", err
		}
	} else if crtErr != nil || keyErr != nil {
		return empty, "", errors.New("incomplete or inaccessible gateway-tls.{crt,key}; restore the certificate pair")
	}
	cert, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		return empty, "", err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return empty, "", err
	}
	if !time.Now().Before(leaf.NotAfter) || !slices.ContainsFunc(leaf.IPAddresses, ip.Equal) {
		return empty, "", errors.New("gateway certificate expired or IP changed; remove gateway-tls.{crt,key}, restart and reissue invitations")
	}
	sum := sha256.Sum256(leaf.Raw)
	return cert, hex.EncodeToString(sum[:]), nil
}

func writePEM(path, kind string, der []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tls-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		err = pem.Encode(f, &pem.Block{Type: kind, Bytes: der})
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
