package mini

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

const (
	arenaSize = 64 << 20
	overworld = "minecraft:overworld"
)

// View is the distance in chunks around the spawn that every player gets.
const View = 3

// ChestAt is the place of the only container.
var ChestAt = geom.BlockPos{X: 3, Y: Ground, Z: 0}

type Options struct {
	Data      *registry.Data
	Auth      port.Auth
	Online    bool
	Threshold int
	Survival  bool
	Hasty     bool // sends a batch of chunks before the client has said anything
	// Command runs what players type behind a slash.
	Command func(p *Player, line string)
	// Drop picks messages that players never get.
	Drop func(m out.Message) bool
	// Lose picks chunks that players never get.
	Lose func(at geom.ChunkPos) bool
	// Seen gets every message from a player before the server handles it.
	Seen func(p *Player, m in.Message)
}

// Server runs one flat world. All players share one lock, so it is only good for tests.
type Server struct {
	Options
	login *login.Server
	codec *codec.Codec
	arena *offheap.Arena[world.Class, world.Ref]
	chest registry.State

	mu      sync.Mutex
	world   *world.World
	framer  *frame.Framer
	players map[int32]*Player
	lastID  int32
	changed map[geom.BlockPos]time.Time // when blocks last did
}

func New(o Options) (*Server, error) {
	s := &Server{Options: o, players: map[int32]*Player{}, changed: map[geom.BlockPos]time.Time{}}
	options := LoginOptions(o.Data)
	options.Auth, options.Online, options.Threshold = o.Auth, o.Online, o.Threshold
	var err error
	if s.login, err = login.New(options); err != nil {
		return nil, err
	}
	if s.codec, err = NewCodec(o.Data); err != nil {
		return nil, err
	}
	if s.framer, err = frame.NewFramer(1, 1, o.Threshold, buf.Get); err != nil {
		return nil, err
	}
	if s.arena, err = offheap.New[world.Class, world.Ref](arenaSize, nil); err != nil {
		return nil, err
	}
	return s, s.build()
}

// Close frees the memory of the world. No connection may be open any more.
func (s *Server) Close() error { return s.arena.Close() }

// LoginOptions takes everything from the pack that a login server needs from it.
func LoginOptions(d *registry.Data) login.Options {
	return login.Options{
		Data:  d,
		Brand: "gopher",
		Packets: func(state, direction, name string) (int32, bool) {
			i := slices.Index(d.Packets[state+"."+direction], name)
			return int32(i), i >= 0
		},
		Value: func(reg, entry key.Key) any {
			r := d.Reg[reg]
			id := r.ID(entry)
			if int(id) >= len(r.Wire) || id < 0 {
				return r.Values[id]
			}
			v, _, err := nbt.DecodeNetwork(r.Wire[id])
			if err != nil {
				return nil
			}
			return v
		},
	}
}

// NewCodec connects the codec with the world model.
func NewCodec(d *registry.Data) (*codec.Codec, error) {
	return codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets, Views: codec.Views{
		Blocks: func(c *world.Column, i int) codec.Cells { return codec.Cells(c.Blocks(i)) },
		Biomes: func(c *world.Column, i int) codec.Cells { return codec.Cells(c.Biomes(i)) },
		Sky:    func(c *world.Column, i int) *[2048]byte { return (*[2048]byte)(c.Levels(world.Sky, i)) },
		Glow:   func(c *world.Column, i int) *[2048]byte { return (*[2048]byte)(c.Levels(world.Glow, i)) },
	}})
}

// build lays a floor of two blocks around the spawn and puts the chest on it.
func (s *Server) build() error {
	d := s.Data
	block := func(name string) registry.State { return d.Blocks[d.ID("minecraft:block", key.MC(name))].Default }
	s.chest = block("chest")
	states, err := world.NewStates(d)
	if err != nil {
		return err
	}
	rules, err := light.NewRules(d)
	if err != nil {
		return err
	}
	dim := &world.Dimension{Key: overworld, Type: d.ID("minecraft:dimension_type", overworld), MinY: bottom, Sections: sections, SkyLight: true, Coord: 1}
	if err := dim.Bind(s.arena, states); err != nil {
		return err
	}
	s.world = world.New(dim)
	lamp := light.NewWorker(rules)
	for x := int32(-View); x <= View; x++ {
		for z := int32(-View); z <= View; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			for i := range int32(256) {
				c.Set(i&15, Ground-2, i>>4, block("bedrock"))
				c.Set(i&15, Ground-1, i>>4, block("stone"))
			}
			if c.Pos == ChestAt.Chunk() {
				c.Set(ChestAt.X, ChestAt.Y, ChestAt.Z, s.chest)
				c.PutEntity(&world.BlockEntity{Type: d.Blocks[d.ID("minecraft:block", "minecraft:chest")].Entity, Pos: ChestAt})
			}
			lamp.Fill(c)
			if err := s.world.Add(c); err != nil {
				return err
			}
		}
	}
	return nil
}

// Serve accepts players until the listener is closed, and returns when the last one is gone.
func (s *Server) Serve(ctx context.Context, l net.Listener) {
	var players sync.WaitGroup
	defer players.Wait()
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		players.Go(func() {
			defer conn.Close()
			defer context.AfterFunc(ctx, func() { conn.Close() })()
			s.Handle(ctx, conn)
		})
	}
}

// Handle serves one connection to its end. The error is nil when the client left.
func (s *Server) Handle(ctx context.Context, conn net.Conn) error {
	remote, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil {
		remote = netip.AddrPort{}
	}
	session, err := s.login.Accept(ctx, conn, remote, Door{})
	if err != nil || session == nil {
		return err
	}
	p := &Player{server: s, conn: conn, session: session, Name: session.Player.Profile.Name, id: session.Player.Profile.ID}
	s.mu.Lock()
	err = p.join()
	s.mu.Unlock()
	defer p.leave()
	for err == nil {
		var packet []byte
		if packet, err = session.Reader.Next(); err != nil {
			return nil
		}
		var m in.Message
		if m, err = s.codec.Decode(packet); err != nil {
			break
		}
		if s.Seen != nil {
			s.Seen(p, m)
		}
		s.mu.Lock()
		err = p.handle(ctx, m)
		s.mu.Unlock()
	}
	return fmt.Errorf("%s: %w", p.Name, err)
}

// Door lets everybody in.
type Door struct{}

func (Door) Status(context.Context, port.StatusQuery) port.StatusReply {
	return port.StatusReply{Hidden: true}
}

func (Door) Greeter() func(context.Context, *port.Greeting) (bool, error) { return nil }

func (Door) Admit(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
	return port.Admission{OK: true, Profile: a.Profile}, nil
}

func (Door) Receive(port.Guest, bool) port.Visit { return visit{} }

type visit struct{}

func (visit) Prepare(context.Context, port.Player) error                  { return nil }
func (visit) Rules(_ context.Context, _ port.Player, usual string) string { return usual }
func (visit) Hear(in.Message)                                             {}
func (visit) Over(error)                                                  {}

func (Door) Join(context.Context, port.Link, port.Player) (port.Inbox, error) {
	return nil, errors.New("not used")
}

// broadcast sends to every player except the given one, which may be nil.
func (s *Server) broadcast(except *Player, m out.Message) {
	for _, p := range s.players {
		if p != except {
			p.Send(m)
		}
	}
}
