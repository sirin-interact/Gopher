// Package session stands in for Mojang's session service, so that bots can join servers in online mode without accounts.
package session

import (
	"bytes"
	"context"
	"crypto"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	joinPath      = "/session/minecraft/join"
	hasJoinedPath = "/session/minecraft/hasJoined"
	keysPath      = "/publickeys"

	maxBody = 1 << 16
	timeout = 10 * time.Second
)

// Service knows every bot that asked for an account.
type Service struct {
	server http.Server
	url    string
	hidden atomic.Bool

	mu     sync.Mutex
	tokens map[string]profile // by access token
	joined map[string]profile // by the id of the server that the player is about to join
}

type profile struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Properties []property `json:"properties"`
}

type property struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Signature string `json:"signature"`
}

// Start serves on addr, such as "127.0.0.1:0".
func Start(addr string) (*Service, error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("session service: %w", err)
	}
	s := &Service{url: "http://" + l.Addr().String(), tokens: map[string]profile{}, joined: map[string]profile{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+joinPath, s.join)
	mux.HandleFunc("GET "+hasJoinedPath, s.hasJoined)
	mux.HandleFunc("GET "+keysPath, s.keys)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "{}") }) // for authlib-injector
	mux.HandleFunc("GET /sessionserver"+hasJoinedPath, s.hasJoined)
	s.server = http.Server{Handler: mux, ReadHeaderTimeout: timeout}
	go s.server.Serve(l)
	return s, nil
}

// URL is the address that replaces Mojang's.
func (s *Service) URL() string { return s.url }

func (s *Service) Close() error { return s.server.Close() }

// Client returns an HTTP client for the server: it sends every request here, whatever host it is meant for.
func (s *Service) Client() *http.Client {
	return &http.Client{Timeout: timeout, Transport: redirect(s.url)}
}

type redirect string

func (to redirect) RoundTrip(r *http.Request) (*http.Response, error) {
	scheme, host, _ := strings.Cut(string(to), "://")
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host, r.Host = scheme, host, ""
	return http.DefaultTransport.RoundTrip(r)
}

// Account creates the account of a player.
func (s *Service) Account(name string) *client.Account {
	id := md5.Sum([]byte("bot account:" + name))
	id[6], id[8] = id[6]&0x0F|0x40, id[8]&0x3F|0x80
	p := profile{ID: hex.EncodeToString(id[:]), Name: name, Properties: []property{{
		Name: "textures", Value: base64.StdEncoding.EncodeToString([]byte(`{"profileName":"` + name + `","textures":{}}`)), Signature: "bm90IHNpZ25lZA==",
	}}}
	token := "token of " + name
	s.mu.Lock()
	s.tokens[token] = p
	s.mu.Unlock()
	return &client.Account{ID: id, Join: func(ctx context.Context, serverID string) error { return s.announce(ctx, token, p.ID, serverID) },
		Vouch: vouch, Trust: trust}
}

// ownKey vouches for the chat keys of players.
var ownKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic("session service: " + err.Error())
	}
	return key
})

func vouch(claim []byte) []byte {
	sum := sha1.Sum(claim)
	b, err := rsa.SignPKCS1v15(nil, ownKey(), crypto.SHA1, sum[:])
	if err != nil {
		panic("session service: " + err.Error())
	}
	return b
}

func trust(claim, signature []byte) error {
	sum := sha1.Sum(claim)
	return rsa.VerifyPKCS1v15(&ownKey().PublicKey, crypto.SHA1, sum[:], signature)
}

// PublicKey is that of the service, as DER.
func PublicKey() []byte {
	b, err := x509.MarshalPKIXPublicKey(&ownKey().PublicKey)
	if err != nil {
		panic("session service: " + err.Error())
	}
	return b
}

// Hide lets the service refuse to tell its public key, or tell it again.
func (s *Service) Hide(hidden bool) { s.hidden.Store(hidden) }

func (s *Service) keys(w http.ResponseWriter, _ *http.Request) {
	if s.hidden.Load() {
		http.Error(w, "not now", http.StatusServiceUnavailable)
		return
	}
	list := []map[string][]byte{{"publicKey": PublicKey()}}
	json.NewEncoder(w).Encode(map[string]any{"profilePropertyKeys": list, "playerCertificateKeys": list})
}

type joinRequest struct {
	AccessToken     string `json:"accessToken"`
	SelectedProfile string `json:"selectedProfile"`
	ServerID        string `json:"serverId"`
}

// announce is what a client does before it answers the key of a server.
func (s *Service) announce(ctx context.Context, token, id, serverID string) error {
	body, err := json.Marshal(joinRequest{token, id, serverID})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+joinPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return errors.New(response.Status)
	}
	return nil
}

func (s *Service) join(w http.ResponseWriter, r *http.Request) {
	var j joinRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&j); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.tokens[j.AccessToken]
	if !ok || p.ID != j.SelectedProfile {
		http.Error(w, "invalid token", http.StatusForbidden)
		return
	}
	s.joined[j.ServerID] = p
	w.WriteHeader(http.StatusNoContent)
}

// hasJoined answers each successful join once.
func (s *Service) hasJoined(w http.ResponseWriter, r *http.Request) {
	serverID := r.URL.Query().Get("serverId")
	s.mu.Lock()
	p, ok := s.joined[serverID]
	delete(s.joined, serverID)
	s.mu.Unlock()
	if !ok || !strings.EqualFold(p.Name, r.URL.Query().Get("username")) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(p)
}
