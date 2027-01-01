package entities

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// spelled writes a message as its key and, in brackets, what it names.
func spelled(t text.Text) string {
	c, ok := t.Value.(*nbt.Compound)
	if !ok {
		s, _ := t.Value.(string)
		return s
	}
	s, _ := c.String("text")
	if name, ok := c.String("translate"); ok {
		s = name
	}
	parts := func(field string) (list []string) {
		l, _ := c.List(field)
		for i := range l.Len() {
			list = append(list, spelled(text.Text{Value: l.Items[i]}))
		}
		return list
	}
	if with := parts("with"); with != nil {
		s += "(" + strings.Join(with, " ") + ")"
	}
	s += strings.Join(parts("extra"), "")
	return s
}

func (b *lab) named(thing, name string) item.Stack {
	return b.with(b.stack(thing, 1), "minecraft:custom_name", name)
}

// tells returns what everybody reads about the last death.
func (c *testClient) tells(t *testing.T) string {
	t.Helper()
	m, ok := last[*out.Dying](c.got)
	if !ok {
		t.Fatal("it lives")
	}
	return spelled(m.Message)
}

// TestFallMessages has what the official server said about each of these fights.
func TestFallMessages(t *testing.T) {
	const deadly = 1000
	type hit struct {
		by     string // the type of damage, and who is to blame for it
		fallen float64
		on     string // what it holds on to
	}
	fire, ygor, yves, void := hit{by: "on_fire"}, hit{by: "mob_attack Ygor"}, hit{by: "mob_attack Yves"}, hit{by: "out_of_world"}
	fall := func(n float64) hit { return hit{by: "fall", fallen: n} }
	from := func(on string, h hit) hit { h.on = on; return h }
	const (
		short, deep  = "death.attack.fall(Anna)", "death.fell.accident.generic(Anna)"
		doomed       = "death.fell.killer(Anna)"
		byYgor       = "death.fell.assist(Anna Ygor)"
		ladder, tall = "death.fell.accident.ladder(Anna)", "death.fell.accident.scaffolding(Anna)"
	)
	for _, x := range []struct {
		fight []hit
		want  string
	}{
		{[]hit{fall(20)}, deep},
		{[]hit{fall(5)}, short},
		{[]hit{fall(5.01)}, deep},
		{[]hit{fire, fall(20)}, doomed},
		{[]hit{fire, fall(5)}, short},
		{[]hit{{by: "fall", fallen: 20}, fall(4)}, deep},
		{[]hit{{by: "stalagmite", fallen: 10}, fall(2)}, deep},
		{[]hit{{by: "on_fire", fallen: 20}, fall(2)}, short},
		{[]hit{ygor, fall(20)}, byYgor},
		{[]hit{yves, fall(20)}, "death.fell.assist.item(Anna Yves chat.square_brackets(Biter))"},
		{[]hit{ygor, fall(2)}, "death.attack.fall.player(Anna Ygor)"},
		{[]hit{yves, fall(2)}, "death.attack.fall.player(Anna Yves)"},
		{[]hit{ygor, fire, fall(20)}, doomed},
		{[]hit{fire, ygor, fall(20)}, byYgor},
		{[]hit{fall(10), fire, fall(4)}, deep},
		{[]hit{fire, fall(10), fall(4)}, doomed},
		{[]hit{fall(10), ygor, fall(20)}, byYgor},
		{[]hit{fall(10), ygor, fall(10)}, deep},
		{[]hit{void, fall(2)}, deep},
		{[]hit{ygor, void, fall(20)}, byYgor},
		{[]hit{void, fire, fall(20)}, deep},
		{[]hit{fire, void, ygor, fall(30)}, doomed},
		{[]hit{fire, {by: "fall Ygor", fallen: 20}}, "death.fell.finish(Anna Ygor)"},
		{[]hit{fire, {by: "fall Yves", fallen: 20}}, "death.fell.finish.item(Anna Yves chat.square_brackets(Biter))"},
		{[]hit{ygor, {by: "fall Ygor", fallen: 20}}, "death.fell.finish(Anna Ygor)"},
		{[]hit{ygor, {by: "fall Yves", fallen: 20}}, byYgor},
		{[]hit{ygor, {by: "fall Yves", fallen: 20}, fall(4)}, byYgor},
		{[]hit{{by: "fall Ygor", fallen: 20}}, deep},

		{[]hit{from("ladder", fall(20))}, ladder},
		{[]hit{from("ladder", fall(3))}, ladder},
		{[]hit{ygor, from("ladder", fall(3))}, ladder},
		{[]hit{ygor, from("ladder", fall(20))}, byYgor},
		{[]hit{from("ladder", fall(3)), fall(2)}, short},
		{[]hit{from("ladder", fall(10)), fall(20)}, ladder},
		{[]hit{fall(10), from("ladder", fall(20))}, deep},
		{[]hit{from("ladder", fall(10)), from("scaffolding", fall(20))}, ladder},
		{[]hit{from("ladder", fall(4)), from("scaffolding", fall(3))}, tall},
		{[]hit{from("ladder", fall(3)), fall(10), fall(2)}, ladder},
		{[]hit{from("stone", fall(20))}, "death.fell.accident.other_climbable(Anna)"},
		{[]hit{from("water", fall(20))}, "death.fell.accident.water(Anna)"},
		{[]hit{from("water", fall(2))}, "death.fell.accident.water(Anna)"},
	} {
		b := newLab(t, nil)
		p, c := b.join("Anna", 0.5, 64, 0.5)
		foes := map[string]*entity.Entity{}
		for _, name := range []string{"Ygor", "Yves"} {
			e, m := b.put("zombie", 5, 64, 5)
			e.Replace(b.known.customName, &text.Text{Value: name})
			m.Gear[MainHand] = b.stack("iron_sword", 1)
			foes[name] = e
		}
		foes["Yves"].Logic.(*Mob).Gear[MainHand] = b.named("iron_sword", "Biter")
		for i, h := range x.fight {
			at := geom.BlockPos{Y: 80, X: int32(i)}
			kind, by, _ := strings.Cut(h.by, " ")
			p.Fallen, p.pause, p.Health, p.clung, p.fluids = h.fallen, 0, 20, cling{}, entity.Immersion{}
			if h.on == "water" {
				p.fluids.Water = 1
			} else if h.on != "" {
				b.blocks.Fill(at.X, at.Y, at.Z, at.X, at.Y, at.Z, h.on)
				p.clung = cling{at, true}
			}
			amount := float32(1)
			if i == len(x.fight)-1 {
				amount = deadly
			}
			b.Hurt(p.Entity, Source{Type: b.Damage(key.MC(kind)).Type, By: foes[by]}, amount)
		}
		if got := c.tells(t); got != x.want {
			t.Errorf("%v: %s, want %s", x.fight, got, x.want)
		}
	}
}

