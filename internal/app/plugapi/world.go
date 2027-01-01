package plugapi

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// WorldChunk loads a chunk, and generates it if need be. Without load it reports whether the chunk goes at the end of the tick.
func (o ops) WorldChunk(w, x, z int32, load bool) (bool, error) {
	p := geom.ChunkPos{X: x, Z: z}
	if load {
		_, _, err := o.api.chunk(w, p)
		return err == nil, err
	}
	l, err := o.api.level(w)
	return err == nil && o.api.game.Chunks.Unload(l, p), err
}

// WorldChunkAsync answers with a note, for which the server thread has to be free to listen.
func (o ops) WorldChunkAsync(w, x, z int32, create bool, token int64) error {
	done := o.api.promise(token)
	o.api.request(w, geom.ChunkPos{X: x, Z: z}, create, func(err error) { done(err == nil) })
	return nil
}

// request loads a chunk without waiting and calls then between two ticks.
func (a *API) request(w int32, p geom.ChunkPos, create bool, then func(error)) {
	a.later(func() {
		l, err := a.level(w)
		if err == nil {
			err = checkChunk(p)
		}
		if err != nil {
			then(err)
			return
		}
		a.game.Chunks.Request(l, p, create, then)
	})
}

func (a *API) later(f func()) { a.opt.Loop.Post(f) }

// promise returns what answers an op with a token. A plugin host that has started since then uses the same tokens for its own.
func (a *API) promise(token int64) (done func(ok bool)) {
	era := a.era
	return func(ok bool) {
		if era == a.era {
			a.tellHost(func(h Host) error { return h.Done(token, ok) })
		}
	}
}

// WorldCreate also tells the plugins about the world. It comes to them before its first chunk.
func (o ops) WorldCreate(w NewWorld) (*WorldInfo, error) {
	a := o.api
	if namespace, path, ok := strings.Cut(w.Key, ":"); !ok || namespace == "" || path == "" || w.Name == "" {
		return nil, fmt.Errorf("%w: a world cannot have the key %q", ErrArgument, w.Key)
	}
	if at := w.Spawn; at != nil && !finite(at.X, at.Y, at.Z, float64(at.Yaw), float64(at.Pitch)) {
		return nil, fmt.Errorf("%w: a world cannot begin at %v", ErrArgument, *at)
	}
	if a.levelNamed(key.Key(w.Key)) != nil {
		return nil, fmt.Errorf("%w: the world %s is open already", ErrState, w.Key)
	}
	l, err := a.game.Worlds.Create(w)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrState, err)
	}
	a.Lands().WorldLoaded(l)
	info := a.worldInfo(l)
	return &info, nil
}

// WorldUnload reports false for the main world, for one with players and when another plugin keeps it.
func (o ops) WorldUnload(w int32, save bool) (bool, error) {
	a := o.api
	l, err := a.level(w)
	if err != nil || w == 0 || a.populated(l) {
		return false, err
	}
	if a.bus.Wants(event.KindWorldUnload) {
		e := event.WorldUnload{W: w}
		if a.bus.Fire(&e); e.Cancelled || a.populated(l) {
			return false, nil
		}
		if _, err := a.level(w); err != nil {
			return true, nil
		}
	}
	if err := a.game.Worlds.Unload(l, save); err != nil {
		a.log.Errorf("The world %s stays: %v", l.Dim.Key, err)
		return false, nil
	}
	a.sayGoodbye()
	a.turnBack(l)
	a.forgetWorld(w)
	return true, nil
}

func (a *API) populated(l *tick.Level) bool {
	return slices.ContainsFunc(a.game.Sessions.Players(), func(p *session.Player) bool { return p.Level() == l })
}

func (o ops) WorldLoaded(w, x, z int32) (bool, error) {
	l, err := o.api.level(w)
	return err == nil && l.Blocks.Column(geom.ChunkPos{X: x, Z: z}) != nil, err
}

// WorldPlayers returns those whom the plugins know. The sessions have everybody a little longer.
func (o ops) WorldPlayers(w int32) ([]int32, error) {
	l, err := o.api.level(w)
	if err != nil {
		return nil, err
	}
	players := o.api.game.Sessions.PlayersIn(l)
	list := make([]int32, 0, len(players))
	for _, p := range players {
		if x := o.api.peers.find(idOf(p.Body())); x != nil && !x.leavesWorld {
			list = append(list, x.id)
		}
	}
	return list, nil
}

