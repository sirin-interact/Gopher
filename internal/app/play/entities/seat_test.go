package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// chaperon notes who sits down and gets up, and lets nobody do what it bars.
type chaperon struct {
	Quiet
	heard []bool
	bars  map[bool]bool
	first func(*entity.Entity) // done before it answers
}

func (x *chaperon) Sitting(e *entity.Entity, on bool) bool {
	if x.heard = append(x.heard, on); x.first != nil {
		x.first(e)
	}
	return !x.bars[on]
}

// told returns what was asked since the last time.
func (x *chaperon) told() []bool {
	all := x.heard
	x.heard = nil
	return all
}

func (x *chaperon) expects(t *testing.T, what string, want ...bool) {
	t.Helper()
	if got := x.told(); !slices.Equal(got, want) {
		t.Errorf("%s: asked %v, want %v", what, got, want)
	}
}

func petIn(e *entity.Entity) *Tame { return e.Logic.(*Mob).Nature.(pet).pet() }

func TestPetsAskBeforeTheyWait(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		nether := b.addLevel("minecraft:the_nether", 1)
		x := &chaperon{}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		away, home := Place{Level: nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}
		anew := func(e *entity.Entity) {
			if err := b.Rewrite(e, b.Save(e)); err != nil {
				t.Fatal(err)
			}
		}
		for _, kind := range []string{"wolf", "cat", "parrot"} {
			for _, first := range []func(*entity.Entity){nil, anew} {
				x.first = first
				e, m := b.put(kind, 1.5, 64, 0.5)
				petIn(e).Owner, m.Stays = p.UUID, true
				m.Nature.show(b.Entities, e)
				b.pass(5)
				x.expects(t, kind+" that stands")

				b.Move(p.Entity, away)
				b.pass(8)
				x.expects(t, kind+" that is left alone", true)
				equal(t, kind+" sits alone", b.sits(e), true)
				anew(e)
				equal(t, kind+" sits alone after it was written anew", b.sits(e), true)
				b.pass(8)
				x.expects(t, kind+" that was written anew")
				equal(t, kind+" sits alone later", b.sits(e), true)
				b.Move(p.Entity, home)
				b.pass(8)
				x.expects(t, kind+" whose owner is back", false)
				equal(t, kind+" sits with its owner", b.sits(e), false)

				x.bars = map[bool]bool{true: true}
				b.Move(p.Entity, away)
				b.pass(3 * seatHolds)
				x.expects(t, kind+" that may not sit down", true)
				equal(t, kind+" that may not sit down sits", b.sits(e), false)
				x.bars = map[bool]bool{false: true}
				b.Move(p.Entity, home)
				b.pass(8)
				x.expects(t, kind+" that stood all the time")
				b.Move(p.Entity, away)
				b.pass(8)
				b.Move(p.Entity, home)
				b.pass(3 * seatHolds)
				x.expects(t, kind+" that may not get up", true, false)
				equal(t, kind+" is told to sit", b.sits(e) && petIn(e).Sits, true)
				x.bars = nil
				b.Move(p.Entity, Place{Level: b.level, Pos: e.Body.Pos})
				b.Interact(p, e, Touch{})
				b.pass(5)
				x.expects(t, kind+" that its owner calls", false)
				equal(t, kind+" sits after all", b.sits(e), false)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestHurtPetsStayDown(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		x := &chaperon{}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat", "parrot"} {
			for _, stays := range []bool{false, true} {
				e, m := b.put(kind, 1.5, 64, 0.5)
				petIn(e).Owner, m.Stays = p.UUID, true
				b.Interact(p, e, Touch{})
				b.pass(5)
				x.expects(t, kind+" that is told to sit", true)
				x.bars = map[bool]bool{false: stays}
				at := e.Body.Pos
				b.Hurt(e, b.Damage("minecraft:cactus"), 1)
				far := 0.0
				for range 70 {
					b.pass(1)
					far = max(far, between(e.Body.Pos, at))
					if stays && !b.sits(e) {
						t.Fatalf("a %s that may not get up stands", kind)
					}
				}
				asked := x.told()
				if len(asked) == 0 || asked[0] || stays && (slices.Contains(asked, true) || len(asked) < 2 || len(asked) > 5) {
					t.Errorf("a %s that stays %v was asked %v", kind, stays, asked)
				}
				if stays && far > 1 {
					t.Errorf("a %s that stays was %v blocks squared away", kind, far)
				}
				x.bars = nil
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// A wolf in water wants to get up in every tick.
func TestWolvesInWaterAskNowAndThen(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		x := &chaperon{bars: map[bool]bool{false: true}}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _, _ := b.own(p, "wolf", 1.5, 0.5)
		b.Interact(p, e, Touch{})
		b.pass(5)
		x.told()
		b.blocks.Fill(-2, 64, -2, 5, 64, 3, "water")
		b.pass(4 * seatHolds)
		if n := len(x.told()); n < 2 || n > 6 || !b.sits(e) {
			t.Errorf("asked %d times, and sits: %v", n, b.sits(e))
		}
	})
}

func TestCatsStayOnTheirBlock(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		x := &chaperon{bars: map[bool]bool{true: true}}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 4.5)
		b.place(3, 64, 0, 3, 64, 0, "chest")
		e, m, pet := b.own(p, "cat", 0.5, 0.5)
		b.until("it wants to sit on the chest", 2000, func() bool { return len(x.heard) > 0 })
		b.pass(10)
		equal(t, "it may not", b.sits(e), false)
		x.bars = nil
		b.until("it has left the chest", 4000, func() bool { return !m.Nature.(*Cat).there })
		b.pass(2)
		x.told()
		b.until("it sits on the chest", 4000, func() bool { return b.sits(e) })
		b.pass(5)
		x.expects(t, "a cat on a chest", true)
		x.bars = map[bool]bool{false: true}
		b.until("it is tired of it", 4000, func() bool { return !m.Nature.(*Cat).there })
		b.pass(3 * seatHolds)
		x.expects(t, "a cat that is tired of it", false)
		equal(t, "it stays, and its owner can call it", [2]bool{b.CatOn(b.level, geom.BlockPos{X: 3, Y: 64}), pet.Sits}, [2]bool{true, true})
	})
}

