package encounters

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// wholeStory is what Anna does from the start to the reward. She takes everything as it is, so the server can stop after every tick.
type wholeStory struct {
	home   key.Key
	begin  func(b *lab)
	act    func(b *lab, p *entities.Player, tick int) // before every tick
	over   func(b *lab, p *entities.Player) bool
	brings func(b *lab, p *entities.Player) string
	want   string
	always string // what is so even after a crash or with difficult plugins
	lasts  int    // about so many ticks
}

const wholeMost = 9000 // ticks

var wholeStories = map[string]*wholeStory{
	"from bottle to hero": {
		home: overworld,
		begin: func(b *lab) {
			for _, e := range b.village(0, 64, 0) {
				entities.LivingOf(e).Invulnerable = true
			}
			b.join("Anna", at(6.5, 64, 6.5))
		},
		act: func(b *lab, p *entities.Player, tick int) {
			k := b.s.known
			if len(b.land.raids.list) == 0 && p.Effect(k.hero) == 0 && p.Effect(k.badOmen) == 0 && p.Effect(k.raidOmen) == 0 {
				if p.Inventory.Get(p.Held).Item != b.data.ID(itemTypes, "minecraft:ominous_bottle") {
					omenBottle(b, p, 1)
				}
				b.ents.UseItem(p, false)
			}
			for _, r := range b.land.raids.list {
				b.stats["waves"] = max(b.stats["waves"], int(r.spawned))
			}
			if tick%15 == 0 {
				raidKills(b, p, raidMembers(b.land))
			}
		},
		over: func(b *lab, p *entities.Player) bool {
			return p.Effect(b.s.known.hero) > 0 && len(b.land.raids.list) == 0
		},
		brings: func(b *lab, p *entities.Player) string {
			return fmt.Sprintf("hero of level %d after %d waves, %d raids begun, %d won, %d raiders left", p.Effect(b.s.known.hero), b.stats["waves"], b.stats["Anna minecraft:raid_trigger"], b.stats["Anna minecraft:raid_win"], len(raidMembers(b.land)))
		},
		want:   "hero of level 2 after 4 waves, 1 raids begun, 1 won, 0 raiders left",
		always: ", 0 raiders left",
		lasts:  2400,
	},
	"from frame to star": {
		home:  overworld,
		begin: func(b *lab) { b.join("Anna", at(120.5, 64, 0.5)) },
		act: func(b *lab, p *entities.Player, tick int) {
			list := b.all("wither")
			if len(list) == 0 && wholeStars(b, p) == 0 {
				f := standingFrame(70, 0)
				b.fill(68, 63, -1, 72, 63, 1, "stone")
				b.fill(68, 64, -1, 72, 66, 1, "air")
				b.buildFrame(f, "soul_sand", "soul_soil")
				b.set(f.heads[1].X, f.heads[1].Y, f.heads[1].Z, "air")
				b.holding(p, "wither_skeleton_skull", 1)
				b.carry(p, b.land, at(70.5, 64, 2.5))
				b.use(p, f.base[1], geom.Up)
				b.carry(p, b.land, at(120.5, 64, 0.5)) // too far away for the wither
			}
			for _, e := range list {
				if tick%15 == 0 {
					b.hit(p, e, 40)
				}
			}
		},
		over: func(b *lab, p *entities.Player) bool { return len(b.all("wither")) == 0 && wholeStars(b, p) > 0 },
		brings: func(b *lab, p *entities.Player) string {
			return fmt.Sprintf("%d stars, %d points", wholeStars(b, p), b.points()+p.XP.Total)
		},
		want:   "1 stars, 50 points",
		always: "1 stars, ",
		lasts:  340,
	},
	"from the first dragon to the second": {
		home: theEnd,
		begin: func(b *lab) {
			for i, spike := range endSpikes {
				top := int32(76 + 3*i)
				b.fill(spike.X, 64, spike.Z, spike.X, top-1, spike.Z, "obsidian")
				b.set(spike.X, top, spike.Z, "bedrock")
				b.summon("end_crystal", at(float64(spike.X)+.5, float64(top+1), float64(spike.Z)+.5), "{ShowBottom:1b}")
			}
			b.join("Anna", at(20.5, 64, 0.5))
		},
		act: func(b *lab, p *entities.Player, tick int) {
			list := b.all("ender_dragon")
			for _, e := range list {
				if tick%15 == 0 {
					b.hit(p, e, 100)
				}
			}
			for _, e := range b.all("experience_orb") { // nothing can be placed over them
				x := e.Logic.(*entities.Orb)
				b.ents.AddExperience(p, x.Value*x.Count)
				b.ents.Erase(e, entities.Erased)
			}
			for _, e := range b.all("item") { // the crystals destroy an egg that an earlier one has knocked down
				e.Logic.(*entities.Item).Health = math.MaxInt32
			}
			f := b.land.fight
			if len(list) > 0 || !f.killed || f.stage != "" || !f.arena.ready || !b.s.podiumOpen(b.land) || endGateways(b) != 1 {
				return
			}
			if four := b.s.respawnCorners(b.land); four != nil { // from before a crash, so they call nobody
				b.hit(p, four[0], 1)
				return
			}
			b.holding(p, "end_crystal", 1)
			on := block.Far(*f.portal, respawnSides[tick%4], 3)
			b.carry(p, b.land, podiumFoot(block.Far(block.Next(on, geom.Up), respawnSides[tick%4], 2)))
			b.use(p, on, geom.Up)
			b.carry(p, b.land, at(20.5, 64, 0.5))
		},
		over: func(b *lab, _ *entities.Player) bool {
			return len(b.all("ender_dragon")) == 0 && endGateways(b) > 1 && b.points() == 0
		},
		brings: func(b *lab, p *entities.Player) string {
			open := b.land.fight.portal != nil && b.s.podiumOpen(b.land)
			return fmt.Sprintf("%d points, %d eggs, %d gateways, open: %t, %d crystals", p.XP.Total, endEggs(b), endGateways(b), open, len(b.all("end_crystal")))
		},
		want:   "12500 points, 1 eggs, 2 gateways, open: true, 10 crystals",
		always: ", 1 eggs, 2 gateways, open: true, 1",
		lasts:  1400,
	},
}