// TestBlameOutlivesTheGuilty lets a creeper throw somebody off a cliff.
func TestBlameOutlivesTheGuilty(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("zombie", 5, 64, 5)
	m.Gear[MainHand] = b.named("iron_sword", "Biter")
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:explosion").Type, By: e}, 1)
	b.exit(e, entity.Killed)
	if m.fight != nil {
		t.Error("the dead remember their fights")
	}
	p.Fallen, p.pause = 20, 0
	b.Hurt(p.Entity, b.Damage(Fall), 1000)
	equal(t, "message", c.tells(t), "death.fell.assist.item(Anna entity.minecraft.zombie chat.square_brackets(Biter))")
}

func TestNobodyRunsFromTheDead(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("zombie", 5, 64, 5)
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: e}, 1)
	m.Health, p.pause = 0, 0
	b.Hurt(p.Entity, b.Damage("minecraft:starve"), 1000)
	equal(t, "message", c.tells(t), "death.attack.starve(Anna)")
}

// TestCommandsLeaveTheFight has a mob whose data a command changes in the middle of a fight.
func TestCommandsLeaveTheFight(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		var said string
		b.env.Mourn = func(_ *entity.Entity, _ bool, why func() text.Text) { said = spelled(why()) }
		foe, _ := b.put("husk", 5, 64, 5)
		e, m := b.put("pig", 0.5, 64, 0.5)
		e.Replace(b.known.customName, &text.Text{Value: "Rex"})
		b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: foe}, 1)
		b.blocks.Put(3, 80, 0, "ladder")
		m.clung = cling{geom.BlockPos{X: 3, Y: 80}, true}
		if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
			t.Fatal(err)
		}
		l := LivingOf(e)
		pains, _, _ := l.Fight(e)
		equal(t, "hits", len(pains), 1)
		equal(t, "place", b.fallsFrom(e, l), "ladder")
		l.Fallen, l.pause = 20, 0
		b.Hurt(e, b.Damage(Fall), 1000)
		equal(t, "message", said, "death.fell.assist(Rex entity.minecraft.husk)")
	})
}

