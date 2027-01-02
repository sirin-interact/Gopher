package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type spot struct {
	level int16
	at    geom.ChunkPos
}

// herds moves the entities of chunks between the levels and their saved form.
type herds struct {
	game *Game
	// refused holds what nobody here can load. It goes back to the disk as it came.
	refused map[spot][]*nbt.Compound
}

func (h *herds) AddLevel(l *tick.Level) {
	h.game.entities.AddLevel(l)
	place := h.game.landOf(l.Dim)
	place.level, place.space = l, h.game.shapes.Space(l.Blocks)
	place.space.Beings = l.Ents.(*entity.Index)
	h.game.entities.SetWorldSeed(l, place.seed)
	place.clock, place.timed = h.game.defaultClock(l.Dim)
	blocks := l.Blocks.(*world.World)
	blocks.Fixed = h.game.fixed(place)
	h.game.blocks.AddLevel(l, blocks)
	h.game.encounters.AddLevel(l, place.encounters)
	h.game.entities.LoadTrader(l, place.trader)
}

func (h *herds) Load(l *tick.Level, p geom.ChunkPos, saved []*nbt.Compound) {
	h.game.blocks.Attach(l, l.Blocks.Column(p))
	if h.game.api != nil {
		h.game.api.ContainersBack(l, p)
	}
	var list []*entity.Entity
	for _, c := range saved {
		e, err := h.game.entities.Load(c)
		if err != nil {
			h.game.log.Warnf("An entity stays in the file of chunk %d %d in %s: %v", p.X, p.Z, l.Dim.Key, err)
			if h.refused == nil {
				h.refused = map[spot][]*nbt.Compound{}
			}
			h.refused[spot{l.Index, p}] = append(h.refused[spot{l.Index, p}], c)
			continue
		}
		if !h.unique(l, e) || h.game.entities.Enter(e, l) != nil {
			continue
		}
		h.game.entities.Settled(e)
		h.game.blocks.Track(l, e)
		list = append(list, e)
	}
	h.game.entities.File(l, p, list)
}

// unique makes sure that no other entity has the UUID of e. Copied chunks have the same ones.
func (h *herds) unique(l *tick.Level, e *entity.Entity) bool {
	other := l.Ents.ByUUID(e.UUID)
	if other == nil {
		return true
	}
	set, fate := h.game.land(l).settings.Twins, "it gets another one"
	drop := set.Drop || other.Type == e.Type && within(other.Body.Pos, e.Body.Pos, set.Within)
	if drop {
		fate = "it is dropped"
	} else {
		h.game.entities.Rename(e)
	}
	if !set.Quiet {
		h.game.log.Warnf("%s at %.0f %.0f %.0f in %s has the UUID of another entity, so %s", h.game.data.Entities[e.Type].Key, e.Body.Pos.X, e.Body.Pos.Y, e.Body.Pos.Z, l.Dim.Key, fate)
	}
	return !drop
}

func within(a, b geom.Vec3, blocks float64) bool {
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return x*x+y*y+z*z <= blocks*blocks
}

func (h *herds) Freeze(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	return append(slices.Clone(h.refused[spot{l.Index, p}]), h.game.entities.SaveChunk(l, p)...)
}

func (h *herds) Unload(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	left := h.game.entities.UnloadChunk(l, p)
	refused := h.refused[spot{l.Index, p}]
	delete(h.refused, spot{l.Index, p})
	return append(refused, left...)
}

func (h *herds) Stale(f func(level int16, p geom.ChunkPos)) { h.game.entities.Stale(f, h.save) }

// save writes the file of a player in the background.
func (h *herds) save(b *entities.Player) {
	if p := h.game.personOf(b.Entity); p != nil && p.session != nil && !p.session.Gone() {
		h.game.sessions.SaveOne(p.session)
	}
}

func (h *herds) Hold(l *tick.Level, on bool) { h.game.entities.Hold(l, on) }
