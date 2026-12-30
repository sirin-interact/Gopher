package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// unpeaceful are the living types that the official server takes out of a peaceful world, watched with all living types of all versions.
// Those with a version do so from that one on.
var unpeaceful = strings.Fields(`blaze bogged breeze cave_spider creaking creeper drowned elder_guardian enderman endermite evoker
	frostbite ghast giant guardian hoglin/26.2 husk illusioner magma_cube parched phantom piglin_brute pillager ravager silverfish skeleton
	slime spider stray vex vindicator warden witch wither wither_skeleton zoglin zombie zombie_villager zombified_piglin`)

func staysInPeace(name, version string) bool {
	return !slices.ContainsFunc(unpeaceful, func(x string) bool {
		kind, since, _ := strings.Cut(x, "/")
		return kind == name && slices.Index(versions, version) >= max(slices.Index(versions, since), 0)
	})
}

func TestPeace(t *testing.T) {
	states := map[string]func(b *lab, e *entity.Entity, l *Living){
		"as it is": func(*lab, *entity.Entity, *Living) {},
		"without AI": func(_ *lab, e *entity.Entity, _ *Living) {
			if m, ok := e.Logic.(*Mob); ok {
				m.Still = true
			}
		},
		"with a name tag": func(_ *lab, e *entity.Entity, _ *Living) {
			if m, ok := e.Logic.(*Mob); ok {
				m.Stays = true
			}
		},
		"in a boat": func(b *lab, e *entity.Entity, _ *Living) {
			boat, err := b.Load(nbt.NewCompound().Put("id", "minecraft:oak_boat").Put("Pos", doubles(e.Body.Pos)))
			if err != nil || b.Enter(boat, b.level) != nil {
				b.t.Fatal("no boat:", err)
			}
			b.mount(e, boat)
		},
		"dying": func(b *lab, e *entity.Entity, l *Living) {
			if _, ok := e.Logic.(*Mob); ok {
				l.Health = 0
			}
		},
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		version := t.Name()[strings.LastIndexByte(t.Name(), '/')+1:]
		watched := 0
		for i := range b.data.Entities {
			info := &b.data.Entities[i]
			if !info.Is("LivingEntity") || !info.Summon {
				continue
			}
			watched++
			name := strings.TrimPrefix(string(info.Key), "minecraft:")
			for state, change := range states {
				for age := range int32(2) { // it does not matter whose turn it is to look for players
					b.rules.difficulty = normal
					e, err := b.Load(nbt.NewCompound().Put("id", string(info.Key)).Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5)))
					if err != nil || b.Enter(e, b.level) != nil {
						t.Fatal(name, err)
					}
					b.pass(1 + int(age))
					change(b, e, LivingOf(e))
					b.pass(1)
					equal(t, name+" "+state+" before", alive(e), true)
					b.rules.difficulty = peaceful
					b.pass(1)
					equal(t, name+" "+state+" in peace", alive(e), staysInPeace(name, version))
					equal(t, "what "+name+" "+state+" leaves", len(b.dropped())+len(b.of("experience_orb")), 0)
					for _, o := range slices.Collect(b.rooms[0].ents.All()) {
						b.exit(o, entity.ChangedWorld)
					}
				}
			}
		}
		if watched < 91 {
			t.Errorf("only %d types", watched)
		}
	})
}

// TestPeaceBreaksUp takes monsters away from those that they ride, that ride them and that hold them.
func TestPeaceBreaksUp(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		spider, _ := b.put("spider", 0.5, 64, 0.5)
		pig, _ := b.put("pig", 0.5, 64, 0.5)
		chicken, _ := b.put("chicken", 8.5, 64, 0.5)
		zombie, _ := b.put("zombie", 8.5, 64, 0.5)
		post, still := b.put("cow", 0.5, 64, 9.5)
		still.Still = true
		tied, _ := b.put("zoglin", 2.5, 64, 9.5)
		b.mount(pig, spider)
		b.mount(zombie, chicken)
		equal(t, "a lead", b.Lead(tied, post), true)
		b.pass(1)
		b.rules.difficulty = peaceful
		b.pass(1)
		equal(t, "monsters", [3]bool{alive(spider), alive(zombie), alive(tied)}, [3]bool{})
		equal(t, "others", [3]bool{alive(pig), alive(chicken), alive(post)}, [3]bool{true, true, true})
		equal(t, "vehicle and riders", [2]int{int(pig.Vehicle), len(chicken.Riders)}, [2]int{})
		equal(t, "leads on the ground", b.dropped()["minecraft:lead"], int32(1))
	})
}

func TestPeaceKeepsMonstersInTheirEggs(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			difficulty uint8
			name       string
			comes      bool
			dispensed  bool // the egg is used up
		}{
			{normal, "pillager", true, true}, {peaceful, "cow", true, true}, {peaceful, "piglin", true, true},
			{peaceful, "pillager", false, !b.has("minecraft:sulfur_cube")},
			{peaceful, "hoglin", !b.has("minecraft:sulfur_cube"), !b.has("minecraft:sulfur_cube")},
		} {
			b.rules.difficulty = c.difficulty
			comes := func(how string) {
				t.Helper()
				list := b.of(c.name)
				equal(t, how+" a "+c.name+" comes", len(list) == 1, c.comes)
				for _, e := range list {
					b.exit(e, entity.ChangedWorld)
				}
			}
			left := int32(5)
			if c.comes {
				left--
			}
			b.hold(p, c.name+"_spawn_egg", 5)
			b.UseOn(p, false, geom.BlockPos{X: 2, Y: 63, Z: 2}, geom.Up, [3]float32{0.5, 1, 0.5})
			equal(t, "eggs in the hand", p.Inventory.Get(p.Held).Count, left)
			comes("by hand")
			_, used := b.Dispense("spawn_mob", Dispenser{Level: b.level, At: geom.BlockPos{X: 5, Y: 64, Z: 5}, Way: geom.South, Item: b.stack(c.name+"_spawn_egg", 2)})
			equal(t, "the dispenser uses the egg of a "+c.name, used, c.dispensed)
			comes("out of a dispenser")
		}
		if b.banned(b.level, registry.None) || !b.banned(b.level, b.Types.ID(key.MC("pillager"))) {
			t.Error("the wrong ones are banned")
		}
	})
}