// TestFallsGoOnInOtherWorlds has what the wiki says: the message asks for the block at the same place of the new world.
func TestFallsGoOnInOtherWorlds(t *testing.T) {
	for _, x := range []struct {
		hurt bool
		want string
	}{{false, "accident.other_climbable(Anna)"}, {true, "killer(Anna)"}} {
		b := newLab(t, nil)
		dim := &world.Dimension{Key: "minecraft:the_nether", Type: b.data.ID("minecraft:dimension_type", "minecraft:the_nether"), MinY: -64, Sections: 24}
		other := &tick.Level{Index: 1, Dim: dim, Blocks: entitytest.NewBlocks(b.data, 8)}
		b.AddLevel(other)
		b.blocks.Fill(0, 80, 0, 0, 80, 0, "ladder")
		p, c := b.join("Anna", 0.5, 80, 0.5)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 80.5, Z: 0.5}, false)
		if x.hurt {
			b.Hurt(p.Entity, b.Damage(onFire), 1)
		}
		b.Move(p.Entity, Place{Level: other, Pos: geom.Vec3{X: 3.5, Y: 90, Z: 0.5}})
		p.Fallen, p.pause = 20, 0
		b.Hurt(p.Entity, b.Damage(Fall), 1000)
		equal(t, "message", c.tells(t), "death.fell."+x.want)
	}
}

// Measured with a pig that died in the Nether by a player in the Overworld.
func TestPlacesOfThoseInAnotherLevel(t *testing.T) {
	b := newLab(t, nil)
	other := &tick.Level{Index: 1, Dim: &world.Dimension{Key: "minecraft:the_nether", MinY: -64, Sections: 24}, Blocks: entitytest.NewBlocks(b.data, 8)}
	b.AddLevel(other)
	p, _ := b.join("Anna", 20.5, 64, 0.5)
	q, _ := b.join("Bert", 0.5, 64, 0.5)
	victim := b.Move(q.Entity, Place{Level: other, Pos: q.Body.Pos})
	c := b.context(victim, Occasion{Source: Source{By: p.Entity, Direct: p.Entity}, ByPlayer: true})
	for name, who := range map[string]loot.Entity{"this": c.This, "attacker": c.Attacker, "direct": c.Direct, "player": c.Player} {
		w, _, origin := who.(loot.Placed).Place()
		equal(t, name+" is looked up where the victim is", w == loot.World(b.roomOf(victim)), true)
		equal(t, name+" is measured from the victim", origin, victim.Body.Pos)
	}
}

