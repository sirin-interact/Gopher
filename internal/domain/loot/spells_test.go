package loot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// someone is a being of a type with nothing else to tell.
type someone registry.ID

func (e someone) Type() registry.ID          { return registry.ID(e) }
func (someone) Vehicle() Entity              { return nil }
func (someone) Equipment(string) item.Stack  { return item.Stack{} }
func (someone) Flag(string) bool             { return false }
func (someone) Component(key.Key) any        { return nil }
func (someone) Detail(kind, name string) any { return nil }

// Place is somewhere under the sky.
func (someone) Place() (w World, at, origin geom.Vec3) { return place{}, at, origin }
func (someone) Passengers() []Entity                   { return nil }

// TestPackSpells checks what enchantments do in every version against public facts of the game.
func TestPackSpells(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		s, err := l.Spells()
		if err != nil {
			t.Error(err)
		}
		kind := func(name string) Entity { return someone(d.ID("minecraft:entity_type", key.MC(name))) }
		with := func(name, spell string, level int32) item.Stack {
			id := d.ID("minecraft:item", key.MC(name))
			return l.enchantments.With(item.Stack{Item: id, Count: 1}, []enchant.Level{{ID: d.ID(enchant.Registry, key.MC(spell)), Level: level}})
		}
		player, zombie, cow, arrow := kind("player"), kind("zombie"), kind("cow"), kind("arrow")
		hit := func(victim, by, direct Entity, damage string) *Context {
			return &Context{Rand: rand.New(rand.NewPCG(1, 2)), This: victim, Attacker: by, Direct: direct, Damage: true, DamageType: d.ID("minecraft:damage_type", key.MC(damage))}
		}
		near := func(a, b float32) bool { return a-b < 1e-4 && b-a < 1e-4 }
		for _, c := range []struct {
			q          Quantity
			slot       string
			st         item.Stack
			x          *Context
			from, want float32
		}{
			{DamageDealt, "mainhand", with("iron_sword", "sharpness", 5), hit(cow, player, player, "player_attack"), 6, 9},
			{DamageDealt, "mainhand", with("iron_sword", "smite", 2), hit(zombie, player, player, "player_attack"), 6, 11},
			{DamageDealt, "mainhand", with("iron_sword", "smite", 2), hit(cow, player, player, "player_attack"), 6, 6},
			{DamageDealt, "offhand", with("iron_sword", "sharpness", 5), hit(cow, player, player, "player_attack"), 6, 6},
			{DamageDealt, "mainhand", with("bow", "power", 5), hit(cow, player, arrow, "arrow"), 2, 5},
			{DamageDealt, "mainhand", with("bow", "power", 5), hit(cow, player, player, "player_attack"), 2, 2},
			{Knockback, "mainhand", with("iron_sword", "knockback", 2), hit(cow, player, player, "player_attack"), 0, 2},
			{Knockback, "mainhand", with("bow", "punch", 2), hit(cow, player, arrow, "arrow"), 0, 2},
			{Protection, "chest", with("iron_chestplate", "protection", 4), hit(player, zombie, zombie, "mob_attack"), 0, 4},
			{Protection, "chest", with("iron_chestplate", "fire_protection", 4), hit(player, zombie, zombie, "mob_attack"), 0, 0},
			{Protection, "chest", with("iron_chestplate", "fire_protection", 4), hit(player, nil, nil, "lava"), 0, 8},
			{Protection, "feet", with("iron_boots", "feather_falling", 4), hit(player, nil, nil, "fall"), 0, 12},
			{Protection, "chest", with("iron_chestplate", "protection", 4), hit(player, nil, nil, "out_of_world"), 0, 0},
			{ProjectileCount, "", with("crossbow", "multishot", 1), hit(player, nil, nil, "arrow"), 1, 3},
			{ChargeTime, "", with("crossbow", "quick_charge", 3), hit(player, nil, nil, "arrow"), 1.25, 0.5},
			{ReturnSpeed, "", with("trident", "loyalty", 3), hit(player, nil, nil, "arrow"), 0, 3},
			{FishingTime, "", with("fishing_rod", "lure", 3), hit(player, nil, nil, "arrow"), 0, 15},
			{FishingTime, "offhand", with("fishing_rod", "lure", 3), hit(player, nil, nil, "arrow"), 0, 0},
			{FishingLuck, "", with("fishing_rod", "luck_of_the_sea", 3), hit(player, nil, nil, "arrow"), 0, 3},
			{RepairByXP, "", with("iron_sword", "mending", 1), hit(player, nil, nil, "arrow"), 5, 10},
			{BlockExperience, "", with("diamond_pickaxe", "silk_touch", 1), hit(player, nil, nil, "arrow"), 5, 0},
			{BlockExperience, "", with("diamond_pickaxe", "fortune", 3), hit(player, nil, nil, "arrow"), 5, 5},
		} {
			if got := s.Change(c.q, c.slot, c.st, c.from, c.x); !near(got, c.want) {
				t.Errorf("%s of %s changes %v to %v, want %v", quantityNames[c.q], l.items.Name("minecraft:item", c.st.Item), c.from, got, c.want)
			}
		}
		x := hit(player, nil, nil, "arrow")
		x.Tool = item.Stack{Item: d.ID("minecraft:item", "minecraft:arrow"), Count: 1}
		if got := s.Change(Ammunition, "mainhand", with("bow", "infinity", 1), 1, x); got != 0 {
			t.Errorf("infinity uses %v arrows", got)
		}
		fire := s.After(nil, Attacker, "mainhand", with("iron_sword", "fire_aspect", 2), hit(cow, player, player, "player_attack"))
		if len(fire) != 1 || fire[0] != (Deed{Kind: Ignites, Amount: 8}) {
			t.Errorf("fire aspect does %+v", fire)
		}
		if far := s.After(nil, Attacker, "mainhand", with("iron_sword", "fire_aspect", 2), hit(cow, player, arrow, "arrow")); len(far) != 0 {
			t.Errorf("fire aspect works from afar: %+v", far)
		}
		if spiders := s.After(nil, Attacker, "mainhand", with("iron_sword", "bane_of_arthropods", 1), hit(kind("spider"), player, player, "player_attack")); len(spiders) != 1 ||
			spiders[0].Kind != Afflicts || spiders[0].Level != 3 || !near(spiders[0].Amount, 1.5) || spiders[0].Effect != d.ID("minecraft:mob_effect", "minecraft:slowness") {
			t.Errorf("bane of arthropods does %+v", spiders)
		}
		pricks := 0
		x = hit(player, zombie, zombie, "mob_attack")
		for range 10000 {
			for _, deed := range s.After(nil, Victim, "chest", with("iron_chestplate", "thorns", 2), x) {
				if deed.Kind == Hurts {
					if pricks++; deed.To != Attacker || deed.Amount < 1 || deed.Amount > 5 || deed.Damage != d.ID("minecraft:damage_type", "minecraft:thorns") {
						t.Fatalf("thorns do %+v", deed)
					}
				}
			}
		}
		if pricks < 2800 || pricks > 3200 {
			t.Errorf("thorns prick %d times of 10000", pricks)
		}
		if flame := s.Launched(nil, with("bow", "flame", 1), hit(player, nil, nil, "arrow")); len(flame) != 1 || flame[0].Kind != Ignites || flame[0].Amount != 100 {
			t.Errorf("flame does %+v", flame)
		}
		storm := hit(cow, player, kind("trident"), "trident")
		if calm := s.After(nil, Attacker, "mainhand", with("trident", "channeling", 1), storm); len(calm) != 0 {
			t.Errorf("channeling works without a thunderstorm: %+v", calm)
		}
		storm.Thunder = true
		bolt := Deed{Kind: Summons, Entity: d.ID("minecraft:entity_type", "minecraft:lightning_bolt")}
		if deeds := s.After(nil, Attacker, "mainhand", with("trident", "channeling", 1), storm); len(deeds) != 2 || deeds[0] != bolt ||
			deeds[1] != (Deed{Kind: Sounds, Amount: 5, Pitch: 1, Sound: Tone{Name: "minecraft:item.trident.thunder"}}) {
			t.Errorf("channeling does %+v", deeds)
		}
		rod, _ := d.ParseState("lightning_rod")
		storm.This, storm.World = kind("trident"), place{state: rod}
		if deeds := s.Grounded(nil, with("trident", "channeling", 1), storm); len(deeds) != 2 || deeds[0] != bolt {
			t.Errorf("channeling does %+v to a lightning rod", deeds)
		}
		if storm.World = (place{state: 1}); len(s.Grounded(nil, with("trident", "channeling", 1), storm)) != 0 {
			t.Error("channeling works on stone")
		}
		if b := s.Boosts(nil, "mainhand", with("iron_pickaxe", "efficiency", 5)); len(b) != 1 || b[0].Amount != 26 || b[0].Key != "minecraft:enchantment.efficiency/mainhand" ||
			b[0].Attribute != d.ID("minecraft:attribute", "minecraft:mining_efficiency") {
			t.Errorf("efficiency boosts %+v", b)
		}
		if b := s.Boosts(nil, "mainhand", with("iron_sword", "sweeping_edge", 3)); len(b) != 1 || b[0].Amount < 0.7499 || b[0].Amount > 0.7501 {
			t.Errorf("sweeping edge boosts %+v", b)
		}
		if !s.Binds(with("iron_chestplate", "binding_curse", 1)) || !s.Vanishes(with("iron_chestplate", "vanishing_curse", 1)) || s.Binds(with("iron_chestplate", "protection", 1)) {
			t.Error("curses do not work")
		}
		plain := item.Stack{Item: 1, Count: 1}
		if n := testing.AllocsPerRun(100, func() { s.Change(DamageDealt, "mainhand", plain, 1, x) }); n != 0 {
			t.Errorf("%v allocations for an item without enchantments", n)
		}
	})
}

