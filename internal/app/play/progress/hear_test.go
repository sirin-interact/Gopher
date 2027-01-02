package progress

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// plugin is a listener that does something before it answers.
type plugin struct {
	entities.Quiet
	refuses bool
	do      func()
}

func (x *plugin) answer() bool {
	if x.do != nil {
		x.do()
	}
	return !x.refuses
}

func (x *plugin) Fishing(*entities.Player, *entities.Catch) bool             { return x.answer() }
func (x *plugin) Spawning(*entity.Entity, *tick.Level, entities.Reason) bool { return x.answer() }
func (x *plugin) Hurting(*entity.Entity, *entities.Hit) bool                 { return x.answer() }
func (x *plugin) Dying(*entity.Entity, *entities.Death) bool                 { return x.answer() }
func (x *plugin) Picking(_, _ *entity.Entity, _ int32) bool                  { return x.answer() }
func (x *plugin) Burning(_ *entity.Entity, ticks *int32, _ entities.Spark) bool {
	*ticks = 7
	return x.answer()
}
func (x *plugin) Touching(*entities.Player, *entity.Entity, entities.Touch) bool {
	return x.answer()
}
func (x *plugin) Attacking(*entities.Player, *entity.Entity, bool) bool { return x.answer() }
func (x *plugin) Respawning(*entities.Player, *entities.Place, bool)    { x.answer() }

func (x *plugin) Bending(_, _ *entity.Entity, _ *entities.BowShot) bool           { return x.answer() }
func (x *plugin) Breeding(_, _, _, _ *entity.Entity, _ item.Stack, _ *int32) bool { return x.answer() }
func (x *plugin) Consuming(*entities.Player, *item.Stack, bool, **item.Stack) bool {
	return x.answer()
}
func (x *plugin) Afflicting(_ *entity.Entity, _, _ entities.Effect, _ entities.Affliction, replace bool) (bool, bool) {
	return replace, x.answer()
}
func (x *plugin) Resting(_ *entities.Player, _ geom.BlockPos, how entities.BedResult, _ bool) entities.BedResult {
	if !x.answer() {
		return entities.NoReason
	}
	return how
}

func (s *scene) source(name string, by *entity.Entity) entities.Source {
	src := s.beings.Damage(key.MC(name))
	src.By = by
	return src
}

func (s *scene) stand() *entity.Entity {
	e := s.spawn("armor_stand", 2, 64, 1)
	e.Logic = &entities.Stand{Living: entities.Living{Health: 1}}
	return e
}

// hits lets a plugin decide about a hit that nothing holds off, and tells how it went.
func (s *scene) hits(next entities.Listener, e *entity.Entity, h *entities.Hit) bool {
	ok := s.Beings(next).Hurting(e, h)
	if ok && h.Done != nil {
		h.Done(entities.Harm{Dealt: h.Amount, Taken: h.Amount})
	}
	return ok
}

