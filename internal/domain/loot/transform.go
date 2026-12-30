package loot

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Transform is one of the things that a file of block_transformer lets an item do to blocks.
type Transform struct {
	registry.Transform // without Changes
	becomes            stateSource
}

// Becomes returns what comes to the place of a block. It is false when this one has nothing for it, and the next one counts.
func (t *Transform) Becomes(r enchant.Rand, w World, at geom.BlockPos) (registry.State, bool) {
	return t.becomes(r, w, at)
}

// The registries of these files are read when the server starts, so a file that is newer does not count yet.
const (
	transformerFolder = "block_transformer"
	behaviourFolder   = "dispense_behavior"
)

func (t *Tables) firstFile(folder string, name key.Key) (p parser, n datafile.Node, ok bool, err error) {
	p = t.parser
	p.early = true
	if _, ok = p.document(folder, name); !ok {
		return p, n, false, nil
	}
	n, err = p.file(folder, name)
	return p, n, true, err
}

// Transformer returns what a named file of block_transformer does, in its order. It is false without such a file. Nothing of a broken one counts.
func (t *Tables) Transformer(name key.Key) (list []Transform, ok bool, err error) {
	p, n, ok, err := t.firstFile(transformerFolder, name)
	if !ok || err != nil {
		return nil, ok, err
	}
	for _, one := range n.List() {
		list = append(list, p.transform(one))
	}
	if err = n.Err(); err != nil {
		return nil, true, err
	}
	return list, true, nil
}

func (p *parser) transform(n datafile.Node) Transform {
	t := Transform{becomes: p.states(n.Field("block_state_provider"))}
	t.UpdateNeighbors, t.ConsumesItem = n.Field("update_from_neighbors").BoolOr(true), n.Field("consume_on_use").BoolOr(true)
	t.Damage, t.Sound = n.Field("item_damage_per_use").IntOr(0), registry.None
	for _, side := range n.Field("disallowed_faces").List() {
		t.ForbiddenFaces |= 1 << sideNamed(side)
	}
	if sound := n.Field("sound"); sound.Present() {
		t.Sound, t.SoundName, t.SoundRange = p.noise(sound)
	}
	if loot := n.Field("loot"); loot.Present() {
		t.Loot = loot.Key()
	}
	if drop := n.Field("drop_strategy"); drop.Present() {
		if t.Drop = drop.Text(); t.Drop != "from_middle" && t.Drop != "clicked_face" {
			drop.Failf("unknown place %q", t.Drop)
		}
	}
	if particle := n.Field("particle"); particle.Present() {
		switch name := particle.Text(); name {
		case "none":
		case "scrape", "wax_on", "wax_off":
			t.LevelEvent = p.items.Data.LevelEvents["PARTICLES_"+strings.ToUpper(name)]
		default:
			particle.Failf("unknown particle %q", name)
		}
	}
	if kind := n.Field("transform_type"); kind.Present() {
		switch kind.Text() {
		case "single_block":
		case "copper_chest":
			t.BothHalves = true
		default:
			kind.Failf("unknown kind %q", kind.Text())
		}
	}
	return t
}

// noise reads a sound. It has no number when only the packs of the players know it, or when it has a range of its own.
func (p *parser) noise(n datafile.Node) (id registry.ID, name key.Key, far float32) {
	if n.IsObject() {
		if most := n.Field("range"); most.Present() {
			far = float32(most.Float())
		}
		return registry.None, n.Field("sound_id").Key(), far
	}
	name = n.Key()
	if id = p.items.Data.ID("minecraft:sound_event", name); id == registry.None {
		n.Failf("unknown sound")
	}
	return id, name, 0
}

// Behaviour returns what a dispenser does by a named file of dispense_behavior. It is false without such a file. Nothing of a broken one counts.
func (t *Tables) Behaviour(name key.Key) (how *registry.Dispense, ok bool, err error) {
	p, n, ok, err := t.firstFile(behaviourFolder, name)
	if !ok || err != nil {
		return nil, ok, err
	}
	how, err = p.behaviour(n)
	return how, true, err
}

// WrittenBehaviour is Behaviour for one that an item has written out.
func (t *Tables) WrittenBehaviour(v any) (*registry.Dispense, error) {
	p, n := t.parser, datafile.Of(v)
	p.early = true
	return p.behaviour(n)
}

func (p *parser) behaviour(n datafile.Node) (*registry.Dispense, error) {
	how := &registry.Dispense{Sound: registry.None}
	for _, one := range n.List() {
		step := registry.Dispense{Kinds: []string{bare(one.Field("type").Name())}, Sound: registry.None}
		switch step.Kinds[0] {
		case "shoot_projectile":
			p.shot(one, &step)
		case "transform_block":
			step.Transformer = one.Field("transformer").Key()
		}
		how.Kinds, how.Steps = append(how.Kinds, step.Kinds[0]), append(how.Steps, step)
	}
	if err := n.Err(); err != nil {
		return nil, err
	}
	return how, nil
}

func (p *parser) shot(n datafile.Node, step *registry.Dispense) {
	step.Power, step.Uncertainty = float32(n.Field("power").Float()), float32(n.Field("uncertainty").Float())
	step.Scale = float32(n.Field("scale").Float())
	if off := n.Field("offset").List(); len(off) == 3 {
		step.OffsetX, step.OffsetY, step.OffsetZ = float32(off[0].Float()), float32(off[1].Float()), float32(off[2].Float())
	} else {
		n.Field("offset").Failf("want three numbers")
	}
	loud, high := func(enchant.Rand) float32 { return 1 }, func(enchant.Rand) float32 { return 1.2 }
	step.SoundName = "minecraft:block.dispenser.launch"
	step.Sound = p.items.Data.ID("minecraft:sound_event", step.SoundName)
	if sound := n.Field("sound"); sound.Present() {
		step.Sound, step.SoundName, step.SoundRange = p.noise(sound.Field("sound"))
		if volume := sound.Field("volume"); volume.Present() {
			loud = p.fractionOf(volume)
		}
		if pitch := sound.Field("pitch"); pitch.Present() {
			high = p.fractionOf(pitch)
		}
	}
	step.Heard = func(r registry.Random) (volume, pitch float32) { return loud(r), high(r) }
}
