package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
)

// Machines that players build, each a few ticks of work. Run them with -covermode=count to see how much is done, whatever else the computer does.

// toggled puts power at a place and takes it away again.
func toggled(b *testing.B, s *scene, at pos) {
	on, tk := s.state("redstone_block"), &tick.Tick{}
	for b.Loop() {
		s.l.set(at, on, notify)
		s.pulse(tk, 6)
		s.l.set(at, block.Air, notify)
		s.pulse(tk, 6)
	}
}

// pulse lets redstone go on for some ticks, and nothing else.
func (s *scene) pulse(tk *tick.Tick, ticks int) {
	for range ticks {
		tk.Number++
		s.l.world.Time++
		s.b.runBlockTicks(tk)
		s.b.runBlockEvents(tk)
		s.b.runBlockEntities(tk)
		s.l.world.ClearChanges()
	}
}

func BenchmarkWireLine(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(1); x <= 15; x++ {
		s.put(p3(x, 1, 0), "redstone_wire")
	}
	toggled(b, s, p3(0, 1, 0))
}

func BenchmarkWireCarpet(b *testing.B) { carpet(b, Wires{}) }

func BenchmarkQuickCarpet(b *testing.B) { carpet(b, Wires{Quick: true}) }

func carpet(b *testing.B, w Wires) {
	s := newScene(b, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Wires = w }) }).floor()
	for x := int32(1); x <= 9; x++ {
		for z := int32(-4); z <= 4; z++ {
			s.put(p3(x, 1, z), "redstone_wire")
		}
	}
	toggled(b, s, p3(0, 1, 0))
}

func BenchmarkLampWall(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(1); x <= 12; x++ {
		s.put(p3(x, 1, 0), "redstone_lamp")
		s.put(p3(x, 1, 1), "redstone_lamp")
		s.put(p3(x, 1, -1), "redstone_lamp")
		s.put(p3(x, 2, 0), "redstone_wire")
	}
	toggled(b, s, p3(0, 2, 0))
}

func BenchmarkPistonRow(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(1); x <= 12; x++ {
		s.put(p3(x, 1, 0), "stone")
		s.put(p3(x, 1, 1), "sticky_piston[facing=south]")
		s.put(p3(x, 1, 2), "stone")
		s.put(p3(x, 2, 0), "redstone_wire")
	}
	toggled(b, s, p3(0, 2, 0))
	s.run(4)
	s.expect(p3(5, 1, 2), "stone")
}

// clocks fills a floor with loops of repeaters that never rest.
func clocks(s *scene) {
	for x := int32(-40); x < 40; x += 5 {
		for z := int32(-40); z < 40; z += 4 {
			s.put(p3(x, 1, z), "repeater[facing=west,delay=1]")
			s.put(p3(x+1, 1, z), "redstone_wire")
			s.put(p3(x+1, 1, z+1), "redstone_wire")
			s.put(p3(x, 1, z+1), "repeater[facing=east,delay=1]")
			s.put(p3(x-1, 1, z+1), "redstone_wire")
			s.put(p3(x-1, 1, z), "redstone_wire")
			s.put(p3(x+2, 1, z), "redstone_lamp")
			s.put(p3(x-1, 1, z-1), "redstone_block")
			s.run(1)
			s.put(p3(x-1, 1, z-1), "air")
		}
	}
	s.run(40)
}

func BenchmarkClocks(b *testing.B) { ticking(b, Wires{}) }

func BenchmarkQuickClocks(b *testing.B) { ticking(b, Wires{Quick: true}) }

func ticking(b *testing.B, w Wires) {
	s := newScene(b, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Wires = w }) }).floor()
	clocks(s)
	tk := &tick.Tick{}
	for b.Loop() {
		s.pulse(tk, 4)
	}
}

// BenchmarkSorter is a hall of item sorters: hoppers whose content comparators read, with torches and repeaters.
func BenchmarkSorter(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(-20); x < 20; x++ {
		s.put(p3(x, 3, 0), "hopper[facing=down]")
		s.stock(p3(x, 3, 0), 0, "stone", int32(1+(x+20)%60))
		s.put(p3(x, 3, 1), "comparator[facing=north]")
		s.put(p3(x, 2, 1), "stone")
		s.put(p3(x, 2, 2), "stone")
		s.put(p3(x, 3, 2), "redstone_wire")
		s.put(p3(x, 1, 2), "stone")
		s.put(p3(x, 1, 1), "redstone_wall_torch[facing=north]")
		s.put(p3(x, 2, 0), "hopper[facing=south]")
	}
	s.run(20)
	tk, a, c := &tick.Tick{}, s.item("stone", 40), s.item("stone", 2)
	for b.Loop() {
		for x := int32(-20); x < 20; x += 5 {
			s.l.storageAt(p3(x, 3, 0)).Inventory.Set(1, a)
		}
		s.pulse(tk, 8)
		for x := int32(-20); x < 20; x += 5 {
			s.l.storageAt(p3(x, 3, 0)).Inventory.Set(1, c)
		}
		s.pulse(tk, 8)
	}
}

// BenchmarkComputer is an adder with torches, repeaters and comparators in layers, like calculators are built.
func BenchmarkComputer(b *testing.B) {
	s := newScene(b).floor()
	for z := int32(-20); z < 20; z += 4 {
		for x := int32(1); x < 30; x += 6 {
			s.put(p3(x, 1, z), "redstone_wire")
			s.put(p3(x+1, 1, z), "stone")
			s.put(p3(x+1, 2, z), "redstone_wire")
			s.put(p3(x+2, 1, z), "redstone_wall_torch[facing=east]")
			s.put(p3(x+3, 1, z), "redstone_wire")
			s.put(p3(x+3, 1, z+1), "redstone_wire")
			s.put(p3(x+4, 1, z+1), "comparator[facing=west,mode=subtract]")
			s.put(p3(x+4, 1, z), "repeater[facing=west]")
			s.put(p3(x+5, 1, z), "redstone_wire")
			s.put(p3(x+5, 1, z+1), "redstone_wire")
		}
	}
	for z := int32(-20); z < 20; z++ {
		s.put(p3(0, 1, z), "redstone_wire")
	}
	toggled(b, s, p3(0, 1, -21))
}

func BenchmarkObserverChain(b *testing.B) {
	s := newScene(b).floor()
	for x := int32(1); x <= 30; x++ {
		s.put(p3(x, 1, 0), "observer[facing=west]")
	}
	toggled(b, s, p3(0, 1, 0))
}