func TestOnlySomeShotsAreToBlameThemselves(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, blamed := range map[string]bool{
			"arrow": true, "spectral_arrow": true, "trident": true, "small_fireball": true, "fireball": true, "falling_block": true,
			"firework_rocket": false, "tnt": false, "tnt_minecart": false, "wind_charge": false, "evoker_fangs": false, "wither_skull": false, "shulker_bullet": false, "splash_potion": false, "area_effect_cloud": false, "lightning_bolt": false,
		} {
			shot := &entity.Entity{Type: b.Types.ID(key.MC(name))}
			equal(t, name, b.causeOf(&Source{Direct: shot}) == shot, blamed)
			equal(t, name+" of somebody", b.causeOf(&Source{Direct: shot, By: &entity.Entity{}}) != shot, true)
		}
	})
}

// TestFallsFromClimbing lets a player and a mob climb, let go and come down.
func TestFallsFromClimbing(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, x := range []struct{ block, then, want string }{
			{"ladder", "", "ladder"}, {"vine", "", "vines"}, {"weeping_vines", "", "weeping_vines"}, {"weeping_vines_plant", "", "weeping_vines"}, {"twisting_vines", "", "twisting_vines"},
			{"twisting_vines_plant", "", "twisting_vines"}, {"scaffolding", "", "scaffolding"}, {"cave_vines", "", "other_climbable"}, {"cave_vines_plant", "", "other_climbable"},
			{"vine", "ladder", "ladder"}, {"vine", "air", "other_climbable"}, {"cobweb", "", "generic"}, {"powder_snow", "", "generic"}, {"air", "", "generic"},
		} {
			at := geom.BlockPos{X: int32(2 * (i % 5)), Y: 80, Z: int32(4 * (i / 5))}
			b.blocks.Fill(at.X, at.Y, at.Z, at.X, at.Y, at.Z, x.block)
			spot := middle(at)
			p, c := b.join("Anna", spot.X, spot.Y, spot.Z)
			walk := func(y, z float64, ground bool) {
				b.Walk(p, geom.Vec3{X: spot.X, Y: y, Z: spot.Z + z}, ground)
			}
			walk(80.5, 0, false)
			walk(80.6, 1.2, false)
			if x.then != "" {
				b.blocks.Fill(at.X, at.Y, at.Z, at.X, at.Y, at.Z, x.then)
			}
			walk(70, 1.2, false)
			p.Health = 1
			walk(64, 1.2, true)
			equal(t, x.block+" and then "+x.then, c.tells(t), "death.fell.accident."+x.want+"(Anna)")
			b.Leave(p)
		}
	})
}

func TestClimbingIsForgotten(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(0, 80, 0, 0, 80, 0, "ladder")
	p, _ := b.join("Anna", 0.5, 80, 0.5)
	hangs := func(when string, want bool) {
		t.Helper()
		equal(t, when, p.clung.ok, want)
	}
	up := func() {
		b.Walk(p, geom.Vec3{X: 0.5, Y: 80.2, Z: 0.5}, false)
		hangs("on the ladder", true)
	}
	up()
	b.Walk(p, geom.Vec3{X: 1.5, Y: 79, Z: 0.5}, false)
	hangs("in the air", true)
	b.Walk(p, geom.Vec3{X: 1.5, Y: 78, Z: 0.5}, true)
	hangs("on the ground", false)
	up()
	p.Abilities.Flying = true
	b.Walk(p, geom.Vec3{X: 1.5, Y: 79, Z: 0.5}, false)
	hangs("in flight", false)
	p.Abilities.Flying = false
	up()
	b.blocks.Fill(1, 79, 0, 1, 79, 0, "water")
	b.Walk(p, geom.Vec3{X: 1.5, Y: 79, Z: 0.5}, false)
	hangs("in water", true)
	b.Walk(p, geom.Vec3{X: 1.5, Y: 78, Z: 0.5}, true)
	p.fluids.Water = 1
	b.Walk(p, geom.Vec3{X: 0.5, Y: 80.2, Z: 0.5}, false)
	hangs("on a ladder in water", false)
}

