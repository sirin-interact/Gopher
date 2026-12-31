package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	sessionTimeout  = 15 * time.Second
	sessionMaxReply = 1 << 20
	sessionMaxIdle  = 32
	sessionPing     = 5 * time.Second
)

// Mojang asks the session service, or another one with the same interface, whether the player joined with a genuine account.
type Mojang struct {
	Client    *http.Client
	Directory *Directory // nil for the services of Mojang
	CheckAddr bool       // the player must have logged in from the address that connects
	Down      text.Text  // replaces vanilla's message for an outage when it is set
}

var _ port.Auth = (*Mojang)(nil)

func NewMojang() *Mojang {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = sessionMaxIdle
	// without pings all logins would wait for a connection that died silently until TCP gives it up
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: sessionPing, PingTimeout: sessionPing}
	return &Mojang{Client: &http.Client{Transport: t, Timeout: sessionTimeout}}
}

type joined struct {
	ID         string
	Name       string
	Properties []out.Property
}

func (m *Mojang) Verify(ctx context.Context, name, serverID string, addr netip.Addr) (port.Profile, error) {
	query := url.Values{"username": {name}, "serverId": {serverID}}
	if m.CheckAddr {
		query.Set("ip", addr.String())
	}
	reply, err := m.ask(ctx, query)
	if err != nil {
		message := m.Down
		if message.Value == nil {
			message = command.Translate("multiplayer.disconnect.authservers_down")
		}
		return port.Profile{}, denied(message, "session service: %w", err)
	}
	if reply == nil {
		return port.Profile{}, denied(command.Translate("multiplayer.disconnect.unverified_username"), "%q has no valid session", name)
	}
	id, err := parseID(reply.ID)
	if err != nil {
		return port.Profile{}, denied(command.Translate("multiplayer.disconnect.unverified_username"), "session service: %w", err)
	}
	if reply.Name != "" {
		name = reply.Name
	}
	return port.Profile{ID: id, Name: name, Properties: reply.Properties}, nil
}

// ask returns nil when the service does not know the session.
func (m *Mojang) ask(ctx context.Context, query url.Values) (*joined, error) {
	at := mojang
	if m.Directory != nil {
		var err error
		if at, err = m.Directory.Services(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at.Joined+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := m.Client.Do(req)
	if err != nil {
		// url.Error repeats the address, which holds the session id
		if e := (*url.Error)(nil); errors.As(err, &e) {
			err = e.Err
		}
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, sessionMaxReply))
	switch {
	case err != nil:
		return nil, err
	case res.StatusCode == http.StatusNoContent, res.StatusCode == http.StatusOK && len(body) == 0:
		return nil, nil
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("status %s", res.Status)
	}
	reply := new(joined)
	if err := json.Unmarshal(body, reply); err != nil {
		return nil, err
	}
	if reply.ID == "" {
		return nil, nil
	}
	return reply, nil
}
