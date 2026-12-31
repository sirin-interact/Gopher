package encounters

import (
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// omenOf returns an effect of a player, without ticks when it has none.
func omenOf(p *entities.Player, id registry.ID) entities.Effect {
	for _, x := range p.Effects() {
		if x.ID == id {
			return x
		}
	}
	return entities.Effect{}
}

func omenGive(b *lab, p *entities.Player, id registry.ID, level, ticks int32) {
	b.t.Helper()
	if !b.ents.AddEffect(p.Entity, entities.Effect{ID: id, Level: level - 1, Ticks: ticks}, entities.ByOrder, nil) {
		b.t.Fatalf("no effect %d of level %d", id, level)
	}
	if id == b.s.known.raidOmen { // which came to it where it is
		p.Kept().Put(omenPlace, []int32{under(p.Entity).X, under(p.Entity).Y, under(p.Entity).Z})
	}
}

func omenSpot(p *entities.Player) []int32 {
	v, _ := p.Kept().Get(omenPlace)
	at, _ := v.([]int32)
	return at
}

// omenBottle puts a bottle into the hand of a player, with the usual strength when it is below 0.
func omenBottle(b *lab, p *entities.Player, strength int32) {
	b.holding(p, "ominous_bottle", 1)
	if strength >= 0 {
		p.Inventory.Set(p.Held, b.goods.Items.With(p.Inventory.Get(p.Held), b.data.ID("minecraft:data_component_type", "minecraft:ominous_bottle_amplifier"), strength))
	}
}

// omenDrink lets a player empty what it holds.
func omenDrink(b *lab, p *entities.Player) {
	b.t.Helper()
	if !b.ents.UseItem(p, false) {
		b.t.Fatal("nothing to drink")
	}
	b.pass(45)
}

// The entities give the omen, on which all of this rests.
func TestOmenBottles(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for strength, want := range map[int32]int32{-1: 1, 0: 1, 1: 2, 4: 5} {
			p := b.join("Anna", at(0.5, 64, 0.5))
			omenBottle(b, p, strength)
			if omenDrink(b, p); p.Effect(b.s.known.badOmen) != want || p.Inventory.Get(p.Held).Count != 0 {
				b.t.Errorf("a bottle of strength %d gives level %d and leaves %+v", strength, p.Effect(b.s.known.badOmen), p.Inventory.Get(p.Held))
			}
			b.leave(p)
		}
	})
}

func TestOmenFromTheBottleToTheRaid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(32.5, 64, 0.5)) // two sections away
		omenBottle(b, p, 2)
		omenDrink(b, p)
		if n, m := len(b.sounds("event.mob_effect.bad_omen")), len(b.sounds("event.mob_effect.raid_omen")); n != 1 || m != 0 {
			b.t.Errorf("a bottle is heard %d and %d times", n, m)
		}
		omenBottle(b, p, 2)
		if omenDrink(b, p); len(b.sounds("event.mob_effect.bad_omen")) != 1 {
			b.t.Error("a second bottle is heard, too")
		}
		if b.pass(40); p.Effect(b.s.known.raidOmen) != 0 || p.Effect(b.s.known.badOmen) != 3 {
			b.t.Fatal("the omen turns outside of the village")
		}
		b.carry(p, b.land, at(2.5, 64, 3.5))
		b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) > 0 })
		x := omenOf(p, b.s.known.raidOmen)
		if x.Level != 2 || x.Ticks != raidOmenTicks || x.Flags != entities.Visible|entities.Icon || p.Effect(b.s.known.badOmen) != 0 || !slices.Equal(omenSpot(p), []int32{2, 64, 3}) {
			b.t.Fatalf("the omen turns into %+v at %v", x, omenSpot(p))
		}
		if n, m := len(b.sounds("event.mob_effect.bad_omen")), len(b.sounds("event.mob_effect.raid_omen")); n != 1 || m != 1 {
			b.t.Errorf("the omens are heard %d and %d times", n, m)
		}
		b.carry(p, b.land, at(-60.5, 64, 0.5))
		omenGive(b, p, b.s.known.hero, 1, 50) // which ends earlier
		b.pass(raidOmenTicks - 2)
		if len(b.land.raids.list) != 0 {
			b.t.Fatal("the raid begins too early")
		}
		b.pass(1)
		if len(b.land.raids.list) != 1 {
			b.t.Fatalf("%d raids", len(b.land.raids.list))
		}
		if r := b.land.raids.list[0]; r.level != 3 || r.center != b.s.villageMiddle(b.land, pos(2, 64, 3)) || omenSpot(p) != nil {
			b.t.Errorf("a raid of level %d at %v, the player remembers %v", r.level, r.center, omenSpot(p))
		}
		for i, want := range []struct{ omen, bars int }{{1, 0}, {0, 0}, {0, 1}} { // the bar comes a tick after the omen has gone
			if omen, bars := p.Effect(b.s.known.raidOmen) > 0, len(b.bars(p)); omen != (want.omen > 0) || bars != want.bars {
				b.t.Errorf("%d ticks after the last one of the omen it is there: %t, with %d bars", i, omen, bars)
			}
			b.pass(1)
		}
		if len(b.land.raids.list) != 1 {
			b.t.Errorf("%d raids", len(b.land.raids.list))
		}
	})
}

