package game

import (
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// wild is what the animals and monsters need from the rest of the game.
func (g *Game) wild() entities.Wild {
	var taming func(*entity.Entity, *entities.Player) bool
	if g.api != nil {
		taming = g.api.Taming
	}
	return entities.Wild{
		Taming:  taming,
		Clock:   timepiece{Game: g}.GameTime,
		Rested:  func(p *entities.Player) int64 { return int64(g.statistic(p, custom, sinceRest)) },
		Played:  func(p *entities.Player) int64 { return int64(g.statistic(p, custom, playTime)) },
		Visited: func(l *tick.Level) bool { return g.opt.VisitAll || g.land(l) == g.main() || g.land(l).own != nil },
		Sea:     func(l *tick.Level) int32 { return g.seaLevel(g.land(l)) },
		Saddle:  g.showMount,
		Village: g.encounters.Village,
		Chart:   g.soldMap,
		Vain:    g.vain,
		Visit: func(l *tick.Level, at geom.ChunkPos, done func(error)) {
			g.chunks.Request(l, at, false, func(err error) {
				if errors.Is(err, chunks.ErrAbsent) {
					err = nil
				}
				done(err)
			})
		},
		Team:  population{g}.Team,
		Shove: func(a, b *entity.Entity) bool { return scoreboard.Collide(g.teamOf(a), g.teamOf(b)) },
		Peace: func(a, b *entity.Entity) bool {
			t := g.teamOf(a)
			return t != nil && !t.FriendlyFire && g.teamOf(b) == t
		},
		Join: func(e, of *entity.Entity) {
			if t := g.teamOf(of); t != nil {
				g.boards.Main().Join(t, []string{ownerOf(e)})
			}
		},
		Start: func(l *tick.Level) (geom.BlockPos, bool) {
			place := g.land(l)
			at, _ := g.spawnIn(place)
			return at, place.own != nil || place == g.spawnLand()
		},
	}
}

// mountGear is what the first slots in the window of a mount hold.
var mountGear = [...]uint8{entities.Saddle, entities.BodyArmor}

// showMount opens the window of a mount. What it wears is shown by a copy, which every click compares with the mount.
func (g *Game) showMount(p *entities.Player, mount *entity.Entity, bag entities.Hold) bool {
	return g.openMount(p, mount, bag, g.entities.NameOf(mount), func() bool { return g.entities.Handles(p, mount) })
}

// letOpenMount opens the same window for a plugin. It lasts for as long as the client knows the mount, which it needs for the window.
func (g *Game) letOpenMount(p *entities.Player, mount *entity.Entity, title text.Text) bool {
	return g.openMount(p, mount, g.entities.Bag(mount), title, func() (sees bool) {
		g.publisher.Watchers(mount, func(id entity.ID) { sees = sees || id == p.ID })
		return sees
	})
}

func (g *Game) openMount(p *entities.Player, mount *entity.Entity, bag entities.Hold, title text.Text, handles func() bool) bool {
	who := g.personOf(p.Entity)
	if who == nil || entities.LivingOf(mount) == nil {
		return false
	}
	chest, _ := bag.(*inventory.Inventory)
	worn := inventory.New(g.items, len(mountGear))
	worn.Watch(func(i int) {
		if now := worn.Get(i); !item.Equal(now, entities.LivingOf(mount).Gear[mountGear[i]]) {
			g.entities.Harness(mount, mountGear[i], now)
		}
	})
	same := func() bool {
		body := entities.LivingOf(mount) // another one after a plugin has changed the mount
		if body.Dead() || g.entities.Bag(mount) != bag || !handles() {
			return false
		}
		for i, slot := range mountGear {
			if now := body.Gear[slot]; !item.Equal(now, worn.Get(i)) {
				worn.Set(i, now)
			}
		}
		return true
	}
	if !same() {
		return false
	}
	fits := func(slot string) func(item.Stack) bool {
		return func(s item.Stack) bool { return g.wears(mount, slot, s) }
	}
	return who.screen.Open(who.screen.Mount(container.Station{Valid: same}, int32(mount.ID), chest, worn, fits("saddle"), fits("body")), title)
}

// wears reports whether an item is made for a slot of a being.
func (g *Game) wears(e *entity.Entity, slot string, s item.Stack) bool {
	t := g.items.Types.Equippable
	about, _ := g.items.Get(s, t)
	if raw, ok := about.(item.Opaque); ok && g.opt.Component != nil {
		about, _ = g.opt.Component(t, raw)
	}
	c, _ := about.(*nbt.Compound)
	wearers, _ := c.Get("allowed_entities")
	kinds, err := g.items.Set("minecraft:entity_type", wearers)
	return err == nil && g.items.EquipmentSlot(s) == slot && slices.Contains(kinds, e.Type)
}
