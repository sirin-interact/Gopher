package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Mannequin is the logic of a mannequin: the body of a mob without a will of its own. What it looks like is only in its metadata.
type Mannequin struct {
	Mob
	pose uint8 // that it has while it lives
}

// mannequins are the metadata fields that only mannequins have.
type mannequins struct{ immovable, profile, description entity.Slot }

const (
	allLayers     = 1<<len(skinLayers) - 1
	savedLayers   = "hidden_layers"
	savedPose     = "pose"
	savedHand     = "main_hand"
	savedLeftHand = "left"
	savedLabel    = "description"
	savedNoLabel  = "hide_description"
	usualLabel    = "entity.minecraft.mannequin.label"

	leftHand, rightHand uint8 = 0, 1
)

var (
	// skinLayers are the outer layers of a skin, by their bits.
	skinLayers     = [...]string{"cape", "jacket", "left_sleeve", "right_sleeve", "left_pants_leg", "right_pants_leg", "hat"}
	mannequinPoses = [...]string{"standing", "crouching", "swimming", "fall_flying", "sleeping"}
	mannequinKind  = species{lifeless: true, costs: path.Plain, voice: "generic", loud: 1}
)

func (s *Entities) readMannequins() {
	s.mannequins = mannequins{s.Types.Slot("Mannequin", "DATA_IMMOVABLE"), s.Types.Slot("Mannequin", "DATA_PROFILE"), s.Types.Slot("Mannequin", "DATA_DESCRIPTION")}
}

func (s *Entities) isMannequin(kind registry.ID) bool { return s.Types.Info(kind).Class == "Mannequin" }

// bodyOf returns the mob that an entity is or has the body of, or nil.
func bodyOf(e *entity.Entity) *Mob {
	switch x := e.Logic.(type) {
	case *Mob:
		return x
	case *Mannequin:
		return &x.Mob
	}
	return nil
}

func (s *Entities) loadMannequin(e *entity.Entity, c *nbt.Compound) {
	x := &Mannequin{Mob: Mob{Living: newLiving(s.data, e.Type), kind: &mannequinKind, reins: reins{driven: neverDriven}}}
	x.mind.dice, x.mind.noted = dice(s.rand.Uint64()), -1
	e.Logic = x
	s.restore(e, &x.Living, c)
	x.DeadFor = number(c, "DeathTime", 0)
	s.dressUp(e)
	if e.Meta[s.mannequins.profile] == nil {
		e.Replace(s.mannequins.profile, nbt.NewCompound())
	}
	if hides, _ := c.Bool(savedNoLabel); hides {
		e.Replace(s.mannequins.description, (*text.Text)(nil))
	}
	shown := uint8(allLayers)
	hidden, _ := c.List(savedLayers)
	for i := range hidden.Len() {
		name, _ := hidden.Items[i].(string)
		if n := slices.Index(skinLayers[:], name); n >= 0 {
			shown &^= 1 << n
		}
	}
	e.Replace(s.known.skin, int8(shown))
	hand := rightHand
	if name, _ := c.String(savedHand); name == savedLeftHand {
		hand = leftHand
	}
	e.Replace(s.known.mainHand, hand)
	pose := s.known.standing
	if name, _ := c.String(savedPose); slices.Contains(mannequinPoses[:], name) {
		pose = s.Types.Pose(name)
	}
	x.stand(s, e, pose)
	e.Replace(s.known.pose, e.Body.Pose)
	gear := s.savedGear(c)
	s.dress(e, &x.Living, func(slot uint8) item.Stack { return gear[slot] })
	e.Next = e.Body
}

// stand puts a mannequin into a pose, which one that dies does not take on any more.
func (x *Mannequin) stand(s *Entities, e *entity.Entity, pose uint8) {
	if x.pose = pose; x.Dead() {
		pose = s.known.dying
	}
	s.poses(e, &x.Mob, pose)
	_, x.eyes = s.Types.Size(e.Type, pose, false)
}