// WorldTrackedBy returns the players whose clients have a chunk.
func (o ops) WorldTrackedBy(w, x, z int32) ([]int32, error) {
	l, err := o.api.level(w)
	if err != nil {
		return nil, err
	}
	var list []int32
	for _, p := range o.api.game.Sessions.Players() {
		if p.Level() == l && p.Viewer().Has(geom.ChunkPos{X: x, Z: z}) {
			list = append(list, idOf(p.Body()))
		}
	}
	return list, nil
}

var everywhere = Box{
	Min: geom.Vec3{X: math.Inf(-1), Y: math.Inf(-1), Z: math.Inf(-1)}, Max: geom.Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)},
}

// WorldCounts returns the sizes of the two indexes without describing
// entities or packing the coordinates of every chunk.
func (o ops) WorldCounts(w int32) (WorldCounts, error) {
	l, err := o.api.level(w)
	if err != nil {
		return WorldCounts{}, err
	}
	var chunks int32
	if blocks, ok := l.Blocks.(*world.World); ok {
		chunks = int32(blocks.Len())
	}
	if all, ok := l.Ents.(interface{ Len() int }); ok {
		return WorldCounts{Entities: int32(all.Len()), Chunks: chunks}, nil
	}
	var n int32
	l.Ents.InBox(geom.AABB{Min: everywhere.Min, Max: everywhere.Max}, func(*entity.Entity) bool {
		n++
		return true
	})
	return WorldCounts{Entities: n, Chunks: chunks}, nil
}

func (o ops) WorldEntities(w int32, box *Box) (Crowd, error) {
	l, err := o.api.level(w)
	if err != nil {
		return Crowd{}, err
	}
	var found Crowd
	if box == nil {
		box = &everywhere
		if all, ok := l.Ents.(interface{ Len() int }); ok {
			found.All = make([]int32, 0, all.Len())
		}
	}
	o.api.gather(l, geom.AABB{Min: box.Min, Max: box.Max}, &found, func(*entity.Entity) bool { return true })
	return found, nil
}

// WorldChunkEntities finds what has its place in a chunk. The index goes by boxes, which reach into other chunks.
func (o ops) WorldChunkEntities(w, x, z int32) (Crowd, error) {
	l, err := o.api.level(w)
	if err != nil {
		return Crowd{}, err
	}
	const width = 16
	low := geom.Vec3{X: float64(x) * width, Y: everywhere.Min.Y, Z: float64(z) * width}
	var found Crowd
	o.api.gather(l, geom.AABB{Min: low, Max: geom.Vec3{X: low.X + width, Y: everywhere.Max.Y, Z: low.Z + width}}, &found,
		func(e *entity.Entity) bool { return e.Body.Pos.Block().Chunk() == geom.ChunkPos{X: x, Z: z} })
	return found, nil
}

func (a *API) gather(l *tick.Level, box geom.AABB, found *Crowd, wanted func(*entity.Entity) bool) {
	l.Ents.InBox(box, func(e *entity.Entity) bool {
		if wanted(e) {
			if !e.Seen {
				found.Fresh = append(found.Fresh, a.infoOf(e))
			}
			found.All = append(found.All, idOf(e))
		}
		return true
	})
}

const (
	dropDelay   = 10 // ticks
	insideBlock = 0.25
	dropSpread  = 0.1
	dropSpeed   = 0.2
)

// WorldDropItem returns -1 when another plugin refused or took the item. A natural drop starts somewhere around the place.
func (o ops) WorldDropItem(where Loc, it item.Stack, natural bool) (int32, error) {
	a := o.api
	l, p, _, err := a.place(where)
	if err != nil {
		return nobody, err
	}
	if it.Count <= 0 {
		return nobody, fmt.Errorf("%w: nothing to drop", ErrArgument)
	}
	around := func(spread float64) float64 { return (rand.Float64()*2 - 1) * spread }
	if natural {
		p.X, p.Y, p.Z = p.X+around(insideBlock), p.Y+around(insideBlock), p.Z+around(insideBlock)
	}
	if _, _, err := a.chunk(where.W, blockAt(p).Chunk()); err != nil {
		return nobody, err
	}
	speed := geom.Vec3{X: around(dropSpread), Y: dropSpeed, Z: around(dropSpread)}
	return idOf(a.game.Entities.DropItem(l, p, speed, it, dropDelay)), nil
}

