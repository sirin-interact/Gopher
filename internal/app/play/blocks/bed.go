package blocks

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Bed is a whole bed. Way leads from the foot to the head.
type Bed struct {
	Head, Foot geom.BlockPos
	Way        geom.Face
	Taken      bool
	Covered    bool // there is no room above it
	Straw      bool
	Rule       BedRule
}

// BedTime says when a bed is good for something.
type BedTime uint8

const (
	InTheDark BedTime = iota
	Always
	Never
)

// Now reports whether a bed is good for something while it is dark or not.
func (t BedTime) Now(dark bool) bool { return t == Always || t == InTheDark && dark }

// BedRule is what the beds of a kind are good for in a dimension.
type BedRule struct {
	Sleep, Home BedTime
	Vanishes    bool   // when somebody gets up
	Refusal     string // JSON of the message that nobody can sleep now, empty for none

	bursts bool // when somebody wants to use one
}

func (s *settings) bedRule(name string) BedRule {
	r := BedRule{Home: Always}
	about, ok := s.Attributes["minecraft:gameplay/"+name].(map[string]any)
	if inner, set := about["argument"].(map[string]any); set {
		about = inner
	}
	if !ok {
		return r
	}
	times := map[any]BedTime{"always": Always, "when_dark": InTheDark, "never": Never}
	r.Sleep, r.Home = times[about["can_sleep"]], times[about["can_set_spawn"]]
	r.bursts = about["explodes"] == true || about["destroy_on_use"] == true
	r.Vanishes = about["destroy_on_leave"] == true
	if why := about["error_message"]; why != nil {
		text, _ := json.Marshal(why)
		r.Refusal = string(text)
	}
	return r
}

const strawBed = "StrawBedBlock"

func (l *level) bedRule(s state) *BedRule {
	if l.b.data.BlockOf(s).Class == strawBed {
		return &l.straws
	}
	return &l.beds
}

// Collapse takes a bed away that is only good for one night.
func (b *Blocks) Collapse(l *tick.Level, x Bed) {
	lvl := b.of(l)
	if s := lvl.get(x.Head); !lvl.kind(s).is(bed) {
		return
	}
	lvl.remove(x.Foot, rigid)
	lvl.remove(x.Head, notify)
	lvl.sound(x.Head, b.soundNamed("minecraft:block.straw_bed.break_leave"), 1, 1, 0)
}

// BedAt returns the bed that a block belongs to.
func (b *Blocks) BedAt(l *tick.Level, at geom.BlockPos) (Bed, bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(bed) || lvl.bedRule(s).bursts {
		return Bed{}, false
	}
	other := block.Next(at, lvl.otherHalf(s))
	if !lvl.completes(s, lvl.get(other)) {
		return Bed{}, false
	}
	x := Bed{Head: at, Foot: other, Way: b.table.Facing(s), Taken: b.table.Is(s, block.Occupied), Rule: *lvl.bedRule(s)}
	x.Straw = b.data.BlockOf(s).Class == strawBed
	if b.table.Get(s, block.Part) == block.Foot {
		x.Head, x.Foot = other, at
	}
	for _, half := range [...]pos{x.Head, x.Foot} {
		x.Covered = x.Covered || b.table.Any(lvl.get(block.Next(half, geom.Up)), registry.Suffocates)
	}
	return x, true
}

// AnchorAt returns the charges of a respawn anchor that works. ok is false when there is none.
func (b *Blocks) AnchorAt(l *tick.Level, at geom.BlockPos) (charges int, ok bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(anchor) || !lvl.anchorsWork {
		return 0, false
	}
	return b.table.Get(s, block.Charges), true
}

// SpendAnchor takes a charge out of a respawn anchor.
func (b *Blocks) SpendAnchor(l *tick.Level, at geom.BlockPos) {
	lvl := b.of(l)
	s := lvl.get(at)
	if n := b.table.Get(s, block.Charges); lvl.kind(s).is(anchor) && n > 0 {
		lvl.set(at, b.table.With(s, block.Charges, n-1), notify)
		lvl.sound(at, b.sounds.AnchorDeplete, 1, 1, 0)
	}
}
