// Package session stands in for Mojang's session service, so that bots can join servers in online mode without accounts.
package session

import (
	"bytes"
	"context"
	"crypto/md5"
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
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	joinPath      = "/session/minecraft/join"
	hasJoinedPath = "/session/minecraft/hasJoined"

	maxBody = 1 << 16
	timeout = 10 * time.Second
)

// Service knows every bot that asked for an account.
type Service struct {
	server http.Server
	url    string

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
	return &client.Account{ID: id, Join: func(ctx context.Context, serverID string) error { return s.announce(ctx, token, p.ID, serverID) }}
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