// TestTrapdoorsEndLadders has trapdoors above a ladder that faces north.
func TestTrapdoorsEndLadders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, x := range []struct {
			above, below, want string
		}{
			{"oak_trapdoor[open=true,facing=north]", "ladder[facing=north]", "ladder"}, {"iron_trapdoor[open=true,facing=north]", "ladder[facing=north]", "ladder"},
			{"copper_trapdoor[open=true,facing=north]", "ladder[facing=north]", "ladder"}, {"oxidized_copper_trapdoor[open=true,facing=north]", "ladder[facing=north]", "ladder"}, {"waxed_copper_trapdoor[open=true,facing=north]", "ladder[facing=north]", "ladder"},
			{"oak_trapdoor[open=true,facing=south]", "ladder[facing=north]", ""}, {"oak_trapdoor[open=false,facing=north]", "ladder[facing=north]", ""}, {"oak_trapdoor[open=true,facing=north]", "vine", ""},
		} {
			at := geom.BlockPos{X: int32(2 * i), Y: 80}
			b.blocks.Put(at.X, at.Y, at.Z, x.above)
			b.blocks.Put(at.X, at.Y-1, at.Z, x.below)
			spot := middle(at)
			p, _ := b.join("Anna", spot.X, spot.Y+1, spot.Z)
			b.Walk(p, geom.Vec3{X: spot.X, Y: spot.Y + 0.5, Z: spot.Z}, false)
			equal(t, x.above+" over "+x.below, b.fallsFrom(p.Entity, &p.Living), x.want)
			b.Leave(p)
		}
	})
}

// TestDatapacksMakeTrapdoorsClimbable has a trapdoor without any ladder below it.
func TestDatapacksMakeTrapdoorsClimbable(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		tags := b.data.Tags[blocks]
		tags["minecraft:climbable"] = append(slices.Clone(tags["minecraft:climbable"]), b.data.ID(blocks, "minecraft:oak_trapdoor"))
		slices.Sort(tags["minecraft:climbable"])
		b.Renew()
		b.blocks.Put(0, 80, 0, "oak_trapdoor[open=true,facing=north]")
		p, _ := b.join("Anna", 0.5, 81, 0.5)
		p.Fallen = 9
		b.Walk(p, geom.Vec3{X: 0.5, Y: 80.5, Z: 0.5}, false)
		equal(t, "it falls from", b.fallsFrom(p.Entity, &p.Living), "other_climbable")
		b.pass(1)
		equal(t, "blocks that it has fallen", p.Fallen, 0)
	})
}

// TestMobsFallDeep has a pet, whose owner hears of its death. The damage of a mob comes after its fall is over.
func TestMobsFallDeep(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		var said []string
		b.env.Mourn = func(_ *entity.Entity, _ bool, why func() text.Text) { said = append(said, spelled(why())) }
		depths := &hitDepths{}
		b.env.Listener = depths
		for i, high := range []float64{90, 68.5, 90, 68.5} {
			if i == 2 {
				b.Entities.hears = Landings
			}
			e, m := b.put("pig", 0.5, high, 0.5)
			e.Replace(b.known.customName, &text.Text{Value: "Rex"})
			m.Health = 1
			for range 200 {
				if b.pass(1); m.Dead() {
					break
				}
			}
			if m.Fallen != 0 {
				t.Errorf("it still falls for %v blocks", m.Fallen)
			}
		}
		equal(t, "messages", strings.Join(said, ", "), strings.Repeat(", death.fell.accident.generic(Rex), death.attack.fall(Rex)", 2)[2:])
		if len(depths.got) != 4 {
			t.Fatalf("plugins hear of falls of %v blocks", depths.got)
		}
		for i := 0; i < 4; i += 2 {
			if got := depths.got[i:]; got[0] < 20 || got[1] < 3 || got[1] > 5 {
				t.Errorf("plugins hear of falls of %v blocks", depths.got)
			}
		}
	})
}

// hitDepths keeps how far those who are hurt have fallen.
type hitDepths struct {
	Quiet
	got []float64
}

