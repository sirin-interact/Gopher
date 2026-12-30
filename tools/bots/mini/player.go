package mini

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	creative       = 1
	teleportID     = 1
	chestWindow    = 1
	chestSize      = 27
	inventorySize  = 46
	firstCarried   = 9
	firstHotbar    = 36
	carriedSize    = 36
	fastest        = 1.0 // blocks per move, horizontally
	chunksFollow   = 13
	everythingInfo = 0xFF &^ 2
	hearsay        = 5 * time.Second // in which clients walk through a new block, because they do not know of it yet

	answersWithPosition = 777 // first protocol in which the answer to a teleport is a single packet
)

var errCheat = errors.New("impossible for a client")

// Player is a connected client. Its methods may only be called while the server handles a message.
type Player struct {
	Name string
	Pos  geom.Vec3

	server  *Server
	conn    net.Conn
	session *login.Session
	id      [16]byte
	entity  int32
	spawned bool
	chat    int32 // messages sent so far
	held    int16
	items   [inventorySize]item.Stack
	chest   [chestSize]item.Stack
	cursor  item.Stack
	window  int32
	state   int32
	digging geom.BlockPos
	moved   bool  // since the last tick of the client
	moving  int32 // teleport that the client has not confirmed yet, 0 for none
	follows bool  // the next packet has the position that belongs to the answer to a teleport
	greeted bool  // the client has said something, so it can answer batches of chunks
	failed  error
}

func (p *Player) ID() [16]byte { return p.id }

// Send encodes a message and writes it at once. The first error ends the connection after the current message.
func (p *Player) Send(m out.Message) {
	if drop := p.server.Drop; drop != nil && drop(m) {
		return
	}
	b, err := p.server.codec.Append(nil, m)
	if err != nil {
		p.fail(err)
		return
	}
	switch m := m.(type) {
	case *out.PlayerChat:
		b = p.numbered(b)
	case *out.Position:
		p.moving = m.ID
	}
	p.SendRaw(b)
}

// SendRaw writes a packet or a batch of the codec.
func (p *Player) SendRaw(packet []byte) {
	b, err := p.server.framer.Append(0, nil, packet)
	if err != nil {
		p.fail(err)
		return
	}
	if p.session.Encrypt != nil {
		p.session.Encrypt.XORKeyStream(b, b)
	}
	if _, err := p.conn.Write(b); err != nil {
		p.fail(err)
	}
}

func (p *Player) fail(err error) {
	if p.failed == nil {
		p.failed = err
	}
}

func (p *Player) join() error {
	s, d := p.server, p.server.Data
	s.lastID++
	p.entity = s.lastID
	p.Pos = geom.Vec3{X: 0.5, Y: Ground, Z: 0.5}
	mode, abilities := int8(creative), uint8(13)
	if s.Survival {
		mode, abilities = 0, 0
		p.items[firstHotbar] = item.Stack{Item: d.ID("minecraft:item", "minecraft:dirt"), Count: 5}
	}
	p.chest[0] = item.Stack{Item: d.ID("minecraft:item", "minecraft:stone"), Count: 40}
	p.Send(&out.Login{Entity: p.entity, Worlds: []key.Key{overworld}, MaxPlayers: 20, View: View, Simulation: View, DeathScreen: true,
		Spawn: out.Spawn{Dimension: d.ID("minecraft:dimension_type", overworld), World: overworld, Mode: mode, Previous: -1, Flat: true}, Online: s.Online})
	if s.Hasty {
		p.Send(&out.BatchStart{})
		p.Send(&out.BatchEnd{})
	}
	p.Send(&out.Abilities{Flags: abilities, Fly: 0.05, Walk: 0.1})
	p.Send(&out.HeldSlot{})
	p.Send(&out.Position{ID: teleportID, Pos: p.Pos})
	p.Send(&out.Time{Game: 1, Clocks: []out.Clock{{ID: d.ID("minecraft:world_clock", overworld), Ticks: 6000, Rate: 1}}})
	p.Send(&out.Event{Code: chunksFollow})
	p.Send(&out.Center{})
	s.players[p.entity] = p
	entries := []out.InfoEntry{}
	for _, o := range s.players {
		entries = append(entries, out.InfoEntry{ID: o.id, Name: o.Name, Mode: int32(mode), Listed: true})
	}
	p.Send(&out.PlayerInfo{Mask: everythingInfo, Entries: entries})
	i := slices.IndexFunc(entries, func(e out.InfoEntry) bool { return e.ID == p.id })
	s.broadcast(p, &out.PlayerInfo{Mask: everythingInfo, Entries: entries[i : i+1]})
	for _, o := range s.players {
		if o != p {
			p.Send(o.appearance())
			o.Send(p.appearance())
		}
	}
	p.sendInventory()
	p.greeted = false
	return p.failed
}

