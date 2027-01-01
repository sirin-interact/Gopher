package game

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestWhoGetsAKill: the last player who hurt the victim within five seconds, or the owner of a wolf that did, whatever ends it. Only a last
// blow of its own counts for the kind of the victim. Plugins hear of the same player.
func TestWhoGetsAKill(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		r.must("gamemode survival @a")
		r.must("gamerule keep_inventory true")
		r.must("team add red")
		r.must("team modify red color red")
		counts := []string{"kills minecraft.custom:minecraft.mob_kills", "ofcow minecraft.killed:minecraft.cow", "total totalKillCount", "players playerKillCount", "pvp minecraft.custom:minecraft.player_kills",
			"ofred teamkill.red", "ofplayer minecraft.killed:minecraft.player", "byplayer minecraft.killed_by:minecraft.player", "bywolf minecraft.killed_by:minecraft.wolf", "byzombie minecraft.killed_by:minecraft.zombie", "byred killedByTeam.red"}
		for _, c := range counts {
			r.must("scoreboard objectives add " + c)
		}
		var killer string
		var points int32
		heard := func(id, xp int32) {
			n, err := h.core.EntityGetNumber(id, uint16(plugapi.NumKiller))
			if err != nil {
				t.Error(err)
			}
			killer, points = "", xp
			for _, p := range r.people {
				if p.body.ID == entity.ID(n) {
					killer = p.body.Name
				}
			}
		}
		hear(h, func(x *event.EntityDeath) { heard(x.ID, x.XP) })
		hear(h, func(x *event.PlayerDeath) { heard(x.P, x.XP) })

		type blow struct {
			kind key.Key
			by   string
		}
		const mob, hand = "minecraft:mob_attack", "minecraft:player_attack"
		hers, his, arrow, pet := blow{hand, "Alice"}, blow{hand, "Bob"}, blow{"minecraft:arrow", "Alice"}, blow{mob, "pet"}
		zombie, lava := blow{mob, "zombie"}, blow{"minecraft:lava", ""}
		for _, x := range []struct {
			name, pet, victim string
			blows             []blow // the last one kills
			wait              int32  // ticks between them
			alice, bob        string
			killer            string // for plugins
			points            bool
		}{
			{"her own blow", "wolf", "cow", []blow{hers}, 0, "kills ofcow total ofred", "", "Alice", true},
			{"her wolf", "wolf", "cow", []blow{pet}, 0, "kills total ofred", "", "Alice", true},
			{"her cat", "cat", "cow", []blow{pet}, 0, "", "", "", false},
			{"her cat, then lava", "cat", "cow", []blow{pet, lava}, 20, "", "", "", false},
			{"her wolf, then lava", "wolf", "cow", []blow{pet, lava}, 20, "kills total ofred", "", "Alice", true},
			{"her wolf, then a zombie", "wolf", "cow", []blow{pet, zombie}, 20, "kills total ofred", "", "Alice", true},
			{"she, then lava", "wolf", "cow", []blow{hers, lava}, 99, "kills total ofred", "", "Alice", true},
			{"she, then lava too late for orbs", "wolf", "cow", []blow{hers, lava}, 100, "kills total ofred", "", "Alice", false},
			{"she, then lava too late", "wolf", "cow", []blow{hers, lava}, 101, "", "", "", false},
			{"she, then a zombie", "wolf", "cow", []blow{hers, zombie}, 20, "kills total ofred", "", "Alice", true},
			{"Bob, then her wolf", "wolf", "cow", []blow{his, pet}, 20, "kills total ofred", "", "Alice", true},
			{"Bob, her wolf, lava", "wolf", "cow", []blow{his, pet, lava}, 60, "kills total ofred", "", "Alice", true},
			{"her wolf, a zombie, lava", "wolf", "cow", []blow{pet, zombie, lava}, 60, "", "", "", false},
			{"her wolf, then Bob", "wolf", "cow", []blow{pet, his}, 20, "", "kills ofcow total ofred", "Bob", true},
			{"Bob by her wolf", "wolf", "Bob", []blow{pet}, 0, "total players pvp", "byplayer", "Alice", false},
			{"Bob by her and then a zombie", "wolf", "Bob", []blow{hers, zombie}, 20, "total players pvp", "byplayer", "Alice", false},
			{"Bob by a zombie and then lava", "wolf", "Bob", []blow{zombie, lava}, 50, "", "byzombie", "", false},
			{"Alice by her wolf", "wolf", "Alice", []blow{pet}, 0, "byplayer", "", "", false},
			{"Alice by her arrow after a zombie", "wolf", "Alice", []blow{zombie, arrow}, 20, "byplayer", "", "", false},
			{"Alice by her arrow after Bob", "wolf", "Alice", []blow{his, arrow}, 20, "byplayer", "", "", false},
			{"Alice by Bob, her arrow and then lava", "wolf", "Alice", []blow{his, arrow, lava}, 20, "byplayer", "", "", false},
			{"Alice by her arrow, Bob and then lava", "wolf", "Alice", []blow{arrow, his, lava}, 20, "byplayer", "total players pvp", "Bob", false},
		} {
			r.must("scoreboard players reset @a")
			r.run("advancement revoke @a everything")
			r.must("summon minecraft:" + x.pet + " 20 4 20 {NoAI:1b,Tags:[w]}")
			r.must("data modify entity @e[tag=w,limit=1] Owner set from entity Alice UUID")
			r.must("summon minecraft:zombie 24 4 20 {NoAI:1b}")
			who := map[string]*entity.Entity{"Alice": a.person().body.Entity, "Bob": b.person().body.Entity, "pet": r.those(overworld, key.Key("minecraft:"+x.pet))[0], "zombie": r.those(overworld, "minecraft:zombie")[0]}
			if x.victim == "cow" {
				r.must("summon minecraft:cow 20 4 24 {NoAI:1b,Tags:[v]}")
				r.must("team join red @e[tag=v]")
				who["cow"] = r.those(overworld, "minecraft:cow")[0]
			} else {
				r.until("nobody is safe any more", func() (hurts bool) {
					r.do(func() { hurts = !r.entities.Spares(who[x.victim], r.entities.Damage("minecraft:generic")) })
					return hurts
				})
			}
			r.do(func() { // in one tick, or a slow computer would make the pauses longer
				killer, points = "nobody heard of it", 0
				for i, blow := range x.blows {
					src, amount := r.entities.Damage(blow.kind), float32(1)
					src.By, src.Direct = who[blow.by], who[blow.by]
					if i == len(x.blows)-1 {
						amount = 1000
					}
					if r.entities.Hurt(who[x.victim], src, amount); amount == 1 {
						who[x.victim].Age += x.wait
						entities.LivingOf(who[x.victim]).SetPause(0)
					}
				}
				if killer != x.killer || points > 0 != x.points {
					t.Errorf("%s: a plugin hears of %q and %d points", x.name, killer, points)
				}
			})
			a.wait(2) // advancements come in the next tick
			for name, want := range map[string]string{"Alice": x.alice, "Bob": x.bob} {
				var got []string
				for _, c := range counts {
					if c, _, _ = strings.Cut(c, " "); r.score(c, name) == 1 {
						got = append(got, c)
					}
				}
				if strings.Join(got, " ") != want {
					t.Errorf("%s: %s counts %q, not %q", x.name, name, strings.Join(got, " "), want)
				}
				if name == x.victim || int(x.wait)*(len(x.blows)-1) > 100 { // advancements have a clock of their own
					continue
				}
				said := r.run("execute if entity @a[name=" + name + ",advancements={minecraft:adventure/root=true}]")
				if got := strings.Contains(said, "passed"); got != (name == x.killer) {
					t.Errorf("%s: an advancement for %s: %s", x.name, name, said)
				}
			}
			r.must("kill @e[type=!player]")
			for _, c := range []*client{a, b} {
				if c.name != x.victim {
					continue
				}
				dead := c.person()
				c.push(in.Respawn{})
				r.until("a new life", func() (live bool) {
					r.do(func() { live = !dead.body.Dead() })
					return live
				})
				c.confirm()
			}
		}
	})
}

// TestAdvancementsForTheKillsOfWolves: the owner gets them as for kills of its own, those of other pets nobody.
func TestAdvancementsForTheKillsOfWolves(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		for _, pet := range []string{"cat", "wolf"} {
			r.must("summon minecraft:" + pet + " 20 4 20 {NoAI:1b,Tags:[w]}")
			r.must("data modify entity @e[tag=w,limit=1] Owner set from entity Alice UUID")
			r.must("summon minecraft:zombie 24 4 20 {NoAI:1b,Tags:[z]}")
			r.must("damage @e[tag=z,limit=1] 1000 minecraft:mob_attack by @e[tag=w,limit=1]")
			said := r.run("execute if entity @a[advancements={minecraft:adventure/kill_a_mob=true}]")
			if got := strings.Contains(said, "passed"); got != (pet == "wolf") {
				t.Errorf("a kill of her %s: %s", pet, said)
			}
			r.must("kill @e[type=!player]")
		}
	})
}