func (h *hitDepths) Hurting(e *entity.Entity, _ *Hit) bool {
	h.got = append(h.got, float64(Fallen(e)))
	return true
}

func TestBedsHaveTheirOwnMessage(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("zombie", 5, 64, 5)
		b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: e}, 1)
		p.pause = 0
		b.Hurt(p.Entity, b.Damage("minecraft:bad_respawn_point"), 1000)
		equal(t, "message", c.tells(t), "death.attack.badRespawnPoint.message(Anna chat.square_brackets(death.attack.badRespawnPoint.link))")
		m, _ := last[*out.Dying](c.got)
		with, _ := m.Message.Value.(*nbt.Compound).List("with")
		note := with.Items[1].(*nbt.Compound)
		click, _ := note.Compound("click_event")
		hover, _ := note.Compound("hover_event")
		equal(t, "click", nbt.Format(click), `{action:"open_url",url:"https://bugs.mojang.com/browse/MCPE-28723"}`)
		equal(t, "hover", nbt.Format(hover), `{action:"show_text",value:"MCPE-28723"}`)
	})
}

func TestMessagesShowWhoAndWhat(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("husk", 5, 64, 5)
		sword := b.named("diamond_sword", "Epic")
		for _, x := range []struct{ rarity, enchanted, plain string }{{"", "aqua", "white"}, {"uncommon", "aqua", "yellow"}, {"rare", "light_purple", "aqua"}, {"epic", "light_purple", "light_purple"}} {
			for _, magic := range []bool{false, true} {
				st, want := sword, x.plain
				if x.rarity != "" {
					st = b.with(st, "minecraft:rarity", x.rarity)
				}
				if magic {
					st, want = b.with(st, "minecraft:enchantments", nbt.NewCompound().Put("minecraft:sharpness", int32(2))), x.enchanted
				}
				label := b.label(st, "Epic").Value.(*nbt.Compound)
				color, _ := label.String("color")
				equal(t, "colour of "+x.rarity, color, want)
			}
		}
		m.Gear[MainHand] = sword
		b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: e}, 1000)
		equal(t, "message", c.tells(t), "death.attack.mob.item(Anna entity.minecraft.husk chat.square_brackets(Epic))")
		said, _ := last[*out.Dying](c.got)
		with, _ := said.Message.Value.(*nbt.Compound).List("with")
		who, tool := with.Items[1].(*nbt.Compound), with.Items[2].(*nbt.Compound)
		about, _ := who.Compound("hover_event")
		id, _ := about.String("id")
		mark, _ := who.String("insertion")
		equal(t, "who", [2]string{id, mark}, [2]string{"minecraft:husk", e.UUID.String()})
		shown, _ := tool.Compound("hover_event")
		equal(t, "what", strings.Contains(nbt.Format(shown), `"minecraft:custom_name":"Epic"`) && strings.Contains(nbt.Format(shown), `id:"minecraft:diamond_sword"`), true)
	})
}

// TestNobodySeesFlashesAndFangs has two kinds of damage whose cause the messages leave out.
func TestNobodySeesFlashesAndFangs(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		foe, _ := b.put("husk", 5, 64, 5)
		for kind, x := range map[string][2]string{"lightning_bolt": {"lightning_bolt", "lightningBolt.player(Anna entity.minecraft.husk)"}, "magic": {"evoker_fangs", "magic.player(Anna entity.minecraft.husk)"},
			"explosion": {"tnt", "explosion(Anna entity.minecraft.tnt)"}, "falling_block": {"arrow", "fallingBlock(Anna entity.minecraft.arrow)"}} {
			p, c := b.join("Anna", 0.5, 64, 0.5)
			b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: foe}, 1)
			p.pause = 0
			b.Hurt(p.Entity, Source{Type: b.Damage(key.MC(kind)).Type, Direct: b.Types.New(b.NewID(), b.newUUID(), b.Types.ID(key.MC(x[0])))}, 1000)
			equal(t, kind, c.tells(t), "death.attack."+x[1])
			b.Leave(p)
		}
	})
}

