package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// decided changes some of the usual settings.
func decided(change func(*Settings)) func(*tick.Level) Settings {
	return func(*tick.Level) Settings {
		set := Usual()
		change(&set)
		return set
	}
}

func TestSettingsOfHoppers(t *testing.T) {
	line := func(change func(*Settings)) (s *scene, first, second int) {
		s = newScene(t, func(e *Env) { e.Settings = decided(change) }).floor()
		s.put(p3(0, 3, 0), "chest")
		s.put(p3(0, 2, 0), "hopper[facing=down]")
		s.put(p3(0, 1, 0), "chest")
		s.stock(p3(0, 3, 0), 0, "stone", 40)
		first = s.until(200, "the first items", func() bool { return s.count(p3(0, 1, 0)) > 0 })
		n := s.count(p3(0, 1, 0))
		second = s.until(200, "the next items", func() bool { return s.count(p3(0, 1, 0)) > n })
		return s, int(n), second
	}
	if _, n, pause := line(func(*Settings) {}); n != 1 || pause != 8 {
		t.Errorf("a hopper moves %d items every %d ticks", n, pause)
	}
	if _, n, pause := line(func(set *Settings) { set.HopperPause, set.HopperAmount = 20, 16 }); n != 16 || pause != 20 {
		t.Errorf("a hopper moves %d items every %d ticks, want 16 every 20", n, pause)
	}
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.HopperCheck = 50 }) }).floor()
	s.put(p3(0, 2, 0), "hopper[facing=down]")
	s.put(p3(0, 1, 0), "chest")
	s.run(2)
	s.stock(p3(0, 2, 0), 0, "stone", 1)
	if wait := s.until(200, "the item", func() bool { return s.count(p3(0, 1, 0)) > 0 }); wait < 40 {
		t.Errorf("a hopper looks again after %d ticks, want about 50", wait)
	}
}

func TestSettingsOfPlants(t *testing.T) {
	ripe := func(growth map[key.Key]int) (n int) {
		s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Growth = growth }) })
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 30
		s.fill(p3(-12, 0, -12), p3(12, 0, 12), "dirt")
		s.fill(p3(-4, 0, -4), p3(4, 0, 4), "farmland[moisture=7]")
		s.raw(p3(0, 0, 0), "water")
		s.fill(p3(-4, 1, -4), p3(-4, 1, 4), "wheat")
		s.run(1200)
		for z := int32(-4); z <= 4; z++ {
			if p := p3(-4, 1, z); s.name(p) == "wheat" {
				n += s.b.table.Get(s.l.get(p), block.Age)
			}
		}
		return n
	}
	none, usual, fast := ripe(map[key.Key]int{"minecraft:wheat": 0}), ripe(nil), ripe(map[key.Key]int{"minecraft:wheat": 400})
	if none != 0 || usual == 0 || fast < 2*usual {
		t.Errorf("wheat is %d, %d and %d steps old with a growth of 0, 100 and 400 percent", none, usual, fast)
	}

	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.Cane = 5 }) })
	s.random = true
	s.rules["minecraft:random_tick_speed"] = 300
	s.fill(p3(-3, 0, -3), p3(3, 0, 3), "dirt")
	s.raw(p3(1, 0, 0), "water")
	s.put(p3(0, 1, 0), "sugar_cane")
	s.until(60000, "a high plant", func() bool { return s.name(p3(0, 5, 0)) == "sugar_cane" })
	s.run(3000)
	s.expect(p3(0, 6, 0), "air")
}

func TestFrostCanBeSwitchedOff(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.NoFrost = true }) }).floor()
	s.sky.rain, s.random = true, true
	s.rules["minecraft:random_tick_speed"] = 100
	s.snowy()
	s.put(p3(5, 0, 5), "water")
	s.run(2000)
	s.expect(p3(5, 0, 5), "water")
	s.expect(p3(2, 1, 2), "air")
}
