package main

import (
	"context"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	guests    = 20
	farOut    = 250.0 // blocks between the middle and the rooms
	roomFloor = 170   // above every tree
	roof      = 127   // of the nether
	stepOut   = 1.4   // blocks from the middle of a portal to a place beside it
)

// guest has a room of its own, high above land that nobody has seen before.
type guest struct {
	bot
	number int
	room   geom.BlockPos // in which it stands
	things []layout.Stack
}

type party struct {
	*running
	dir    string
	hall   geom.BlockPos // where a portal is, above the spawn
	guests []*guest
}

// TestLongEvening has many friends begin on a new server with the plugins that most servers have. They cross new land, pay, trade, fight,
// die and visit the nether. The server starts again in between, and everybody keeps what is theirs.
func TestLongEvening(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) {
			k, jars := gateFolder(t, version)
			plugins := []string{filepath.Join(jars, "luckperms.jar"), filepath.Join(jars, "essentialsx.jar")}
			if version == insiderVersion {
				k, jars = insiderFolder(t)
				plugins = append(plugins, filepath.Join(jars, "tab.jar"))
			}
			testLongEvening(t, k, plugins)
		})
	}
}

func testLongEvening(t *testing.T, k *kit, plugins []string) {
	p := &party{dir: k.landFolder(t, nightRules+"gamemode=survival\nmax-players=50\n", plugins...)}
	p.open(k, t)
	p.prepare()
	p.all(p.leaves)
	p.all(p.pays)
	p.all(p.trades)
	p.all(p.fights)
	p.again()
	p.all(p.dies)
	p.all(p.visitsTheNether)
	p.again()
	p.command("stop")
	p.wantEnd(exitOK)
	p.quiet()
}

// all has every guest do something at the same time.
func (p *party) all(do func(*guest)) {
	p.Helper()
	var jobs sync.WaitGroup
	for _, g := range p.guests {
		jobs.Go(func() { do(g) })
	}
	jobs.Wait()
	if p.Failed() {
		p.FailNow()
	}
}

func (p *party) open(k *kit, t *testing.T) {
	t.Helper()
	p.running = k.startLand(t, p.dir)
	if p.guests == nil {
		for i := range guests {
			p.guests = append(p.guests, &guest{number: i})
		}
	}
	p.all(func(g *guest) {
		g.bot = p.join(client.Options{Name: fmt.Sprintf("Guest%d", g.number+1), View: 6, Lenient: k.version == insiderVersion}) // TAB sends scores early
	})
}

// again stops the server and wants everybody back as they were.
func (p *party) again() {
	p.Helper()
	at := make([]geom.Vec3, len(p.guests))
	p.all(func(g *guest) {
		g.must("see everything", g.Settle(soon(p.T)))
		at[g.number], g.things = g.Position(), g.Slots()
	})
	p.command("stop")
	p.wantEnd(exitOK)
	p.quiet()
	p.open(p.kit, p.T)
	p.all(func(g *guest) {
		if d := distance(g.Position(), at[g.number]); d > 0.01 {
			p.Errorf("%s comes back %.3f blocks away", g.Name(), d)
		}
		g.until("its things", func() bool { return slices.Equal(g.Slots(), g.things) })
		g.runs("essentials:balance")
		g.hears(fmt.Sprintf("Balance: $%d", p.balance(g)))
	})
}

// prepare gives everybody rights and money, and builds a portal.
func (p *party) prepare() {
	p.Helper()
	p.command("lp creategroup guest")
	p.says("guest was successfully created")
	for _, right := range []string{"sethome", "home", "pay", "balance"} {
		p.command("lp group guest permission set essentials." + right + " true")
		p.says("Set essentials." + right + " to true for guest")
	}
	for _, g := range p.guests {
		p.command("lp user " + g.Name() + " parent add guest")
		p.says(strings.ToLower(g.Name()) + " now inherits permissions from guest")
		p.command("eco give " + g.Name() + " 100")
		p.says("$100 added to " + g.Name() + " account")
	}
	p.hall = p.guests[0].feet()
	p.hall.Y = roomFloor
	p.builds(p.hall)
	at := p.hall
	p.fills(geom.BlockPos{X: at.X - 1, Y: at.Y - 1, Z: at.Z}, geom.BlockPos{X: at.X + 2, Y: at.Y + 3, Z: at.Z}, "obsidian")
	p.fills(at, geom.BlockPos{X: at.X + 1, Y: at.Y + 2, Z: at.Z}, "air")
	p.command(fmt.Sprintf("minecraft:setblock %d %d %d minecraft:fire", at.X, at.Y, at.Z))
	p.guests[0].seesBlock(at, "minecraft:nether_portal")
}

