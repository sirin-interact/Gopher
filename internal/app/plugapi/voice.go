package plugapi

import (
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// voice sends things to players. On the tick goroutine they are queued in order with everything else a player gets.
// On other goroutines they go out at once, and only connections are touched. Only somebody whose login has not left the server
// yet gets them with the next tick, because a client understands nothing before.
type voice struct {
	api     *API
	deliver func(a *API, to []*peer, m out.Message) error
	distant bool
	reused  *reused // nil for a voice that several goroutines share
}

// reused messages keep the most frequent ops free of allocations.
type reused struct {
	one   [1]*peer
	some  []*peer
	chat  out.SystemChat
	title out.Title
	tab   out.TabHeader
}

func (a *API) tell(to []*peer, m out.Message) error {
	if len(to) == 1 {
		to[0].Viewer().Send(m)
		return nil
	}
	f := a.game.Publisher.Frame(m)
	if f == nil {
		return nil
	}
	defer f.Release()
	for _, p := range to {
		p.Queue(f)
	}
	return nil
}

func (a *API) tellFromAnywhere(to []*peer, m out.Message) error {
	frame, err := a.game.Encode(m)
	if err != nil {
		return err
	}
	var waiting []*peer
	for _, p := range to {
		if p.seated.Load() {
			p.link.Inject(frame)
		} else {
			waiting = append(waiting, p)
		}
	}
	if len(waiting) > 0 {
		a.later(func() {
			for _, p := range waiting {
				p.Queue(&buf.Frame{B: frame})
			}
		})
	}
	return nil
}

// one sends m to one player.
func (v voice) one(id int32, m out.Message) error {
	p := v.api.peers.find(id)
	if p == nil {
		return ErrGone
	}
	if v.reused == nil {
		return v.deliver(v.api, []*peer{p}, m)
	}
	v.reused.one[0] = p
	return v.deliver(v.api, v.reused.one[:], m)
}

// many sends m to those of the players who are still here.
func (v voice) many(ids []int32, m out.Message) error {
	var to []*peer
	if v.reused != nil {
		to = v.reused.some[:0]
	}
	for _, id := range ids {
		if p := v.api.peers.find(id); p != nil {
			to = append(to, p)
		}
	}
	if v.reused != nil {
		v.reused.some = to
		defer clear(to)
	}
	if len(to) == 0 {
		return nil
	}
	return v.deliver(v.api, to, m)
}

// scratch returns a message to fill in.
func scratch[M any](shared *reused, m func(*reused) *M) *M {
	if shared == nil {
		return new(M)
	}
	return m(shared)
}

func (v voice) PlayerMessage(id int32, m text.Text, bar bool) error {
	if id <= firstGuest {
		v.api.tellGuest(id, m, v.distant)
		return nil
	}
	c := scratch(v.reused, func(r *reused) *out.SystemChat { return &r.chat })
	c.Text, c.ActionBar = m, bar
	return v.one(id, c)
}

func (v voice) PlayerTitle(id int32, title, sub *text.Text, in, stay, away int32, reset bool) error {
	t := scratch(v.reused, func(r *reused) *out.Title { return &r.title })
	*t = out.Title{Title: title, Subtitle: sub, In: in, Stay: stay, Out: away, Times: !reset, Clear: reset, Reset: reset}
	return v.one(id, t)
}

func (v voice) PlayerTabHeader(id int32, header, footer text.Text) error {
	t := scratch(v.reused, func(r *reused) *out.TabHeader { return &r.tab })
	t.Header, t.Footer = header, footer
	return v.one(id, t)
}

func (v voice) PlayerStopSound(id int32, name string, source int8) error {
	return v.one(id, &out.StopSound{Source: source, Name: soundKey(name)})
}

func (v voice) PlayerPayload(id int32, channel string, data []byte) error {
	return v.one(id, &out.Payload{Channel: key.Key(channel), Data: data})
}

// PlayerFakeBlocks sends blocks as they are not. Several ones in a section travel together.
func (v voice) PlayerFakeBlocks(id int32, list []BlockSet) error {
	type place struct{ x, y, z int32 }
	sections := map[place]*out.SectionChange{}
	var order []*out.SectionChange
	for _, b := range list {
		if err := v.api.checkState(b.S); err != nil {
			return err
		}
		at := place{b.X >> 4, b.Y >> 4, b.Z >> 4}
		s := sections[at]
		if s == nil {
			s = &out.SectionChange{X: at.x, Y: at.y, Z: at.z}
			sections[at] = s
			order = append(order, s)
		}
		s.Cells = append(s.Cells, out.Cell{Index: uint16(b.X&15<<8 | b.Z&15<<4 | b.Y&15), State: b.S})
	}
	for _, s := range order {
		var m out.Message = s
		if len(s.Cells) == 1 {
			i := s.Cells[0].Index
			at := geom.BlockPos{X: s.X<<4 | int32(i>>8), Y: s.Y<<4 | int32(i&15), Z: s.Z<<4 | int32(i>>4&15)}
			m = &out.BlockChange{Pos: at, State: s.Cells[0].State}
		}
		if err := v.one(id, m); err != nil {
			return err
		}
	}
	return nil
}

func (v voice) PlayerCompass(id int32, to Loc) error {
	l, p, r, err := v.api.place(to)
	if err != nil {
		return err
	}
	return v.one(id, &out.SpawnPoint{World: l.Dim.Key, Pos: blockAt(p), Rot: r})
}

// named puts names in the place of the numbers of block states, as particles and entities have them on disk.
func (a *API) named(options *nbt.Compound) *nbt.Compound {
	for _, field := range [...]string{"block_state", savedState} {
		n, ok := options.Int64(field)
		if !ok || n < 0 || int(n) >= len(a.data.States) {
			continue
		}
		s := registry.State(n)
		block, properties := a.data.BlockOf(s), nbt.NewCompound()
		for i, p := range block.Props {
			properties.Put(p.Name, p.Values[block.Index(s, i)])
		}
		options.Put(field, nbt.NewCompound().Put("Name", string(block.Key)).Put("Properties", properties))
	}
	return options
}

const farthestWall = 29999984 // where clients stop drawing a border

// PlayerBorder shows a border that does not hold anybody back. Without one the player sees that of its world again.
func (v voice) PlayerBorder(id int32, b *Border) error {
	if b == nil {
		return v.inOrder(id, func(p *peer) {
			own := v.api.game.Borders.Border(p.Level())
			p.Viewer().Send(&out.Border{X: own.X, Z: own.Z, From: own.Size, To: own.Target, Millis: own.Ticks * tickMillis, MaxSize: farthestWall,
				Warn: own.Warn, WarnTime: own.WarnTicks / ticksPerSecond})
		})
	}
	return v.one(id, &out.Border{X: b.X, Z: b.Z, From: b.Size, To: b.Target, Millis: b.Millis, MaxSize: farthestWall, Warn: b.Warn, WarnTime: b.WarnTime})
}

// inOrder runs f on the tick goroutine, for what has to look at the game.
func (v voice) inOrder(id int32, f func(*peer)) error {
	run := func() {
		if p := v.api.peers.find(id); p != nil {
			f(p)
		}
	}
	if v.distant {
		v.api.later(run)
	} else {
		run()
	}
	return nil
}

// PlayerListName changes the line of a player in the list, nil for the name of the account.
func (v voice) PlayerListName(id int32, name *text.Text, order int32) error {
	return v.inOrder(id, func(p *peer) {
		p.SetTabName(name)
		p.SetTabOrder(order)
	})
}

const soundReach = 16.0

// soundKey completes a name as plugins write it. No name stands for every sound.
func soundKey(name string) key.Key {
	if name == "" || strings.Contains(name, ":") {
		return key.Key(name)
	}
	return key.MC(name)
}

func (v voice) WorldSound(where Loc, name string, source uint8, volume, pitch float32, seed int64, to []int32) error {
	l, p, _, err := v.api.place(where)
	if err != nil {
		return err
	}
	id := soundKey(name)
	m := &out.Sound{ID: v.api.data.ID("minecraft:sound_event", id), Name: id, Range: -1, Source: source, At: p, Entity: -1,
		Volume: volume, Pitch: pitch, Seed: seed}
	return v.around(l, p, soundReach*float64(max(volume, 1)), to, m)
}

// around sends m to some players, or to everybody near a place when none are named.
func (v voice) around(l *tick.Level, p geom.Vec3, reach float64, to []int32, m out.Message) error {
	if len(to) > 0 {
		return v.many(to, m)
	}
	near := func() { v.api.game.Publisher.Nearby(l, p, reach, 0, m) }
	if v.distant {
		v.api.later(near)
	} else {
		near()
	}
	return nil
}

const effectReach = 64.0

// WorldEffect plays one of the effects that worlds have a number for.
func (v voice) WorldEffect(w int32, p geom.BlockPos, id, data int32, to []int32) error {
	l, err := v.api.level(w)
	if err != nil {
		return err
	}
	at := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.5, Z: float64(p.Z) + 0.5}
	return v.around(l, at, effectReach, to, &out.WorldEvent{Code: registry.LevelEvent{Number: id}, Pos: p, Data: data})
}

