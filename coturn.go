package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type turnAccount struct {
	Username   string `json:"username"`
	Credential string `json:"credential"`
}

func iceResponse(a turnAccount, ttl int64, exp int64, stun, turn []string) map[string]any {
	return map[string]any{"username": a.Username, "credential": a.Credential, "ttl": ttl, "expiresAt": exp,
		"iceServers": []map[string]any{{"urls": stun}, {"urls": turn, "username": a.Username, "credential": a.Credential}}}
}

type quota struct {
	tokens  float64
	updated time.Time
	devices map[string]time.Time
}
type coturnBroker struct {
	tlsEnabled bool
	host       string
	secret     []byte
	ttl        int64
	mu         sync.Mutex
	quotas     map[string]*quota
}

func (c *coturnBroker) provider(string) string { return "coturn" }
func (c *coturnBroker) account(exp int64, scope string) turnAccount {
	user := fmt.Sprintf("%d:%s", exp, scope)
	mac := hmac.New(sha1.New, c.secret)
	mac.Write([]byte(user))
	return turnAccount{user, base64.StdEncoding.EncodeToString(mac.Sum(nil))}
}
func (c *coturnBroker) allow(id, device string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, q := range c.quotas {
		if now.Sub(q.updated) >= 10*time.Minute {
			delete(c.quotas, key)
		}
	}
	q := c.quotas[id]
	if q == nil {
		q = &quota{32, now, make(map[string]time.Time)}
		c.quotas[id] = q
	}
	q.tokens = min(32, q.tokens+now.Sub(q.updated).Seconds()/6)
	q.updated = now
	for k, t := range q.devices {
		if now.Sub(t) >= 10*time.Minute {
			delete(q.devices, k)
		}
	}
	if _, seen := q.devices[device]; q.tokens < 1 || (!seen && len(q.devices) >= 32) {
		return false
	}
	q.tokens--
	q.devices[device] = now
	return true
}
func (c *coturnBroker) issue(w http.ResponseWriter, r *http.Request, id, device string) {
	now := time.Now()
	if !c.allow(id, device, now) {
		http.Error(w, "quota exceeded", 429)
		return
	}
	exp := now.Unix() + c.ttl
	a := c.account(exp, id[:16]+"."+device)
	w.Header().Set("Content-Type", "application/json")
	stun := []string{"stun:" + c.host + ":3478"}
	tcp := "turn:" + c.host + ":3478?transport=tcp"
	if c.tlsEnabled {
		tcp = "turns:" + c.host + ":5349?transport=tcp"
	}
	turn := []string{"turn:" + c.host + ":3478?transport=udp", tcp}
	json.NewEncoder(w).Encode(iceResponse(a, c.ttl, exp, stun, turn))
}