func (p *party) fills(from, to geom.BlockPos, with string) {
	p.Helper()
	p.command(fmt.Sprintf("minecraft:fill %d %d %d %d %d %d minecraft:%s", from.X, from.Y, from.Z, to.X, to.Y, to.Z, with))
}

// builds makes a room of glass, in which no monsters appear, around a place.
func (p *party) builds(at geom.BlockPos) {
	p.Helper()
	p.fills(geom.BlockPos{X: at.X - 5, Y: at.Y - 1, Z: at.Z - 5}, geom.BlockPos{X: at.X + 5, Y: at.Y + 5, Z: at.Z + 5}, "glass hollow")
}

// tells runs a command of the console about a guest, whose name comes first.
func (p *party) tells(g *guest, command, rest string) {
	p.Helper()
	p.command("minecraft:" + command + " " + g.Name() + " " + rest)
}

// leaves crosses new land, each guest in another direction, and moves into a room.
func (p *party) leaves(g *guest) {
	p.tells(g, "gamemode creative", "")
	g.until("creative mode", g.Creative)
	angle := 2 * math.Pi * float64(g.number) / guests
	to := g.above(float64(p.hall.X)+farOut*math.Cos(angle), float64(p.hall.Z)+farOut*math.Sin(angle))
	g.fly(to, landLimit)
	ctx, cancel := context.WithTimeout(p.Context(), landLimit)
	defer cancel()
	g.must("see everything", g.Settle(ctx))
	g.room = g.feet()
	g.room.Y = roomFloor
	p.builds(g.room)
	g.seesBlock(beneath(g.room), "minecraft:glass")
	p.tells(g, "gamemode survival", "")
	p.tells(g, "tp", fmt.Sprintf("%d %d %d", g.room.X, g.room.Y, g.room.Z))
	g.arrives(g.home())
	g.runs("essentials:sethome")
	g.hears("Home set to current location")
}

func (g *guest) home() geom.Vec3 {
	return geom.Vec3{X: float64(g.room.X) + 0.5, Y: float64(g.room.Y), Z: float64(g.room.Z) + 0.5}
}

// pays gives the next guest a sum that nobody else gives.
func (p *party) pays(g *guest) {
	next := p.guests[(g.number+1)%guests]
	g.runs(fmt.Sprintf("essentials:pay %s %d", next.Name(), g.number+1))
	before := p.guests[(g.number+guests-1)%guests]
	g.hears(fmt.Sprintf("$%d has been received from %s", before.number+1, before.Name()))
}

// balance is what a guest has after that.
func (p *party) balance(g *guest) int { return 100 - (g.number + 1) + (g.number+guests-1)%guests + 1 }

func (p *party) summons(g *guest, what string, dx int32, tag string) {
	p.command(fmt.Sprintf("minecraft:summon minecraft:%s %d %d %d %s", what, g.room.X+dx, g.room.Y, g.room.Z, tag))
}

// finds returns what stands with a guest in its room, and nothing that lives on the ground below.
func (g *guest) finds(what key.Key) (found client.Entity) {
	g.until("its "+string(what), func() bool {
		near := g.near(what)
		if len(near) > 0 {
			found = near[0]
		}
		return len(near) > 0 && distance(found.Pos, g.home()) < 8
	})
	return found
}

func (g *guest) slotOf(name key.Key) int {
	id := int32(g.k.data.ID("minecraft:item", name))
	return slices.IndexFunc(g.Slots(), func(s layout.Stack) bool { return s.Count > 0 && s.Item == id })
}

func (p *party) trades(g *guest) {
	p.tells(g, "give", "minecraft:emerald 8")
	g.until("emeralds", func() bool { return g.carries("minecraft:emerald") == 8 })
	p.summons(g, "villager", 2, `{NoAI:1b,VillagerData:{profession:"minecraft:farmer",level:1,type:"minecraft:plains"},Offers:{Recipes:[`+
		`{buy:{id:"minecraft:emerald",count:2},sell:{id:"minecraft:golden_apple",count:1},maxUses:99,rewardExp:0b}]}}`)
	g.must("meet the villager", g.Meet(g.finds("minecraft:villager").ID))
	const first, result, slots = 0, 2, 39
	g.until("the offers", func() bool { return len(g.Slots()) == slots })
	g.must("take emeralds", g.Click(g.slotOf("minecraft:emerald"), 0, client.Pickup))
	g.must("offer emeralds", g.Click(first, 0, client.Pickup))
	g.until("a golden apple", func() bool { return g.Slots()[result].Count == 1 })
	g.must("trade", g.Click(result, 0, client.QuickMove))
	g.until("four golden apples", func() bool { return g.carries("minecraft:golden_apple") == 4 && g.carries("minecraft:emerald") == 0 })
	g.must("say goodbye", g.CloseWindow())
}