// wholeStars counts what the withers have left, also in the pockets of Anna.
func wholeStars(b *lab, p *entities.Player) int32 {
	n := b.lying("nether_star")
	for i := range inventory.PlayerSize {
		if st := p.Inventory.Get(i); st.Item == b.s.known.star {
			n += st.Count
		}
	}
	return n
}

// play goes on with a story until it is over. between may stop the server after any tick.
func (x *wholeStory) play(b *lab, between func(tick int)) string {
	b.t.Helper()
	for tick := 0; ; tick++ {
		p := b.people["Anna"]
		if x.over(b, p) {
			break
		}
		if tick == wholeMost {
			b.t.Fatalf("it never ends: %s", x.brings(b, p))
		}
		p.Abilities.Invulnerable = true
		x.act(b, p, tick)
		b.pass(1)
		if between != nil {
			between(tick)
		}
	}
	b.pass(40)
	p := b.people["Anna"]
	if len(b.bars(p)) != 0 || len(b.land.witherBars) != 0 || b.land.fight == nil && b.holds != 0 {
		b.t.Errorf("%d bars of Anna, %d of withers and %d arenas are left", len(b.bars(p)), len(b.land.witherBars), b.holds)
	}
	return x.brings(b, p)
}

// eachStory lets every version have every story.
func eachStory(t *testing.T, script func(t *testing.T, x *wholeStory, version int)) {
	for name, x := range wholeStories {
		for i, version := range versions {
			t.Run(name+"/"+version, func(t *testing.T) {
				t.Parallel()
				script(t, x, i)
			})
		}
	}
}

// in runs a script in a new land where the story can begin.
func (x *wholeStory) in(t *testing.T, version int, script func(b *lab)) {
	newLab(t, loadPack(t, versions[version]), x.home).run(func(b *lab) {
		b.difficulty = easy
		x.begin(b)
		b.ears.calls = nil
		script(b)
	})
}

func TestWholeStories(t *testing.T) {
	eachStory(t, func(t *testing.T, x *wholeStory, version int) {
		x.in(t, version, func(b *lab) {
			if got := x.play(b, nil); got != x.want {
				t.Errorf("it brings %s", got)
			}
		})
	})
}

// TestWholeStoriesWithRestarts stops the server at random ticks. The end has to be the same.
func TestWholeStoriesWithRestarts(t *testing.T) {
	eachStory(t, func(t *testing.T, x *wholeStory, version int) {
		x.in(t, version, func(b *lab) {
			r := rand.New(rand.NewPCG(uint64(version), 11))
			got := x.play(b, func(int) {
				if r.IntN(x.lasts/12) == 0 {
					b.restart()
				}
			})
			if got != x.want || b.starts < 6 {
				t.Errorf("after %d starts it brings %s", b.starts, got)
			}
		})
	})
}

// TestWholeStoriesAfterACrash goes on with blocks, files and beings of different ages. Something may have to be done again.
func TestWholeStoriesAfterACrash(t *testing.T) {
	eachStory(t, func(t *testing.T, x *wholeStory, version int) {
		for round := range 3 {
			t.Run(fmt.Sprint(round), func(t *testing.T) {
				r := rand.New(rand.NewPCG(uint64(version), uint64(round)))
				saved := r.IntN(x.lasts)
				crash := saved + r.IntN(x.lasts-saved)
				x.in(t, version, func(b *lab) {
					var old *disk
					got := x.play(b, func(tick int) {
						if tick == saved {
							old = b.save()
						}
						if tick != crash {
							return
						}
						switch now := b.save(); round {
						case 0:
							old.beings, old.people = now.beings, now.people
						case 1:
							old.files = now.files
						}
						b.boot(old)
					})
					if old == nil || !strings.Contains(got, x.always) {
						t.Errorf("saved after %d ticks, a crash after %d: it brings %s", saved, crash, got)
					}
				})
			})
		}
	})
}