const (
	particleReach     = 32.0
	fromAfarParticles = 512.0
)

func (v voice) WorldParticle(where Loc, kind int32, options []byte, count int32, spread geom.Vec3, speed float64, force bool, to []int32) error {
	l, p, _, err := v.api.place(where)
	if err != nil {
		return err
	}
	types := v.api.data.Reg["minecraft:particle_type"]
	if types == nil || kind < 0 || int(kind) >= len(types.Keys) {
		return fmt.Errorf("%w: no particle %d", ErrArgument, kind)
	}
	m := &out.Particles{Type: registry.ID(kind), Force: force, At: p, Speed: float32(speed), Count: count,
		Spread: [3]float32{float32(spread.X), float32(spread.Y), float32(spread.Z)}}
	if len(options) > 0 {
		x, n, err := nbt.DecodeNetwork(options)
		if err != nil || n != len(options) {
			return fmt.Errorf("%w: options of a particle: %w", ErrArgument, err)
		}
		if c, ok := x.(*nbt.Compound); ok {
			m.Options = v.api.named(c)
		}
	}
	reach := particleReach
	if force {
		reach = fromAfarParticles
	}
	return v.around(l, p, reach, to, m)
}

func (v voice) InvFree(id int32) error {
	if v.distant {
		v.api.later(func() { v.api.freeInventory(id) })
	} else {
		v.api.freeInventory(id)
	}
	return nil
}

func (v voice) ServerRestart() error {
	v.api.game.Restart()
	return nil
}

func (v voice) ServerTurn() error {
	v.api.later(func() { v.api.tellHost(func(h Host) error { return h.Turn() }) })
	return nil
}

func (v voice) ServerStop() error {
	v.api.game.Stop()
	return nil
}
