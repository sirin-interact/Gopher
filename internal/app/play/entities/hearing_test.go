package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// voice returns who the only sound of a name comes from, or 0 when it comes from a place.
func (b *lab) voice(t *testing.T, name string) int32 {
	t.Helper()
	list := b.soundsOf(name)
	if len(list) != 1 {
		t.Fatalf("%d sounds %s, heard %v", len(list), name, b.sounds())
	}
	return list[0].Entity
}

// Measured: clients hear these sounds move along with whoever they belong to.
func TestSoundsMoveAlong(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, "trident", 1)
			b.UseItem(p, false)
			b.pass(11)
			b.audience.near = nil
			b.Release(p)
			thrown := b.of("trident")[0]
			equal(t, "a trident that is thrown", b.voice(t, "item.trident.throw"), int32(thrown.ID))
			equal(t, "its category", b.soundsOf("item.trident.throw")[0].Source, sourcePlayers)

			b.blocks.Fill(-1, 64, -1, 1, 66, 1, "water")
			b.pass(2)
			p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 2))
			b.UseItem(p, false)
			b.pass(11)
			b.audience.near = nil
			b.Release(p)
			equal(t, "a spin", b.voice(t, "item.trident.riptide_2"), int32(p.ID))
			b.blocks.Fill(-1, 64, -1, 1, 66, 1, "air")
			b.pass(spinLasts + 1)

			p.Inventory.Set(p.Held, b.made("goat_horn", "minecraft:instrument", "minecraft:ponder_goat_horn"))
			b.audience.near = nil
			b.UseItem(p, false)
			equal(t, "a horn", b.voice(t, "item.goat_horn.sound.0"), int32(p.ID))
		})
	}
}

// Measured: the blow of a mace sounds like any other, before its own sound.
func TestSmashesSoundLikeBlows(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			for _, x := range []struct {
				blow  string
				swung int32
				blind bool
			}{{"crit", 100, false}, {"strong", 100, true}, {"weak", 1, false}} {
				b, _ := newSpellLab(t, version)
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				e, _ := b.put("iron_golem", 2, 64, 0.5)
				b.hold(p, "mace", 1)
				b.pass(5)
				if x.blind {
					b.AddEffect(p.Entity, Effect{ID: b.data.ID(effectTypes, "minecraft:blindness"), Ticks: 100}, ByOrder, nil)
				}
				p.swung, p.Fallen, p.Body.OnGround = x.swung, 3, false
				b.audience.near = nil
				equal(t, "smashes", b.Attack(p, e), true)
				list := b.sounds()
				i := slices.Index(list, key.MC("entity.player.attack."+x.blow))
				if i < 0 || i+1 >= len(list) || !strings.HasPrefix(string(list[i+1]), "minecraft:item.mace.smash") {
					t.Errorf("%s is heard as %v", x.blow, list)
				}
			}
		})
	}
}

// Measured with blocks that were taken away below: only the first landing has the sound of a trident.
func TestTridentsLandOnce(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(0, 64, 0, 0, 65, 0, "stone")
	b.load(t, "trident", geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, "Motion", doubles(geom.Vec3{Y: -0.5}))
	for i, want := range []string{"item.trident.hit_ground", "entity.arrow.hit", "entity.arrow.hit"} {
		b.audience.near = nil
		b.pass(30)
		if list := b.sounds(); len(list) != 1 || list[0] != key.MC(want) {
			t.Errorf("landing %d sounds like %v, want %s", i, list, want)
		}
		if i < 2 {
			b.blocks.Fill(0, int32(65-i), 0, 0, int32(65-i), 0, "air")
		}
	}
}

// Measured: an arrow sounds as its file says until it is in the ground, and a trident that hits somebody has a sound for that besides.
func TestArrowsHaveTheirOwnSound(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		const moo, arrow = "entity.cow.ambient", "entity.arrow.hit"
		for _, c := range []struct {
			what, own, weapon string
			somebody          bool
			want              []string
		}{
			{"arrow", "", "", false, []string{arrow}}, {"arrow", "", "crossbow", false, []string{arrow}}, {"arrow", moo, "", false, []string{moo}}, {"arrow", moo, "crossbow", true, []string{moo}},
			{"arrow", "no.such", "", true, []string{arrow}}, {"trident", "", "", false, []string{"item.trident.hit_ground"}}, {"trident", moo, "", true, []string{"item.trident.hit", moo}},
		} {
			more := []any{"Motion", doubles(geom.Vec3{Y: -1})}
			if c.own != "" {
				more = append(more, savedThud, "minecraft:"+c.own)
			}
			if c.weapon != "" {
				more = append(more, "weapon", b.env.Items.Encode(b.stack(c.weapon, 1)))
			}
			if c.somebody {
				b.put("armor_stand", 0.5, 64, 0.5)
			}
			e := b.load(t, c.what, geom.Vec3{X: 0.5, Y: 68, Z: 0.5}, more...)
			b.audience.near = nil
			b.pass(30)
			var heard []string
			for _, name := range b.sounds() {
				heard = append(heard, strings.TrimPrefix(string(name), "minecraft:"))
			}
			heard = slices.DeleteFunc(heard, func(name string) bool { return strings.Contains(name, "armor_stand") })
			if !slices.Equal(heard, c.want) {
				t.Errorf("%+v: %v", c, heard)
			}
			if alive(e) {
				name, _ := b.Save(e).String(savedThud)
				equal(t, c.what+": sound of the next time", name, "minecraft:"+arrow)
			}
			b.clearNether()
		}
	})
}

func TestOminousBottlesShowNoParticles(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, "ominous_bottle", 1)
			b.digestMeal(p, p.Inventory.Get(p.Held))
			list := p.Effects()
			if len(list) != 1 || list[0].ID != b.data.ID(effectTypes, "minecraft:bad_omen") {
				t.Fatalf("effects %+v", list)
			}
			equal(t, "flags", list[0].Flags, Icon)
			equal(t, "the bottle", p.Inventory.Get(p.Held) == item.Stack{}, false)
		})
	}
}
