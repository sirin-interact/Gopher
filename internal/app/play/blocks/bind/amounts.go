package bind

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// The folders with the numbers that components name.
const (
	wholeNumbers = "context_int_provider"
	realNumbers  = "context_float_provider"
)

type numberFile struct {
	folder string
	name   key.Key
}

func (f numberFile) path() string {
	return registry.PathOf(f.folder, f.name, ".json")
}

type number func(*loot.Context) float64

// measures returns a component whose numbers count for every use anew.
func (g *Goods) measures(s item.Stack, t registry.ID) (*nbt.Compound, bool) {
	if !g.counted {
		return nil, false
	}
	own, _ := g.Items.Get(s, t)
	about, ok := own.(*nbt.Compound)
	return about, ok
}

// spot is where a machine stands.
type spot struct {
	at  blocks.Place
	sky blocks.Sky
}

func (s *spot) Settle(at blocks.Place, sky blocks.Sky) { s.at, s.sky = at, sky }

// meter works out the numbers of a fuel for the machine at a place.
func (g *Goods) meter(at *spot, t registry.ID, lasts string) container.Meter {
	return func(s item.Stack) (int32, float32, bool) {
		about, ok := g.measures(s, t)
		if !ok || at.at.Level == nil {
			return 0, 0, false
		}
		x := g.occasion(at.at, at.sky, nil)
		times, _ := g.amount(x, about, lasts, wholeNumbers)
		speed, ok := g.amount(x, about, "speed_multiplier", realNumbers)
		if !ok {
			speed = 1
		}
		return int32(times), float32(speed), true
	}
}

const mostLayers = 7

func (g *Goods) Layers(at blocks.Place, sky blocks.Sky, by *entity.Entity, s item.Stack) (int32, bool) {
	about, ok := g.measures(s, g.Items.Types.Compostable)
	if !ok {
		return 0, false
	}
	x := g.occasion(at, sky, by)
	x.Tool = s
	n, _ := g.amount(x, about, "layers", wholeNumbers)
	return int32(min(max(n, 0), mostLayers)), true
}

// occasion is what the numbers of a component may ask about: a block and who uses something on it, which may be nobody.
func (g *Goods) occasion(at blocks.Place, sky blocks.Sky, by *entity.Entity) *loot.Context {
	state := at.State
	x := &loot.Context{Rand: g.rand, State: &state, At: at.Pos, World: sites.Site{Level: at.Level, Data: g.table.Data}}
	if sky != nil {
		x.Rain, x.Thunder = sky.Raining(at.Level), sky.Thundering(at.Level)
	}
	var e *world.BlockEntity
	if column := at.Level.Blocks.Column(at.Pos.Chunk()); column != nil {
		e = column.Entity(at.Pos)
	}
	g.about(x, e)
	x.Toucher = g.seen(by)
	return x
}

// seen is what loot tables may ask about somebody, nil about nobody.
func (g *Goods) seen(e *entity.Entity) loot.Entity {
	switch {
	case e == nil:
		return nil
	case g.Loot.Server != nil:
		return g.Loot.Server.About(e)
	}
	return self{e, g.flags}
}

// amount works out a number of a component, which is there itself or by the name of a file. It is false without that file.
func (g *Goods) amount(x *loot.Context, about *nbt.Compound, field, folder string) (float64, bool) {
	v, _ := about.Get(field)
	if n, ok := nbt.AsFloat64(v); ok {
		return n, true
	}
	name, _ := v.(string)
	f := numberFile{folder, key.Key(item.Canonical(name))}
	n, known := g.numbers[f]
	if !known {
		if _, there := g.Items.Data.File(f.path()); !there {
			return 0, false // not kept: clients may name anything
		}
		n = g.number(f)
		g.numbers[f] = n
	}
	if n == nil {
		return 0, false
	}
	return n(x), true
}