// TestOmenThatNothingComesOf also gives an omen from a command afterwards, which counts at the place of one that somebody took away.
func TestOmenThatNothingComesOf(t *testing.T) {
	taken := []string{"milk", "command", "death", "ghost"}
	for name, stop := range map[string]func(b *lab, p *entities.Player){
		"milk": func(b *lab, p *entities.Player) {
			b.holding(p, "milk_bucket", 1)
			omenDrink(b, p)
		},
		"death": func(b *lab, p *entities.Player) {
			b.hit(nil, p.Entity, 1000)
			b.pass(5)
			b.ents.Respawn(p, entities.Place{Level: b.land.Level, Pos: at(60.5, 64, 60.5)})
		},
		"command":  func(b *lab, p *entities.Player) { b.ents.ClearEffects(p.Entity, entities.ByOrder) },
		"rule":     func(b *lab, _ *entities.Player) { b.rules["minecraft:raids"] = 0 },
		"peaceful": func(b *lab, _ *entities.Player) { b.difficulty = peaceful },
		"nether":   func(b *lab, p *entities.Player) { b.carry(p, b.in(nether), at(0.5, 64, 0.5)) },
		"ghost":    func(_ *lab, p *entities.Player) { p.Mode = entities.Spectator },
	} {
		t.Run(name, func(t *testing.T) {
			eachVersion(t, func(b *lab) {
				b.village(8, 64, 8)
				p := b.join("Anna", at(2.5, 64, 3.5))
				omenGive(b, p, b.s.known.badOmen, 2, 5000)
				b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) > 0 })
				b.pass(100)
				stop(b, p)
				b.until("the end", raidOmenTicks, func() bool { return p.Effect(b.s.known.raidOmen) == 0 })
				for l := range b.lands() {
					if len(l.raids.list) != 0 {
						b.t.Errorf("%d raids in %s", len(l.raids.list), l.Dim.Key)
					}
				}
				b.rules["minecraft:raids"], b.difficulty, p.Mode = 1, normal, entities.Survival
				want := 0
				if slices.Contains(taken, name) {
					want = 1
				}
				if b.pass(5); (omenSpot(p) != nil) != (want == 1) {
					b.t.Errorf("the player remembers %v", omenSpot(p))
				}
				b.carry(p, b.land, at(-20.5, 64, 9.5))
				b.pass(1)
				b.ents.AddEffect(p.Entity, entities.Effect{ID: b.s.known.raidOmen, Level: 99, Ticks: 3}, entities.ByOrder, nil)
				b.pass(2)
				if list := b.land.raids.list; len(list) != want || want == 1 && (list[0].level != worstOmen || list[0].center != b.s.villageMiddle(b.land, pos(2, 64, 3))) {
					b.t.Errorf("%d raids after an omen from a command", len(list))
				}
			})
		})
	}
}