func (o ops) WorldSpawnPoint(w int32) (Loc, error) {
	l, err := o.api.level(w)
	if err != nil {
		return Loc{}, err
	}
	pos, look := o.api.game.Worlds.Spawn(l)
	return at(w, pos.Corner(), look), nil
}

const tickMillis = 50

func (o ops) WorldBorder(w int32) (Border, error) {
	l, err := o.api.level(w)
	if err != nil {
		return Border{}, err
	}
	b := o.api.game.Borders.Border(l)
	return Border{X: b.X, Z: b.Z, Size: b.Size, Target: b.Target, Millis: b.Ticks * tickMillis, Damage: b.Damage, Buffer: b.Buffer,
		Warn: b.Warn, WarnTime: b.WarnTicks / ticksPerSecond}, nil
}

const ticksPerSecond = 20

func (o ops) WorldSetBorder(w int32, b Border) error {
	l, err := o.api.level(w)
	if err != nil {
		return err
	}
	if !finite(b.X, b.Z, b.Size, b.Target, b.Damage, b.Buffer) {
		return ErrArgument
	}
	o.api.game.Borders.SetBorder(l, borderOf(b))
	return nil
}

func borderOf(b Border) cmds.Border {
	return cmds.Border{X: b.X, Z: b.Z, Size: b.Size, Target: b.Target, Ticks: b.Millis / tickMillis, Damage: b.Damage, Buffer: b.Buffer,
		Warn: b.Warn, WarnTicks: floored(float64(b.WarnTime) * ticksPerSecond)}
}

const clockRegistry = "minecraft:world_clock"

// clock finds a clock, or the one of the level for a number below 0. Versions without clocks have one with the number None.
func (a *API) clock(l *tick.Level, id int32) (registry.ID, error) {
	clocks := a.data.Reg[clockRegistry]
	if clocks == nil {
		return registry.None, nil
	}
	if id >= 0 {
		if int(id) >= len(clocks.Keys) {
			return registry.None, ErrArgument
		}
		return registry.ID(id), nil
	}
	if found := a.data.DefaultClock(l.Dim.Type); found != registry.None {
		return found, nil
	}
	return registry.None, ErrState
}

// WorldTime counts all ticks of the clock of a world. A world without a clock stands at 0.
func (o ops) WorldTime(w int32) (int64, error) {
	l, err := o.api.level(w)
	if err != nil {
		return 0, err
	}
	id, err := o.api.clock(l, -1)
	if err != nil {
		return 0, nil
	}
	return o.api.game.Clocks.Clock(l, id).Ticks, nil
}

func (o ops) WorldSetTime(w, clock int32, ticks int64) error {
	l, err := o.api.level(w)
	if err != nil {
		return err
	}
	id, err := o.api.clock(l, clock)
	if err != nil {
		return err
	}
	c := o.api.game.Clocks.Clock(l, id)
	c.Ticks = ticks
	o.api.game.Clocks.SetClock(l, id, c)
	return nil
}

func (a *API) rule(name string) (cmds.Rule, error) {
	if r, ok := a.game.Rules.Find(key.Key(name)); ok {
		return r, nil
	}
	return cmds.Rule{}, fmt.Errorf("%w: no game rule %q", ErrArgument, name)
}

func (o ops) WorldRule(w int32, name string) (string, error) {
	l, err := o.api.level(w)
	if err != nil {
		return "", err
	}
	r, err := o.api.rule(name)
	if err != nil {
		return "", err
	}
	return ruleText(r, o.api.game.Rules.Rule(l, r.Name)), nil
}

func ruleText(r cmds.Rule, v int32) string {
	if r.Switch {
		return strconv.FormatBool(v != 0)
	}
	return strconv.Itoa(int(v))
}

func (o ops) ServerRuleDefault(name string) (string, error) {
	r, err := o.api.rule(name)
	return ruleText(r, r.Default), err
}

