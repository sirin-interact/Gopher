package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	brushStrokes  = 10 // that uncover what is inside
	brushPause    = 10 // ticks between two strokes that count
	dustStays     = 40 // ticks until it gathers again
	dustGathers   = 4  // ticks for two strokes less
	dustForgotten = 2  // strokes
	fromAnywhere  = noFace
)

// dusty is the data of suspicious sand and gravel. A loot table says what is inside until somebody brushes it.
type dusty struct {
	content Inventory
	strokes int
	from    face  // the side that was brushed first
	settles int64 // time from which on the dust gathers again
	next    int64 // time of the next stroke that counts
}

func newDusty(l *level, _ pos, _ state) entityData { return readDusty(l.b, nbt.NewCompound()) }

func readDusty(b *Blocks, saved *nbt.Compound) entityData {
	d := &dusty{content: b.env.Goods.Inventory(1), from: fromAnywhere}
	if x, ok := saved.Compound("item"); ok {
		d.content.Read(nbt.NewList(nbt.CompoundKind, x.Clone().Put("Slot", int8(0))))
	}
	return d
}

func (d *dusty) item() *nbt.Compound {
	list := d.content.Write()
	if list.Len() == 0 {
		return nil
	}
	x, _ := list.Items[0].(*nbt.Compound)
	x = x.Clone()
	x.Delete("Slot")
	return x
}

func (d *dusty) Save(into *nbt.Compound) {
	if into.Delete("item"); !into.Has("LootTable") {
		if x := d.item(); x != nil {
			into.Put("item", x)
		}
	}
}

// ClientData lets clients show what looks out of the block.
func (d *dusty) ClientData() *nbt.Compound {
	c := nbt.NewCompound()
	if d.from != fromAnywhere {
		c.Put("hit_direction", int8(d.from))
	}
	if x := d.item(); x != nil {
		c.Put("item", x)
	}
	return c
}

// cleared tells how much of the block is gone, from 0 to 3.
func (d *dusty) cleared() int {
	switch {
	case d.strokes == 0:
		return 0
	case d.strokes < 3:
		return 1
	case d.strokes < 6:
		return 2
	}
	return 3
}

// Brush takes dust off a block with a brush. It reports whether what was inside has come out.
func (b *Blocks) Brush(w *tick.Level, p geom.BlockPos, side geom.Face, by *entity.Entity, tool item.Stack) bool {
	l := b.of(w)
	s := l.get(p)
	info := &b.data.Blocks[b.table.Block(s)]
	l.happenBrush(p, s, info.Extra, by)
	e := l.entity(p)
	if e == nil {
		return false
	}
	d, ok := e.Data.(*dusty)
	if !ok {
		return false
	}
	if d.from == fromAnywhere {
		d.from = side
	}
	now := l.world.Time
	d.settles = now + dustStays
	if now < d.next {
		return false
	}
	d.next = now + brushPause
	if table, ok := e.Extra.String("LootTable"); ok {
		e.Extra.Delete("LootTable")
		e.Extra.Delete("LootTableSeed")
		b.env.Feats.Tell(by, feat.Feat{Kind: "minecraft:player_generates_container_loot", Name: key.Key(table)})
		if list := b.env.Spoils.Roll(w, nil, key.Key(table), &Broken{Pos: p, State: s, Tool: tool, By: by}); len(list) > 0 {
			d.content.Set(0, list[0])
		}
	}
	was := d.cleared()
	if d.strokes++; d.strokes >= brushStrokes {
		l.uncover(p, s, d, info.Extra)
		return true
	}
	l.schedule(p, s, 2)
	if now := d.cleared(); now != was {
		l.set(p, b.table.With(s, block.Dusted, now), notify)
	}
	l.refresh(p)
	return false
}

func (l *level) uncover(p pos, s state, d *dusty, about map[string]any) {
	at := block.Middle(block.Next(p, d.from))
	at.Y -= 0.125
	l.happen(p, "PARTICLES_AND_SOUND_BRUSH_BLOCK_COMPLETE", int32(s), 0)
	name, _ := about["turnsInto"].(string)
	plain, ok := l.b.table.Find(key.Key(name))
	if !ok {
		plain = block.Air
	}
	inside := d.content.Retire()
	l.set(p, plain, notify)
	for _, x := range inside {
		l.b.env.Beings.Throw(l.Level, at, geom.Vec3{}, x)
	}
}

func (l *level) happenBrush(p pos, s state, about map[string]any, by being) {
	name, ok := about["brushSound"].(string)
	if !ok {
		name = "minecraft:item.brush.brushing.generic"
	}
	l.sound(p, l.b.data.ID("minecraft:sound_event", key.Key(name)), 1, 1, by.ID)
}

// tickBrushable lets the dust gather again and the block fall.
func tickBrushable(l *level, p pos, s state) {
	if e := l.entity(p); e != nil {
		if d, ok := e.Data.(*dusty); ok {
			l.cover(p, s, d)
		}
	}
	tickFalling(l, p, l.get(p))
}

func (l *level) cover(p pos, s state, d *dusty) {
	if d.strokes == 0 {
		if l.b.table.Get(s, block.Dusted) > 0 {
			l.set(p, l.b.table.With(s, block.Dusted, 0), notify)
		}
		return
	}
	if l.world.Time >= d.settles {
		d.strokes = max(d.strokes-dustForgotten, 0)
		l.set(p, l.b.table.With(s, block.Dusted, d.cleared()), notify)
		d.settles = l.world.Time + dustGathers
	}
	if d.strokes == 0 {
		d.from, d.next = fromAnywhere, 0
		l.refresh(p)
		return
	}
	l.schedule(p, l.get(p), 2)
}
