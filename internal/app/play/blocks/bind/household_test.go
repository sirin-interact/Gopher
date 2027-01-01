package bind

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// furnishings stand around the corner of four chunks. Nothing here uses anything up that the people have.
var furnishings = []struct {
	at    geom.BlockPos
	state string
}{
	{geom.BlockPos{X: -1, Y: 1, Z: 2}, "chest[facing=north,type=left]"}, {geom.BlockPos{X: 0, Y: 1, Z: 2}, "chest[facing=north,type=right]"},
	{geom.BlockPos{X: 2, Y: 1, Z: 2}, "barrel"}, {geom.BlockPos{X: 2, Y: 2, Z: 2}, "hopper[facing=down]"}, {geom.BlockPos{X: 2, Y: 3, Z: 2}, "chest"},
	{geom.BlockPos{X: 3, Y: 1, Z: 2}, "hopper[facing=west]"}, {geom.BlockPos{X: 4, Y: 1, Z: 2}, "hopper[facing=west]"}, {geom.BlockPos{X: 4, Y: 2, Z: 2}, "shulker_box"},
	{geom.BlockPos{X: -2, Y: 1, Z: -1}, "dropper[facing=east]"}, {geom.BlockPos{X: -1, Y: 1, Z: -1}, "hopper[facing=east]"}, {geom.BlockPos{X: 0, Y: 1, Z: -1}, "crafter[orientation=east_up]"},
	{geom.BlockPos{X: 1, Y: 1, Z: -1}, "dispenser[facing=up]"}, {geom.BlockPos{X: 1, Y: 1, Z: -2}, "ender_chest"}, {geom.BlockPos{X: 2, Y: 1, Z: -2}, "crafting_table"},
	{geom.BlockPos{X: 3, Y: 1, Z: -2}, "jukebox"}, {geom.BlockPos{X: 4, Y: 1, Z: -2}, "chiseled_bookshelf[facing=south]"}, {geom.BlockPos{X: -3, Y: 1, Z: -2}, "decorated_pot"},
	{geom.BlockPos{X: -4, Y: 1, Z: -2}, "lectern[facing=south]"}, {geom.BlockPos{X: -4, Y: 1, Z: 1}, "anvil"}, {geom.BlockPos{X: -4, Y: 1, Z: 2}, "grindstone[face=floor]"},
	{geom.BlockPos{X: -5, Y: 1, Z: 0}, "oak_shelf[facing=east]"}, {geom.BlockPos{X: -5, Y: 1, Z: 1}, "oak_shelf[facing=east]"}, {geom.BlockPos{X: -3, Y: 1, Z: 3}, "sticky_piston[facing=up]"},
	{geom.BlockPos{X: -3, Y: 2, Z: 3}, "shulker_box"}, {geom.BlockPos{X: 1, Y: 1, Z: 4}, "powered_rail[powered=true]"}, {geom.BlockPos{X: 0, Y: 1, Z: 4}, "rail"}, {geom.BlockPos{X: -1, Y: 1, Z: 4}, "rail"},
	{geom.BlockPos{X: -2, Y: 1, Z: 4}, "powered_rail[powered=true]"}, {geom.BlockPos{X: 5, Y: 1, Z: 0}, "nether_portal[axis=z]"}, {geom.BlockPos{X: -6, Y: 1, Z: 3}, "nether_portal[axis=x]"},
	{geom.BlockPos{X: 6, Y: 1, Z: 3}, "copper_chest"},
}

var inmates = []string{
	`{id:"minecraft:donkey",Tame:1b,ChestedHorse:1b}`, `{id:"minecraft:llama",Tame:1b,ChestedHorse:1b,Strength:3}`, `{id:"minecraft:oak_chest_boat"}`, `{id:"minecraft:armor_stand",ShowArms:1b}`,
	`{id:"minecraft:allay"}`, `{id:"minecraft:fox"}`, `{id:"minecraft:zombie",CanPickUpLoot:1b,PersistenceRequired:1b,IsImmuneToZombification:1b}`, `{id:"minecraft:copper_golem"}`,
	`{id:"minecraft:piglin",IsImmuneToZombification:1b,PersistenceRequired:1b}`,
}

const lasting = `"!minecraft:max_damage":{}` // or two of a kind could be repaired into one

var belongings = []struct {
	name string
	n    int32
	more string
}{
	{"flint", 64, ""}, {"flint", 5, ""}, {"iron_sword", 1, lasting}, {"bundle", 1, ""}, {"bundle", 1, ""}, {"shulker_box", 1, ""}, {"written_book", 3, ""},
	{"music_disc_13", 1, ""}, {"iron_helmet", 1, lasting}, {"trident", 1, lasting}, {"saddle", 1, ""}, {"clock", 40, ""}, {"shield", 1, lasting},
}

