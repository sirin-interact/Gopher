package auth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	discoveryPath = "/minecraft/client"
	directoryMax  = 1 << 20
	apiLocation   = "X-Authlib-Injector-API-Location"
)

// Services are the addresses of those who know the accounts of players.
type Services struct {
	Joined string // whether a player has logged in
	Keys   string // the public keys of the service
	Name   string // finds the account of a name, which comes at the end
	Names  string // finds the accounts of a list of names, and is asked instead of Name if there is one
}

var mojang = Services{
	Joined: "https://sessionserver.mojang.com/session/minecraft/hasJoined",
	Keys:   "https://api.minecraftservices.com/publickeys",
	Name:   "https://api.minecraftservices.com/minecraft/profile/lookup/name/",
}

// Elsewhere says who has the accounts instead of Mojang. What is empty stays with Mojang.
type Elsewhere struct {
	Session, Services, Profiles string // hosts with the paths of Mojang
	Discovery                   string // a document that names all addresses
	Agent                       string // the root that the agent authlib-injector gets
}

// Checks reports whether the service publishes keys that belong to its accounts, so that chat can be signed.
func (e Elsewhere) Checks() bool {
	return e.Agent == "" && (e.Session == "" || e.Services != "" || e.Discovery != "")
}

func (e Elsewhere) String() string {
	return cmp.Or(e.Agent, e.Discovery, e.Session, e.Services, e.Profiles)
}

// Directory finds the addresses of the account service.
type Directory struct {
	Client    *http.Client
	Elsewhere Elsewhere

	once  sync.Once
	turn  chan struct{} // held by who asks
	known atomic.Pointer[Services]
}

// Services may have to ask somebody the first time.
func (d *Directory) Services(ctx context.Context) (Services, error) {
	d.once.Do(func() { d.turn = make(chan struct{}, 1) })
	if s := d.known.Load(); s != nil {
		return *s, nil
	}
	select {
	case d.turn <- struct{}{}:
		defer func() { <-d.turn }()
	case <-ctx.Done():
		return Services{}, ctx.Err()
	}
	if s := d.known.Load(); s != nil {
		return *s, nil
	}
	s, e := mojang, d.Elsewhere
	switch {
	case e.Agent != "":
		root, err := d.root(ctx, e.Agent)
		if err != nil {
			return s, fmt.Errorf("%s: %w", e.Agent, err)
		}
		s = Services{Joined: root + "/sessionserver/session/minecraft/hasJoined", Names: root + "/api/profiles/minecraft"}
	case e.Discovery != "":
		if err := d.discover(ctx, e.Discovery, &s); err != nil {
			return s, fmt.Errorf("%s: %w", e.Discovery, err)
		}
	}
	if e.Session != "" {
		s.Joined = trimmed(e.Session) + "/session/minecraft/hasJoined"
	}
	if e.Services != "" {
		s.Keys, s.Name = trimmed(e.Services)+"/publickeys", trimmed(e.Services)+"/minecraft/profile/lookup/name/"
	}
	if e.Profiles != "" {
		s.Names = trimmed(e.Profiles) + "/profiles/minecraft"
	}
	d.known.Store(&s)
	return s, nil
}

func trimmed(address string) string {
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	return strings.TrimRight(address, "/")
}

func (d *Directory) get(ctx context.Context, address string) (*http.Response, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	reply, err := d.Client.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusOK {
		return nil, nil, errors.New("status " + reply.Status)
	}
	b, err := io.ReadAll(io.LimitReader(reply.Body, directoryMax))
	return reply, b, err
}

// root follows the page that somebody may have named instead of the interface.
func (d *Directory) root(ctx context.Context, address string) (string, error) {
	reply, _, err := d.get(ctx, trimmed(address))
	if err != nil {
		return "", err
	}
	at := reply.Request.URL
	if location := reply.Header.Get(apiLocation); location != "" {
		if at, err = at.Parse(location); err != nil {
			return "", err
		}
	}
	return strings.TrimRight(at.String(), "/"), nil
}

func (d *Directory) discover(ctx context.Context, address string, s *Services) error {
	address = trimmed(address)
	if u, err := url.Parse(address); err != nil {
		return err
	} else if u.Path == "" {
		address += discoveryPath
	}
	_, b, err := d.get(ctx, address)
	if err != nil {
		return err
	}
	var document struct {
		Discovery map[string]struct {
			Endpoints map[string]struct{ URI string }
		}
	}
	if err := json.Unmarshal(b, &document); err != nil {
		return err
	}
	find := func(service, endpoint string) string { return document.Discovery[service].Endpoints[endpoint].URI }
	if s.Joined = find("session", "verify"); s.Joined == "" {
		return errors.New("it does not name the session service")
	}
	s.Keys, s.Names = cmp.Or(find("authentication", "getPublicKeys"), s.Keys), cmp.Or(find("profiles", "getManyByName"), s.Names)
	return nil
}
