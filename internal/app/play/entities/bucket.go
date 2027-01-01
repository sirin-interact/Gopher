package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// FromBucket is the reason of beings that somebody pours out.
const FromBucket Reason = "BUCKET"

const (
	bucketData  key.Key = "minecraft:bucket_entity_data"
	cubeContent key.Key = "minecraft:sulfur_cube_content"
	savedBucket         = "FromBucket"
)

const bucketsKeepLeads = 776 // protocol of the first version in which the lead of who gets into a bucket is not lost

// bucketed are the parts of a saved being that a bucket keeps when they are not as usual.
var bucketed = [...]string{"NoAI", "Silent", "NoGravity", "Glowing", "Invulnerable", "AgeLocked", "Age"}

// cubeAges are the words that a bucket with a sulfur cube has for what other beings save.
var cubeAges = map[string]string{"AgeLocked": "age_locked", "Age": "age"}

// readBuckets finds the buckets that beings fit into.
func (s *Entities) readBuckets() {
	s.buckets = map[registry.ID]registry.ID{}
	for i := range s.data.Items {
		if kind := s.data.InBucket(registry.ID(i)); kind != registry.None {
			s.buckets[kind] = registry.ID(i)
		}
	}
}

// swimsOut adds to the saved form of a being what its bucket has kept of it.
func (s *Entities) swimsOut(c *nbt.Compound, st item.Stack) {
	c.PutBool(savedBucket, true)
	kept, _ := s.own(st, bucketData).(*nbt.Compound)
	for _, name := range append(bucketed[:], "Health") {
		if v, ok := kept.Get(name); ok {
			c.Put(name, v)
		}
	}
	axolotlRecalls(c, kept)
	if s.own(st, cubeContent) != nil { // it says nothing about the chance
		c.Put(savedChances, nbt.NewCompound().Put(gearNames[BodyArmor], float32(alwaysDropped)))
	}
	for name, own := range cubeAges {
		if v, ok := kept.Get(own); ok {
			c.Put(name, v)
		}
	}
}

// inBucket returns the bucket with a being in it.
func (s *Entities) inBucket(e *entity.Entity, full registry.ID) item.Stack {
	saved, kept := s.Save(e), nbt.NewCompound()
	for _, name := range bucketed {
		if n, ok := saved.Int64(name); ok && n != 0 {
			v, _ := saved.Get(name)
			kept.Put(name, v)
		}
	}
	kept.Put("Health", LivingOf(e).Health)
	axolotlKeeps(kept, saved)
	if m, _ := e.Logic.(*Mob); m != nil {
		if _, cube := m.Nature.(*SulfurCube); cube {
			locked, _ := saved.Bool("AgeLocked")
			kept.Delete("Age")
			kept.Delete("AgeLocked")
			kept.PutBool(cubeAges["AgeLocked"], locked)
			kept.Put(cubeAges["Age"], number(saved, "Age", 0))
		}
	}
	st := s.env.Items.With(item.Stack{Item: full, Count: 1}, s.data.ID(components, bucketData), kept)
	if name, ok := saved.Get("CustomName"); ok {
		st = s.env.Items.With(st, s.data.ID(components, "minecraft:custom_name"), name)
	}
	of := strings.TrimPrefix(string(s.Types.Info(e.Type).Key), "minecraft:")
	for i := range hints {
		t := &hints[i]
		id := s.data.ID(components, t.part)
		if about, _, _ := strings.Cut(string(t.part)[len("minecraft:"):], "/"); about != of && about != of+"_content" || id == registry.None {
			continue
		}
		if was, ok := saved.Get(t.name); ok {
			if v := t.take(s, was); v != nil {
				st = s.env.Items.With(st, id, v)
			}
		}
	}
	return st
}

// Catches returns the item that a bucket becomes with a being in it: one with water for those that swim, an empty one for the others.
func (s *Entities) Catches(st item.Stack, e *entity.Entity) (full registry.ID, sound key.Key, ok bool) {
	m, _ := e.Logic.(*Mob)
	if full, ok = s.buckets[e.Type]; !ok || m == nil || m.Dead() {
		return registry.None, "", false
	}
	needs := key.Key("minecraft:water_bucket")
	sound = "minecraft:item.bucket.fill_fish"
	switch info := s.Types.Info(e.Type); {
	case info.Is("AbstractCubeMob"):
		needs, sound = "minecraft:bucket", "minecraft:item.bucket.fill_sulfur_cube"
		ok = !m.Baby()
	case info.Class == "Axolotl", info.Class == "Tadpole":
		sound = "minecraft:item.bucket.fill_" + info.Key[len("minecraft:"):]
	}
	return full, sound, ok && s.isItem(st, needs)
}

// scoopUp lets a player catch a being with a bucket.
func (s *Entities) scoopUp(p *Player, e *entity.Entity, m *Mob, off bool, slot int, st item.Stack) bool {
	full, sound, ok := s.Catches(st, e)
	if !ok {
		return false
	}
	r, got, gear := s.roomOf(e), s.inBucket(e, full), m.Gear
	if !s.env.Listener.Bucketing(p, e, st, &got, off) || !s.in(r, e) || !s.in(r, p.Entity) || m.Dead() || p.Inventory.Get(slot) != st {
		return false
	}
	now := LivingOf(e)
	if !slices.EqualFunc(now.Gear[:], gear[:], item.Equal) { // somebody has taken off what is in the bucket, too
		return false
	}
	clear(now.Gear[:])
	s.play(e, sound, 1, 1, true)
	if p.Abilities.Instabuild {
		p.Inventory.Give(got, p.Held)
	} else {
		s.swap(p, slot, got)
	}
	if alive(e) { // before anybody hears of it, who may kill the being for what it drops
		if s.data.Version.Protocol < bucketsKeepLeads {
			r.cutLead(e)
		}
		s.exit(e, entity.Discarded)
	}
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:filled_bucket", Item: got})
	return true
}