func (x *Mannequin) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.keep(s, c)
	note(c, "DeathTime", short(x.DeadFor), x.DeadFor == 0)
	pose := mannequinPoses[0]
	for _, name := range mannequinPoses {
		if s.Types.Pose(name) == x.pose {
			pose = name
		}
	}
	hand := "right"
	if side, ok := e.Meta[s.known.mainHand].(uint8); ok && side == leftHand {
		hand = savedLeftHand
	}
	hidden, shown := nbt.NewList(nbt.String), s.layers(e)
	for i, name := range skinLayers {
		if shown>>i&1 == 0 {
			hidden.Append(name)
		}
	}
	c.Put(savedPose, pose).Put(savedHand, hand).Put(savedLayers, hidden).Put("profile", s.profileOf(e)).PutBool("immovable", s.immovable(e))
	c.Delete(savedLabel)
	c.Delete(savedNoLabel)
	switch label, known := e.Meta[s.mannequins.description].(*text.Text); {
	case label != nil && !nbt.Equal(label.Value, nbt.NewCompound().Put("translate", usualLabel)):
		c.Put(savedLabel, label.Value)
	case label == nil && known:
		c.PutBool(savedNoLabel, true)
	}
}

func (s *Entities) layers(e *entity.Entity) uint8 {
	shown, known := e.Meta[s.known.skin].(int8)
	if !known {
		return allLayers
	}
	return uint8(shown)
}

func (s *Entities) immovable(e *entity.Entity) bool {
	fixed, _ := e.Meta[s.mannequins.immovable].(bool)
	return fixed
}

// profileOf returns whom a mannequin looks like in the form of the component of heads.
func (s *Entities) profileOf(e *entity.Entity) *nbt.Compound {
	if saved, _ := e.Meta[s.mannequins.profile].(*nbt.Compound); saved != nil {
		return saved
	}
	return nbt.NewCompound()
}

// profiled brings a profile into the form that is saved. A name alone may stand for all of it.
func profiled(_ *Entities, v any) any {
	if name, ok := v.(string); ok {
		return nbt.NewCompound().Put("name", name)
	}
	saved, ok := v.(*nbt.Compound)
	if !ok {
		return nbt.NewCompound()
	}
	for _, name := range [...]string{"texture", "cape", "elytra"} {
		if at, ok := saved.String(name); ok && string(canonical(at)) != at {
			saved = saved.Clone().Put(name, string(canonical(at)))
		}
	}
	return saved
}

// showMannequin is Show for a mannequin.
func (s *Entities) showMannequin(e *entity.Entity, x *Mannequin, slot entity.Slot, v any) bool {
	switch slot {
	case s.known.pose:
		pose, ok := v.(uint8)
		if !ok {
			pose = s.known.standing
		}
		x.stand(s, e, pose)
		return true
	case s.mannequins.description:
		label, _ := v.(*text.Text)
		v = label // without a value it is hidden, and not the usual one
	case s.mannequins.profile:
		v = profiled(s, v)
	case s.known.skin:
		if v == nil {
			v = int8(allLayers)
		}
	default:
		return false
	}
	e.Replace(slot, v)
	return true
}

// stands is what remains of a move for a mannequin that nothing moves. The speed that others give it stays as it is.
func (t *thought) stands() {
	speed := t.b.Vel
	f := t.w.feel(t.e, &drift{}, geom.Vec3{})
	if t.m.grip = f.grip; f.noticed {
		t.plan(deed{do: feelsBlocks})
	}
	t.bear(&f)
	t.crowd()
	t.b.Vel = speed // or the shoves of a crowd would add up until it may move again
}

// thuds is the sound of a fall that hurts.
func thuds(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	name := key.Key("minecraft:entity.generic.small_fall")
	if d.n > bigFall {
		name = "minecraft:entity.generic.big_fall"
	}
	s.play(e, name, 1, 1, true)
}
