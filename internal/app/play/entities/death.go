package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Die ends a life without damage, which somebody could prevent.
func (s *Entities) Die(e *entity.Entity) {
	l := LivingOf(e)
	if !alive(e) || l == nil || l.Dead() || s.leaves(e) {
		return
	}
	switch x := e.Logic.(type) {
	case *Player:
		s.WakeUp(x)
	case *Stand:
		s.fell(e, x, s.Damage(anything), nil)
		return
	}
	s.SetHealth(e, 0)
	s.die(e, l, s.Damage(anything))
}

// Settled calls f now, or once p has left everything behind when it is about to die.
func (p *Player) Settled(f func()) {
	if p.dying {
		p.afterwards = append(p.afterwards, f)
		return
	}
	f()
}

// lastWill fills in what a dying player leaves behind unless a plugin changes it.
func (s *Entities) lastWill(p *Player, d *Death) {
	l := s.Level(p.Entity)
	m := s.deathMessage(p.Entity, &p.Living, d.Source)
	d.Message, d.Shown = &m, s.rule(l, "minecraft:show_death_messages")
	if p.Mode == Spectator || s.rule(l, "minecraft:keep_inventory") {
		d.KeepItems, d.KeepLevels = true, true
		return
	}
	for i := range allSlots {
		if st := p.Inventory.Get(i); st.Count > 0 && !s.env.Spells.Vanishes(st) {
			d.Drops = append(d.Drops, st)
		}
	}
	d.Experience = min(p.XP.Level, mostDeathXP) * deathPoints
	d.Experience = min(d.Experience, mostDeathXP)
}

// bury carries the last will out.
func (s *Entities) bury(p *Player, d *Death, at Spot) {
	if !d.KeepItems {
		s.strip(p, d.Kept)
		p.wear(s)
	}
	p.keepsLevels, p.legacy = d.KeepLevels, d.Next
	p.LastDeath = &at
	last, told := out.Dying{ID: int32(p.ID)}, d.Shown && d.Message != nil
	switch {
	case d.Screen != nil:
		last.Message = *d.Screen
	case told:
		last.Message = *d.Message
	}
	p.send(&last)
	p.endCombat()
	if told {
		s.env.Audience.Everyone(&out.SystemChat{Text: *d.Message})
	}
}

// strip empties what a player carries, except for some stacks. Those that it does not have it gets.
func (s *Entities) strip(p *Player, kept []item.Stack) {
	kept = slices.Clone(kept)
	for i := range allSlots {
		st := p.Inventory.Get(i)
		if at := slices.IndexFunc(kept, func(k item.Stack) bool { return st.Count > 0 && item.Equal(k, st) }); at >= 0 {
			kept = slices.Delete(kept, at, at+1)
		} else {
			p.Inventory.Set(i, item.Stack{})
		}
	}
	for _, st := range kept {
		if st.Count > 0 {
			if rest := p.Inventory.Give(st, p.Held); rest.Count > 0 {
				s.DropItem(s.Level(p.Entity), s.mouth(p.Entity), s.scattered(), rest, throwDelay)
			}
		}
	}
}

// Respawn brings a dead player back to life and returns where. The caller has to give its client the new level.
func (s *Entities) Respawn(p *Player, to Place) (Place, bool) { return s.comesBack(p, to, false) }

// RespawnWithoutHome is Respawn for a player whose bed or anchor is gone or has no room beside it any more. The player forgets it once everybody has
// heard where it comes back.
func (s *Entities) RespawnWithoutHome(p *Player, to Place) (Place, bool) {
	return s.comesBack(p, to, true)
}