// TestEnchantmentsComeInOrder compares the enchantments that a slot has to do with, and the order in which they work.
func TestEnchantmentsComeInOrder(t *testing.T) {
	type call struct {
		id    int
		level int32
	}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s, err := tables(t, d).Spells()
		if err != nil {
			t.Fatal(err)
		}
		r := rand.New(rand.NewPCG(7, 8))
		for id := range d.Items {
			for range 5 {
				var levels []enchant.Level
				for range r.IntN(12) {
					levels = enchant.Raise(levels, enchant.Level{ID: registry.ID(r.IntN(len(s.list))), Level: int32(1 + r.IntN(5))})
				}
				st := s.enchantments.With(item.Stack{Item: registry.ID(id), Count: 1}, levels)
				for _, slot := range []string{"", "mainhand", "offhand", "feet", "chest", "body"} {
					var want, got []call
					if st.Patch != nil && !st.Empty() {
						for _, l := range s.enchantments.Attached(st) {
							if slot == "" || s.list[l.ID].worksIn(slot) {
								want = append(want, call{int(l.ID), l.Level})
							}
						}
					}
					s.numbered(slot, st, func(id int, m *spell, level int32) {
						if m != &s.list[id] {
							t.Fatal("another enchantment")
						}
						got = append(got, call{id, level})
					})
					if !slices.Equal(got, want) {
						t.Fatalf("%v in %q are %v, want %v", levels, slot, got, want)
					}
				}
			}
		}
	})
}

