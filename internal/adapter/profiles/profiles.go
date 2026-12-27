// Package profiles finds the accounts of players who have never been on the server.
package profiles

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	lookup   = "https://api.minecraftservices.com/minecraft/profile/lookup/name/"
	maxReply = 1 << 16
)

var (
	ErrUnknown = errors.New("no account has this name")

	accountName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
)

// Service asks Mojang.
type Service struct{ Client *http.Client }

// Lookup returns the account with a name, in any case.
func (s Service) Lookup(ctx context.Context, name string) (port.Profile, error) {
	p, err := s.ask(ctx, name)
	if err != nil {
		return port.Profile{}, fmt.Errorf("look up the account %q: %w", name, err)
	}
	return p, nil
}

func (s Service) ask(ctx context.Context, name string) (p port.Profile, err error) {
	if !accountName.MatchString(name) {
		return p, ErrUnknown
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, lookup+url.PathEscape(name), nil)
	if err != nil {
		return p, err
	}
	reply, err := s.Client.Do(request)
	if err != nil {
		return p, err
	}
	defer reply.Body.Close()
	switch reply.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusNoContent:
		return p, ErrUnknown
	default:
		return p, errors.New(reply.Status)
	}
	var found struct{ ID, Name string }
	if err := json.NewDecoder(io.LimitReader(reply.Body, maxReply)).Decode(&found); err != nil {
		return p, err
	}
	id, err := hex.DecodeString(found.ID)
	if err != nil || len(id) != len(p.ID) || found.Name == "" {
		return p, errors.New("the answer has no valid account")
	}
	return port.Profile{ID: [16]byte(id), Name: found.Name}, nil
}
