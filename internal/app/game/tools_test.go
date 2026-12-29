package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// count returns how many items of a kind a player carries.
func (c *client) count(name key.Key) (n int32) {
	c.r.Helper()
	p := c.person()
	c.r.do(func() {
		for _, x := range p.screen.Inv.All() {
			if !x.Empty() && x.Item == c.r.items.Item("minecraft:"+name) {
				n += x.Count
			}
		}
	})
	return n
}

func TestBrushesAndHornsOfEveryVersion(t *testing.T) {
	haste = 4
	defer func() { haste = 1 }()
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		p := a.at()
		at := block.At(p)
		at.Z += 2
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:suspicious_sand{item:{id:\"minecraft:emerald\",count:1}}", at.X, at.Y, at.Z))
		a.settle()
		last := func() string { return r.run(fmt.Sprintf("execute if block %d %d %d minecraft:sand", at.X, at.Y, at.Z)) }
		r.must("give Alice minecraft:brush")
		a.look(0, 40)
		brush := in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0}}
		a.push(brush)
		a.wait(30)
		a.push(in.Dig{Action: in.ReleaseUse})
		if a.settle(); !has(b, func(m *out.BlockEntityData) bool {
			return m.Pos == at && strings.Contains(nbt.Format(m.Data), "emerald")
		}) {
			t.Error("nobody sees what is inside")
		}
		if s := r.run(fmt.Sprintf("execute if block %d %d %d minecraft:suspicious_sand[dusted=0]", at.X, at.Y, at.Z)); strings.Contains(s, "passed") {
			t.Error("the dust does not move")
		}
		a.wait(80)
		if s := r.run(fmt.Sprintf("execute if block %d %d %d minecraft:suspicious_sand[dusted=0]", at.X, at.Y, at.Z)); !strings.Contains(s, "passed") {
			t.Errorf("the dust does not gather again: %s", s)
		}
		a.push(brush)
		a.wait(105)
		if s := last(); !strings.Contains(s, "passed") {
			t.Errorf("at %v, the sand is still suspicious: %s", p, s)
		}
		if n := r.beings("item"); n != 1 && a.count("emerald") != 1 {
			t.Errorf("%d items came out", n)
		}
		a.push(in.Dig{Action: in.ReleaseUse})
		a.wait(20)
		if s := a.slot(0); !strings.Contains(s, "damage") {
			t.Errorf("the brush does not wear off: %s", s)
		}

		r.must("clear Alice")
		r.must(`give Alice minecraft:goat_horn[instrument="minecraft:ponder_goat_horn"]`)
		horns := func(c *client) (n int) {
			for _, m := range c.read() {
				if s, ok := m.(*out.Sound); ok && s.Name == "minecraft:item.goat_horn.sound.0" && s.Volume == 16 {
					n++
				}
			}
			return n
		}
		a.push(in.Use{})
		if a.settle(); horns(b) != 1 || horns(a) != 0 {
			t.Errorf("%d others and %d players hear the horn", horns(b), horns(a))
		}
		if !has(a, func(m *out.Cooldown) bool { return m.Ticks == 140 }) {
			t.Error("the horn has no pause")
		}
		a.push(in.Dig{Action: in.ReleaseUse}, in.Use{})
		if a.settle(); horns(b) != 1 {
			t.Error("the horn sounds again too soon")
		}
	})
}