func TestHurting(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"cow":   {"player_hurt_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
		"melee": {"player_hurt_entity", `{"damage":{"type":{"direct_entity":{"type":"player"},"source_entity":{"type":"player"}}}}`},
		"shot":  {"player_hurt_entity", `{"damage":{"type":{"direct_entity":{"type":"item"}}}}`},
		"hurt":  {"entity_hurt_player", ""}, "burnt": {"entity_hurt_player", `{"damage":{"type":{"tags":[{"id":"is_fire","expected":true}]}}}`},
		"by_cow": {"entity_hurt_player", `{"damage":{"source_entity":{"type":"cow"}}}`}, "hard": {"entity_hurt_player", `{"damage":{"dealt":{"min":4}}}`},
	}, nil)
	a, b, cow := s.enter("Alice"), s.enter("Bob"), s.spawn("cow", 1, 64, 1)
	thing := s.beings.DropItem(s.level, geom.Vec3{Y: 70}, geom.Vec3{}, s.stack("egg", 1), 0)
	arrow := s.source("player_attack", a.Entity)
	arrow.Direct = thing
	for _, x := range []struct {
		about  string
		victim *entity.Entity
		src    entities.Source
		a, b   []string
	}{
		{"a player hits a cow", cow, s.source("player_attack", a.Entity), []string{"cow", "melee"}, nil},
		{"with an arrow", cow, arrow, []string{"cow", "shot"}, nil},
		{"a player hits a player", b.Entity, s.source("player_attack", a.Entity), []string{"melee"}, []string{"hurt"}},
		{"a cow hits a player", b.Entity, s.source("mob_attack", cow), nil, []string{"by_cow", "hurt"}},
		{"fire", a.Entity, s.source("in_fire", nil), []string{"burnt", "hurt"}, nil},
		{"a player hits a thing", thing, s.source("player_attack", a.Entity), nil, nil},
		{"a player hits an armor stand", s.stand(), s.source("player_attack", a.Entity), nil, nil},
		{"an arrow hits an armor stand", s.stand(), arrow, nil, nil},
	} {
		for _, next := range []*plugin{{}, {refuses: true}} {
			h := &entities.Hit{Source: x.src, Amount: 3}
			if got := s.hits(next, x.victim, h); got == next.refuses {
				t.Errorf("%s: %v", x.about, got)
			}
			if next.refuses {
				x.a, x.b = nil, nil
			}
			s.expect(a, x.about, x.a...)
			s.expect(b, x.about, x.b...)
		}
	}
	// A listener may do anything before it allows a hit.
	s.hits(&plugin{do: func() { s.beings.SetHealth(b.Entity, 0) }}, b.Entity, &entities.Hit{Source: s.source("player_attack", a.Entity), Amount: 1})
	s.expect(a, "the victim died in the middle")
	if !s.hits(&plugin{do: func() { s.Service.Leave(a.Player) }}, cow, &entities.Hit{Source: s.source("player_attack", a.Entity), Amount: 1}) || len(s.heard.hits) != 2 {
		t.Errorf("%d victims are remembered", len(s.heard.hits)) // the cow and Bob, of before
	}
}

// What an interaction makes of clicks and hits is what the official servers did.
func TestInteractions(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"clicked": {"player_interacted_with_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"interaction"}}}`},
		"stick":   {"player_interacted_with_entity", `{"item":{"items":"stick"}}`}, "egg": {"player_interacted_with_entity", `{"item":{"items":"egg"}}`},
		"hit":    {"player_hurt_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"interaction"}}}`},
		"one":    {"player_hurt_entity", `{"damage":{"dealt":{"min":1,"max":1},"taken":{"min":1,"max":1},"blocked":false}}`},
		"by_her": {"player_hurt_entity", `{"damage":{"source_entity":{"type":"player"}}}`}, "through": {"player_hurt_entity", `{"damage":{"type":{"direct_entity":{"type":"player"}}}}`},
		"generic": {"player_hurt_entity", `{"damage":{"type":{"tags":[{"id":"bypasses_armor","expected":true}]}}}`},
	}, nil)
	p, target, cow := s.enter("Alice"), s.spawn("interaction", 1, 64, 1), s.spawn("cow", 1, 64, 1)
	p.inv.Set(p.Held(), s.stack("stick", 1))
	p.inv.Set(inventory.Offhand, s.stack("egg", 1))
	s.turns(1, p)
	s.noticed(p)
	touches := func(e *entity.Entity, off bool) func(entities.Listener) bool {
		return func(l entities.Listener) bool { return l.Touching(p.Player, e, entities.Touch{Off: off}) }
	}
	hits := func(e *entity.Entity) func(entities.Listener) bool {
		return func(l entities.Listener) bool { return l.Attacking(p.Player, e, true) }
	}
	for _, x := range []struct {
		about string
		do    func(entities.Listener) bool
		want  []string
	}{
		{"a click", touches(target, false), []string{"clicked", "stick"}}, {"a click with the other hand", touches(target, true), []string{"clicked", "egg"}},
		{"a hit", hits(target), []string{"generic", "hit", "one"}}, {"a click on a cow", touches(cow, false), nil}, {"a hit on a cow", hits(cow), nil},
	} {
		if x.do(s.Beings(&plugin{refuses: true})) {
			t.Errorf("%s: a plugin cannot refuse", x.about)
		}
		s.expect(p, x.about+", which is refused")
		if !x.do(s.Beings(nil)) {
			t.Errorf("%s: refused", x.about)
		}
		s.expect(p, x.about, x.want...)
	}
}