// TestWholeStoriesWithPlugins has a difficult plugin for every question that is asked in a story. Every version has some of them.
func TestWholeStoriesWithPlugins(t *testing.T) {
	eachStory(t, func(t *testing.T, x *wholeStory, version int) {
		var asked []string
		x.in(t, version, func(b *lab) {
			x.play(b, nil)
			asked = slices.Compact(slices.Sorted(slices.Values(b.ears.calls)))
		})
		for i, what := range asked {
			for j, how := range []string{"refuses", "removes", "kills and refuses"} {
				if (3*i+j)%len(versions) != version {
					continue
				}
				t.Run(what+" "+how, func(t *testing.T) {
					x.in(t, version, func(b *lab) {
						now, first := 0, -1 // the tick of the first question
						b.ears.refuse = func(call string) bool { return call == what && how != "removes" && now < first+100 }
						b.ears.meddle = func(call string, e *entity.Entity, _ any) {
							if call != what || first >= 0 {
								return
							}
							first = now
							switch p := b.people["Anna"]; {
							case e == nil || how == "refuses":
							case how != "removes":
								b.ents.Hurt(e, b.ents.Damage("minecraft:generic_kill"), 1e6)
							case e == p.Entity:
								b.leave(p)
							default:
								b.ents.Erase(e, entities.Erased)
							}
						}
						got := x.play(b, func(tick int) {
							now = tick + 1
							if p := b.people["Anna"]; p == nil {
								b.join("Anna", at(6.5, 64, 6.5))
							} else if p.Dead() {
								b.ents.Respawn(p, entities.Place{Level: b.land.Level, Pos: at(6.5, 64, 6.5)})
							}
						})
						if how == "kills and refuses" { // the dragon has nowhere to go but down, and may break the egg there
							got = strings.Replace(got, ", 0 eggs", ", 1 eggs", 1)
						}
						if first < 0 || !strings.Contains(got, x.always) || len(b.warnings) > 0 {
							t.Errorf("it brings %s, warnings %v", got, b.warnings)
						}
					})
				})
			}
		}
	})
}

// TestWholeStoriesWithoutFiles goes on where a file cannot be read. Later somebody repairs it.
func TestWholeStoriesWithoutFiles(t *testing.T) {
	for version := range versions {
		t.Run(versions[version], func(t *testing.T) {
			t.Parallel()
			torn := func(b *lab, file key.Key) *disk {
				d := b.save()
				d.broken, b.warnings = map[key.Key]error{file: errors.New("torn")}, nil
				b.boot(d)
				return d
			}
			repaired := func(b *lab, file key.Key, before *disk) {
				d := b.save()
				if d.files[b.home][file] != nil {
					t.Errorf("%s is written over", file)
				}
				d.broken = nil
				d.files[b.home][file] = before.files[b.home][file]
				b.boot(d)
			}

			raid, wither := wholeStories["from bottle to hero"], wholeStories["from frame to star"]
			raid.in(t, version, func(b *lab) {
				b.until("the second wave", raid.lasts, func() bool {
					raid.act(b, b.people["Anna"], 1+14*(int(b.s.now)%2))
					return b.stats["waves"] == 2
				})
				before := torn(b, raidsFile)
				if got := wither.play(b, nil); !strings.Contains(got, wither.always) || len(b.warnings) != len(b.dims) {
					t.Errorf("without raids a wither brings %s, warnings %v", got, b.warnings)
				}
				repaired(b, raidsFile, before)
				b.carry(b.people["Anna"], b.land, at(6.5, 64, 6.5))
				if got := raid.play(b, nil); got != raid.want {
					t.Errorf("a raid that goes on brings %s", got)
				}
			})
			dragon := wholeStories["from the first dragon to the second"]
			dragon.in(t, version, func(b *lab) {
				before := torn(b, fightFile)
				if b.pass(100); len(b.all("ender_dragon")) != 0 || len(b.bars(b.people["Anna"])) != 0 || b.holds != 0 || len(b.warnings) != 1 {
					t.Errorf("without a fight there are %d dragons, warnings %v", len(b.all("ender_dragon")), b.warnings)
				}
				repaired(b, fightFile, before)
				if got := dragon.play(b, nil); got != dragon.want {
					t.Errorf("a fight that begins late brings %s", got)
				}
			})
		})
	}
}

// TestArrowsAroundADragon lets workers read the parts of a dragon that flies. With -race it finds out who changes them meanwhile.
func TestArrowsAroundADragon(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.ears.refuse = only("Hurting")
		dragonGuest(b, at(0.5, 64, 9.5))
		e := b.s.newDragon(b.land, at(0.5, 90, 0.5))
		r := rand.New(rand.NewPCG(1, 2))
		for range 300 {
			for range 4 {
				from := plus(e.Body.Pos, geom.Vec3{X: r.Float64()*30 - 15, Y: r.Float64()*8 - 2, Z: r.Float64()*30 - 15})
				b.shoot(nil, from, minus(e.Body.Pos, from), 1)
			}
			b.pass(1)
		}
		if n := b.ears.count("Striking arrow"); n < 100 {
			b.t.Errorf("only %d arrows meet the dragon", n)
		}
	})
}
