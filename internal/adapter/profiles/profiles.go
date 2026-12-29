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
	"strings"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const maxReply = 1 << 16

var (
	ErrUnknown = errors.New("no account has this name")

	accountName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
)

// Service asks those who know the accounts. Where returns the address that a name completes, and that of an interface for lists of
// names, which is asked instead if there is one.
type Service struct {
	Client *http.Client
	Where  func(context.Context) (name, names string, err error)
}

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
	one, many, err := s.Where(ctx)
	if err != nil {
		return p, err
	}
	method, address, body := http.MethodGet, one+url.PathEscape(name), ""
	if many != "" {
		method, address, body = http.MethodPost, many, `["`+name+`"]`
	}
	request, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(body))
	if err != nil {
		return p, err
	}
	if many != "" {
		request.Header.Set("Content-Type", "application/json")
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
	answer := json.NewDecoder(io.LimitReader(reply.Body, maxReply))
	if many == "" {
		err = answer.Decode(&found)
	} else {
		list := []struct{ ID, Name string }{}
		if err = answer.Decode(&list); err == nil && len(list) == 0 {
			return p, ErrUnknown
		} else if err == nil {
			found = list[0]
		}
	}
	if err != nil {
		return p, err
	}
	id, err := hex.DecodeString(found.ID)
	if err != nil || len(id) != len(p.ID) || found.Name == "" {
		return p, errors.New("the answer has no valid account")
	}
	return port.Profile{ID: [16]byte(id), Name: found.Name}, nil
}
