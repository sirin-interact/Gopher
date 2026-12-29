package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	keysTimeout = 5 * time.Second
	keysEvery   = 24 * time.Hour
	keysAgain   = time.Minute     // after a failure
	keysFresh   = 5 * time.Minute // in which a signature that does not fit is wrong
	keysMax     = 1 << 20
)

// PublicKeys is where Mojang publishes the keys of its services.
const PublicKeys = "https://api.minecraftservices.com/publickeys"

// Keys are the public keys with which the account service vouches for the chat keys of players.
type Keys struct {
	client *http.Client
	from   string
	file   string
	warnf  func(string, ...any)

	known atomic.Pointer[[]*rsa.PublicKey]
	turn  chan struct{} // held by who asks the service
	last  time.Time     // of the last attempt
	fault error         // of that attempt
}

var _ port.Notary = (*Keys)(nil)

// NewKeys begins with the keys that an earlier start has left in the file.
func NewKeys(client *http.Client, from, file string, warnf func(string, ...any)) *Keys {
	k := &Keys{client: client, from: from, file: file, warnf: warnf, turn: make(chan struct{}, 1)}
	b, err := os.ReadFile(file)
	if err == nil {
		err = k.adopt(b)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		warnf("The kept keys of the account service are of no use: %v", err)
	}
	return k
}

type published struct {
	Keys []publishedKey `json:"playerCertificateKeys"`
}

type publishedKey struct {
	Key []byte `json:"publicKey"`
}

func (k *Keys) adopt(b []byte) error {
	var p published
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var list []*rsa.PublicKey
	for _, x := range p.Keys {
		key, err := x509.ParsePKIXPublicKey(x.Key)
		if err != nil {
			return err
		}
		if key, ok := key.(*rsa.PublicKey); ok {
			list = append(list, key)
		}
	}
	if len(list) == 0 {
		return errors.New("no key for players")
	}
	k.known.Store(&list)
	return nil
}

func (k *Keys) Ready() bool { return k.known.Load() != nil }

// Keep asks for the keys now and then until ctx ends.
func (k *Keys) Keep(ctx context.Context) {
	for failed := false; ; {
		wait := keysEvery
		err := k.renew(ctx, 0)
		if err != nil {
			wait = keysAgain
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil && !failed && !k.Ready() {
			k.warnf("Clients say that chat cannot be verified, until the account service sends its keys: %v", err)
		}
		failed = err != nil
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Await waits for the first keys, but not longer than a request takes.
func (k *Keys) Await(ctx context.Context) {
	if !k.Ready() {
		_ = k.renew(ctx, keysFresh)
	}
}

// renew asks the service, unless somebody else has done that a moment ago.
func (k *Keys) renew(ctx context.Context, fresh time.Duration) error {
	select {
	case k.turn <- struct{}{}:
		defer func() { <-k.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if k.fault != nil {
		fresh = min(fresh, keysAgain)
	}
	if !k.last.IsZero() && time.Since(k.last) < fresh {
		return k.fault
	}
	k.fault = k.fetch(ctx)
	k.last = time.Now()
	return k.fault
}

func (k *Keys) fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, keysTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, k.from, nil)
	if err != nil {
		return err
	}
	reply, err := k.client.Do(request)
	if err != nil {
		return err
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusOK {
		return errors.New("status " + reply.Status)
	}
	b, err := io.ReadAll(io.LimitReader(reply.Body, keysMax))
	if err != nil {
		return err
	}
	if err := k.adopt(b); err != nil {
		return err
	}
	if err := k.save(b); err != nil {
		k.warnf("The keys of the account service are not kept for the next start: %v", err)
	}
	return nil
}

func (k *Keys) save(b []byte) error {
	if err := os.MkdirAll(filepath.Dir(k.file), 0o755); err != nil {
		return err
	}
	part := k.file + ".new"
	if err := os.WriteFile(part, b, 0o644); err != nil {
		return err
	}
	return os.Rename(part, k.file)
}

func (k *Keys) Vouches(ctx context.Context, claim, signature []byte) error {
	sum := sha1.Sum(claim)
	fits := func() bool {
		if list := k.known.Load(); list != nil {
			for _, key := range *list {
				if rsa.VerifyPKCS1v15(key, crypto.SHA1, sum[:], signature) == nil {
					return true
				}
			}
		}
		return false
	}
	if fits() {
		return nil
	}
	if err := k.renew(ctx, keysFresh); err != nil {
		return fmt.Errorf("the account service does not send its keys: %w", err)
	}
	if !fits() {
		return port.ErrForged
	}
	return nil
}