// enchantedSword has three enchantments that are gone through for each hit.
func enchantedSword(t testing.TB) (*Spells, item.Stack) {
	d := itemtest.Data(itemtest.Spec{Name: "sword", Durability: 100})
	files, names := map[string]string{}, []string{"sharpness", "mending", "looting"}
	entry := nbt.NewCompound().Put("max_level", int32(5)).Put("supported_items", "sword")
	itemtest.Registry(d, "enchantment", names, entry, entry, entry)
	for _, name := range names {
		files["data/minecraft/enchantment/"+name+".json"] = `{"slots":["mainhand"],"effects":{"minecraft:damage":[{"effect":{"type":"add","value":{"type":"linear","base":1,"per_level_above_first":0.5}}}]}}`
	}
	itemtest.Files(d, files)
	l := tables(t, d)
	s, err := l.Spells()
	if err != nil {
		t.Fatal(err)
	}
	return s, l.enchantments.With(item.Stack{Item: 1, Count: 1}, []enchant.Level{{ID: 2, Level: 3}, {ID: 0, Level: 5}, {ID: 1, Level: 1}})
}

// The official 1.21.11 and 26.4.1 show what is left out like this.
func TestUsualParticlesOfEnchantments(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "sword", Durability: 100})
	itemtest.Registry(d, "particle_type", []string{"flame"}, nil)
	entry := nbt.NewCompound().Put("max_level", int32(1)).Put("supported_items", "sword")
	itemtest.Registry(d, "enchantment", []string{"plain", "written"}, entry, entry)
	file := func(more string) string {
		return `{"slots":["any"],"effects":{"minecraft:tick":[{"effect":{"type":"spawn_particles","particle":{"type":"flame"},"horizontal_position":{"type":"in_bounding_box"` + more + `},"vertical_position":{"type":"entity_position"}`
	}
	const end = `}}]}}`
	itemtest.Files(d, map[string]string{"data/minecraft/enchantment/plain.json": file("") + `,"horizontal_velocity":{},"vertical_velocity":{}` + end,
		"data/minecraft/enchantment/written.json": file(`,"scale":3,"offset":0.5`) + `,"horizontal_velocity":{"movement_scale":2},"vertical_velocity":{"base":4},"speed":5` + end})
	l := tables(t, d)
	s, err := l.Spells()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range []Spray{{Inside: [2]bool{true, false}, Scale: [2]float64{1, 1}}, {Inside: [2]bool{true, false}, Scale: [2]float64{3, 1}, Offset: [2]float64{0.5, 0}, Movement: [2]float64{2, 0}, Base: [3]float64{0, 4, 0}, Speed: 5}} {
		sword := l.enchantments.With(item.Stack{Item: 1, Count: 1}, []enchant.Level{{ID: registry.ID(id), Level: 1}})
		if got := s.Ticked(nil, "mainhand", sword, &Context{Rand: newRand()}); len(got) != 1 || *got[0].Spray != want {
			t.Errorf("enchantment %d shows %+v, want %+v", id, got, want)
		}
	}
}