// TestTheLastInAFightIsNamed when nobody gave the last blow, and the owner instead of its wolf.
func TestTheLastInAFightIsNamed(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		otto, _ := b.join("Otto", 8.5, 64, 8.5)
		dog, m := b.put("wolf", 5, 64, 5)
		m.Nature.(pet).pet().Owner = otto.UUID
		stray, _ := b.put("wolf", 7, 64, 5)
		own, hers := b.put("wolf", 11, 64, 5)
		husk, _ := b.put("husk", 9, 64, 5)
		lava, kill := b.Damage("minecraft:lava"), b.Damage("minecraft:generic_kill")
		bite := b.Damage("minecraft:mob_attack")
		bite.By = dog
		for _, x := range []struct {
			fight []*entity.Entity
			last  Source
			want  string
		}{
			{[]*entity.Entity{otto.Entity}, lava, "lava.player(Anna Otto)"},
			{[]*entity.Entity{dog}, lava, "lava.player(Anna Otto)"},
			{[]*entity.Entity{dog}, kill, "genericKill.player(Anna Otto)"},
			{[]*entity.Entity{dog}, bite, "mob(Anna entity.minecraft.wolf)"},
			{[]*entity.Entity{stray}, lava, "lava.player(Anna entity.minecraft.wolf)"},
			{[]*entity.Entity{otto.Entity, husk}, lava, "lava.player(Anna entity.minecraft.husk)"},
			{[]*entity.Entity{dog, husk}, kill, "genericKill.player(Anna entity.minecraft.husk)"},
			{[]*entity.Entity{husk, otto.Entity}, lava, "lava.player(Anna Otto)"},
			{[]*entity.Entity{husk, dog}, lava, "lava.player(Anna Otto)"},
			{[]*entity.Entity{own}, lava, "lava.player(Anna Anna)"}, // that is what the official server says
			{[]*entity.Entity{otto.Entity, nil}, lava, "lava.player(Anna Anna)"},
			{[]*entity.Entity{nil, otto.Entity}, lava, "lava.player(Anna Otto)"},
		} {
			p, c := b.join("Anna", 0.5, 64, 0.5)
			hers.Nature.(pet).pet().Owner = p.UUID
			for _, by := range x.fight {
				src := b.Damage("minecraft:mob_attack")
				src.By = cmp.Or(by, p.Entity)
				b.Hurt(p.Entity, src, 1)
				p.pause = 0
			}
			b.Hurt(p.Entity, x.last, 1000)
			equal(t, "the message", c.tells(t), "death.attack."+x.want)
			b.Leave(p)
		}
	})
}

// hitKinds keeps the types of damage.
type hitKinds struct {
	Quiet
	got []registry.ID
}

func (h *hitKinds) Hurting(_ *entity.Entity, x *Hit) bool {
	h.got = append(h.got, x.Type)
	return true
}

func TestShotsOfNobody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		h := &hitKinds{}
		b.env.Listener = h
		shooter, _ := b.put("blaze", 9, 64, 9)
		for name, want := range map[string][2]key.Key{
			"small_fireball": {"minecraft:unattributed_fireball", "minecraft:fireball"}, "fireball": {"minecraft:unattributed_fireball", "minecraft:fireball"},
			"wither_skull": {"minecraft:magic", "minecraft:wither_skull"}, "wind_charge": {"minecraft:wind_charge", "minecraft:wind_charge"},
		} {
			for i, by := range []*entity.Entity{nil, shooter} {
				victim, _ := b.put("cow", 0.5, 64, 0.5)
				e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 65, Z: 3.5}, Way: geom.Vec3{Z: -1}, Force: 1, By: by})
				h.got = nil
				b.ballHurts(e, e.Logic.(*Projectile), victim, 1)
				equal(t, name, slices.Equal(h.got, []registry.ID{b.Damage(want[i]).Type}), true)
			}
		}
	})
}