// Methods of the listener that nobody here cares about reach the next one.
func TestListenersPassOn(t *testing.T) {
	s := noticing(t, nil, nil)
	ticks := int32(1)
	if s.Beings(&plugin{refuses: true}).Burning(nil, &ticks, entities.Spark{}) || ticks != 7 {
		t.Error("the listener of a plugin was left out")
	}
	asked := false
	s.Beings(&plugin{do: func() { asked = true }}).Respawning(s.enter("Alice").Player, &entities.Place{}, false)
	if !asked {
		t.Error("the listener of a plugin was not told of a respawn")
	}
	if !s.Beings(nil).Burning(nil, &ticks, entities.Spark{}) || s.Ground(nil).Wants() != 0 {
		t.Error("without a listener something is forbidden")
	}
}

func TestDying(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"kill": {"player_killed_entity", ""}, "cow": {"player_killed_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
		"far":    {"player_killed_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"distance":{"horizontal":{"min":20}}}}}`},
		"fell":   {"player_killed_entity", `{"killing_blow":{"tags":[{"id":"is_fall","expected":true}]}}`},
		"killed": {"entity_killed_player", ""}, "by_cow": {"entity_killed_player", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
	}, nil)
	a, b, cow := s.enter("Alice"), s.enter("Bob"), s.spawn("cow", 1, 64, 1)
	thing := s.beings.DropItem(s.level, geom.Vec3{Y: 70}, geom.Vec3{}, s.stack("egg", 1), 0)
	fall := s.source("fall", nil)
	for _, x := range []struct {
		about  string
		victim *entity.Entity
		src    entities.Source
		hitBy  *entity.Entity
		ago    uint64
		a, b   []string
	}{
		{"by a player", cow, s.source("player_attack", a.Entity), nil, 0, []string{"cow", "kill"}, nil},
		{"far away", s.spawn("cow", 30, 64, 0), s.source("player_attack", a.Entity), nil, 0, []string{"cow", "far", "kill"}, nil},
		{"by itself", cow, fall, nil, 0, nil, nil},
		{"by itself, long after a hit", cow, fall, a.Entity, 101, nil, nil},
		{"by itself, after a hit", cow, fall, a.Entity, 100, []string{"cow", "fell", "kill"}, nil},
		{"by another being, after a hit", cow, s.source("mob_attack", s.spawn("cow", 2, 64, 1)), a.Entity, 40, []string{"cow", "kill"}, nil},
		{"by another player, after a hit", cow, s.source("player_attack", b.Entity), a.Entity, 40, nil, []string{"cow", "kill"}},
		{"after a hit by a cow", b.Entity, fall, cow, 1, nil, nil},
		{"a player by a player", b.Entity, s.source("player_attack", a.Entity), nil, 0, []string{"kill"}, []string{"killed"}},
		{"a player by a cow", b.Entity, s.source("mob_attack", cow), nil, 0, nil, []string{"by_cow", "killed"}},
		{"a player by itself", b.Entity, s.source("player_attack", b.Entity), nil, 0, nil, nil},
		{"a player by itself, after a hit", b.Entity, s.source("player_attack", b.Entity), a.Entity, 9, []string{"kill"}, nil},
		{"a player by falling, after it hit itself", b.Entity, fall, b.Entity, 1, nil, nil},
		{"a player by a thing", b.Entity, s.source("cactus", thing), nil, 0, nil, nil},
		{"an armor stand by a player", s.stand(), s.source("player_attack", a.Entity), nil, 0, nil, nil},
		{"an armor stand by falling, after a hit", s.stand(), fall, a.Entity, 1, nil, nil},
	} {
		for _, age := range []int32{0, 5000} { // time does not depend on the age of the victim
			for _, next := range []*plugin{{refuses: true}, {}} {
				if x.hitBy != nil {
					s.Beings(nil).Hurting(x.victim, &entities.Hit{Source: s.source("player_attack", x.hitBy), Amount: 1})
				}
				for range x.ago {
					x.victim.Age += age
					s.turns(1, a, b)
				}
				s.noticed(a)
				s.noticed(b)
				if got := s.Beings(next).Dying(x.victim, &entities.Death{Source: x.src}); got == next.refuses {
					t.Errorf("%s: %v", x.about, got)
				}
				if next.refuses {
					s.expect(a, x.about+", which is refused")
					s.expect(b, x.about+", which is refused")
					continue
				}
				s.expect(a, x.about, x.a...)
				s.expect(b, x.about, x.b...)
				if len(s.heard.hits) > 0 {
					t.Errorf("%s: the dead are remembered", x.about)
				}
			}
		}
	}
	s.Beings(nil).Hurting(cow, &entities.Hit{Source: s.source("player_attack", a.Entity), Amount: 1})
	s.Service.Leave(a.Player)
	s.Beings(nil).Dying(cow, &entities.Death{Source: fall})
	s.expect(b, "the killer has left")
}

// Measured with a ghast and with a pig on a horse: a being counts as if it was in the world of the player.
func TestBeingsInAnotherWorld(t *testing.T) {
	in := func(part, dim string) [2]string {
		return [2]string{"player_killed_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{` + part + `"location":{"dimension":"` + dim + `"}}}` + strings.Repeat("}", strings.Count(part, "{")) + `}`}
	}
	s := noticing(t, map[string][2]string{"above": in("", "overworld"), "below": in("", "the_nether"), "mount_above": in(`"vehicle":{`, "overworld"), "mount_below": in(`"vehicle":{`, "the_nether"),
		"rider_above": in(`"vehicle":{"passenger":{`, "overworld"), "rider_below": in(`"vehicle":{"passenger":{`, "the_nether")}, nil)
	below := s.addLevel(1, nether, 1)
	p, cow, horse := s.enter("Alice"), s.spawn("cow", 1, 64, 1), s.spawn("cow", 1, 64, 1)
	cow.Vehicle, horse.Riders = horse.ID, append(horse.Riders, cow.ID)
	for _, x := range []struct {
		to   *tick.Level
		want []string
	}{{s.level, []string{"above", "mount_above", "rider_above"}}, {below, []string{"below", "mount_below", "rider_below"}}} {
		s.move(p, x.to, 1, 64, 1)
		s.noticed(p)
		s.Beings(nil).Dying(cow, &entities.Death{Source: s.source("player_attack", p.Entity)})
		s.expect(p, "a player in "+string(x.to.Dim.Key), x.want...)
	}
}

// Measured with kills by a sword, by an arrow and by lava after a hit, which are all alike.
func TestBlowsNearCatalysts(t *testing.T) {
	blow := func(what string) [2]string {
		return [2]string{"kill_mob_near_sculk_catalyst", what}
	}
	s := noticing(t, map[string][2]string{
		"any": blow(""), "blow": blow(`{"killing_blow":{}}`), "by_cow": blow(`{"killing_blow":{"source_entity":{"type":"cow"}}}`), "by_player": blow(`{"killing_blow":{"source_entity":{"type":"player"}}}`),
		"fell": blow(`{"killing_blow":{"tags":[{"id":"is_fall","expected":true}]}}`), "other": blow(`{"killing_blow":{"tags":[{"id":"is_fall","expected":false}]}}`),
	}, nil)
	p := s.enter("Alice")
	s.Happened(p.Player, "minecraft:kill_mob_near_sculk_catalyst", Happening{Entity: s.spawn("cow", 1, 64, 1)})
	s.expect(p, "a kill", "any", "blow", "by_player", "other")
}

// Nobody is remembered for ever.
func TestOldHits(t *testing.T) {
	s := noticing(t, nil, nil)
	p := s.enter("Alice")
	for i := range 400 {
		cow := s.spawn("cow", 1, 64, 1)
		s.Beings(nil).Hurting(cow, &entities.Hit{Source: s.source("player_attack", p.Entity), Amount: 1})
		if s.turns(1, p); len(s.heard.hits) > creditLasts+sweepEvery+1 {
			t.Fatalf("%d victims are remembered in tick %d", len(s.heard.hits), i)
		}
	}
	s.turns(creditLasts+sweepEvery, p)
	if len(s.heard.hits) != 0 {
		t.Errorf("%d victims are still remembered", len(s.heard.hits))
	}
}

func TestPicking(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"player": {"thrown_item_picked_up_by_player", ""}, "being": {"thrown_item_picked_up_by_entity", ""},
		"from_cow": {"thrown_item_picked_up_by_player", `{"item":{"items":"egg"},"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
		"to_cow":   {"thrown_item_picked_up_by_entity", `{"item":{"items":"egg"},"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
	}, nil)
	below := s.addLevel(1, nether, 1)
	a, b, cow := s.enter("Alice"), s.enter("Bob"), s.spawn("cow", 1, 64, 1)
	for _, x := range []struct {
		about string
		taker *entity.Entity
		by    entity.UUID
		a, b  []string
	}{
		{"from a dispenser", a.Entity, entity.UUID{}, nil, nil}, {"its own", a.Entity, a.UUID, nil, nil},
		{"from somebody unknown", a.Entity, entity.UUID{9: 9}, nil, nil},
		{"from another player", a.Entity, b.UUID, []string{"player"}, nil}, {"from a cow", a.Entity, cow.UUID, []string{"from_cow", "player"}, nil},
		{"a cow from a player", cow, b.UUID, nil, []string{"being", "to_cow"}}, {"a cow from a cow", cow, s.spawn("cow", 5, 64, 1).UUID, nil, nil},
	} {
		dropped := func() *entity.Entity {
			e := s.beings.DropItem(s.level, geom.Vec3{X: 1, Y: 64, Z: 1}, geom.Vec3{}, s.stack("egg", 1), 0)
			e.Logic.(*entities.Item).Thrower = x.by
			return e
		}
		if s.Beings(&plugin{refuses: true}).Picking(x.taker, dropped(), 0) {
			t.Error("a listener was not heard")
		}
		s.expect(a, x.about+", which is refused")
		s.expect(b, x.about+", which is refused")
		gone := dropped()
		s.Beings(&plugin{do: func() { s.level.Ents.Remove(gone.ID, entity.Discarded) }}).Picking(x.taker, gone, 0)
		s.expect(a, x.about+", which a plugin took away")
		s.expect(b, x.about+", which a plugin took away")
		s.Beings(nil).Picking(x.taker, dropped(), 0)
		s.expect(a, x.about, x.a...)
		s.expect(b, x.about, x.b...)
	}
	s.move(b, below, 0, 64, 0)
	e := s.beings.DropItem(s.level, geom.Vec3{X: 1, Y: 64, Z: 1}, geom.Vec3{}, s.stack("egg", 1), 0)
	e.Logic.(*entities.Item).Thrower = b.UUID
	s.Beings(nil).Picking(cow, e, 0)
	s.expect(b, "from another level", "being", "to_cow")
}

func TestEatingShootingAndSleeping(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"ate": {"consume_item", ""}, "egg": {"consume_item", `{"item":{"items":"egg"}}`},
		"shot": {"shot_crossbow", ""}, "crossbow": {"shot_crossbow", `{"item":{"items":"crossbow"}}`}, "slept": {"slept_in_bed", ""},
	}, nil)
	p, cow := s.enter("Alice"), s.spawn("cow", 1, 64, 1)
	eats := func(name string) func(entities.Listener) bool {
		return func(l entities.Listener) bool {
			st, left := s.stack(name, 1), (*item.Stack)(nil)
			return l.Consuming(p.Player, &st, false, &left)
		}
	}
	shoots := func(by *entity.Entity, bow string) func(entities.Listener) bool {
		return func(l entities.Listener) bool {
			return l.Bending(by, cow, &entities.BowShot{Bow: s.stack(bow, 1), Arrow: s.stack("stick", 1)})
		}
	}
	sleeps := func(how entities.BedResult) func(entities.Listener) bool {
		return func(l entities.Listener) bool { return l.Resting(p.Player, geom.BlockPos{}, how, false) == how }
	}
	for _, x := range []struct {
		about string
		do    func(entities.Listener) bool
		want  []string
	}{
		{"eats an egg", eats("egg"), []string{"ate", "egg"}}, {"eats coal", eats("coal"), []string{"ate"}},
		{"shoots a crossbow", shoots(p.Entity, "crossbow"), []string{"crossbow", "shot"}}, {"shoots a bow", shoots(p.Entity, "bow"), nil},
		{"a cow shoots", shoots(cow, "crossbow"), nil},
		{"sleeps", sleeps(entities.Sleeps), []string{"slept"}}, {"cannot sleep", sleeps(entities.NotNow), nil},
	} {
		if x.do(s.Beings(&plugin{refuses: true})) {
			t.Errorf("%s: a listener was not heard", x.about)
		}
		s.expect(p, x.about+", which is refused")
		if !x.do(s.Beings(nil)) {
			t.Errorf("%s: forbidden by nobody", x.about)
		}
		s.expect(p, x.about, x.want...)
	}
	eats("egg")(s.Beings(&plugin{do: func() { s.Service.Leave(p.Player) }})) // must not crash
}