// household lets some people live together and returns what they did last.
type household struct {
	*manor
	r   *rand.Rand
	log []string
}

func (h *household) say(format string, args ...any) {
	h.log = append(h.log, fmt.Sprintf(format, args...))
}

func (h *household) furnish() {
	l := h.lands[0]
	for _, x := range furnishings {
		if name := strings.SplitN(x.state, "[", 2)[0]; h.d.ID("minecraft:block", key.MC(name)) != registry.None && h.name(l, x.at) == "air" {
			h.blocks.Set(l, x.at, h.state(x.state), false)
		}
	}
}

func (h *household) move() {
	h.furnish()
	h.summon(h.lands[0], geom.Vec3{X: 0.5, Y: 1.1, Z: 4.5}, `{id:"minecraft:hopper_minecart"}`)
	h.summon(h.lands[0], geom.Vec3{X: -0.5, Y: 1.1, Z: 4.5}, `{id:"minecraft:chest_minecart"}`)
	h.summon(h.lands[0], geom.Vec3{X: 2.5, Y: 1.5, Z: 3.03}, `{id:"minecraft:item_frame",Facing:3b,block_pos:[I;2,1,3]}`)
	for _, x := range inmates {
		h.summon(h.lands[0], h.spot(), x)
	}
	for _, name := range []string{"Anna", "Ben", "Cleo"} {
		p := h.join(name, h.lands[0], h.spot())
		p.Invulnerable = true
		for i, x := range belongings {
			more := []string{}
			if x.more != "" {
				more = append(more, x.more)
			}
			p.gives(i, h.thing(x.name, x.n, more...))
		}
	}
}

// spot is somewhere between all the things.
func (h *household) spot() geom.Vec3 {
	return geom.Vec3{X: h.r.Float64()*9 - 4, Y: 1, Z: h.r.Float64() + 0.2}
}

