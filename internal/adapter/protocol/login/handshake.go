package login

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

const (
	nextStatus   = 1
	nextLogin    = 2
	nextTransfer = 3

	maxHost = 1024
)

type intention struct {
	protocol int32
	host     string // as received: proxies, mod loaders and clients append data
	port     uint16
	next     int32
}

func (s *Server) readIntention(c *stream, long bool) (h intention, err error) {
	limit := maxHost
	if long || s.forwarded() {
		limit = wire.MaxString
	}
	id, r, err := c.next()
	if err != nil {
		return h, err
	}
	if id != intentionPacket {
		return h, invalid("packet %#x", id)
	}
	h = intention{protocol: r.VarInt(), host: r.String(limit), port: r.U16(), next: r.VarInt()}
	if err := r.Close(); err != nil {
		return h, invalid("%w", err)
	}
	if h.next < nextStatus || h.next > nextTransfer {
		return h, invalid("next state %d", h.next)
	}
	return h, nil
}

// forwarded reports whether a proxy writes into the host who the player is.
func (s *Server) forwarded() bool {
	if s.Proxy == nil {
		return false
	}
	channel, _ := s.Proxy.Query()
	return channel == ""
}

// address splits the host and what newer clients put behind it, which is empty as a whole when a part of it is broken.
func (h intention) address() (host string, properties url.Values) {
	host, _, _ = strings.Cut(h.host, "\x00")
	host, query, _ := strings.Cut(host, "?")
	if properties, err := url.ParseQuery(query); err == nil {
		return host, properties
	}
	return host, nil
}

// id is what stands before the @ in the address that the player typed. The last one counts, as in the game.
func (h intention) id() string {
	_, properties := h.address()
	if ids := properties["_id"]; len(ids) > 0 {
		return ids[len(ids)-1]
	}
	return ""
}

// typed returns the host:port that the player typed. Newer clients keep it in the query when an SRV record led elsewhere.
func (h intention) typed() string {
	host, properties := h.address()
	if typed := properties.Get("_o"); typed != "" {
		_, number, err := net.SplitHostPort(typed)
		if err != nil {
			host = typed
		} else if _, err := strconv.ParseUint(number, 10, 16); err == nil {
			return typed
		}
	}
	return net.JoinHostPort(strings.TrimSuffix(host, "."), strconv.Itoa(int(h.port)))
}