func TestBreeding(t *testing.T) {
	is := func(kind string) string {
		return `{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"` + kind + `"}}`
	}
	s := noticing(t, map[string][2]string{
		"bred": {"bred_animals", ""}, "calf": {"bred_animals", `{"child":` + is("cow") + `}`},
		"parents": {"bred_animals", `{"parent":` + is("cow") + `,"partner":` + is("player") + `}`},
	}, nil)
	a, b := s.enter("Alice"), s.enter("Bob")
	mother, child, points := s.spawn("cow", 1, 64, 1), s.spawn("cow", 1, 64, 1), int32(1)
	breeds := func(l entities.Listener, father, by *entity.Entity) bool {
		return l.Breeding(child, mother, father, by, item.Stack{}, &points)
	}
	if breeds(s.Beings(&plugin{refuses: true}), mother, a.Entity) {
		t.Error("a listener was not heard")
	}
	s.expect(a, "refused")
	for _, by := range []*entity.Entity{nil, mother} {
		if !breeds(s.Beings(nil), mother, by) {
			t.Error("forbidden by nobody")
		}
		s.expect(a, "no player has fed them")
	}
	breeds(s.Beings(nil), mother, a.Entity)
	s.expect(a, "fed by Alice", "bred", "calf")
	breeds(s.Beings(nil), b.Entity, a.Entity)
	s.expect(a, "each parent", "bred", "calf", "parents")
	s.expect(b, "somebody else")
	breeds(s.Beings(&plugin{do: func() { mother.Removed = entity.Discarded }}), mother, a.Entity)
	s.expect(a, "a parent has gone meanwhile")
}

