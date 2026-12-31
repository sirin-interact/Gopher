package login

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

type statusJSON struct {
	Description json.RawMessage `json:"description,omitempty"`
	Players     *statusPlayers  `json:"players,omitempty"`
	Version     statusVersion   `json:"version"`
	Favicon     string          `json:"favicon,omitempty"`
	SecureChat  bool            `json:"enforcesSecureChat,omitempty"`
	Contact     string          `json:"contact,omitempty"`
}

type statusPlayers struct {
	Max    int            `json:"max"`
	Online int            `json:"online"`
	Sample []statusPlayer `json:"sample,omitempty"`
}

type statusPlayer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type statusVersion struct {
	Name     string `json:"name"`
	Protocol int32  `json:"protocol"`
}

// status answers one request and one ping, in this order or without the request.
func (s *Server) status(ctx context.Context, c *stream, h intention, remote netip.AddrPort, door port.Door) error {
	answered := false
	for {
		id, r, err := c.next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("login: status: %w", err)
		}
		var stamp int64
		if id == pingRequest {
			stamp = r.I64()
		}
		if err := r.Close(); err != nil {
			return fmt.Errorf("login: status: %w", err)
		}
		switch {
		case id == statusRequest && !answered:
			reply := door.Status(ctx, port.StatusQuery{Protocol: h.protocol, Host: h.typed(), Remote: remote})
			if reply.Hidden {
				return nil
			}
			b, err := s.statusResponse(reply)
			if err != nil {
				return fmt.Errorf("login: status: %w", err)
			}
			c.begin(statusResponse).String(string(b))
			c.end()
			answered = true
		case id == pingRequest:
			c.begin(pongResponse).I64(stamp)
			c.end()
			if err := c.flush(); err != nil {
				return fmt.Errorf("login: status: %w", err)
			}
			return nil
		default:
			return fmt.Errorf("login: status: unexpected packet %#x", id)
		}
	}
}

func (s *Server) statusResponse(reply port.StatusReply) ([]byte, error) {
	v := statusJSON{
		Version:    statusVersion{Name: reply.VersionName, Protocol: s.Data.Version.Protocol},
		SecureChat: reply.EnforcesSecure,
		Contact:    reply.Contact,
	}
	if reply.Online >= 0 {
		v.Players = &statusPlayers{Max: reply.Max, Online: reply.Online}
		for _, p := range reply.Sample {
			v.Players.Sample = append(v.Players.Sample, statusPlayer{entity.UUID(p.ID).String(), p.Name})
		}
	}
	if reply.Protocol != 0 {
		v.Version.Protocol = reply.Protocol
	}
	if v.Version.Name == "" {
		v.Version.Name = s.Data.Version.Name
	}
	if reply.MOTD.Value != nil {
		v.Description = appendJSON(nil, reply.MOTD.Value)
	}
	if len(reply.Icon) > 0 {
		v.Favicon = s.favicon(reply.Icon)
	}
	b, err := json.Marshal(v)
	if err == nil && v.Favicon != "" && tooLong(b) {
		v.Favicon = ""
		b, err = json.Marshal(v)
	}
	return b, err
}

// favicon is an icon as text, which stays the same for nearly everybody who asks.
type favicon struct {
	icon []byte
	text string
}

func (s *Server) favicon(icon []byte) string {
	last := s.icon.Load()
	if last == nil || !bytes.Equal(last.icon, icon) {
		last = &favicon{bytes.Clone(icon), "data:image/png;base64," + base64.StdEncoding.EncodeToString(icon)}
		s.icon.Store(last)
	}
	return last.text
}

// tooLong counts UTF-16 units, as the client does. There are never more of them than bytes.
func tooLong(b []byte) bool {
	if len(b) <= wire.MaxString {
		return false
	}
	n := 0
	for _, r := range string(b) {
		n += utf16.RuneLen(r)
	}
	return n > wire.MaxString
}