func (s *Entities) comesBack(p *Player, to Place, lost bool) (Place, bool) {
	here := func() bool { return s.byBody[p.ID] == p } // until a listener kicks it
	if !p.Dead() || p.returns || !here() {
		return to, false
	}
	p.returns = true
	defer func() { p.returns = false }()
	wish := to
	if s.env.Listener.Respawning(p, &to, lost); to.Level == nil {
		to = wish
	}
	if lost && here() {
		s.SetHome(p, nil, HomeIsGone)
	}
	if !p.Dead() || !here() {
		return to, false
	}
	if alive(p.Entity) {
		s.exit(p.Entity, entity.Killed)
	}
	s.StopUsing(p)
	p.Food, p.pauses, p.cushion, p.Blown, p.sway = fed, nil, nil, nil, sway{}
	if !p.keepsLevels {
		p.Score, p.XP = 0, Experience{Seed: p.XP.Seed, Level: max(p.legacy.Level, 0), Total: max(p.legacy.Total, 0)}
		p.SetInt(s.known.score, 0)
		if p.legacy.Points > 0 {
			s.AddExperience(p, p.legacy.Points)
		}
	}
	p.legacy = Legacy{}
	s.ClearEffects(p.Entity, ByDeath)
	p.unmodifyAll()
	p.reach(s)
	p.Living = Living{Attributes: p.Attributes, listed: p.listed, life: p.life + 1, Air: fullAir, Fire: -playerFirePause, Invulnerable: p.Invulnerable}
	p.Age, p.level, p.orbPause = 0, 0, 0
	p.Replace(s.known.flags, int8(0))
	p.SetFlag(s.known.flags, flagInvisible, p.Mode == Spectator)
	p.SetInt(s.known.air, fullAir)
	p.SetInt(s.known.arrows, 0)
	s.setPose(p.Entity, s.known.standing)
	s.SetHealth(p.Entity, float32(p.Value(s.known.maxHealth)))
	s.SetAbsorption(p.Entity, 0)
	edit(p.Entity, func(b *entity.Body) { b.Vel, b.OnGround = geom.Vec3{}, false })
	s.setPlace(p.Entity, to.Pos, to.Rot)
	s.Refresh(p)
	if !here() {
		return to, false
	}
	s.enter(p.Entity, to.Level)
	p.wear(s)
	return to, true
}

// SetHome lets a player come back somewhere else after its death, or at the spawn of the world without a place. It returns false when a listener objects.
func (s *Entities) SetHome(p *Player, h *Home, why Homecoming) bool {
	x := Homing{To: h, Why: why, Tells: h != nil && (why == HomeByBed || why == HomeByAnchor) && (p.Home == nil || p.Home.Spot != h.Spot)}
	if x.Tells {
		note := translate("block.minecraft.set_spawn")
		x.Note = &note
	}
	changes := h != nil && (p.Home == nil || *h != *p.Home) || h == nil && p.Home != nil
	if (changes || why == HomeByBed || why == HomeByCommand || why == HomeByPlugin) && !s.env.Listener.Homing(p, &x) { // those are told each time, as on Paper
		return false
	}
	if p.Home = x.To; x.Tells && x.Note != nil {
		p.Tell(*x.Note, false)
	}
	return true
}

// Tell shows a message to a player, above its hotbar or in the chat.
func (p *Player) Tell(m text.Text, above bool) { p.send(&out.SystemChat{Text: m, ActionBar: above}) }

func translate(name string, with ...text.Text) text.Text {
	c := nbt.NewCompound().Put("translate", name)
	if len(with) == 0 {
		return text.Text{Value: c}
	}
	list := nbt.NewList(nbt.CompoundKind)
	for _, t := range with {
		part, ok := t.Value.(*nbt.Compound)
		if !ok {
			plain, _ := t.Value.(string)
			part = nbt.NewCompound().Put("text", plain)
		}
		list.Append(part)
	}
	return text.Text{Value: c.Put("with", list)}
}

// NameOf returns how messages call an entity.
func (s *Entities) NameOf(e *entity.Entity) text.Text {
	if p, ok := e.Logic.(*Player); ok {
		return p.clickable(nbt.NewCompound().Put("text", p.Name))
	}
	if name, ok := e.Meta[s.known.customName].(*text.Text); ok && name != nil {
		return *name
	}
	return s.TypeName(e)
}

// clickable lets a name show more under the mouse and start a whisper when it is clicked.
func (p *Player) clickable(name *nbt.Compound) text.Text {
	about := nbt.NewCompound().Put("action", "show_entity").Put("id", "minecraft:player").Put("uuid", uuidInts(p.UUID)).Put("name", p.Name)
	tell := nbt.NewCompound().Put("action", "suggest_command").Put("command", "/tell "+p.Name+" ")
	return text.Text{Value: name.Put("insertion", p.Name).Put("hover_event", about).Put("click_event", tell)}
}

// Titled is what messages call somebody, with what its team adds to the name.
func (s *Entities) Titled(e *entity.Entity) text.Text {
	name := s.NameOf(e)
	shown := name
	if p, ok := e.Logic.(*Player); ok {
		if s.env.Title == nil {
			return name
		}
		shown = s.env.Title(e, text.Plain(p.Name))
		c, ok := shown.Value.(*nbt.Compound)
		if !ok {
			c = nbt.NewCompound().Put("text", shown.Value)
		}
		return p.clickable(c)
	}
	if s.env.Title != nil {
		shown = s.env.Title(e, name)
	}
	return s.pointed(e, shown, name)
}