// A cat on a block that is told to sit does so already.
func TestCatsOnBlocksSitAsTold(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		x := &chaperon{}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 4.5)
		b.place(3, 64, 0, 3, 64, 0, "chest")
		e, _, pet := b.own(p, "cat", 0.5, 0.5)
		b.until("it sits on the chest", 4000, func() bool { return b.sits(e) })
		x.told()
		pet.Sits = true
		for range 20 {
			b.pass(1)
			equal(t, "it sits", b.sits(e), true)
		}
		x.expects(t, "a cat that sits already")
		pet.Sits = false
		b.pass(5)
		x.expects(t, "a cat that is called", false)
		equal(t, "it sits", b.sits(e), false)
	})
}

func TestFoxesStayDown(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		x := &chaperon{bars: map[bool]bool{false: true}}
		b.env.Listener = x
		b.join("Anna", 0.5, 64, 40)
		e, m := b.put("fox", 0.5, 64, 0.5)
		sits := func() bool { return foxOf(m).shown&foxSits != 0 }
		b.until("it sits", 4000, sits)
		x.expects(t, "a fox that sits", true)
		at := e.Body.Pos
		b.Hurt(e, b.Damage("minecraft:cactus"), 1)
		for range 5 * seatHolds {
			b.pass(1)
			equal(t, "it stays, and sits", sits(), true)
		}
		if n := len(x.told()); n < 3 || n > 7 || flat(e, &entity.Entity{Body: entity.Body{Pos: at}}) > 0.5 {
			t.Errorf("asked %d times, and it went from %v to %v", n, at, e.Body.Pos)
		}
		x.bars = nil
		b.until("it gets up", 2*seatHolds, func() bool { return !sits() })
	})
}

func TestPandasStayDown(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		x := &chaperon{bars: map[bool]bool{false: true}}
		b.env.Listener = x
		b.join("Anna", 40.5, 64, 0.5)
		e, m, panda := b.farmPanda(pandaNormal, pandaNormal, 0.5, 64, 0.5)
		b.equip(e, m, MainHand, b.stack("bamboo", 1))
		b.until("it has eaten", 20000, func() bool { return m.Gear[MainHand].Count == 0 })
		b.pass(10)
		at := e.Body.Pos
		for range 4 * seatHolds {
			b.pass(1)
			equal(t, "it stays, and sits", panda.sits && e.Body.Pos == at, true)
		}
		if asked := x.told(); len(asked) < 4 || len(asked) > 8 || !asked[0] || slices.Contains(asked[1:], true) {
			t.Errorf("asked %v", asked)
		}
		b.equip(e, m, MainHand, b.stack("bamboo", 1))
		panda.rests = 0
		b.until("it eats again", 10, func() bool { return panda.does == pandaEats })
		b.pass(5)
		x.expects(t, "a panda that sits already")
		x.bars = nil
		b.until("it gets up", 20000, func() bool { return !panda.sits })
	})
}

