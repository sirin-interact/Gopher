// Package rawpipe leads the packets of players through the plugin host while plugins there look at them.
package rawpipe

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

const (
	answerLimit = 25 * time.Second // the first connection may take plugins long on a slow machine, and clients give up after 30
	stallLimit  = 30 * time.Second
	closeLimit  = 5 * time.Second
)

var (
	errNoAnswer = errors.New("rawpipe: the plugin host does not take the connection")
	errFlood    = errors.New("rawpipe: plugins pass on more than the server can take")
)

// One sender per packet worker. Keep the routing table immutable until detach.
type routes struct {
	region *ring.Region
	lanes  []func(method uint16, connection uint32, body []byte) bool
}

func (r *routes) tell(method uint16, connection uint32, body []byte) bool {
	return r.lanes[ring.PacketLane(connection, len(r.lanes))](method, connection, body)
}

// Hub knows the connections that plugins may look at. Without a plugin host that asks for them it does nothing.
type Hub struct {
	frames *frame.Encoder
	index  frame.PacketIndex
	play   playIDs
	lastID atomic.Uint32
	send   atomic.Pointer[routes] // nil while no plugin is interested
	flow   flow
	chunks chunkCache

	mu    sync.RWMutex
	conns map[uint32]*Conn
}

// New makes a hub that compresses with the given level.
func New(level int) (*Hub, error) {
	frames, err := frame.NewEncoder(level)
	if err != nil {
		return nil, fmt.Errorf("rawpipe: %w", err)
	}
	h := &Hub{frames: frames, conns: map[uint32]*Conn{}}
	h.flow.changed.L = &h.flow.mu
	return h, nil
}

// PacketIndex connects the server's encoders to selective delivery.
func (h *Hub) PacketIndex() *frame.PacketIndex {
	if h == nil {
		return nil
	}
	return &h.index
}

// Accept returns the connection that the server has to use instead of tcp, or nil when it can use tcp itself.
func (h *Hub) Accept(ctx context.Context, tcp Socket, remote netip.AddrPort) (*Conn, error) {
	send := h.send.Load()
	if send == nil {
		return nil, nil
	}
	c := newConn(h, h.lastID.Add(1), tcp)
	h.mu.Lock()
	h.conns[c.id] = c
	h.mu.Unlock()
	send.tell(ring.PacketOpen, c.id, []byte(remote.String()))
	if h.send.Load() != send {
		c.answer(0) // the host may have gone before it knew of the connection
	}
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	select {
	case <-c.answered:
	case <-ctx.Done():
		h.tell(ring.PacketClose, c.id, nil)
		h.forget(c)
		return nil, errNoAnswer
	}
	c.start()
	return c, nil
}

func (h *Hub) tell(method uint16, connection uint32, body []byte) bool {
	send := h.send.Load()
	return send != nil && send.tell(method, connection, body)
}

func (h *Hub) find(id uint32) *Conn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.conns[id]
}

func (h *Hub) forget(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, c.id)
}

// Attach connects transports without a mapped host. They see all packets.
func (h *Hub) Attach(send ...func(uint16, uint32, []byte) bool) {
	h.AttachPackets(nil, send...)
}

// AttachPackets comes when plugins ask for packets.
func (h *Hub) AttachPackets(region *ring.Region, send ...func(method uint16, connection uint32, body []byte) bool) {
	if len(send) == 0 || len(send) > ring.Threads {
		panic("rawpipe: invalid packet lane count")
	}
	h.send.Store(&routes{region: region, lanes: send})
}

// Detach lets the packets of everybody pass directly, so that players can still be told why they have to leave.
func (h *Hub) Detach() {
	h.send.Store(nil)
	h.chunks.clear()
	h.mu.Lock()
	all := make([]*Conn, 0, len(h.conns))
	for _, c := range h.conns {
		all = append(all, c)
	}
	h.mu.Unlock()
	for _, c := range all {
		c.answer(0)
		c.straighten()
		c.settle()
	}
	h.index.Disable()
}

// Receive gets what comes back from the plugins. Connections that are gone meanwhile are normal.
func (h *Hub) Receive(method uint16, connection uint32, body []byte) error {
	c := h.find(connection)
	if c == nil {
		return nil
	}
	switch method {
	case ring.PacketAnswer:
		if len(body) != 1 {
			return fmt.Errorf("answer of %d bytes", len(body))
		}
		c.answer(body[0])
	case ring.PacketInterest:
		return c.subscribe(body)
	case ring.PacketEcho:
		return c.echo(body)
	case ring.PacketDivert:
		c.divert()
	case ring.PacketIn:
		if len(body) == 0 {
			return errors.New("empty packet for the server")
		}
		c.toServer(body)
	case ring.PacketOut, ring.PacketInject:
		if len(body) == 0 {
			return errors.New("empty packet for a client")
		}
		if method == ring.PacketOut {
			c.out.add(plainPacket, body)
		} else {
			c.insert(body)
		}
	case ring.PacketMark:
		if len(body) != markSize {
			return fmt.Errorf("mark of %d bytes", len(body))
		}
		return c.passed(body)
	case ring.PacketClose:
		c.closed()
	case ring.PacketAdmit:
		if len(body) == 0 {
			return errors.New("empty profile")
		}
		c.admit(body)
	default:
		return fmt.Errorf("unknown record %d", method)
	}
	return nil
}