func (p *Player) appearance() *out.Bundle {
	kind := p.server.Data.ID("minecraft:entity_type", "minecraft:player")
	return &out.Bundle{Items: []out.Message{
		&out.AddEntity{ID: p.entity, UUID: p.id, Type: kind, Pos: p.Pos},
		&out.EntityData{ID: p.entity, Type: kind, Fields: []out.Field{{Index: 0, Value: int8(0)}}},
	}}
}

func (p *Player) sendChunks() {
	p.Send(&out.BatchStart{})
	n := int32(0)
	for c := range p.server.world.All() {
		if lose := p.server.Lose; lose != nil && lose(c.Pos) {
			continue
		}
		b, err := p.server.codec.AppendChunk(nil, c)
		if err != nil {
			p.fail(err)
			return
		}
		p.SendRaw(b)
		n++
	}
	p.Send(&out.BatchEnd{Chunks: n})
}

func (p *Player) sendInventory() {
	p.state++
	p.Send(&out.Contents{State: p.state, Items: p.items[:], Carried: p.cursor})
}

func (p *Player) leave() {
	s := p.server
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.players, p.entity)
	s.broadcast(nil, &out.RemoveEntities{IDs: []int32{p.entity}})
	s.broadcast(nil, &out.PlayerInfoRemove{IDs: [][16]byte{p.id}})
}

func (p *Player) handle(ctx context.Context, m in.Message) error {
	if !p.greeted {
		p.greeted = true
		p.sendChunks()
	}
	s := p.server
	if p.follows {
		p.follows = false
		if at, ok := m.(in.Move); !ok || !at.HasPos || !at.HasRot || at.OnGround || at.Bumped || at.Pos != p.Pos {
			return fmt.Errorf("answers a teleport to %v with %+v: %w", p.Pos, m, errCheat)
		}
		return p.failed
	}
	switch m := m.(type) {
	case in.TeleportDone:
		if s.Data.Version.Protocol < answersWithPosition {
			p.follows, m.Pos = true, p.Pos
		}
		if m.Pos != p.Pos {
			return fmt.Errorf("answers a teleport to %v with %v: %w", p.Pos, m.Pos, errCheat)
		}
		if m.ID == p.moving {
			p.moving = 0
		}
	case in.Loaded:
		p.spawned = true
	case in.Move:
		return p.move(m)
	case in.TickEnd:
		p.moved = false
	case in.Dig:
		return p.dig(m)
	case in.UseOn:
		p.use(m)
	case in.HeldSlot:
		p.held = m.Slot
	case in.CreativeSlot:
		p.items[m.Slot] = m.Item
	case in.Click:
		p.click(m)
	case in.CloseContainer:
		p.window = 0
	case in.Chat:
		s.broadcast(nil, &out.PlayerChat{Sender: p.id, Content: m.Text, Time: m.Time, Name: text.Plain(p.Name)})
	case in.RunCommand:
		if s.Command != nil {
			s.Command(p, m.Line)
		}
	case in.Suggest:
		p.Send(&out.Suggestions{ID: m.ID, Start: 1, Length: int32(len(m.Line)) - 1, List: []out.Suggestion{{Text: "help"}, {Text: "hello"}}})
	case in.Ping:
		p.Send(&out.Pong{Time: m.Time})
	case in.Reconfigured:
		if err := p.session.Reconfigure(ctx, Door{}); err != nil {
			return err
		}
		delete(s.players, p.entity)
		p.chat = 0
		return p.join()
	}
	return p.failed
}

func (p *Player) move(m in.Move) error {
	if !p.spawned {
		return fmt.Errorf("moves before it is loaded: %w", errCheat)
	}
	if m.HasPos {
		if p.moved {
			return fmt.Errorf("moves twice in a tick: %w", errCheat)
		}
		if p.moved = true; p.moving != 0 {
			return p.failed
		}
		far := math.Hypot(m.Pos.X-p.Pos.X, m.Pos.Z-p.Pos.Z)
		at := geom.BlockPos{X: int32(math.Floor(m.Pos.X)), Y: int32(math.Floor(m.Pos.Y)), Z: int32(math.Floor(m.Pos.Z))}
		inside, _ := p.server.world.Get(at)
		solid := len(p.server.Data.Shapes[p.server.Data.States[inside].Collision]) > 0
		if far > fastest || solid && time.Since(p.server.changed[at]) > hearsay {
			return fmt.Errorf("moves from %v to %v: %w", p.Pos, m.Pos, errCheat)
		}
		p.Pos = m.Pos
	}
	p.server.broadcast(p, &out.EntitySync{ID: p.entity, Pos: p.Pos, Rot: m.Rot, HeadYaw: m.Rot.Yaw, OnGround: m.OnGround})
	return p.failed
}

func (p *Player) dig(m in.Dig) error {
	s := p.server
	switch m.Action {
	case in.StartDig:
		p.digging = m.Pos
		if s.Survival {
			break
		}
		s.setBlock(m.Pos, Air)
	case in.FinishDig:
		if p.digging != m.Pos {
			return fmt.Errorf("finishes %v instead of %v: %w", m.Pos, p.digging, errCheat)
		}
		s.setBlock(m.Pos, Air)
	case in.AbortDig:
	default:
		return p.failed
	}
	p.Send(&out.BlockAck{Seq: m.Seq})
	return p.failed
}