// hand is a player as blocks see it.
type hand struct {
	blocks.Player
	p         *person
	main, off item.Stack
}

func (h *hand) Body() *entity.Entity { return h.p.Entity }
func (h *hand) Held(off bool) item.Stack {
	if off {
		return h.off
	}
	return h.main
}

type builder struct {
	blocks.Quiet
	refuses bool
	do      func()
}

func (x *builder) Placing(blocks.Player, blocks.Place, registry.State, []blocks.Change, geom.BlockPos, bool) bool {
	if x.do != nil {
		x.do()
	}
	return !x.refuses
}

func TestPlacing(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"placed": {"placed_block", ""}, "stick": {"placed_block", `{"location":{"type":"minecraft:match_tool","predicate":{"items":"stick"}}}`},
		"state": {"placed_block", `{"location":{"type":"minecraft:match_block","blocks":"snow","state":{"layers":"3"}}}`},
		"place": {"placed_block", `{"location":{"type":"minecraft:location_check","predicate":{"block":{"blocks":"snow"}}}}`},
		"under": {"placed_block", `{"location":{"type":"minecraft:location_check","offsetY":-1,"predicate":{"block":{"blocks":"stone"}}}}`},
	}, nil)
	p := s.enter("Alice")
	h := &hand{p: p, main: s.stack("stick", 1), off: s.stack("coal", 1)}
	s.blocks.Put(2, 63, 0, "stone")
	place := func(next blocks.Listener, off bool) bool {
		s.blocks.Put(2, 64, 0, "snow[layers=3]") // it is in the world already when listeners are asked
		at := blocks.Place{Level: s.level, Pos: geom.BlockPos{X: 2, Y: 64}, State: s.state("snow[layers=3]")}
		return s.Ground(next).Placing(h, at, 0, nil, geom.BlockPos{X: 2, Y: 63}, off)
	}
	if !place(nil, false) {
		t.Error("forbidden by nobody")
	}
	s.expect(p, "with the main hand", "place", "placed", "state", "stick", "under")
	place(nil, true)
	s.expect(p, "with the other hand", "place", "placed", "state", "under")
	if place(&builder{refuses: true}, false) {
		t.Error("a listener was not heard")
	}
	s.expect(p, "refused")
	place(&builder{do: func() { s.blocks.Put(2, 64, 0, "stone") }}, false)
	s.expect(p, "a plugin has put something else there")
	place(&builder{do: func() { h.main = item.Stack{} }}, false)
	s.expect(p, "a plugin has emptied the hand", "place", "placed", "state", "stick", "under")
	place(&builder{do: func() { s.Service.Leave(p.Player) }}, false) // must not crash
}

