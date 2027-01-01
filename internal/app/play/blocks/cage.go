package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Brood is what a spawner tries to let out.
type Brood struct {
	Being *nbt.Compound  // saved form of an entity
	Rules *nbt.Compound  // where it may appear, nil for the rules of its kind
	Gear  *nbt.Compound  // the loot table it wears something of, nil for none
	Reach int32          // blocks around the spawner
	Crowd int32          // so many of its kind there are enough
	Trial bool           // it is for a trial spawner
	Born  *entity.Entity // what came out
}

// Birth says what became of an attempt of a spawner.
type Birth = cage.Birth

const (
	NoRoom  = cage.NoRoom
	Crowded = cage.Crowded
	Refused = cage.Refused // by a plugin
	Born    = cage.Born
)

// spawner is the data of a spawner.
type spawner struct {
	*cage.Cage
	somebody bool // is near enough
	looked   bool
}

const cageLooks = 4 // ticks between two looks for players

// A locator can search the frozen player list without calling game code.
// A hit is only a hint. A previous turn may move a player, change game
// modes, or even rearrange the list. Recheck the slot before using it.
type locator interface {
	FindPlayerNear(*tick.Level, geom.Vec3, float64) int
	StillNear(*tick.Level, geom.Vec3, float64, int) bool
}

func (l *level) playerByCage(p pos, s state, radius float64) bool {
	at := block.Middle(p)
	if j := l.result(p, s, cagePlayer); j != nil && j.value >= 0 {
		if b, ok := l.b.env.Beings.(locator); ok && b.StillNear(l.Level, at, radius, int(j.value)) {
			return true
		}
	}
	return l.b.env.Beings.PlayerNear(l.Level, at, radius)
}

func newCage(*level, pos, state) entityData { return &spawner{Cage: cage.New()} }

func readCage(_ *Blocks, saved *nbt.Compound) entityData { return &spawner{Cage: cage.Read(saved)} }

// ClientData lets the being turn inside of the spawner.
func (c *spawner) ClientData() *nbt.Compound {
	all := nbt.NewCompound()
	c.Save(all)
	return visible(all)
}

func runCage(l *level, p pos, s state, e *world.BlockEntity) {
	c, ok := e.Data.(*spawner)
	if !ok {
		return
	}
	every := l.settings.CageEvery
	if c.Empty() || every < 1 {
		l.waitForChange()
		return
	}
	offset := int64(p.X) + int64(p.Z)
	l.waitForCheck(int64(every), offset)
	if (l.world.Time+offset)%int64(every) != 0 {
		return
	}
	if !c.looked || every > 1 || (l.world.Time+offset)%cageLooks == 0 {
		c.looked, c.somebody = true, l.playerByCage(p, s, float64(c.Players))
	}
	if !c.somebody {
		if every == 1 {
			l.waitForCheck(cageLooks, offset)
		}
		return
	}
	if !l.flag("minecraft:spawner_blocks_work") {
		return
	}
	c.Run(every, l.b.rand, func(x cage.Inmate) Birth {
		became := l.b.env.Beings.Release(l.place(p, s), &Brood{Being: x.Being, Rules: x.Rules, Gear: x.Gear, Reach: c.Reach, Crowd: c.Crowd})
		if became == Born {
			l.happen(p, "PARTICLES_MOBBLOCK_SPAWN", 0, 0)
		}
		if l.entity(p) != e || e.Data != entityData(c) {
			return cage.Gone
		}
		return became
	}, func() {
		l.refresh(p)
		l.announce(p, s, 1, 0)
	})
}

// useCageWith changes what a spawner lets out by a spawn egg.
func useCageWith(l *level, p pos, s state, c *Click) result {
	b := l.b
	kind := b.data.Hatches(c.Stack.Item)
	e := l.entity(p)
	if kind == registry.None || e == nil || l.settings.FixedCages || !c.By.Fits(c.Off, p) || !c.By.Allowed(p, s) {
		return passed
	}
	d, ok := e.Data.(*spawner)
	if !ok || !l.spend(c) {
		return passed
	}
	d.Put(string(b.data.Entities[kind].Key))
	l.wakeAt(p)
	l.refresh(p)
	return done
}
