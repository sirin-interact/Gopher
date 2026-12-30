package entities

import (
	"maps"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestBeingsFollowTheTags changes tags while beings live that have learned the old ones.
func TestBeingsFollowTheTags(t *testing.T) {
	everyVersion(t, func(t *testing.T, was *lab) {
		d := was.data.With(nil)
		b := newLabWith(t, d, nil)
		b.place(-4, 63, -4, 4, 63, 4, "stone")
		_, strider := b.put("strider", 0.5, 64, 0.5)
		_, golem := b.put("snow_golem", 2.5, 64, 0.5)
		stone := &d.Blocks[d.ID(blocks, "minecraft:stone")]
		check := func(when string, warm bool) {
			t.Helper()
			b.pass(2)
			equal(t, when+": the strider is cold", strider.Nature.(*Strider).cold, !warm)
			equal(t, when+": snow lies on stone", golem.Nature.(*SnowGolem).land.carries[stone.Default], !warm)
		}
		check("at first", false)

		tags, own := maps.Clone(d.Tags), maps.Clone(d.Tags[blocks])
		for _, name := range [...]key.Key{striderWarmth, "minecraft:cannot_support_snow_layer", "minecraft:snow_layer_cannot_survive_on"} {
			own[name] = []registry.ID{d.ID(blocks, "minecraft:stone")}
		}
		tags[blocks] = own
		d.Renew(&registry.Fresh{Tags: tags, File: d.Files, List: d.Dir})
		b.Renew()
		check("with other tags", true)
	})
}

// TestHitsFollowTheTags asks which items push players without harm when they fly as snowballs, and which damage makes nobody angry.
func TestHitsFollowTheTags(t *testing.T) {
	everyVersion(t, func(t *testing.T, was *lab) {
		d := was.data.With(nil)
		b := newLabWith(t, d, nil)
		p, client := b.join("Anna", 4.5, 64, 0.5)
		pushes := func(item string) bool {
			b.pass(hurtPause)
			client.got = nil
			b.Shoot(b.level, Shot{Kind: d.ID(entityTypes, "minecraft:snowball"), Item: b.stack(item, 1), At: geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5})
			b.pass(5)
			push, _ := last[*out.EntityVelocity](client.got)
			return push != nil && push.ID == int32(p.ID) && push.Vel.X > 0.1
		}
		angers := func(name key.Key) (angry [2]bool) {
			for i, kind := range [...]string{"iron_golem", "polar_bear"} {
				e, _ := b.put(kind, 0.5, 64, 20.5)
				cow, _ := b.put("cow", 3.5, 64, 20.5)
				b.Hurt(e, Source{Type: b.Damage(name).Type, By: cow}, 1)
				b.pass(3)
				angry[i] = TargetOf(e) == cow.ID
				b.exit(e, entity.Discarded)
				b.exit(cow, entity.Discarded)
			}
			return angry
		}
		all, none := [2]bool{true, true}, [2]bool{}
		equal(t, "snowballs and eggs push", [2]bool{pushes("snowball"), pushes("egg")}, [2]bool{b.has("minecraft:frostbite"), false})
		equal(t, "a blow and a ram anger", [2][2]bool{angers(mobAttack), angers(goatButt)}, [2][2]bool{all, none})

		tags := maps.Clone(d.Tags)
		for _, x := range [...][3]key.Key{{itemTypes, "minecraft:knocks_back_players_even_with_zero_damage", "minecraft:egg"}, {damageTypes, "minecraft:no_anger", mobAttack}} {
			tags[x[0]] = maps.Clone(tags[x[0]])
			tags[x[0]][x[1]] = []registry.ID{d.ID(x[0], x[2])}
		}
		d.Renew(&registry.Fresh{Tags: tags, File: d.Files, List: d.Dir})
		b.Renew()
		equal(t, "snowballs and eggs push with other tags", [2]bool{pushes("snowball"), pushes("egg")}, [2]bool{false, true})
		equal(t, "a blow and a ram anger with other tags", [2][2]bool{angers(mobAttack), angers(goatButt)}, [2][2]bool{none, all})
	})
}