func (h *household) near(p *resident) *entity.Entity {
	var list []*entity.Entity
	for e := range p.land().Ents.(*entity.Index).All() {
		if e != p.Entity && h.ents.Reaches(p.Player, e) {
			list = append(list, e)
		}
	}
	if len(list) == 0 {
		return nil
	}
	slices.SortFunc(list, func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
	return list[h.r.IntN(len(list))]
}

func (h *household) lives(p *resident) bool { return !p.Dead() && p.Removed == entity.Alive }

func (h *household) act() {
	r := h.r
	p := h.people[r.IntN(len(h.people))]
	if p.Dead() {
		h.say("%s comes back", p.Name)
		p.screen.Close(container.Died)
		h.ents.Respawn(p.Player, entities.Place{Level: h.lands[0], Pos: h.spot()})
		return
	}
	at := furnishings[r.IntN(len(furnishings))].at
	switch what := r.IntN(100); {
	case what < 12:
		h.say("%s clicks on %s at %v", p.Name, h.name(p.land(), at), at)
		side := geom.Face(r.IntN(6))
		if name := h.name(p.land(), at); name == "chiseled_bookshelf" {
			side = geom.South
		} else if name == "oak_shelf" {
			side = geom.East
		}
		p.clicksAt(at, side, [3]float32{r.Float32(), r.Float32(), r.Float32()})
	case what < 52:
		for range 1 + r.IntN(6) {
			w := p.screen.Window()
			slot, button, mode := r.IntN(len(w.Slots)+4)-2, int8(r.IntN(2)), in.ClickMode(r.IntN(7))
			if slot < 0 {
				slot = -999
			}
			switch mode {
			case in.Swap:
				button = []int8{0, 1, 2, 3, 4, 5, 8, 40}[r.IntN(8)]
			case in.QuickCraft:
				kind := int8(r.IntN(2))
				p.clickSlot(-999, kind<<2, mode)
				for range r.IntN(4) {
					p.clickSlot(r.IntN(len(w.Slots)), kind<<2|1, mode)
				}
				button, slot = kind<<2|2, -999
			case in.Throw:
				if r.IntN(4) > 0 {
					mode = in.Pickup
				}
			}
			h.say("%s clicks slot %d button %d mode %d in %q", p.Name, slot, button, mode, w.Kind)
			p.clickSlot(slot, button, mode)
			if !h.lives(p) {
				return
			}
		}
	case what < 56:
		h.say("%s closes", p.Name)
		p.screen.Closed(in.CloseContainer{Container: p.screen.Window().ID()})
	case what < 60:
		all := r.IntN(2) == 0
		h.say("%s drops, all %t", p.Name, all)
		p.screen.DropHeld(all)
	case what < 64:
		h.say("%s swaps hands", p.Name)
		p.screen.SwapHands()
	case what < 70:
		n := r.IntN(9)
		h.say("%s selects %d", p.Name, n)
		h.ents.Select(p.Player, n)
	case what < 74:
		off := r.IntN(3) == 0
		h.say("%s uses %v, off %t", p.Name, p.hand.Held(off), off)
		p.usesAir(off)
	case what < 76:
		h.say("%s lets go", p.Name)
		h.ents.Release(p.Player)
	case what < 82:
		if e := h.near(p); e != nil {
			h.say("%s touches %s", p.Name, h.d.Entities[e.Type].Key)
			h.ents.Interact(p.Player, e, entities.Touch{Off: r.IntN(4) == 0, Sneaks: r.IntN(2) == 0, At: geom.Vec3{Y: r.Float64() * 1.8}})
		}
	case what < 83:
		if p.Vehicle != 0 {
			h.say("%s gets off", p.Name)
			h.ents.Dismount(p.Entity)
		} else if e := h.near(p); e != nil {
			h.say("%s rides %s", p.Name, h.d.Entities[e.Type].Key)
			h.ents.Ride(p.Entity, e)
		}
	case what < 85:
		if e := h.near(p); e != nil {
			h.say("%s hits %s", p.Name, h.d.Entities[e.Type].Key)
			h.ents.Attack(p.Player, e)
		}
	case what < 88:
		h.say("%s breaks %s at %v", p.Name, h.name(p.land(), at), at)
		h.blocks.BreakAt(p.land(), at, true, p.Entity)
	case what < 90:
		h.say("the furniture comes back")
		h.furnish()
	case what < 92:
		to := geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 1 - 2*int32(r.IntN(2))}
		if h.name(h.lands[0], to) == "air" {
			h.say("power at %v", to)
			h.put(h.lands[0], to, "redstone_block")
			h.leaves = append(h.leaves, func() { h.leaves = append(h.leaves, func() { h.put(h.lands[0], to, "air") }) })
		}
	case what < 95:
		to, pos := p.land(), h.spot()
		if r.IntN(3) == 0 {
			to = h.lands[r.IntN(2)]
		}
		if r.IntN(6) == 0 {
			pos.X += 40
		}
		h.say("%s goes to %v in %s", p.Name, pos, to.Dim.Key)
		h.goes(p.Entity, to, pos)
	case what < 96:
		h.rules["minecraft:keep_inventory"] = int32(r.IntN(2))
		h.say("%s dies, keeps %d", p.Name, h.rules["minecraft:keep_inventory"])
		h.ents.Die(p.Entity)
	case what < 97:
		h.say("%s leaves and comes back", p.Name)
		h.back(p.Name, p.quit())
	case what < 99:
		l, c := h.lands[r.IntN(2)], geom.ChunkPos{X: int32(r.IntN(3)) - 1, Z: int32(r.IntN(3)) - 1}
		for _, o := range h.people {
			if at := block.At(o.Body.Pos).Chunk(); o.land() == l && max(at.X-c.X, c.X-at.X, at.Z-c.Z, c.Z-at.Z) < 2 {
				return
			}
		}
		h.say("chunk %v of %s goes", c, l.Dim.Key)
		h.unload(l, c)
	default:
		if e := h.near(p); e != nil {
			if _, mob := e.Logic.(*entities.Mob); mob {
				h.say("%s dies", h.d.Entities[e.Type].Key)
				h.ents.Die(e)
			}
		}
	}
}

// around keeps the land there that the server would keep for its players.
func (h *household) around() {
	for _, o := range h.people {
		at := block.At(o.Body.Pos).Chunk()
		for x := at.X - 1; x <= at.X+1; x++ {
			for z := at.Z - 1; z <= at.Z+1; z++ {
				h.load(o.land(), geom.ChunkPos{X: x, Z: z})
			}
		}
	}
}

// People who live together do with their things what they want, and still have all of them at the end.
func TestHouseholdsKeepWhatTheyHave(t *testing.T) {
	households, scripts := 10, map[string]func(*manor){}
	if n, err := strconv.Atoi(os.Getenv("GOPHER_ROUNDS")); err == nil {
		households = n
	}
	for seed := range uint64(households) {
		scripts[fmt.Sprint(seed)] = func(m *manor) {
			h := &household{manor: m, r: rand.New(rand.NewPCG(seed, 1))}
			h.move()
			for step := range 60 {
				for range 20 {
					h.act()
					h.around()
					m.pass(h.r.IntN(3))
					if h.r.IntN(4) == 0 {
						m.saves()
					}
				}
				m.settle()
				if m.check(); m.t.Failed() {
					m.t.Logf("after %d rounds:\n%s", step, strings.Join(h.log, "\n"))
					return
				}
				h.log = h.log[:0]
			}
		}
	}
	inManor(t, scripts)
}