func TestLooksAndSoundsOfEnchantments(t *testing.T) {
	const dust, flame = `{"type":"dust","color":[1,0.5,0],"scale":1.5}`, `{"type":"flame"}`
	deeds := func(protocol int32, effect string) ([]Deed, error) {
		d := itemtest.Data(itemtest.Spec{Name: "sword", Durability: 100})
		d.Version.Protocol = protocol
		itemtest.Registry(d, "particle_type", []string{"flame", "dust"}, nil)
		itemtest.Registry(d, "sound_event", []string{"bell"}, nil)
		itemtest.Registry(d, "entity_type", []string{"pig"}, nil)
		itemtest.Registry(d, "enchantment", []string{"own"}, nbt.NewCompound().Put("max_level", int32(1)).Put("supported_items", "sword"))
		itemtest.Files(d, map[string]string{"data/minecraft/enchantment/own.json": `{"slots":["any"],"effects":{"minecraft:tick":[{"effect":` + effect + `}]}}`})
		l := tables(t, d)
		s, err := l.Spells()
		sword := l.enchantments.With(item.Stack{Item: 1, Count: 1}, []enchant.Level{{Level: 1}})
		return s.Ticked(nil, "mainhand", sword, &Context{Rand: newRand()}), err
	}
	one := func(protocol int32, effect string) Deed {
		t.Helper()
		got, err := deeds(protocol, effect)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s does %+v, %v", effect, got, err)
		}
		return got[0]
	}
	tinted := func(p *Particle) bool {
		options, _ := p.Options.(*nbt.Compound)
		scale, _ := options.Get("scale")
		size, _ := nbt.AsFloat64(scale)
		return p.Type == 1 && size == 1.5
	}
	shown := one(774, `{"type":"spawn_particles","particle":`+dust+`,"horizontal_position":{"type":"entity_position"},"vertical_position":{"type":"entity_position"},
		"horizontal_velocity":{"base":{"type":"uniform","min_inclusive":5,"max_exclusive":6}},"vertical_velocity":{}}`)
	if x := shown.Spray.Base; !tinted(shown.Particle) || x[0] < 5 || x[0] >= 6 || x[2] < 5 || x[2] >= 6 || x[0] == x[2] || x[1] != 0 {
		t.Errorf("shows %+v with %+v", shown.Particle, shown.Spray)
	}
	for text, want := range map[string]Tone{`"bell"`: {Name: "minecraft:bell"}, `{"sound_id":"my:horn"}`: {Name: "my:horn"}, `{"sound_id":"my:horn","range":30}`: {"my:horn", 30}} {
		if got := one(774, `{"type":"play_sound","sound":`+text+`,"volume":1,"pitch":1}`); got.Sound != want {
			t.Errorf("%s sounds like %+v", text, got.Sound)
		}
		x := one(774, `{"type":"explode","radius":1,"block_interaction":"none","small_particle":`+flame+`,"large_particle":`+dust+`,"sound":`+text+`,
			"block_particles":[{"weight":3,"particle":`+dust+`,"scaling":0.5,"speed":0.25},{"particle":`+flame+`}]}`).Blast
		if x.Sound != want || *x.Small != (Particle{}) || !tinted(x.Large) || len(x.Pieces) != 2 || !tinted(&x.Pieces[0].Particle) || x.Pieces[0].Weight != 3 || x.Pieces[0].Scaling != 0.5 || x.Pieces[0].Speed != 0.25 ||
			x.Pieces[1] != (Piece{Particle{}, 1, 1, 1}) {
			t.Errorf("explodes as %+v", x)
		}
	}
	if got, err := deeds(774, `{"type":"spawn_particles","horizontal_position":{"type":"entity_position"},"vertical_position":{"type":"entity_position"},"horizontal_velocity":{},"vertical_velocity":{}}`); err == nil || len(got) != 0 {
		t.Errorf("one without a particle does %+v", got)
	}
	for text, usual := range map[string]bool{``: true, `,"immune_blocks":[]`: false} { // an empty list lets everything through
		if got := one(779, `{"type":"explode","radius":1,"block_interaction":"trigger"`+text+`}`).Blast.Immune; len(got) != 0 || (got == nil) != usual {
			t.Errorf("one with %q is held up by %#v", text, got)
		}
	}
	for text, want := range map[string]bool{``: false, `,"join_team":false`: false, `,"join_team":true`: true} {
		if got := one(774, `{"type":"summon_entity","entity":"pig"`+text+`}`); got.Joins != want {
			t.Errorf("one with %q joins the team: %t", text, got.Joins)
		}
	}
	const bare = `{"type":"explode","radius":1,"block_interaction":"none"}`
	if x := one(779, bare).Blast; x.Small != nil || x.Large != nil || x.Sound != (Tone{}) || x.Pieces != nil {
		t.Errorf("one without a look explodes as %+v", x)
	}
	if got, err := deeds(777, bare); err == nil {
		t.Errorf("an older version takes an explosion without a look, which does %+v", got)
	}
}

func TestHitsWithEnchantmentsDoNotAllocate(t *testing.T) {
	s, sword := enchantedSword(t)
	var x Context
	if got := s.Change(DamageDealt, "mainhand", sword, 6, &x); got != 12 {
		t.Fatalf("the sword deals %v", got)
	}
	if n := testing.AllocsPerRun(100, func() { s.Change(DamageDealt, "mainhand", sword, 6, &x) }); n > 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSpells(b *testing.B) {
	s, sword := enchantedSword(b)
	var x Context
	b.ReportAllocs()
	for b.Loop() {
		s.Change(DamageDealt, "mainhand", sword, 6, &x)
	}
}
