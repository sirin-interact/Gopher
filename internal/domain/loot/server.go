package loot

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Server answers what datapacks ask about more than the block, the entity or the place of a roll.
type Server interface {
	// Score and ScoreOf are false when there is no such objective or no score.
	Score(e *entity.Entity, objective string) (int32, bool)
	ScoreOf(holder, objective string) (int32, bool)
	// Storage returns nil when there is nothing. Nobody may change the result, nor that of Save.
	Storage(name key.Key) *nbt.Compound
	Save(*entity.Entity) *nbt.Compound
	Team(*entity.Entity) string
	// Name is the name that somebody has given an entity, or nil.
	Name(*entity.Entity) any
	// Profile returns what makes a head the one of a player, or nil for others.
	Profile(*entity.Entity) *nbt.Compound
	Effect(e *entity.Entity, id registry.ID) (level, ticks int32, ambient, visible, ok bool)
	Speed(*entity.Entity) (blocksPerTick geom.Vec3, fallen float64)
	Target(*entity.Entity) *entity.Entity
	Slot(e *entity.Entity, n int) (item.Stack, bool)
	Advanced(e *entity.Entity, advancement key.Key, criterion string) bool
	Learned(e *entity.Entity, recipe key.Key) bool
	Statistic(e *entity.Entity, kind, name key.Key) int32
	About(*entity.Entity) Entity
	Luck(*entity.Entity) float32
	// Time is what a clock shows at a place. No name stands for the usual one there.
	Time(w World, clock key.Key) (int64, bool)
	Light(w World, at geom.BlockPos) int32
	BlockData(w World, at geom.BlockPos) *nbt.Compound
	// Attribute returns a bool, a number or a text, or nil when nobody knows.
	Attribute(w World, at geom.Vec3, name key.Key) any
	// Resolve replaces scores, names and data in a text, with an entity as @s that may be nil.
	Resolve(text any, as *entity.Entity) any
}

// absent is the server of tables that are read on their own.
type absent struct{}

func (absent) Score(*entity.Entity, string) (int32, bool)                    { return 0, false }
func (absent) ScoreOf(string, string) (int32, bool)                          { return 0, false }
func (absent) Storage(key.Key) *nbt.Compound                                 { return nil }
func (absent) Save(*entity.Entity) *nbt.Compound                             { return nil }
func (absent) Team(*entity.Entity) string                                    { return "" }
func (absent) Name(*entity.Entity) any                                       { return nil }
func (absent) Profile(*entity.Entity) *nbt.Compound                          { return nil }
func (absent) Effect(*entity.Entity, registry.ID) (a, b int32, c, d, e bool) { return }
func (absent) Speed(*entity.Entity) (v geom.Vec3, fallen float64)            { return }
func (absent) Target(*entity.Entity) *entity.Entity                          { return nil }
func (absent) Slot(*entity.Entity, int) (item.Stack, bool)                   { return item.Stack{}, false }
func (absent) Advanced(*entity.Entity, key.Key, string) bool                 { return false }
func (absent) Learned(*entity.Entity, key.Key) bool                          { return false }
func (absent) Statistic(*entity.Entity, key.Key, key.Key) int32              { return 0 }
func (absent) Luck(*entity.Entity) float32                                   { return 0 }
func (absent) About(*entity.Entity) Entity                                   { return nil }
func (absent) Time(World, key.Key) (int64, bool)                             { return 0, false }
func (absent) Light(World, geom.BlockPos) int32                              { return 0 }
func (absent) BlockData(World, geom.BlockPos) *nbt.Compound                  { return nil }
func (absent) Attribute(World, geom.Vec3, key.Key) any                       { return nil }
func (absent) Resolve(text any, _ *entity.Entity) any                        { return text }

func (p *parser) server() Server {
	if s := p.tables.Server; s != nil {
		return s
	}
	return absent{}
}

// Being is an Entity that says which one it is.
type Being interface{ Being() *entity.Entity }

// beingOf returns nil for nobody, and for an entity that does not say who it is.
func beingOf(e Entity) *entity.Entity {
	if b, ok := e.(Being); ok {
		return b.Being()
	}
	return nil
}

// place is where a roll happens.
func (x *Context) place() geom.Vec3 {
	if x.IsExact {
		return x.Exact
	}
	return geom.Vec3{X: float64(x.At.X) + 0.5, Y: float64(x.At.Y) + 0.5, Z: float64(x.At.Z) + 0.5}
}