// TypeName is what a being is called that has no name of its own.
func (s *Entities) TypeName(e *entity.Entity) text.Text {
	name := "entity." + dotted(string(s.Types.Info(e.Type).Key))
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(*Villager); ok {
			_, job, _ := strings.Cut(string(s.data.Reg[professions].Key(x.Job)), ":")
			name += "." + job
		}
	}
	if x, ok := e.Logic.(interface{ Falls() registry.State }); ok {
		return translate(name+"_type", translate("block."+dotted(string(s.data.BlockOf(x.Falls()).Key))))
	}
	return translate(name)
}

// dotted turns "minecraft:zombie" into the form language files use.
func dotted(name string) string {
	b := []byte(name)
	for i, c := range b {
		if c == ':' || c == '/' {
			b[i] = '.'
		}
	}
	return string(b)
}

// lastBlow is what a message names as the reason of a death. A plugin may have ended a life without any, after a fight.
func (s *Entities) lastBlow(e *entity.Entity, l *Living, src Source) Source {
	pains, _, _ := l.Fight(e)
	if len(pains) == 0 || src.By != nil || src.Type != s.Damage(anything).Type {
		return src
	}
	last, ents := pains[len(pains)-1], s.roomOf(e).ents
	by, direct := ents.ByID(last.By), ents.ByID(last.Direct)
	if last.By != 0 && by == nil {
		return src
	}
	return Source{Type: last.Type, By: by, Direct: direct, At: last.At}
}

const mostSpawnTries = 1024

// FindSpawn looks for a free spot under the sky around a block. Chunks that are not loaded are left out. Without any
// free spot the player stands on top of whatever is at the block itself.
func (s *Entities) FindSpawn(l *tick.Level, around geom.BlockPos) geom.Vec3 {
	r := s.rooms[l.Index]
	size, _ := s.Types.Size(s.known.player, s.known.standing, false)
	if l.Dim.SkyLight {
		radius := min(max(s.env.Rules.Rule(l, "minecraft:respawn_radius"), 0), 1<<10)
		side := int64(2*radius + 1)
		spots, tries := side*side, min(side*side, mostSpawnTries)
		// A step without a common divisor visits every spot once.
		step := int64(17)
		if spots <= 16 || spots%step == 0 {
			step = max(spots-1, 1)
		}
		for i, at := int64(0), s.rand.Int64N(spots); i < tries; i, at = i+1, (at+step)%spots {
			x, z := around.X+int32(at%side)-radius, around.Z+int32(at/side)-radius
			if p, ok := s.surface(r, x, z, size); ok {
				return p
			}
		}
	}
	return s.SpawnAt(l, around)
}

// SpawnAt is the place of a player exactly at a block: on top of whatever is in the way there, or on the ground below it.
func (s *Entities) SpawnAt(l *tick.Level, block geom.BlockPos) geom.Vec3 {
	r := s.rooms[l.Index]
	size, _ := s.Types.Size(s.known.player, s.known.standing, false)
	at := middle(block)
	free := func(p geom.Vec3) bool { return r.space.Free(size.At(p), entity.Stance{}) && !s.wetAt(l.Blocks, p) }
	top := float64(l.Dim.MinY + l.Dim.Height())
	for !free(at) && at.Y < top {
		at.Y++
	}
	for at.Y > float64(l.Dim.MinY) && free(geom.Vec3{X: at.X, Y: at.Y - 1, Z: at.Z}) {
		at.Y--
	}
	return at
}

func middle(p geom.BlockPos) geom.Vec3 { return p.Foot() }

func (s *Entities) wetAt(b world.Blocks, p geom.Vec3) bool {
	state, _ := b.Get(blockAt(p))
	return s.data.Fluids[s.data.States[state].Fluid].Amount > 0
}

// surface returns where a player stands in a column when that is on dry solid ground.
func (s *Entities) surface(r *room, x, z int32, size entity.Size) (geom.Vec3, bool) {
	c := r.Blocks.Column(geom.ChunkPos{X: x >> 4, Z: z >> 4})
	if c == nil || c.Status != world.Full {
		return geom.Vec3{}, false
	}
	p := geom.BlockPos{X: x, Y: c.Height(world.MotionBlocking, x, z), Z: z}
	state, _ := r.Blocks.Get(geom.BlockPos{X: x, Y: p.Y - 1, Z: z})
	if p.Y <= r.Dim.MinY || s.data.Fluids[s.data.States[state].Fluid].Amount > 0 || s.data.States[state].Sturdy>>(3*uint(geom.Up))&1 == 0 {
		return geom.Vec3{}, false
	}
	at := middle(p)
	return at, r.space.Free(size.At(at), entity.Stance{})
}

func uuidInts(u entity.UUID) []int32 { return u.Ints() }