func TestOmenStaysWithoutAVillageToRaid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(2.5, 64, 3.5))
		omenGive(b, p, b.s.known.badOmen, 2, 5000)
		for name, c := range map[string]struct{ now, later func() }{
			"peaceful":    {func() { b.difficulty = peaceful }, func() { b.difficulty = normal }},
			"broken file": {func() { b.land.noRaids = true }, func() { b.land.noRaids = false }},
			"ghost":       {func() { p.Mode = entities.Spectator }, func() { p.Mode = entities.Survival }},
			"refused":     {func() { b.ears.refuse = only("Afflicting") }, func() { b.ears.refuse = nil }},
			"worst raid": {
				func() { b.s.beginRaid(b.land, p, pos(8, 64, 8), worstOmen) },
				func() { b.s.closeRaids(b.land); b.land.raids.list = nil },
			},
			"after the worst raid": {
				func() { b.s.beginRaid(b.land, p, pos(8, 64, 8), worstOmen); raidNow(b).status = raidWon },
				func() { b.s.closeRaids(b.land); b.land.raids.list = nil },
			},
		} {
			c.now()
			b.pass(5)
			c.later()
			if p.Effect(b.s.known.raidOmen) != 0 || p.Effect(b.s.known.badOmen) != 2 || omenSpot(p) != nil {
				b.t.Fatalf("%s: %+v at %v", name, p.Effects(), omenSpot(p))
			}
		}
		b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) == 2 })
	})
}

func TestOmenWithoutTheRule(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(2.5, 64, 3.5))
		b.rules["minecraft:raids"] = 0
		omenGive(b, p, b.s.known.badOmen, 2, 5000)
		b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) == 2 && p.Effect(b.s.known.badOmen) == 0 })
		b.until("the end", raidOmenTicks, func() bool { return p.Effect(b.s.known.raidOmen) == 0 })
		if len(b.land.raids.list) != 0 || omenSpot(p) != nil {
			b.t.Errorf("%d raids, the player remembers %v", len(b.land.raids.list), omenSpot(p))
		}
	})
}

// TestOmenAfterTheVictory comes true while the bar still tells of the last raid, which nothing comes of.
func TestOmenAfterTheVictory(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		b.pass(5)
		r.status, r.after = raidWon, 0
		omenGive(b, p, b.s.known.raidOmen, 3, 5)
		if b.pass(10); raidNow(b) != r || r.level != 1 || r.status != raidWon || omenSpot(p) != nil {
			b.t.Errorf("a raid %+v, the player remembers %v", raidNow(b), omenSpot(p))
		}
	})
}

func TestOmenInTheNether(t *testing.T) {
	eachVersionIn(t, nether, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(2.5, 64, 3.5))
		omenGive(b, p, b.s.known.badOmen, 1, 5000)
		b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) > 0 })
		b.until("the end", raidOmenTicks, func() bool { return p.Effect(b.s.known.raidOmen) == 0 })
		if len(b.land.raids.list) != 0 || omenSpot(p) != nil {
			b.t.Errorf("%d raids, the player remembers %v", len(b.land.raids.list), omenSpot(p))
		}
	})
}

func TestOmenOfSeveralPlayers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		var players []*entities.Player
		for i, name := range []string{"Anna", "Bert", "Cora", "Dora"} {
			p := b.join(name, at(2.5+float64(i), 64, 3.5))
			omenGive(b, p, b.s.known.raidOmen, []int32{2, 1, 200, 3}[i], []int32{3, 5, 7, 9}[i])
			players = append(players, p)
		}
		for i, want := range []int32{2, 3, 5} {
			b.until("another omen comes true", 3, func() bool { return omenOf(players[i], b.s.known.raidOmen).Ticks == 1 })
			if len(b.land.raids.list) != 1 || b.land.raids.list[0].level != want {
				b.t.Fatalf("%d omens: %d raids, the first %+v", i+1, len(b.land.raids.list), b.land.raids.list[0])
			}
		}
		r := b.land.raids.list[0]
		r.level, r.started = 2, true
		b.until("the last omen comes true", 3, func() bool { return omenOf(players[3], b.s.known.raidOmen).Ticks == 1 })
		if len(b.land.raids.list) != 1 || r.level != 5 {
			b.t.Errorf("%d raids after the start, the level is %d", len(b.land.raids.list), r.level)
		}
	})
}

// TestOmensInALongVillage has two players who are too far apart for the raid of the other.
func TestOmensInALongVillage(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, x := range []int32{0, 45, 90} {
			b.villager(at(float64(x)+0.5, 64, 0.5), pos(x, 64, 3))
			b.set(x, 64, 3, "bell")
		}
		omenGive(b, b.join("Anna", at(110.5, 64, 0.5)), b.s.known.raidOmen, 1, 3)
		omenGive(b, b.join("Bert", at(-15.5, 64, 0.5)), b.s.known.raidOmen, 1, 5)
		b.pass(5)
		if list := b.land.raids.list; len(list) != 1 || list[0].level != 2 {
			b.t.Errorf("%d raids over one village, the first is %+v", len(list), list[0])
		}
	})
}