func (s *Server) setBlock(at geom.BlockPos, state registry.State) {
	s.world.Set(at, state)
	s.changed[at] = time.Now()
	for _, p := range s.players {
		if p.greeted { // the others get it with their chunks
			p.Send(&out.BlockChange{Pos: at, State: state})
		}
	}
}

func (p *Player) use(m in.UseOn) {
	s, d := p.server, p.server.Data
	defer p.Send(&out.BlockAck{Seq: m.Seq})
	if at, _ := s.world.Get(m.Pos); at == s.chest {
		p.window = chestWindow
		p.Send(&out.OpenScreen{Container: chestWindow, Menu: d.ID("minecraft:menu", "minecraft:generic_9x3"), Title: text.Plain("Chest")})
		p.sendChest()
		return
	}
	hand := &p.items[firstHotbar+p.held]
	block := registry.None
	if hand.Count > 0 {
		block = d.Items[hand.Item].Block
	}
	if block <= 0 {
		return
	}
	at := m.Pos
	switch m.Face {
	case geom.Up:
		at.Y++
	case geom.Down:
		at.Y--
	case geom.North:
		at.Z--
	case geom.South:
		at.Z++
	case geom.West:
		at.X--
	case geom.East:
		at.X++
	}
	if p.othersNear(at) {
		return
	}
	s.setBlock(at, d.Blocks[block].Default)
	if s.Survival {
		if hand.Count--; hand.Count == 0 {
			*hand = item.Stack{}
		}
		p.Send(&out.Slot{State: p.state, Slot: int16(firstHotbar + p.held), Item: *hand})
	}
}

// othersNear tells whether another player is in a block or could step into it before hearing of a change.
func (p *Player) othersNear(at geom.BlockPos) bool {
	const reach, height = 0.8, 1.8
	for _, o := range p.server.players {
		x, y, z := o.Pos.X-float64(at.X), o.Pos.Y-float64(at.Y), o.Pos.Z-float64(at.Z)
		if o != p && x > -reach && x < 1+reach && z > -reach && z < 1+reach && y > -height && y < 1 {
			return true
		}
	}
	return false
}

func (p *Player) sendChest() {
	p.state++
	items := append(slices.Clone(p.chest[:]), p.items[firstCarried:firstCarried+carriedSize]...)
	p.Send(&out.Contents{Container: chestWindow, State: p.state, Items: items, Carried: p.cursor})
}

// click knows only ordinary clicks and answers with everything that the client did not foresee.
func (p *Player) click(m in.Click) {
	slot := p.slot(m.Container, int(m.Slot))
	if m.Mode == in.Pickup && slot != nil {
		pickUp(slot, &p.cursor, m.Button == 1)
	}
	foreseen := slot != nil && sameItem(m.Changed[m.Slot], *slot) && len(m.Changed) == 1 && sameItem(m.Carried, p.cursor)
	switch {
	case foreseen:
	case m.Container == chestWindow && p.window == chestWindow:
		p.sendChest()
	default:
		p.sendInventory()
	}
}

func (p *Player) slot(container int32, i int) *item.Stack {
	switch {
	case i < 0:
		return nil
	case container == 0 && i < inventorySize:
		return &p.items[i]
	case container == chestWindow && p.window == chestWindow && i < chestSize:
		return &p.chest[i]
	case container == chestWindow && p.window == chestWindow && i < chestSize+carriedSize:
		return &p.items[firstCarried+i-chestSize]
	}
	return nil
}

func sameItem(c in.Claim, s item.Stack) bool { return c.Item == s.Item && c.Count == s.Count }

func pickUp(slot, cursor *item.Stack, right bool) {
	switch {
	case cursor.Count == 0 && slot.Count > 0:
		n := slot.Count
		if right {
			n = (n + 1) / 2
		}
		*cursor = item.Stack{Item: slot.Item, Count: n}
		if slot.Count -= n; slot.Count == 0 {
			*slot = item.Stack{}
		}
	case cursor.Count > 0 && (slot.Count == 0 || slot.Item == cursor.Item):
		n := cursor.Count
		if right {
			n = 1
		}
		*slot = item.Stack{Item: cursor.Item, Count: slot.Count + n}
		if cursor.Count -= n; cursor.Count == 0 {
			*cursor = item.Stack{}
		}
	default:
		*slot, *cursor = *cursor, *slot
	}
}

// numbered puts the number of the message for this player into a chat packet. The codec always writes zero, which takes one byte.
func (p *Player) numbered(packet []byte) []byte {
	head := wire.VarIntSize(wire.NewReader(packet).VarInt())
	b := wire.AppendVarInt(slices.Clone(packet[:head]), p.chat)
	p.chat++
	return append(b, packet[head+1:]...)
}