func TestFishingAndTotems(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"hooked": {"fishing_rod_hooked", ""}, "egg": {"fishing_rod_hooked", `{"item":{"items":"egg"}}`}, "rod": {"fishing_rod_hooked", `{"rod":{"items":"stick"}}`},
		"cow":   {"fishing_rod_hooked", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
		"saved": {"used_totem", ""}, "stick": {"used_totem", `{"item":{"items":"stick"}}`}, "coal": {"used_totem", `{"item":{"items":"coal"}}`},
	}, nil)
	p, cow, hook := s.enter("Alice"), s.spawn("cow", 1, 64, 1), s.spawn("cow", 2, 64, 1)
	egg := s.beings.DropItem(s.level, geom.Vec3{Y: 70}, geom.Vec3{}, s.stack("egg", 1), 0)
	hook.Type = egg.Type
	catches := func(state entities.FishState, got *entity.Entity) func(entities.Listener) bool {
		return func(l entities.Listener) bool {
			return l.Fishing(p.Player, &entities.Catch{State: state, Hook: hook, Got: got, Rod: s.stack("stick", 1)})
		}
	}
	revives := func(e *entity.Entity, hand uint8) func(entities.Listener) bool {
		return func(l entities.Listener) bool { return l.Reviving(e, hand) == (hand != entities.NoTotem) }
	}
	p.screen.Inv.Set(p.Player.Held, s.stack("stick", 1))
	p.screen.Inv.Set(inventory.Offhand, s.stack("coal", 1))
	s.turns(1, p)
	s.noticed(p)
	for _, x := range []struct {
		about string
		do    func(entities.Listener) bool
		want  []string
	}{
		{"casts", catches(entities.Casting, nil), nil}, {"reels in", catches(entities.ReelIn, nil), nil},
		{"catches an egg", catches(entities.CaughtFish, egg), []string{"egg", "hooked", "rod"}},
		{"pulls a cow", catches(entities.CaughtEntity, cow), []string{"cow", "hooked", "rod"}},
		{"is saved by the main hand", revives(p.Entity, entities.MainHand), []string{"saved", "stick"}},
		{"is saved by the other hand", revives(p.Entity, entities.OffHand), []string{"coal", "saved"}},
		{"has no totem", revives(p.Entity, entities.NoTotem), nil}, {"a cow is saved", revives(cow, entities.MainHand), nil},
	} {
		s.Beings(&plugin{refuses: true}).Fishing(p.Player, &entities.Catch{State: entities.CaughtFish, Hook: hook, Got: egg})
		s.expect(p, x.about+", which is refused")
		if !x.do(s.Beings(nil)) {
			t.Errorf("%s: a wrong answer", x.about)
		}
		s.expect(p, x.about, x.want...)
	}
}