func TestOmenOfTheDead(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(2.5, 64, 3.5))
		omenGive(b, p, b.s.known.raidOmen, 1, 3)
		b.pass(2)
		b.hit(nil, p.Entity, 1000) // which stops the time of the omen in its last tick
		b.pass(5)
		if list := b.land.raids.list; !p.Dead() || p.Effect(b.s.known.raidOmen) != 1 || len(list) != 1 || list[0].level != 1 {
			b.t.Errorf("%d raids after the player with %+v has died", len(list), p.Effects())
		}
	})
}

func TestOmenAfterAnother(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		for _, c := range []struct{ raid, bad, left, leftBad int32 }{{2, 2, 2, 0}, {2, 3, 3, 0}, {3, 2, 3, 2}} {
			p := b.join("Anna", at(2.5, 64, 3.5))
			omenGive(b, p, b.s.known.raidOmen, c.raid, 300)
			p.Kept().Delete(omenPlace)
			omenGive(b, p, b.s.known.badOmen, c.bad, 5000)
			b.ears.calls = nil
			b.pass(5)
			x := omenOf(p, b.s.known.raidOmen)
			if x.Level+1 != c.left || (b.ears.count("Afflicting") == 0) != (c.leftBad > 0) || (x.Ticks > 300) != (c.leftBad == 0) || p.Effect(b.s.known.badOmen) != c.leftBad || (omenSpot(p) != nil) != (c.leftBad == 0) {
				b.t.Errorf("%+v leaves %+v at %v", c, p.Effects(), omenSpot(p))
			}
			b.leave(p)
		}
	})
}

// TestOmenWithMeddlers lets others do things while they hear of the change.
func TestOmenWithMeddlers(t *testing.T) {
	for name, act := range map[string]func(b *lab, p *entities.Player){
		"kill":   func(b *lab, p *entities.Player) { b.hit(nil, p.Entity, 1000) },
		"kick":   func(b *lab, p *entities.Player) { b.leave(p) },
		"carry":  func(b *lab, p *entities.Player) { b.carry(p, b.in(theEnd), at(0.5, 64, 0.5)) },
		"refuse": func(*lab, *entities.Player) {},
	} {
		for _, second := range []bool{false, true} { // when the bad omen goes, or when the raid omen comes
			t.Run(name, func(t *testing.T) {
				eachVersion(t, func(b *lab) {
					b.village(8, 64, 8)
					p := b.join("Anna", at(2.5, 64, 3.5))
					q := b.join("Bert", at(3.5, 64, 3.5))
					omenGive(b, p, b.s.known.badOmen, 2, 5000)
					omenGive(b, q, b.s.known.badOmen, 1, 5000)
					calls, busy, refused := 0, false, false
					b.ears.meddle = func(_ string, e *entity.Entity, about any) {
						now, ok := about.(entities.Effect)
						if refused = false; busy || !ok || e != p.Entity || (now.ID == b.s.known.badOmen) != second {
							return
						}
						calls++
						busy, refused = true, name == "refuse"
						act(b, p)
						busy = false
					}
					b.ears.refuse = func(string) bool { return refused }
					b.until("raid omen of the other", 2, func() bool { return q.Effect(b.s.known.raidOmen) == 1 })
					b.pass(5)
					if q.Effect(b.s.known.badOmen) != 0 || calls == 0 {
						b.t.Errorf("the other has %+v after %d calls", q.Effects(), calls)
					}
					raid, bad := p.Effect(b.s.known.raidOmen), p.Effect(b.s.known.badOmen)
					switch {
					case name == "kill" && !p.Dead(), name == "refuse" && !second && (raid != 0 || bad != 2 || omenSpot(p) != nil), name == "refuse" && second && (raid != 2 || bad != 2),
						name == "carry" && (raid != 2 || bad != 0 || !slices.Equal(omenSpot(p), []int32{2, 64, 3})):
						b.t.Errorf("the player has %+v at %v", p.Effects(), omenSpot(p))
					}
				})
			})
		}
	}
}

