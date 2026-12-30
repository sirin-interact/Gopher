package encounters

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestRosesOfWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		w, zombie, bert := b.summon("wither", at(0.5, 90, 0.5), "{NoAI:1b}"), b.summon("zombie", at(9.5, 90, 0.5), "{NoAI:1b,NoGravity:1b}"), b.join("Bert", at(5.5, 64, 0.5))
		skull := func(by *entity.Entity) entities.Source {
			return entities.Source{Type: b.ents.Damage("minecraft:wither_skull").Type, By: by}
		}
		slain := func(e *entity.Entity) { b.ents.Hurt(e, skull(w), 1000) }
		after := func(ticks int) func(*entity.Entity) {
			return func(e *entity.Entity) {
				b.ents.Hurt(e, skull(w), 1)
				b.pass(ticks)
				b.ents.Kill(e)
			}
		}
		// steps lets some hit in turn, each a number of ticks after the one before
		type step struct {
			by     string
			points float32
			later  int
		}
		steps := func(list ...step) func(*entity.Entity) {
			return func(e *entity.Entity) {
				for _, x := range list {
					switch b.pass(x.later); x.by {
					case "wither":
						b.ents.Hurt(e, skull(w), x.points)
					case "zombie":
						b.ents.Hurt(e, entities.Source{Type: b.ents.Damage("minecraft:mob_attack").Type, By: zombie}, x.points)
					case "player":
						b.hit(bert, e, x.points)
					case "fall":
						b.ents.Hurt(e, b.ents.Damage("minecraft:fall"), x.points)
					}
				}
				if entities.LivingOf(e).Health > 0 {
					b.t.Error("it is still alive")
				}
			}
		}
		const place, ground = 0, -1
		for _, c := range []struct {
			name    string
			who     string // a cow if empty
			at      float64
			block   int32
			is      string
			off     string // a rule
			how     func(*entity.Entity)
			planted bool
			items   int32
		}{
			{name: "on grass", planted: true}, {name: "on soul sand", block: ground, is: "soul_sand", planted: true}, {name: "on moss", block: ground, is: "moss_block", planted: true},
			{name: "on farmland", block: ground, is: "farmland", planted: true}, {name: "on netherrack", block: ground, is: "netherrack", planted: true},
			{name: "on stone", block: ground, is: "stone", items: 1}, {name: "on sand", block: ground, is: "sand", items: 1},
			{name: "in short grass", block: place, is: "short_grass", items: 1}, {name: "in snow", block: place, is: "snow", items: 1}, {name: "in water", block: place, is: "water", items: 1},
			{name: "in cave air", block: place, is: "cave_air", planted: true}, {name: "high up", at: 5, items: 1}, {name: "a zombie", who: "zombie", planted: true},
			{name: "an armor stand", who: "armor_stand"},
			{name: "without griefing", off: "mob_griefing", items: 1}, {name: "without drops", off: "mob_drops", planted: true},
			{name: "on stone without drops", block: ground, is: "stone", off: "mob_drops", items: 1},
			{name: "killed soon after its hit", how: after(100), planted: true}, {name: "killed long after its hit", how: after(101)},
			{name: "nobody to blame", how: func(e *entity.Entity) { b.ents.Hurt(e, skull(nil), 1000) }},
			{name: "somebody objects", how: func(e *entity.Entity) {
				b.ears.refuse = only("Dying")
				slain(e)
				b.ears.refuse = nil
			}},
			{name: "killed by a zombie", how: steps(step{"zombie", 1000, 0})},
			{name: "killed soon after the hit of a player", how: steps(step{"player", 1, 0}, step{"wither", 1000, 20})},
			{name: "killed long after the hit of a player", how: steps(step{"player", 1, 0}, step{"wither", 1000, 110}), planted: true},
			{name: "killed by a player after its hit", how: steps(step{"wither", 1, 0}, step{"player", 1000, 20})},
			{name: "killed by a zombie after its hit", how: steps(step{"wither", 1, 0}, step{"zombie", 1000, 20})},
			{name: "a player hits and it falls", how: steps(step{"wither", 1, 0}, step{"player", 1, 20}, step{"fall", 1000, 20})},
			{name: "a zombie hits too soon and it falls", how: steps(step{"wither", 1, 0}, step{"zombie", 1, 5}, step{"fall", 1000, 20}), planted: true},
		} {
			b.fill(0, 63, 0, 0, 63, 0, "grass_block")
			b.fill(0, 64, 0, 0, 70, 0, "air")
			if c.is != "" {
				b.set(0, 64+c.block, 0, c.is)
			}
			if c.off != "" {
				b.rules[key.MC(c.off)] = 0
			}
			if c.who == "" {
				c.who = "cow"
			}
			if c.how == nil {
				c.how = slain
			}
			e := b.summon(c.who, at(0.5, 64+c.at, 0.5), "{NoAI:1b}")
			c.how(e)
			if planted := b.name(0, 64, 0) == "wither_rose"; planted != c.planted || b.lying("wither_rose") != c.items {
				b.t.Errorf("%s: planted %t, %d items", c.name, planted, b.lying("wither_rose"))
			}
			b.rules["minecraft:mob_griefing"], b.rules["minecraft:mob_drops"] = 1, 1
			for _, e := range append(b.all("item"), e) {
				if b.s.here(b.land, e) {
					b.ents.Erase(e, entities.Erased)
				}
			}
		}

		b.set(0, 64, 0, "air")
		p := b.join("Anna", at(0.5, 64, 0.5))
		if slain(p.Entity); b.name(0, 64, 0) != "wither_rose" {
			b.t.Error("a player leaves no rose")
		}
	})
}

// TestRosesAndSkulls is about the blast of the skull that has killed somebody, which comes after the rose.
func TestRosesAndSkulls(t *testing.T) {
	eachVersion(t, func(b *lab) {
		w := b.summon("wither", at(0.5, 90, 0.5), "{NoAI:1b}")
		b.set(0, 63, 0, "grass_block")
		b.summon("cow", at(0.5, 64, 0.5), "{NoAI:1b,Health:4f}")
		b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.s.known.skull, By: w, At: at(-2.5, 64.7, 0.5), Way: geom.Vec3{X: 1}, Force: 0.5})
		if b.pass(10); b.name(0, 64, 0) != "air" || b.lying("wither_rose") != 1 {
			b.t.Errorf("there is %s and %d roses lie around", b.name(0, 64, 0), b.lying("wither_rose"))
		}
	})
}
