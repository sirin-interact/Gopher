// Package manage is the Minecraft server management protocol, JSON-RPC over a WebSocket, as management-server-enabled in
// server.properties turns it on.
package manage

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	stdlog "log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	browserProtocol = "minecraft-v1" // browsers send the secret behind it, because they cannot choose other headers
	maxClients      = 32
	mostWaiting     = 512 // notifications of a client that does not read
	headerTimeout   = 10 * time.Second
	callTimeout     = 30 * time.Second
	maxHeader       = 16 << 10
	warnEvery       = 10 * time.Second
)

// Server answers clients that know the secret.
type Server struct {
	Secret  string
	Origins []string    // of the web pages whose clients may connect
	TLS     *tls.Config // nil for none
	Backend Backend     // nil for one that comes with Start
	Version Version
	// Heartbeat is the number of seconds between two of them before Start, 0 for none. Before 26.2 there are none.
	Heartbeat int
	Warnf     func(format string, args ...any)
	// Final waits until the world is saved for the last time and reports whether it is. Clients stay for that when it is there.
	Final func() bool

	mu      sync.Mutex
	clients map[*client]struct{}
	last    *census // what the clients know, nil without any
	every   time.Duration
	warned  time.Time
	started chan struct{} // closed once there is a Backend
}

type client struct {
	*socket
	outbox chan []byte
	cancel context.CancelFunc
}

// Serve accepts connections until ctx ends. It closes the listener.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	if s.Secret == "" {
		return errors.Join(errors.New("manage: there is no secret"), listener.Close())
	}
	s.mu.Lock()
	s.clients = map[*client]struct{}{}
	s.mu.Unlock()
	if s.every == 0 {
		s.every = watchEvery
	}
	if s.TLS != nil {
		listener = tls.NewListener(listener, s.TLS)
	}
	life, end := context.WithCancel(context.WithoutCancel(ctx)) // the clients still hear that the server stops
	defer end()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var open sync.WaitGroup
	h := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			open.Add(1)
			defer open.Done()
			s.meet(life, w, r)
		}),
		ReadHeaderTimeout: headerTimeout, IdleTimeout: headerTimeout, MaxHeaderBytes: maxHeader,
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){}, ErrorLog: stdlog.New(quiet{}, "", 0),
	}
	go s.watch(ctx)
	defer context.AfterFunc(ctx, func() { _ = h.Close() })()
	err := h.Serve(listener)
	stopped := ctx.Err() != nil
	cancel()
	s.farewell(stopped)
	end()
	open.Wait()
	if stopped {
		return nil
	}
	return fmt.Errorf("manage: %w", err)
}

// Start gives the clients a server that runs and tells them so. Not for the tick goroutine, which has to answer.
func (s *Server) Start(ctx context.Context, b Backend) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ready := s.ready()
	s.Backend = b
	if now, err := s.look(ctx); err == nil && len(s.clients) > 0 {
		s.last = now
	}
	close(ready)
	s.tell([]notice{told("server/started")})
}

// ready needs the lock.
func (s *Server) ready() chan struct{} {
	if s.started == nil {
		if s.started = make(chan struct{}); s.Backend != nil {
			close(s.started)
		}
	}
	return s.started
}

func closed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// await holds up a method until the server has started. Since 26.2 the client has to ask again.
func (s *Server) await(ctx context.Context, name string) error {
	s.mu.Lock()
	ready := s.ready()
	s.mu.Unlock()
	if s.Version.Protocol >= protocol26_2 && !closed(ready) {
		return &failure{badRequest, "Invalid Request", "Method cannot be dispatched pre server initialization: " + name}
	}
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// quiet drops what the web server says about strangers.
type quiet struct{}

func (quiet) Write(p []byte) (int, error) { return len(p), nil }

func (s *Server) knows(secret string) bool {
	return subtle.ConstantTimeCompare([]byte(secret), []byte(s.Secret)) == 1
}

// admits reports whether a client knows the secret, and the protocol that has to be in the answer.
func (s *Server) admits(r *http.Request) (protocol string, ok bool) {
	if secret, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); found {
		return "", s.knows(strings.TrimSpace(secret))
	}
	var offered []string
	for _, line := range r.Header.Values("Sec-WebSocket-Protocol") {
		for word := range strings.SplitSeq(line, ",") {
			offered = append(offered, strings.TrimSpace(word))
		}
	}
	if len(offered) != 2 || offered[0] != browserProtocol {
		return "", false
	}
	return browserProtocol, s.knows(offered[1]) && slices.Contains(s.Origins, r.Header.Get("Origin"))
}