// TestOmenOfSomebodyWhoIsGone lets a plugin throw out one player while it hears of the omen of another.
func TestOmenOfSomebodyWhoIsGone(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		raids := 0
		for i, names := range [][2]string{{"Anna", "Bert"}, {"Bert", "Anna"}} {
			b.join("Anna", at(2.5, 64, 3.5))
			b.join("Bert", at(3.5, 64, 3.5))
			b.pass(1)
			turns, leaves := b.people[names[0]], b.people[names[1]]
			first := slices.Index(b.land.players, leaves) < slices.Index(b.land.players, turns)
			omenGive(b, turns, b.s.known.badOmen, 1, 5000)
			omenGive(b, leaves, b.s.known.raidOmen, 1, 2)
			b.ears.meddle = func(_ string, e *entity.Entity, about any) {
				if now, ok := about.(entities.Effect); ok && e == turns.Entity && now.ID == b.s.known.raidOmen {
					b.leave(leaves)
				}
			}
			b.pass(1)
			b.ears.meddle = nil
			if b.people[names[1]] != nil || (len(b.land.raids.list) == 1) != first {
				b.t.Errorf("round %d: %d raids, the one who left was first: %t", i, len(b.land.raids.list), first)
			}
			raids += len(b.land.raids.list)
			b.s.closeRaids(b.land)
			b.land.raids.list = nil
			b.leave(turns)
		}
		if raids != 1 {
			b.t.Errorf("%d raids in both orders", raids)
		}
	})
}

// TestOmenGoesOnAfterARestart stops the server after every tick.
func TestOmenGoesOnAfterARestart(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(-60.5, 64, 0.5))
		omenGive(b, p, b.s.known.raidOmen, 4, 25)
		p.Kept().Put(omenPlace, []int32{2, 64, 3})
		var begins []int
		for tick := range 45 {
			had := len(b.land.raids.list)
			if b.pass(1); len(b.land.raids.list) > had {
				begins = append(begins, tick)
				if r := b.land.raids.list[had]; r.level != 4 || r.center != b.s.villageMiddle(b.land, pos(2, 64, 3)) {
					b.t.Errorf("a raid of level %d at %v", r.level, r.center)
				}
			}
			b.restart()
		}
		if p = b.people["Anna"]; !slices.Equal(begins, []int{23}) || omenSpot(p) != nil || p.Effect(b.s.known.raidOmen) != 0 {
			b.t.Errorf("raids begin after %v ticks, the player has %+v at %v", begins, p.Effects(), omenSpot(p))
		}
	})
}

func TestOmenWithStrangeFiles(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(2.5, 64, 3.5))
		omenGive(b, p, b.s.known.raidOmen, 2, 6)
		b.pass(1)
		old := b.save()
		for name, saved := range map[string]any{"nothing": nil, "a text": "here", "too short": []int32{1, 2}, "far away": []int32{-5000000, 64, 7000000}} {
			if old.people[0].Delete(omenPlace); saved != nil {
				old.people[0].Put(omenPlace, saved)
			}
			b.boot(old)
			b.pass(8)
			if list := b.land.raids.list; name != "far away" && len(list) > 0 || name == "far away" && (len(list) != 1 || list[0].center != pos(-5000000, 64, 7000000)) {
				b.t.Errorf("%s: %d raids", name, len(list))
			}
			if p := b.people["Anna"]; p.Effect(b.s.known.raidOmen) != 0 || omenSpot(p) != nil {
				b.t.Errorf("%s: the player still has %+v at %v", name, p.Effects(), omenSpot(p))
			}
		}

		b.boot(old)
		from := b.save()
		from.broken = map[key.Key]error{raidsFile: errors.New("torn")}
		b.boot(from)
		omenGive(b, b.people["Anna"], b.s.known.badOmen, 1, 5000)
		if b.pass(40); len(b.land.raids.list) != 0 || b.people["Anna"].Effect(b.s.known.badOmen) != 1 {
			b.t.Errorf("%d raids without a file, the player has %+v", len(b.land.raids.list), b.people["Anna"].Effects())
		}
		if _, ok := b.people["Anna"].Kept().Get(omenPlace); ok {
			b.t.Error("a place without an omen")
		}
	})
}

func TestOmenIsInTheFile(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(-8, 64, -8)
		p := b.join("Anna", at(-2.5, 64.5, -3.5))
		omenGive(b, p, b.s.known.badOmen, 1, 5000)
		b.until("raid omen", 1, func() bool { return p.Effect(b.s.known.raidOmen) > 0 })
		saved := b.save().people[0]
		if v, _ := saved.Get("raid_omen_position"); !nbt.Equal(v, []int32{-3, 64, -4}) {
			b.t.Errorf("saved as %s", nbt.Format(saved))
		}
	})
}
