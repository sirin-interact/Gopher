package plugapi

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Works are what plugins do with blocks and loot besides changing the world.
type Works interface {
	// Power returns what a block gets from a side, or the most from any when the side is noFace.
	Power(l *tick.Level, at geom.BlockPos, side uint8, strong bool) int32
	// Lid is false for a block without one.
	Lid(l *tick.Level, at geom.BlockPos, open bool) bool
	// Look tells a container that somebody begins or ends to look into it.
	Look(l *tick.Level, at geom.BlockPos, begins bool)
	Fertilize(l *tick.Level, at geom.BlockPos) bool
	// Order lets a block do something at once. It is false when it cannot.
	Order(l *tick.Level, at geom.BlockPos, what string, v *nbt.Compound) (answer any, ok bool)
	// Tree plans one, or nothing when there is no room.
	// Tree may be called on any goroutine when nobody else knows the level.
	Tree(l *tick.Level, at geom.BlockPos, species uint8, seed int64) ([]BlockSet, error)
	// EditSign is false where no sign is.
	EditSign(p *entities.Player, at geom.BlockPos, front bool) bool
	// Mine lets a player break a block with what it holds, however far it is.
	Mine(p *entities.Player, at geom.BlockPos) bool
	// BreakWhole destroys a block with the drops and the experience that a tool gets from it.
	BreakWhole(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) bool
	// Lectern returns the one at a place, or nil.
	Lectern(l *tick.Level, at geom.BlockPos) *container.Lectern

	HasLoot(table key.Key) bool
	// LootValues is what a table may ask for, with an exclamation mark in front of what has to be there. known is false for anything.
	LootValues(table key.Key) (values []string, known bool)
	Loot(l *tick.Level, at geom.BlockPos, table key.Key, o LootOf) ([]item.Stack, error)
}

// LootOf is what a loot table may depend on.
type LootOf struct {
	Seed           int64 // 0 for a random one
	Looted, Killer *entity.Entity
	Luck           float32
}

// working returns the level for an op about a place, once its chunk is there.
func (a *API) working(w int32, p geom.BlockPos) (*tick.Level, error) {
	if a.game.Works == nil {
		return nil, ErrUnsupported
	}
	l, _, err := a.chunk(w, p.Chunk())
	return l, err
}

func (o ops) BlockPower(w int32, p geom.BlockPos, face uint8, strong bool) (int32, error) {
	l, err := o.api.working(w, p)
	if err != nil {
		return 0, err
	}
	return o.api.game.Works.Power(l, p, face, strong), nil
}

func (t pluginThread) BlockPower(w int32, p geom.BlockPos, face uint8, strong bool) (int32, error) {
	if !t.ops.api.loaded(w, p.Chunk()) {
		return 0, ErrUnloaded
	}
	return t.ops.BlockPower(w, p, face, strong)
}

func (o ops) BlockLid(w int32, p geom.BlockPos, open bool) (bool, error) {
	l, err := o.api.working(w, p)
	if err != nil {
		return false, err
	}
	return o.api.game.Works.Lid(l, p, open), nil
}

func (o ops) BlockFertilize(w int32, p geom.BlockPos) (bool, error) {
	l, err := o.api.working(w, p)
	if err != nil {
		return false, err
	}
	return o.api.game.Works.Fertilize(l, p), nil
}

const treeReach = 1 // chunks around the trunk that a crown gets into

func (o ops) WorldTree(where Loc, species uint8, seed int64) ([]BlockSet, error) {
	a := o.api
	_, p, _, err := a.place(where)
	if err != nil {
		return nil, err
	}
	at := blockAt(p)
	l, err := a.working(where.W, at)
	if err != nil {
		return nil, err
	}
	for x := int32(-treeReach); x <= treeReach; x++ {
		for z := int32(-treeReach); z <= treeReach; z++ {
			if _, _, err := a.chunk(where.W, geom.ChunkPos{X: at.Chunk().X + x, Z: at.Chunk().Z + z}); err != nil {
				return nil, err
			}
		}
	}
	return a.game.Works.Tree(l, at, species, seed)
}

// WorldTree does not wait for chunks, which a plugin thread has nothing to do with.
func (t pluginThread) WorldTree(where Loc, species uint8, seed int64) ([]BlockSet, error) {
	at := geom.Vec3{X: where.X, Y: where.Y, Z: where.Z}
	for x := -treeReach; x <= treeReach; x++ {
		for z := -treeReach; z <= treeReach; z++ {
			if p := blockAt(at).Chunk(); !t.ops.api.loaded(where.W, geom.ChunkPos{X: p.X + int32(x), Z: p.Z + int32(z)}) {
				return nil, ErrUnloaded
			}
		}
	}
	return t.ops.WorldTree(where, species, seed)
}