// WorldSetRule reports false for a value the rule cannot have.
func (o ops) WorldSetRule(w int32, name, value string) (bool, error) {
	l, err := o.api.level(w)
	if err != nil {
		return false, err
	}
	r, err := o.api.rule(name)
	if err != nil {
		return false, err
	}
	v, ok := ruleValue(r, value)
	if ok {
		v, ok = o.api.Ruling(nil, l, r, v)
	}
	if ok {
		o.api.game.Rules.SetRule(l, r.Name, v)
	}
	return ok, nil
}

func (o ops) WorldExplode(where Loc, power float32, fire, breaks bool, source int32) (bool, error) {
	return o.WorldBlast(where, power, fire, breaks, source, false)
}

// WorldBlast is WorldExplode for a source that may be hurt as well.
func (o ops) WorldBlast(where Loc, power float32, fire, breaks bool, source int32, hurts bool) (bool, error) {
	if o.api.game.Blocks == nil {
		return false, ErrUnsupported
	}
	l, p, _, err := o.api.place(where)
	if err != nil {
		return false, err
	}
	e, err := o.api.optional(source)
	if err != nil {
		return false, err
	}
	return o.api.game.Blocks.Explode(l, p, power, fire, breaks, e, hurts), nil
}

// heightmaps are the maps by their place in the HeightMap enum of the Bukkit API. The two of world generation are gone in a
// finished chunk, where the map of the same blocks takes their place.
var heightmaps = [...]uint8{world.MotionBlocking, world.MotionBlockingNoLeaves, world.OceanFloor, world.OceanFloor, world.WorldSurface, world.WorldSurface}

func heightmap(kind uint8) (uint8, error) {
	if int(kind) >= len(heightmaps) {
		return 0, ErrArgument
	}
	return heightmaps[kind], nil
}

func (o ops) WorldHighest(w, x, z int32, kind uint8) (int32, error) {
	at, err := heightmap(kind)
	if err != nil {
		return 0, err
	}
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x >> 4, Z: z >> 4})
	if err != nil {
		return 0, err
	}
	return c.Height(at, x, z) - 1, nil
}

func (o ops) WorldHeightMap(w, x, z int32, kind uint8) ([]int32, error) {
	at, err := heightmap(kind)
	if err != nil {
		return nil, err
	}
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return nil, err
	}
	return columnHeights(c, at), nil
}

// The editor counts blocks from the bottom, with X varying fastest.
func columnHeights(c *world.Column, at uint8) []int32 {
	values := make([]int32, 16*16)
	for i := range values {
		values[i] = c.Height(at, int32(i&15), int32(i>>4)) - c.Dim.MinY
	}
	return values
}

// WorldSave returns when the files besides those of the chunks are written, and with flush also those.
func (o ops) WorldSave(w int32, flush bool) error {
	l, err := o.api.level(w)
	if err != nil {
		return err
	}
	if err := o.api.game.Worlds.Save(l, flush); err != nil {
		return fmt.Errorf("%w: %w", ErrState, err)
	}
	return nil
}

type ticketKey struct {
	plugin string
	w      int32
	at     geom.ChunkPos
}

// WorldTickets keeps a chunk loaded for a plugin or lets it go. It reports false when that was so already.
func (o ops) WorldTickets(w, x, z int32, plugin string, add bool) (bool, error) {
	l, err := o.api.level(w)
	if err != nil {
		return false, err
	}
	if plugin == "" {
		return false, fmt.Errorf("%w: a ticket of nobody", ErrArgument)
	}
	at := geom.ChunkPos{X: x, Z: z}
	if add {
		return o.api.hold(l, at, plugin), checkChunk(at)
	}
	return o.api.letGo(ticketKey{plugin, w, at}), nil
}

func (a *API) hold(l *tick.Level, at geom.ChunkPos, plugin string) bool {
	k := ticketKey{plugin, int32(l.Index), at}
	if a.tickets[k] != nil || checkChunk(at) != nil {
		return false
	}
	a.tickets[k] = a.game.Chunks.Hold(l, at)
	return true
}

func (a *API) letGo(k ticketKey) bool {
	release := a.tickets[k]
	if release == nil {
		return false
	}
	delete(a.tickets, k)
	release()
	return true
}
