package game

import (
	"errors"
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
	place.clock, place.timed = h.game.defaultClock(l.Dim)
	h.game.blocks.AddLevel(l, l.Blocks.(*world.World))
}

func (h *herds) Load(l *tick.Level, p geom.ChunkPos, saved []*nbt.Compound) {
	h.game.blocks.Attach(l, l.Blocks.Column(p))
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
		if err := h.game.entities.Enter(e, l); errors.Is(err, entities.ErrDuplicate) {
			h.game.log.Warnf("%s at %.0f %.0f %.0f is in %s twice, one is dropped", h.game.data.Entities[e.Type].Key, e.Body.Pos.X, e.Body.Pos.Y, e.Body.Pos.Z, l.Dim.Key)
			continue
		}
		h.game.blocks.Track(l, e)
		h.game.effects.load(e, c)
	}
}

// isPlayer: players have files of their own.
func isPlayer(e *entity.Entity) bool {
	_, ok := e.Logic.(*entities.Player)
	return ok
}

func (h *herds) Freeze(l *tick.Level, p geom.ChunkPos) []*nbt.Compound {
	list := slices.Clone(h.refused[spot{l.Index, p}])
	for _, e := range l.Ents.InChunk(p) {
		if !isPlayer(e) && !entities.Fleeting(e) {
			c := h.game.entities.Save(e)
			h.game.effects.save(e, c)
			list = append(list, c)
		}
	}
	return list
}

func (h *herds) Unload(l *tick.Level, p geom.ChunkPos) {
	delete(h.refused, spot{l.Index, p})
	for _, e := range slices.Clone(l.Ents.InChunk(p)) {
		if !isPlayer(e) {
			l.Ents.Remove(e.ID, entity.Unloaded)
		}
	}
}