// The official server counts it as doing something with a minecart to get into it, since 26.3.
func TestGettingIntoMinecarts(t *testing.T) {
	for _, protocol := range []int32{cartsCount - 1, cartsCount} {
		s := noticing(t, map[string][2]string{"touched": {"player_interacted_with_entity", ""}}, func(e *Env) { e.Items.Data.Version.Protocol = protocol })
		p := s.enter("Alice")
		s.noticed(p)
		s.Touched(p.Player, s.spawn("cow", 1, 64, 1), item.Stack{})
		s.expect(p, "a cow", "touched")
		if s.Touched(p.Player, s.spawn("minecart", 1, 64, 1), item.Stack{}); protocol < cartsCount {
			s.expect(p, "a minecart")
		} else {
			s.expect(p, "a minecart", "touched")
		}
	}
}

func TestFeats(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"golem": {"summoned_entity", `{"entity":{"type":"minecraft:entity_properties","entity":"this","predicate":{"type":"cow"}}}`},
		"hit":   {"target_hit", ""}, "bullseye": {"target_hit", `{"signal_strength":15,"projectile":{"type":"minecraft:entity_properties","entity":"this","predicate":{"distance":{"horizontal":{"min":30}}}}}`},
		"beacon": {"construct_beacon", `{"level":{"min":1}}`}, "full": {"construct_beacon", `{"level":4}`},
		"glass": {"crafter_recipe_crafted", `{"recipe_id":"a:glass"}`}, "loot": {"player_generates_container_loot", `{"loot_table":"a:chest"}`},
		"eggs":    {"crafter_recipe_crafted", `{"recipe_id":"a:glass","ingredients":[{"items":"egg","count":{"min":2}}]}`},
		"touched": {"player_interacted_with_entity", `{"item":{"items":"egg"}}`}, "bare": {"player_interacted_with_entity", `{"item":{"count":{"max":0}}}`},
	}, nil)
	a, far := s.enter("Alice"), s.enter("Bob")
	s.move(far, s.level, 40, 64, 1)
	s.noticed(far)
	at := blocks.Place{Level: s.level, Pos: geom.BlockPos{X: 1, Y: 64, Z: 1}}
	arrow := s.spawn("cow", 1, 64, 1)
	arrow.Logic = &entities.Projectile{Owner: far.UUID}
	cow := s.spawn("cow", 1, 64, 1)
	beaconFrom := func(x, y, z float64) func() {
		return func() {
			s.move(a, s.level, x, y, z)
			s.Feat(at, blocks.BeaconLit, nil, "", 1, nil)
		}
	}
	for _, x := range []struct {
		about  string
		do     func()
		a, far []string
	}{
		{"a golem", func() { s.Beings(nil).Spawning(cow, s.level, "BUILD_IRONGOLEM") }, []string{"golem"}, nil},
		{"a cow", func() { s.Beings(nil).Spawning(cow, s.level, entities.Naturally) }, nil, nil},
		{"a refused golem", func() { s.Beings(&plugin{refuses: true}).Spawning(cow, s.level, "BUILD_IRONGOLEM") }, nil, nil},
		{"a shot from afar", func() { s.Feat(at, blocks.TargetHit, arrow, "", 15, nil) }, nil, []string{"bullseye", "hit"}},
		{"a bad shot", func() { s.Feat(at, blocks.TargetHit, arrow, "", 3, nil) }, nil, []string{"hit"}},
		{"a target hit by nobody", func() { s.Feat(at, blocks.TargetHit, cow, "", 15, nil) }, nil, nil},
		{"a small beacon", func() { s.Feat(at, blocks.BeaconLit, nil, "", 1, nil) }, []string{"beacon"}, nil},
		{"a big beacon", func() { s.Feat(at, blocks.BeaconLit, nil, "", 4, nil) }, []string{"beacon", "full"}, nil},
		{"a beacon as far away as possible", beaconFrom(-9.2, 68.9, 11.2), []string{"beacon"}, nil},
		{"a beacon as far above as possible", beaconFrom(1, 53.3, 1), []string{"beacon"}, nil},
		{"a beacon too far to one side", beaconFrom(-9.4, 64, 1), nil, nil},
		{"a beacon too far to the other", beaconFrom(1, 64, 11.4), nil, nil},
		{"a beacon too far below", beaconFrom(1, 69.1, 1), nil, nil},
		{"a beacon too far above", beaconFrom(1, 53.1, 1), nil, nil},
		{"a craft", func() { s.move(a, s.level, 1, 64, 1); s.Feat(at, blocks.CrafterThrew, nil, "a:glass", 0, nil) }, []string{"glass"}, nil},
		{"a craft of one egg", func() { s.Feat(at, blocks.CrafterThrew, nil, "a:glass", 0, []item.Stack{s.stack("egg", 1)}) }, []string{"glass"}, nil},
		{"a craft of an egg out of two", func() { s.Feat(at, blocks.CrafterThrew, nil, "a:glass", 0, []item.Stack{{}, s.stack("egg", 2)}) }, []string{"eggs", "glass"}, nil},
		{"another craft", func() { s.Feat(at, blocks.CrafterThrew, nil, "a:stone", 0, nil) }, nil, nil},
		{"loot", func() { s.Feat(at, blocks.LootFound, far.Entity, "a:chest", 0, nil) }, nil, []string{"loot"}},
		{"loot for a hopper", func() { s.Feat(at, blocks.LootFound, nil, "a:chest", 0, nil) }, nil, nil},
		{"a cow and an egg", func() { s.Touched(a.Player, cow, s.stack("egg", 1)) }, []string{"touched"}, nil},
		{"a cow and an empty hand", func() { s.Touched(a.Player, cow, item.Stack{}) }, []string{"bare"}, nil},
		{"a cow that is let go", func() {
			drops := true
			s.Beings(nil).Untying(cow, a.Player, entities.ByHand, false, &drops)
			s.Touched(a.Player, cow, s.stack("egg", 1))
		}, []string{"bare"}, nil},
		{"the same cow again", func() { s.Touched(a.Player, cow, s.stack("egg", 1)) }, []string{"touched"}, nil},
	} {
		x.do()
		s.expect(a, x.about, x.a...)
		s.expect(far, x.about, x.far...)
	}
}
