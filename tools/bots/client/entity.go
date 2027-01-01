package client

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const deltaScale = 4096

func (b *Bot) onEntity(r *layout.Reader) error {
	id, uuid := r.VarInt(), r.UUID()
	e := entity{kind: registry.ID(r.VarInt()), uuid: uuid, pos: vec(r)}
	if known, ok := b.world.entities[id]; ok && !known.stale || id == b.self {
		return fmt.Errorf("%w: entity %d exists", errOrder, id)
	}
	if e.kind == b.id("minecraft:entity_type", "minecraft:player") {
		if _, listed := b.players[uuid]; !listed {
			return fmt.Errorf("%w: player %x is not in the player list yet", errOrder, uuid)
		}
	}
	b.world.entities[id] = e
	return nil
}

func (b *Bot) onRemoveEntities(r *layout.Reader) error {
	for range r.VarInt() {
		id := r.VarInt()
		_, here := b.world.entities[id]
		_, before := b.former.entities[id]
		if !here && !before {
			return unknownEntity(id)
		}
		delete(b.world.entities, id)
		delete(b.former.entities, id)
		if id == b.body.vehicle {
			b.body.vehicle = 0
		}
	}
	return nil
}

func unknownEntity(id int32) error { return fmt.Errorf("%w: no entity %d", errOrder, id) }

// about handles packets of which only the entity matters to a bot.
func about(read func(*layout.Reader) int32) handler {
	return func(b *Bot, r *layout.Reader) error {
		_, err := b.entity(read(r))
		return err
	}
}

// entity also knows the player itself, which servers do not add.
func (b *Bot) entity(id int32) (entity, error) {
	if id == b.self {
		return entity{kind: b.id("minecraft:entity_type", "minecraft:player"), pos: b.body.pos}, nil
	}
	e, ok := b.world.entities[id]
	if !ok {
		return e, unknownEntity(id)
	}
	return e, nil
}

func (b *Bot) moveEntity(id int32, to func(geom.Vec3) geom.Vec3) error {
	e, ok := b.world.entities[id]
	if !ok {
		return unknownEntity(id)
	}
	from := e.pos
	e.pos = to(from)
	b.world.entities[id] = e
	b.stats.EntityMoves++
	b.stats.EntityWay += math.Hypot(math.Hypot(e.pos.X-from.X, e.pos.Y-from.Y), e.pos.Z-from.Z)
	return nil
}

func (b *Bot) onDamage(r *layout.Reader) error {
	b.stats.Hits++
	_, err := b.entity(r.VarInt())
	return err
}

func (b *Bot) onEntityStep(r *layout.Reader) error {
	id := r.VarInt()
	x, y, z := r.Delta()
	return b.moveEntity(id, func(p geom.Vec3) geom.Vec3 {
		return geom.Vec3{X: p.X + float64(x)/deltaScale, Y: p.Y + float64(y)/deltaScale, Z: p.Z + float64(z)/deltaScale}
	})
}

func (b *Bot) onEntitySync(r *layout.Reader) error {
	id := r.VarInt()
	x, y, z := r.Path()
	return b.moveEntity(id, func(geom.Vec3) geom.Vec3 { return geom.Vec3{X: x, Y: y, Z: z} })
}

func (b *Bot) onEntityTeleport(r *layout.Reader) error {
	id, to := r.VarInt(), vec(r)
	vec(r)
	r.F32()
	r.F32()
	relative := r.I32()
	return b.moveEntity(id, func(from geom.Vec3) geom.Vec3 {
		if relative&relativeX != 0 {
			to.X += from.X
		}
		if relative&relativeY != 0 {
			to.Y += from.Y
		}
		if relative&relativeZ != 0 {
			to.Z += from.Z
		}
		return to
	})
}

func (b *Bot) onEntityData(r *layout.Reader) error {
	e, err := b.entity(r.VarInt())
	if err != nil {
		return err
	}
	return r.Metadata(e.kind)
}

// onPassengers may be about a vehicle that appears only afterwards. A client takes no notice of it then.
func (b *Bot) onPassengers(r *layout.Reader) error {
	vehicle := r.VarInt()
	_, unknown := b.entity(vehicle)
	riding := false
	for range r.VarInt() {
		riding = riding || r.VarInt() == b.self
	}
	if riding && unknown == nil {
		b.body.vehicle = vehicle
	} else if b.body.vehicle == vehicle {
		b.body.vehicle = 0
	}
	return nil
}

// onPickup is about an item and whoever takes it, who may stand in a chunk that the client does not have yet.
func (b *Bot) onPickup(r *layout.Reader) error {
	_, err := b.entity(r.VarInt())
	return err
}

// Entity is something the bot sees.
type Entity struct {
	ID   int32
	Type key.Key
	Name string // of a player
	Pos  geom.Vec3
}

func (b *Bot) seen(id int32, e entity) Entity {
	s := Entity{ID: id, Type: b.game.data.Entities[e.kind].Key, Pos: e.pos}
	if s.Type == "minecraft:player" {
		s.Name = b.players[e.uuid]
	}
	return s
}

// Entities lists what the bot sees, itself excluded.
func (b *Bot) Entities() []Entity {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := make([]Entity, 0, len(b.world.entities))
	for id, e := range b.world.entities {
		list = append(list, b.seen(id, e))
	}
	return list
}

// Entity returns what the bot knows about an entity, false when it does not see it.
func (b *Bot) Entity(id int32) (Entity, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.world.entities[id]
	if !ok {
		return Entity{}, false
	}
	return b.seen(id, e), true
}