func (g *Goods) number(f numberFile) number {
	about := key.Key(f.folder + " " + string(f.name))
	whole, real, err := g.Loot.Number(f.name, f.folder)
	if err != nil {
		g.complain(about, err)
		return nil
	}
	return func(x *loot.Context) (v float64) {
		var err error
		if f.folder == wholeNumbers {
			var n int32
			n, err = whole(x)
			v = float64(n)
		} else {
			var n float32
			n, err = real(x)
			v = float64(n)
		}
		if err != nil {
			g.complain(about, err)
		}
		return v
	}
}

const mostBehaviours = 256 // that items have written out and that are kept

// putsOn is what dispensers do up to 26.3 with everything that can be worn and has no use of its own there.
var putsOn = registry.Dispense{Kinds: []string{"equip", "drop_item"}}

func (g *Goods) Dispense(s item.Stack) *registry.Dispense {
	t, data := g.Items.Types.DispenseBehavior, g.Items.Data
	v, _ := g.Items.Get(s, t)
	switch v := v.(type) {
	case string:
		if how := g.Behaviour(key.Key(v)); how != nil {
			return how
		}
	case *nbt.List:
		how, known := g.behaves[v]
		if !known {
			var err error
			if how, err = g.Loot.WrittenBehaviour(v); err != nil {
				g.complain(g.Items.Name("minecraft:item", s.Item), err)
			}
			if len(g.behaves) >= mostBehaviours {
				clear(g.behaves)
			}
			g.behaves[v] = how
		}
		if how != nil {
			return how
		}
	}
	like := g.Items.Like(s, t)
	if like == registry.None && t != registry.None {
		return &registry.Dispense{Sound: registry.None} // without the component nothing happens
	}
	var how *registry.Dispense
	if like != registry.None && int(like) < len(data.Dispense) {
		how = &data.Dispense[like]
	}
	if t == registry.None && (how == nil || slices.Equal(how.Kinds, putsOn.Kinds[1:])) && g.Items.EquipmentSlot(s) != "" {
		return &putsOn
	}
	return how
}

func (g *Goods) Behaviour(name key.Key) *registry.Dispense {
	if g.Items.Types.DispenseBehavior == registry.None { // datapacks for several versions may have such files all the same
		return nil
	}
	name = key.Key(item.Canonical(string(name)))
	how, known := g.behaves[name]
	if !known {
		var err error
		if how, known, err = g.Loot.Behaviour(name); err != nil {
			g.complain("dispense_behavior "+name, err)
		}
		if known {
			g.behaves[name] = how
		}
	}
	return how
}

func (g *Goods) Transformer(s item.Stack) string {
	t := g.Items.Types.BlockTransformer
	if name, ok := g.Items.Get(s, t); ok {
		if name, ok := name.(string); ok {
			return item.Canonical(name)
		}
	}
	if like := g.Items.Like(s, t); like != registry.None {
		return g.Items.Data.Items[like].Transformer
	}
	return ""
}

func (g *Goods) Transforms(name key.Key) ([]blocks.Transform, bool) {
	if !strings.Contains(string(name), ":") {
		return nil, false
	}
	list, known := g.changes[name]
	if !known {
		read, ok, err := g.Loot.Transformer(name)
		if err != nil {
			g.complain("block_transformer "+name, err)
		}
		if !ok {
			return nil, false
		}
		if err == nil {
			list = make([]blocks.Transform, len(read))
		}
		for i := range read {
			one := &read[i]
			list[i] = blocks.Transform{Transform: &one.Transform, Becomes: func(b *blocks.Blocks, l *tick.Level, at geom.BlockPos) (registry.State, bool) {
				return one.Becomes(g.rand, ground{sites.Site{Level: l, Data: g.table.Data}, b}, at)
			}}
		}
		g.changes[name] = list
	}
	return list, list != nil
}

// ground is a level that knows what can be where.
type ground struct {
	sites.Site
	blocks *blocks.Blocks
}

func (g ground) Stands(at geom.BlockPos, s registry.State) bool {
	return g.blocks.Stands(g.Level, at, s)
}