func (s *Server) meet(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	protocol, ok := s.admits(r)
	if !ok {
		s.complain(r.RemoteAddr)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := upgrade(w, r, protocol)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &client{socket: ws, outbox: make(chan []byte, mostWaiting), cancel: cancel}
	if !s.enter(ctx, c) {
		ws.end(nil)
		return
	}
	defer s.leave(c)
	defer context.AfterFunc(ctx, func() { ws.end(nil) })()
	go c.speak(ctx)
	for {
		message, err := ws.next()
		if err != nil {
			ws.end(err)
			return
		}
		if answer := s.answer(ctx, message); answer != nil {
			if err := ws.write(frameText, answer); err != nil {
				ws.end(err)
				return
			}
		}
	}
}

// complain names strangers, but not each of many.
func (s *Server) complain(addr string) {
	s.mu.Lock()
	quiet := time.Since(s.warned) < warnEvery
	if !quiet {
		s.warned = time.Now()
	}
	s.mu.Unlock()
	if !quiet {
		s.Warnf("A program at %s was not let in to manage the server: wrong secret or origin", addr)
	}
}

func (s *Server) enter(ctx context.Context, c *client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.clients) >= maxClients {
		return false
	}
	if len(s.clients) == 0 && closed(s.ready()) {
		now, err := s.look(ctx)
		if err != nil {
			return false
		}
		s.last = now
	}
	s.clients[c] = struct{}{}
	return true
}

func (s *Server) leave(c *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if delete(s.clients, c); len(s.clients) == 0 {
		s.last = nil
	}
}

// speak sends notifications and keeps the connection alive.
func (c *client) speak(ctx context.Context) {
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case message := <-c.outbox:
			err = c.write(frameText, message)
		case <-ping.C:
			err = c.write(framePing, nil)
		}
		if err != nil {
			c.cancel()
			return
		}
	}
}

// The error codes of JSON-RPC 2.0.
const (
	badJSON    = -32700
	badRequest = -32600
	noMethod   = -32601
	badParams  = -32602
	failed     = -32603
)

type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

func (f *failure) Error() string { return f.Message + ": " + f.Data }

func wrong(format string, args ...any) error {
	return &failure{badParams, "Invalid params", fmt.Sprintf(format, args...)}
}

type request struct {
	Method *string         `json:"method"`
	ID     json.RawMessage `json:"id"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *failure        `json:"error,omitempty"`
}

type notice struct {
	Version string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  []any  `json:"params,omitempty"`
}

const rpcVersion = "2.0"

func encode(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil
	}
	return bytes.TrimSpace(b.Bytes())
}

// answer returns nil when a message wants no answer.
func (s *Server) answer(ctx context.Context, message []byte) []byte {
	if message = bytes.TrimSpace(message); len(message) == 0 || message[0] != '[' {
		if r := s.one(ctx, message); r != nil {
			return encode(r)
		}
		return nil
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(message, &parts); err != nil || len(parts) == 0 {
		return encode(s.one(ctx, message))
	}
	var answers []*response
	for _, part := range parts {
		if r := s.one(ctx, part); r != nil {
			answers = append(answers, r)
		}
	}
	if len(answers) == 0 {
		return nil
	}
	return encode(answers)
}

func (s *Server) one(ctx context.Context, message []byte) *response {
	r := &response{Version: rpcVersion, ID: json.RawMessage("null")}
	if !json.Valid(message) {
		r.Error = &failure{badJSON, "Parse error", ""}
		return r
	}
	var q request
	if err := json.Unmarshal(message, &q); err != nil || q.Method == nil || len(q.ID) > 0 && (q.ID[0] == '{' || q.ID[0] == '[') {
		r.Error = &failure{badRequest, "Invalid Request", ""}
		return r
	}
	result, err := s.call(ctx, *q.Method, q.Params)
	if len(q.ID) == 0 { // nobody waits
		return nil
	}
	r.ID = q.ID
	var f *failure
	switch {
	case err == nil:
		r.Result = encode(result)
	case errors.As(err, &f):
		r.Error = f
	default:
		r.Error = &failure{failed, "Internal error", err.Error()}
	}
	return r
}

func (s *Server) call(ctx context.Context, name string, params json.RawMessage) (any, error) {
	if name == discover {
		return s.schema(), nil
	}
	m, ok := methods[name]
	if !ok {
		return nil, &failure{noMethod, "Method not found", "Method not found: " + name}
	}
	arg, err := m.pick(params)
	if err != nil {
		return nil, err
	}
	if err := s.await(ctx, name); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return m.run(ctx, s, arg)
}

// pick finds the only parameter of a method, by its place or by its name.
func (m *method) pick(params json.RawMessage) (json.RawMessage, error) {
	params = bytes.TrimSpace(params)
	if m.param == "" {
		return nil, nil
	}
	switch {
	case len(params) > 0 && params[0] == '[':
		var list []json.RawMessage
		if err := json.Unmarshal(params, &list); err != nil || len(list) != 1 {
			return nil, wrong("%s takes one parameter, %s", m.name, m.param)
		}
		return list[0], nil
	case len(params) > 0 && params[0] == '{':
		var named map[string]json.RawMessage
		if err := json.Unmarshal(params, &named); err != nil {
			return nil, wrong("%v", err)
		}
		if v, ok := named[m.param]; ok {
			return v, nil
		}
	}
	return nil, wrong("%s needs the parameter %s", m.name, m.param)
}