func (p *party) fights(g *guest) {
	p.tells(g, "give", "minecraft:iron_sword")
	g.until("a sword", func() bool { return g.carries("minecraft:iron_sword") == 1 })
	g.must("hold the sword", g.Hold(g.slotOf("minecraft:iron_sword")-firstHotbar))
	p.summons(g, "zombie", -3, `{IsBaby:0b,DeathLootTable:"minecraft:empty",equipment:{head:{id:"minecraft:leather_helmet",count:1}},drop_chances:{head:0.0f}}`)
	g.slays(g.finds("minecraft:zombie"))
	g.until("experience", func() bool { return len(g.near("minecraft:experience_orb")) == 0 })
	p.tells(g, "effect give", "minecraft:instant_health 1 10")
	g.until("health", func() bool { return g.Health() == 20 })
}

func (g *guest) belongings() map[int32]int32 {
	all := map[int32]int32{}
	for _, s := range g.Slots() {
		if s.Count > 0 {
			all[s.Item] += s.Count
		}
	}
	return all
}

// dies has a guest begin again at the spawn, go home, and gather what it has lost there.
func (p *party) dies(g *guest) {
	had, lives := g.belongings(), g.Stats().Spawns
	p.tells(g, "kill", "")
	g.must("come back to life", waitForDeath(p.T, g.bot, lives))
	if left := g.belongings(); len(left) > 0 || len(had) != 2 {
		p.Errorf("%s had %v and still has %v", g.Name(), had, left)
	}
	g.runs("essentials:home")
	g.hears("Teleporting to home")
	g.arrives(g.home())
	const inside = 4.0
	near := func(at, middle float64) float64 { return min(max(at, middle-inside), middle+inside) }
	g.until("everything it had", func() bool {
		if lost := g.near("minecraft:item"); len(lost) > 0 {
			ctx, cancel := context.WithTimeout(p.Context(), 3*time.Second)
			defer cancel()
			_ = g.WalkTo(ctx, near(lost[0].Pos.X, g.home().X), near(lost[0].Pos.Z, g.home().Z))
		}
		return maps.Equal(g.belongings(), had)
	})
}

// visitsTheNether goes through the portal at the same time as everybody else, and comes back through the one on the other side.
func (p *party) visitsTheNether(g *guest) {
	for _, effect := range []string{"resistance", "fire_resistance"} {
		p.tells(g, "effect give", "minecraft:"+effect+" 300 4 true")
	}
	p.tells(g, "tp", fmt.Sprintf("%.2f %d %.1f", float64(p.hall.X)+0.5+float64(g.number)/guests, p.hall.Y, float64(p.hall.Z)+0.5))
	g.within(landLimit, "the nether", func() bool { return g.World() == string(nether) })
	g.must("arrive", g.Ready(soon(p.T)))
	at := g.Position()
	if at.Y >= roof {
		p.Errorf("%s comes out above the nether, at %v", g.Name(), at)
	}
	if g.block(g.feet()) != "minecraft:nether_portal" {
		p.Errorf("%s stands in %s at %v", g.Name(), g.block(g.feet()), at)
	}
	g.stepsOut()
	time.Sleep(time.Second)
	g.walk(at.X, math.Floor(at.Z)+0.5)
	g.within(landLimit, "the way back", func() bool { return g.World() == string(overworld) })
	g.must("arrive", g.Ready(soon(p.T)))
	if d := distance(g.Position(), geom.Vec3{X: float64(p.hall.X) + 1, Y: float64(p.hall.Y), Z: float64(p.hall.Z) + 0.5}); d > 2 {
		p.Errorf("%s comes back %.1f blocks from where it left", g.Name(), d)
	}
	g.stepsOut()
}

// stepsOut leaves a portal along the x axis to the side that is free.
func (g *guest) stepsOut() {
	at := g.Position()
	for _, side := range []float64{1, -1} {
		ctx, cancel := context.WithTimeout(g.t.Context(), 5*time.Second)
		err := g.WalkTo(ctx, at.X, math.Floor(at.Z)+0.5+side*stepOut)
		cancel()
		if err == nil {
			return
		}
	}
	g.t.Errorf("%s cannot leave the portal at %v", g.Name(), at)
}