// A camel that somebody rides wants to get up in every tick.
func TestCamelsAskNowAndThen(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		x := &chaperon{bars: map[bool]bool{false: true}}
		b.env.Listener = x
		e, m := b.tamely("camel", 3.5, 0.5)
		camelLiesDown(b.Entities, e, m, nil)
		b.blocks.Fill(0, 64, -3, 7, 64, 3, "water")
		b.pass(camelDown + 4*seatHolds)
		if n := len(x.told()); n < 3 || n > 8 || m.Nature.(*Camel).Since >= 0 {
			t.Errorf("asked %d times", n)
		}
		x.bars = nil
		b.until("it gets up", 2*seatHolds, func() bool { return m.Nature.(*Camel).Since >= 0 })
	})
}

// Whoever writes to a being while it asks has not refused by that.
func TestBeingsAreWrittenAnewWhileTheyAsk(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		x := &chaperon{first: func(e *entity.Entity) {
			if err := b.Rewrite(e, b.Save(e)); err != nil {
				t.Fatal(err)
			}
		}}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, kind := range []string{"wolf", "cat", "parrot"} {
			e, m := b.put(kind, 1.5, 64, 0.5)
			petIn(e).Owner, m.Stays = p.UUID, true
			for _, sits := range []bool{true, false} {
				b.Interact(p, e, Touch{})
				b.pass(30)
				x.expects(t, kind+" that may", sits)
				equal(t, kind+" that may sits", b.sits(e), sits)
			}
			b.exit(e, entity.Discarded)
		}
		b.env.Taming = func(e *entity.Entity, _ *Player) bool { x.first(e); return true }
		for kind, food := range map[string]string{"wolf": "bone", "cat": "cod", "parrot": "wheat_seeds", "nautilus": "pufferfish_bucket"} {
			e, m := b.put(kind, 1.5, 64, 0.5)
			for tries := 0; tries < 200 && !petIn(e).owned(); tries++ {
				b.hold(p, food, 2)
				b.Interact(p, e, Touch{})
			}
			equal(t, kind+" belongs to who feeds it", petIn(e).Owner, p.UUID)
			if m = e.Logic.(*Mob); kind == "wolf" {
				equal(t, "health of a tame wolf", m.Health, float32(wolfHealth))
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("camel", 3.5, 64, 0.5)
		camelLiesDown(b.Entities, e, m, nil)
		equal(t, "the camel sits", e.Logic.(*Mob).Nature.(*Camel).Since < 0, true)
		camelGetsUp(b.Entities, e, e.Logic.(*Mob), nil)
		equal(t, "the camel sits", e.Logic.(*Mob).Nature.(*Camel).Since < 0, false)
	})
}

func TestOwnersHearOfTheirNautilus(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		other, d := b.join("Bert", 3.5, 64, 0.5)
		r := &ranger{change: func(about any) {
			if why, ok := about.(*text.Text); ok {
				why.Value = "farewell"
			}
		}}
		dies := func(kind string, owned bool) (own, others int, said string) {
			e, m := b.put(kind, 1.5, 64, 0.5)
			if owned {
				m.Nature.(pet).pet().Owner = p.UUID
			}
			c.got, d.got = nil, nil
			b.hurts(e, other.Entity, 1000)
			if chat, ok := last[*out.SystemChat](c.got); ok {
				said, _ = chat.Text.Value.(string)
			}
			return count[*out.SystemChat](c.got), count[*out.SystemChat](d.got), said
		}
		for _, kind := range []string{"nautilus", "zombie_nautilus"} {
			b.env.Listener = Quiet{}
			own, others, said := dies(kind, true)
			equal(t, kind+": messages", [2]int{own, others}, [2]int{1, 0})
			equal(t, kind+": what the owner hears is of the plugin", said == "farewell", false)
			own, _, _ = dies(kind, false)
			equal(t, kind+" of nobody: messages", own, 0)
			b.env.Listener, r.refuse = r, false
			_, _, said = dies(kind, true)
			equal(t, kind+": what a plugin says", said, "farewell")
			r.refuse = true
			b.rules.off["minecraft:show_death_messages"] = true
			r.asked = nil
			own, _, _ = dies(kind, true)
			equal(t, kind+": messages with the rule off", own+r.times("mourn"), 0)
			b.rules.off["minecraft:show_death_messages"] = false
		}
	})
}
