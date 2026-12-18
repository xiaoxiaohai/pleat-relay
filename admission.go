package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf8"
)

type inviteRecord struct {
	ID      string    `json:"id"`
	Digest  string    `json:"tokenSha256"`
	Label   string    `json:"label"`
	Created time.Time `json:"createdAt"`
	Expires time.Time `json:"expiresAt"`
}
type hostRecord struct {
	Route     string    `json:"routeId"`
	Label     string    `json:"label"`
	Enrolled  time.Time `json:"enrolledAt"`
	LastSeen  time.Time `json:"lastSeenAt"`
	IP        string    `json:"lastIp"`
	Revoked   bool      `json:"revoked"`
	RevokedAt string    `json:"revokedAt"`
}
type state struct {
	Version int                   `json:"schemaVersion"`
	Invites []inviteRecord        `json:"invites"`
	Hosts   map[string]hostRecord `json:"hosts"`
}
type admissionStore struct {
	path string
	lock *os.File
	data state // Protected by the routes mutex and one process-lifetime flock.
}

func openStore(path string) (*admissionStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("state in use: %w", err)
	}
	a := &admissionStore{path: path, lock: f}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		err = a.commit(state{1, []inviteRecord{}, make(map[string]hostRecord)})
	} else if err == nil {
		err = json.Unmarshal(raw, &a.data)
		if a.data.Version != 1 || a.data.Hosts == nil || a.data.Invites == nil {
			err = errors.New("invalid state schema")
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return a, nil
}
func (a *admissionStore) next() state {
	return state{1, slices.Clone(a.data.Invites), maps.Clone(a.data.Hosts)}
}
func (a *admissionStore) commit(s state) error {
	f, err := os.CreateTemp(filepath.Dir(a.path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(s); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), a.path); err == nil {
		a.data = s
	}
	return err
}
func validLabel(s string) bool {
	return utf8.RuneCountInString(s) <= 64 && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (a *admissionStore) invite(ttl time.Duration, label string, now time.Time) (string, time.Time, error) {
	if ttl < time.Minute || ttl > 24*time.Hour || !validLabel(label) {
		return "", time.Time{}, errors.New("invalid TTL or label")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	hash := digest(token)
	exp := now.Add(ttl)
	s := a.next()
	s.Invites = slices.DeleteFunc(s.Invites, func(i inviteRecord) bool { return !now.Before(i.Expires) })
	s.Invites = append(s.Invites, inviteRecord{"inv_" + hash[:8], hash, label, now, exp})
	return token, exp, a.commit(s)
}
func (a *admissionStore) enroll(id, token, label, ip string, now time.Time) (bool, error) {
	if host, ok := a.data.Hosts[id]; ok && !host.Revoked {
		return true, nil
	}
	hash := digest(token)
	for i, invite := range a.data.Invites {
		if subtle.ConstantTimeCompare([]byte(invite.Digest), []byte(hash)) == 1 && now.Before(invite.Expires) {
			s := a.next()
			s.Invites = slices.Delete(s.Invites, i, i+1)
			if label == "" {
				label = invite.Label
			}
			s.Hosts[id] = hostRecord{Route: id, Label: label, Enrolled: now, LastSeen: now, IP: ip}
			return true, a.commit(s)
		}
	}
	return false, nil
}
func (a *admissionStore) seen(id, ip string, t time.Time) error {
	s := a.next()
	record := s.Hosts[id]
	record.LastSeen = t
	record.IP = ip
	s.Hosts[id] = record
	return a.commit(s)
}
func (h *routes) enroll(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := identity(r)
	if !ok {
		http.Error(w, "invalid identity", 401)
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if err != nil || (len(raw) > 0 && json.Unmarshal(raw, &body) != nil) || !validLabel(body.Label) {
		http.Error(w, "invalid label", 400)
		return
	}
	h.Lock()
	defer h.Unlock()
	ok, err = h.admission.enroll(id, r.Header.Get("X-Pleat-Invite"), body.Label, h.clientIP(r), time.Now().UTC())
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		http.Error(w, "state unavailable", 503)
		return
	}
	if !ok {
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid_or_expired_invite"})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"route": id})
}
func (h *routes) revoke(id string) error {
	s := h.admission.next()
	rec, ok := s.Hosts[id]
	if !ok {
		return errors.New("unknown route")
	}
	rec.Revoked = true
	rec.RevokedAt = time.Now().UTC().Format(time.RFC3339)
	s.Hosts[id] = rec
	if err := h.admission.commit(s); err != nil {
		return err
	}
	if reg := h.hosts[id]; reg != nil {
		reg.disconnect()
	}
	return nil
}

type admin struct {
	h      *routes
	domain string
	gwpin  string
	turn   *coturnBroker
}
type hostStatus struct {
	hostRecord
	Status    string `json:"status"`
	Streams   int    `json:"activeStreams"`
	Connected string `json:"connectedAt"`
	Bytes     int64  `json:"signalBytes"`
}

func (a *admin) command(out io.Writer, args []string) error {
	h := a.h
	if len(args) == 1 && args[0] == "healthcheck" {
		return a.healthcheck()
	}
	h.Lock()
	defer h.Unlock()
	flags := flag.NewFlagSet("routed", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	now := time.Now().UTC()
	switch {
	case len(args) == 1 && args[0] == "gateway-pin":
		if a.gwpin == "" {
			return errors.New("gateway-pin is only available in self-signed IP mode")
		}
		_, err := fmt.Fprintln(out, a.gwpin)
		return err
	case len(args) >= 2 && args[0] == "invite" && args[1] == "create":
		ttl := flags.Duration("ttl", 15*time.Minute, "")
		label := flags.String("label", "", "")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("unexpected argument")
		}
		token, exp, err := h.admission.invite(*ttl, *label, now)
		if err != nil {
			return err
		}
		invite := "https://" + a.domain + "/#invite=" + token
		if a.gwpin != "" {
			invite += "&gwpin=" + a.gwpin
		}
		payload := url.QueryEscape(invite)
		browserJoin := invite
		if a.gwpin != "" {
			browserJoin = "https://pleatdesk.com/join#" + payload
		}
		_, err = fmt.Fprintf(out, "%s\nexpiresAt %s\nbrowserJoin %s\nappLink pleat://join#%s\n",
			invite, exp.Format(time.RFC3339), browserJoin, payload)
		return err
	case len(args) >= 2 && args[0] == "host" && args[1] == "list":
		asJSON := flags.Bool("json", false, "")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("unexpected argument")
		}
		rows := []hostStatus{}
		for _, id := range slices.Sorted(maps.Keys(h.admission.data.Hosts)) {
			rec := h.admission.data.Hosts[id]
			row := hostStatus{hostRecord: rec, Status: "offline"}
			if reg := h.hosts[id]; reg != nil {
				row.Streams = reg.count
				row.Bytes = reg.bytes.Load()
				if !reg.offline {
					row.Status = "online"
					row.Connected = reg.connected.Format(time.RFC3339)
				}
			}
			if rec.Revoked {
				row.Status = "revoked"
			}
			rows = append(rows, row)
		}
		if *asJSON {
			return json.NewEncoder(out).Encode(rows)
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ROUTE_ID\tLABEL\tSTATUS\tACTIVE_STREAMS\tLAST_IP\tCONNECTED_AT\tLAST_SEEN_AT\tSIGNAL_BYTES")
		for _, r := range rows {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\t%s\t%d\n", r.Route, r.Label, r.Status, r.Streams, r.IP, r.Connected, r.LastSeen.Format(time.RFC3339), r.Bytes)
		}
		return tw.Flush()
	case len(args) == 3 && args[0] == "host" && args[1] == "revoke" && routeID.MatchString(args[2]):
		return h.revoke(args[2])
	case len(args) >= 1 && args[0] == "turn-probe-cred":
		ttl := flags.Duration("ttl", 120*time.Second, "")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *ttl < time.Second || *ttl > 120*time.Second {
			return errors.New("probe TTL must be 1s..120s")
		}
		return json.NewEncoder(out).Encode(a.turn.account(now.Add(*ttl).Unix(), "selfcheck"))
	}
	return errors.New("expected gateway-pin, healthcheck, invite create, host list, host revoke or turn-probe-cred")
}

func (a *admin) healthcheck() error {
	a.h.Lock()
	addr := a.h.listenAddr
	a.h.Unlock()
	if addr == "" {
		addr = setting("PLEAT_LISTEN_ADDR", defaultAddr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if host == "::" {
		host = "::1"
	}
	scheme := "http"
	transport := &http.Transport{}
	if a.gwpin != "" {
		scheme = "https"
		pin, err := hex.DecodeString(a.gwpin)
		if err != nil {
			return err
		}
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12,
			InsecureSkipVerify: true, // The persisted leaf fingerprint is the trust anchor.
			VerifyConnection: func(state tls.ConnectionState) error {
				actual := sha256.Sum256(state.PeerCertificates[0].Raw)
				if subtle.ConstantTimeCompare(actual[:], pin) != 1 {
					return errors.New("gateway fingerprint mismatch")
				}
				return nil
			}}
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(scheme + "://" + net.JoinHostPort(host, port) + "/r/health")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("gateway health: %s", response.Status)
	}
	return nil
}

func (a *admin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var args []string
	if r.Method != "POST" || r.URL.Path != "/command" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&args) != nil {
		http.Error(w, "bad command", 400)
		return
	}
	var out bytes.Buffer
	if err := a.command(&out, args); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	out.WriteTo(w)
}
func remoteCommand(socket string, args []string) (bool, error) {
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	defer conn.Close()
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return conn, nil }}
	defer transport.CloseIdleConnections()
	body, _ := json.Marshal(args)
	client := http.Client{Transport: transport, Timeout: 10 * time.Second}
	resp, err := client.Post("http://unix/command", "application/json", bytes.NewReader(body))
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return true, errors.New(strings.TrimSpace(string(msg)))
	}
	_, err = io.Copy(os.Stdout, resp.Body)
	return true, err
}
