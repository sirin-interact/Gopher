// Package noise names what happens in the world that sculk and wardens may hear.
package noise

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Event is a game event.
type Event uint8

const (
	BlockActivate Event = iota
	BlockAttach
	BlockChange
	BlockClose
	BlockDeactivate
	BlockDestroy
	BlockDetach
	BlockOpen
	BlockPlace
	Bounce
	ContainerClose
	ContainerOpen
	Drink
	Eat
	Glide
	Hurt
	Die
	Dismount
	Interact
	Mount
	Place
	Action
	Equip
	Explode
	Flap
	FluidPickup
	FluidPlace
	HitGround
	Instrument
	UseFinish
	UseStart
	Lightning
	NoteBlock
	PrimeFuse
	Land
	Shoot
	SensorClicks
	Shear
	Shriek
	Splash
	Step
	Swim
	Teleport
	Unequip
	events
)

var names = [events]key.Key{
	BlockActivate: "block_activate", BlockAttach: "block_attach", BlockChange: "block_change", BlockClose: "block_close", BlockDeactivate: "block_deactivate",
	BlockDestroy: "block_destroy", BlockDetach: "block_detach", BlockOpen: "block_open", BlockPlace: "block_place", Bounce: "bounce",
	ContainerClose: "container_close", ContainerOpen: "container_open", Drink: "drink", Eat: "eat", Glide: "elytra_glide", Hurt: "entity_damage", Die: "entity_die",
	Dismount: "entity_dismount", Interact: "entity_interact", Mount: "entity_mount", Place: "entity_place", Action: "entity_action", Equip: "equip",
	Explode: "explode", Flap: "flap", FluidPickup: "fluid_pickup", FluidPlace: "fluid_place", HitGround: "hit_ground", Instrument: "instrument_play",
	UseFinish: "item_interact_finish", UseStart: "item_interact_start", Lightning: "lightning_strike", NoteBlock: "note_block_play", PrimeFuse: "prime_fuse",
	Land: "projectile_land", Shoot: "projectile_shoot", SensorClicks: "sculk_sensor_tendrils_clicking", Shear: "shear", Shriek: "shriek", Splash: "splash",
	Step: "step", Swim: "swim", Teleport: "teleport", Unequip: "unequip",
}

// Named returns the event with a name, or false when nobody here makes it.
func Named(name key.Key) (Event, bool) {
	i := slices.IndexFunc(names[:], func(n key.Key) bool { return "minecraft:"+n == name })
	return Event(max(i, 0)), i >= 0
}

// Table returns the number of each event in the registry of a version, None for those that it does not have.
func Table(d *registry.Data) (ids [events]registry.ID) {
	for i, name := range names {
		ids[i] = d.ID("minecraft:game_event", "minecraft:"+name)
	}
	return ids
}

// IDs is what Table returns.
type IDs = [events]registry.ID