// plot is a piece of land that is in no world yet.
type plot struct {
	world.Blocks
	corner geom.BlockPos
	side   int32
	top    int32
	states []byte
}

const (
	nowhere     = math.MaxUint16 // the state of a place that does not exist
	tallestLand = 4096
)

func (x *plot) Get(p geom.BlockPos) (registry.State, bool) {
	dx, dy, dz := p.X-x.corner.X, p.Y-x.corner.Y, p.Z-x.corner.Z
	if dx < 0 || dz < 0 || dy < 0 || dx >= x.side || dz >= x.side || p.Y >= x.top {
		return 0, false
	}
	at := 2 * ((int(dy)*int(x.side)+int(dz))*int(x.side) + int(dx))
	if at >= len(x.states) {
		return block.Air, true
	}
	s := binary.BigEndian.Uint16(x.states[at:])
	return registry.State(s), s != nowhere
}

func (o ops) LandTree(p geom.BlockPos, species uint8, seed int64, reach, depth uint8, top int32, around []byte) ([]BlockSet, error) {
	if o.api.game.Works == nil {
		return nil, ErrUnsupported
	}
	x := &plot{corner: geom.BlockPos{X: p.X - int32(reach), Y: p.Y - int32(depth), Z: p.Z - int32(reach)}, side: 2*int32(reach) + 1, top: top, states: around}
	if len(around)%2 != 0 || top <= x.corner.Y || top-x.corner.Y > tallestLand {
		return nil, fmt.Errorf("%w: no land for a tree", ErrArgument)
	}
	for i := 0; i < len(around); i += 2 {
		if s := binary.BigEndian.Uint16(around[i:]); s != nowhere && int(s) >= len(o.api.data.States) {
			return nil, fmt.Errorf("%w: no state %d", ErrArgument, s)
		}
	}
	return o.api.game.Works.Tree(&tick.Level{Dim: &world.Dimension{MinY: x.corner.Y, Sections: (top - x.corner.Y + 15) / 16}, Blocks: x}, p, species, seed)
}

func (o ops) PlayerEditSign(id int32, at geom.BlockPos, front bool) (bool, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return false, err
	}
	if o.api.game.Works == nil {
		return false, ErrUnsupported
	}
	return o.api.game.Works.EditSign(p, at, front), nil
}

func (o ops) LootKnown(table string) (bool, error) {
	if o.api.game.Works == nil {
		return false, ErrUnsupported
	}
	return o.api.game.Works.HasLoot(key.Key(table)), nil
}

func (o ops) LootRoll(table string, where Loc, seed int64, looted, killer int32, luck float32) ([]item.Stack, error) {
	a := o.api
	if a.game.Works == nil {
		return nil, ErrUnsupported
	}
	if !finite(float64(luck)) {
		return nil, fmt.Errorf("%w: a luck of %v", ErrArgument, luck)
	}
	l, p, _, err := a.place(where)
	if err != nil {
		return nil, err
	}
	of := LootOf{Seed: seed, Luck: luck}
	for id, to := range map[int32]**entity.Entity{looted: &of.Looted, killer: &of.Killer} {
		if id != nobody {
			if *to, err = a.entity(id); err != nil {
				return nil, err
			}
		}
	}
	list, err := a.game.Works.Loot(l, blockAt(p), key.Key(table), of)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return list, nil
}

const savedStatistics = "stats"

func (o ops) ServerSetStat(id [16]byte, kind, name string, value int32) error {
	a := o.api
	if s := a.game.Sessions.ByID(id); s != nil {
		return o.PlayerSetStat(int32(s.Body().ID), kind, name, value)
	}
	c, err := aside(a, "the data of a player who is away", func(ctx context.Context) (*nbt.Compound, error) { return a.game.Sessions.Saved(ctx, id) })
	if err != nil {
		return fmt.Errorf("read the data of player %s: %w", entity.UUID(id).String(), err)
	}
	if s := a.game.Sessions.ByID(id); s != nil { // has come meanwhile
		return o.PlayerSetStat(int32(s.Body().ID), kind, name, value)
	}
	if _, _, ok := scoreboard.StatisticOf(a.data, key.Key(kind), key.Key(name)); !ok || value < 0 {
		return fmt.Errorf("%w: %d for the statistic %s %s", ErrArgument, value, kind, name)
	}
	if !port.HasPlayed(c) {
		return fmt.Errorf("%w: nobody with the id %s has been here", ErrState, entity.UUID(id).String())
	}
	c = c.Clone()
	all, _ := c.Compound(savedStatistics)
	if all == nil {
		all = nbt.NewCompound()
		c.Put(savedStatistics, all)
	}
	counts, _ := all.Compound(kind)
	if counts == nil {
		counts = nbt.NewCompound()
		all.Put(kind, counts)
	}
	counts.Put(name, value)
	a.game.Sessions.PutSaved(id, c)
	return nil
}
