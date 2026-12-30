package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
)

// notary is an account service that can change its key.
type notary struct {
	*httptest.Server
	key   *rsa.PrivateKey
	asked atomic.Int32
	down  atomic.Bool
}

func newNotary(t *testing.T) *notary {
	n := &notary{}
	n.renew(t)
	n.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.asked.Add(1)
		if n.down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		b, _ := x509.MarshalPKIXPublicKey(&n.key.PublicKey)
		json.NewEncoder(w).Encode(map[string]any{"playerCertificateKeys": []map[string]any{{"publicKey": b}}, "other": 1})
	}))
	t.Cleanup(n.Close)
	return n
}

func (n *notary) renew(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	n.key = key
}

func (n *notary) sign(claim string) []byte {
	sum := sha1.Sum([]byte(claim))
	b, _ := rsa.SignPKCS1v15(nil, n.key, crypto.SHA1, sum[:])
	return b
}

func (n *notary) keys(t *testing.T, file string) *Keys {
	return NewKeys(&Directory{Client: n.Client(), Elsewhere: Elsewhere{Services: n.URL}}, file, t.Logf)
}

func TestKeys(t *testing.T) {
	n, file, ctx := newNotary(t), filepath.Join(t.TempDir(), "own", "keys.json"), t.Context()
	k := n.keys(t, file)
	if k.Ready() {
		t.Fatal("ready without a key")
	}
	k.Await(ctx)
	if !k.Ready() || k.Vouches(ctx, []byte("a"), n.sign("a")) != nil {
		t.Fatal("the key of the service is not used")
	}
	if err := k.Vouches(ctx, []byte("a"), n.sign("b")); !errors.Is(err, port.ErrForged) {
		t.Errorf("a wrong signature: %v", err)
	}
	if n := n.asked.Load(); n != 1 {
		t.Errorf("the service was asked %d times", n)
	}

	// The next start has no network, and the service has a new key meanwhile.
	old := n.sign("a")
	n.down.Store(true)
	k = n.keys(t, file)
	if !k.Ready() || k.Vouches(ctx, []byte("a"), old) != nil {
		t.Fatal("the keys were not kept")
	}
	n.renew(t)
	if err := k.Vouches(ctx, []byte("a"), n.sign("a")); err == nil || errors.Is(err, port.ErrForged) {
		t.Errorf("nobody can know whether this is right, but: %v", err)
	}
	asked := n.asked.Load()
	if k.Vouches(ctx, []byte("a"), n.sign("a")) == nil || n.asked.Load() != asked {
		t.Error("everybody has to wait for a service that is down")
	}
	n.down.Store(false)
	k.last = k.last.Add(-keysAgain)
	if err := k.Vouches(ctx, []byte("a"), n.sign("a")); err != nil {
		t.Errorf("the new key: %v", err)
	}
	if err := k.Vouches(ctx, []byte("a"), old); !errors.Is(err, port.ErrForged) {
		t.Errorf("the old key: %v", err)
	}
}

func TestSlowKeys(t *testing.T) {
	stuck := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stuck }))
	defer s.Close()
	defer close(stuck)
	k := NewKeys(&Directory{Client: s.Client(), Elsewhere: Elsewhere{Services: s.URL}}, filepath.Join(t.TempDir(), "keys.json"), t.Logf)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	go k.Await(t.Context())
	if err := k.Vouches(ctx, nil, nil); err == nil || errors.Is(err, port.ErrForged) {
		t.Error(err)
	}
}

func TestBrokenKeys(t *testing.T) {
	file := filepath.Join(t.TempDir(), "keys.json")
	for _, content := range []string{"", "{}", `{"playerCertificateKeys":[{"publicKey":"AAAA"}]}`, `{"playerCertificateKeys":[]}`} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		warned := false
		if k := NewKeys(&Directory{}, file, func(string, ...any) { warned = true }); k.Ready() || !warned {
			t.Errorf("%q was accepted", content)
		}
	}
}
