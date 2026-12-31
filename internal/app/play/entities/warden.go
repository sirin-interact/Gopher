package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	wardenEmerging  = 134 // ticks
	wardenDigging   = 100
	wardenRoaring   = 85
	wardenSniffing  = 84
	wardenCalm      = 60 * perSecond // ticks without noticing anybody until it digs itself in
	wardenSniffGap  = 5 * perSecond  // ticks until the next sniff: up to twice as many from the start of one, so many when it was of use
	wardenRoarsLate = 26             // ticks until one hears a roar that one sees
	wardenPause     = 19             // ticks between two blows
	wardenShield    = 5 * perSecond  // ticks for which a blow takes a shield away
	wardenClose     = 5.0            // blocks from which who attacks it hears no roar
	wardenFollows   = 0.7            // pace on the way to a vibration
	wardenLow       = 1.0            // blocks that are out of the ground while it digs
	wardenSmellSide = 6.0            // blocks
	wardenSmellUp   = 20.0

	wardenDark       = 120  // ticks between two times
	wardenDarkens    = 20.0 // blocks
	wardenVoice      = float32(4)
	wardenEmergeLoud = float32(5)
	wardenDigLoud    = float32(5)
	wardenRoarLoud   = float32(3)
	wardenSniffLoud  = float32(3.75)
	wardenBlowLoud   = float32(10)
	wardenHeedLoud   = float32(10)
)

// What keeps a warden busy, and the pose that shows it.
const (
	wardenEmerges = iota
	wardenDigs
	wardenRoars
	wardenSniffs
)

var wardenPoses = [...]string{wardenEmerges: "emerging", wardenDigs: "digging", wardenRoars: "roaring", wardenSniffs: "sniffing"}

// Warden is what a warden knows of those around it.
type Warden struct {
	Grudges []wardenGrudge // by UUID
	unread  []*nbt.Compound

	busy    [len(wardenPoses)]int32 // ticks left
	calm    int32                   // ticks until it digs itself in
	sniffed int32                   // ticks until it sniffs again
	booms   int32                   // ticks until its next sonic boom
	charged int32                   // its age when that began
	hunted  entity.ID               // target that it has taken up
	roared  entity.ID               // at whom last
	place   geom.Vec3               // of the last sign of somebody
	curious bool                    // about that place

	heard, coming vibration
	dulled        int32     // ticks in which it feels no other
	shooter       entity.ID // of the last projectile
	recent        int32     // ticks in which another one of theirs counts in full
}

// What a warden remembers in the files of the game.
const (
	wardenDigsAgain   = "minecraft:dig_cooldown"
	wardenSniffsAgain = "minecraft:sniff_cooldown"
)

func (x *Warden) load(s *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.loadAnger(c)
	x.loadVibration(s, c)
	x.sniffed = number(farmMemory(c, wardenSniffsAgain), "ttl", 0)
	for name := range c.All() {
		if name != "id" && name != "Pos" && name != "Rotation" { // one that comes with anything else digs itself in, unless it remembers not to
			x.calm = number(farmMemory(c, wardenDigsAgain), "ttl", 0)
			break
		}
	}
}

func (x *Warden) save(s *Entities, c *nbt.Compound) {
	x.saveAnger(c)
	x.saveVibration(s, c)
	for _, one := range [...]struct {
		name string
		left int32
	}{{wardenDigsAgain, x.calm}, {wardenSniffsAgain, x.sniffed}} {
		var v *nbt.Compound
		if one.left > 0 {
			v = nbt.NewCompound().Put("value", nbt.NewCompound()).Put("ttl", int64(one.left))
		}
		farmRemembers(c, one.name, v)
	}
}

func (x *Warden) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Warden", "CLIENT_ANGER_LEVEL", x.top())
}

func newWarden() *species {
	rises := func(_ *thought, x *Warden) bool { return x.busy[wardenEmerges] > 0 }
	k := &species{
		hunts: []goal{wardenHates(1)},
		goals: []goal{
			staysAfloat(0),
			wardenBusy{what: wardenEmerges, lasts: wardenEmerging, sound: "emerge", loud: wardenEmergeLoud, when: rises}.goal(0),
			wardenBusy{what: wardenDigs, lasts: wardenDigging, sound: "dig", loud: wardenDigLoud, when: wardenRetires, done: wardenLeaves}.goal(0),
			wardenBusy{what: wardenRoars, lasts: wardenRoaring, sound: "roar", loud: wardenRoarLoud, late: wardenRoarsLate, when: wardenWarns, done: wardenRaves}.goal(1),
			wardenBooms(2),
			fightsWith(3, 1.2, nil, fighting{pause: wardenPause, hit: wardenStrikes}),
			wardenBusy{what: wardenSniffs, lasts: wardenSniffing, sound: "sniff", loud: wardenSniffLoud, when: wardenSeeks, done: wardenSmells}.goal(4),
			wardenListens(5), stroll(6, 0.5),
		},
		costs: path.Plain, act: wardenLives, voice: "warden", calls: 80, worth: 5, prowls: true,
		nature: func() nature { return &Warden{calm: wardenCalm} },
	}
	for _, kind := range [...]path.Kind{path.Fire, path.Thorns, path.Snow, path.Lava, path.NearFire, path.NearThorns} {
		k.costs[kind] = 0
	}
	k.spares = func(t *thought, o *entity.Entity) bool { return o.Type == t.e.Type }
	k.loner = true
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		if x := m.Nature.(*Warden); b.why == Naturally { // a shrieker has called it
			x.busy[wardenEmerges] = wardenEmerging
			s.wardenPoses(e, x)
		}
	}
	k.stays = func(*Mob) bool { return true } // until it digs itself in
	k.wards = func(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
		return m.Nature.(*Warden).buried() && !s.hurtOf(h.Type).ignoresInvulnerable
	}
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		if h.By != nil {
			s.wardenAngers(e, m, h.By, wardenHurt)
		}
	}
	k.sound = func(m *Mob, sound string) (key.Key, float32, float32) {
		if x := m.Nature.(*Warden); sound == "ambient" {
			switch top := x.top(); {
			case x.pose() != "standing":
				return "", 0, 0
			case top >= wardenAngry:
				sound = "angry"
			case top >= wardenAgitated:
				sound = "agitated"
			}
		}
		return key.Key("minecraft:entity.warden." + sound), wardenVoice, 1
	}
	return k
}

func (x *Warden) pose() string {
	for i, left := range x.busy {
		if left > 0 {
			return wardenPoses[i]
		}
	}
	return "standing"
}

// buried reports whether a warden is partly in the ground.
func (x *Warden) buried() bool { return x.busy[wardenEmerges] > 0 || x.busy[wardenDigs] > 0 }

// wardenBusy is something that a warden does for some ticks without anything else.
type wardenBusy struct {
	what  int
	lasts int32
	sound string
	loud  float32
	late  int32 // ticks until one hears it
	when  func(*thought, *Warden) bool
	done  func(s *Entities, e *entity.Entity, m *Mob, d *deed) // may be nil
}

func (w wardenBusy) goal(rank int8) goal {
	sound := key.Key("minecraft:entity.warden." + w.sound)
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		if !w.when(t, x) {
			return false
		}
		t.halt()
		x.busy[w.what] = w.lasts
		if w.late == 0 {
			t.plan(deed{do: wardenSounds, name: sound, n: w.loud})
		}
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Warden).busy[w.what] > 0 }, run: func(t *thought) {
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, 30)
		}
		switch left := t.m.Nature.(*Warden).busy[w.what]; {
		case left == 1 && w.done != nil:
			t.plan(deed{do: w.done, other: t.m.mind.target})
		case w.late > 0 && left == w.lasts-w.late:
			t.plan(deed{do: wardenSounds, name: sound, n: w.loud})
		}
	}, end: func(t *thought) { t.m.Nature.(*Warden).busy[w.what] = 0 }}
}

func wardenSounds(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, d.n, 1, true) }

func wardenPosed(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	if m.mind.target == 0 {
		x.busy[wardenRoars] = 0 // somebody has just objected to whom it roars at
	}
	s.wardenPoses(e, x)
}

// wardenPoses shows what a warden does. In the ground it is not as high.
func (s *Entities) wardenPoses(e *entity.Entity, x *Warden) {
	if s.poses(e, e.Logic.(*Mob), s.Types.Pose(x.pose())); x.buried() {
		edit(e, func(b *entity.Body) { b.Size.Height = wardenLow })
	}
}

// wardenRetires reports whether a warden digs itself in. Where it swims it just goes.
func wardenRetires(t *thought, x *Warden) bool {
	if x.calm > 0 || t.deepRemains() || t.prey() != nil {
		return false
	}
	if swimming(t) {
		t.plan(deed{do: wardenLeaves})
		return false
	}
	return t.b.OnGround
}

func wardenLeaves(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.exitAs(e, entity.Discarded, Despawned)
}

// wardenWarns reports whether a warden roars at a new target. It has no time for that when somebody attacks it from close by.
func wardenWarns(t *thought, x *Warden) bool {
	o := t.prey()
	if o == nil || x.roared == o.ID {
		return false
	}
	x.roared = o.ID
	return t.m.attacker != o.ID || t.e.Age-t.m.blamedAt > blameTicks || between(o.Body.Pos, t.b.Pos) > wardenClose*wardenClose
}

func wardenRaves(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	d.n = wardenRoared
	m.Nature.(*Warden).booms = sonicWait
	wardenAngered(s, e, m, d)
}

// wardenSeeks reports whether a warden sniffs. It does that only while somebody is near.
func wardenSeeks(t *thought, x *Warden) bool {
	if x.sniffed > 0 || t.prey() != nil || !t.b.OnGround || (t.e.Age+int32(t.e.ID))%perSecond != 0 || t.w.room.wardenNearest(t.e) == nil {
		return false
	}
	x.sniffed = wardenSniffGap + t.m.mind.dice.below(wardenSniffGap+1)
	return true
}

// wardenSmells takes a warden to the closest being, and makes it angry when that is very close.
func wardenSmells(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	o := s.roomOf(e).wardenNearest(e)
	if o == nil {
		return
	}
	x := m.Nature.(*Warden)
	x.place, x.curious, x.sniffed, x.calm = o.Body.Pos, true, wardenSniffGap, wardenCalm
	if math.Hypot(o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z) <= wardenSmellSide && math.Abs(o.Body.Pos.Y-e.Body.Pos.Y) <= wardenSmellUp {
		s.wardenAngers(e, m, o, wardenNoticed)
		s.wardenHeeds(e, x)
	}
}

// wardenHeeds lets others hear that a warden has noticed something.
func (s *Entities) wardenHeeds(e *entity.Entity, x *Warden) {
	name := key.Key("minecraft:entity.warden.listening")
	if x.top() >= wardenAgitated {
		name = "minecraft:entity.warden.listening_angry"
	}
	s.play(e, name, wardenHeedLoud, s.voice(), true)
}

// wardenListens takes a warden to where it has noticed somebody.
func wardenListens(rank int8) goal {
	goes := func(t *thought, x *Warden) bool {
		if !x.curious || !t.b.OnGround && !swimming(t) || !t.mayLook() {
			return false
		}
		x.curious = false
		return t.leave(x.place, wardenFollows)
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		return t.prey() == nil && goes(t, t.m.Nature.(*Warden))
	}, stay: walking, run: func(t *thought) {
		x := t.m.Nature.(*Warden)
		goes(t, x)
		t.lookAt(x.place, headTurn)
	}, end: halts}
}

// wardenStrikes is a blow that also takes the shield away it is caught with.
func wardenStrikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Warden)
	x.booms = sonicPause
	s.emit(e, "START_ATTACKING")
	s.play(e, "minecraft:entity.warden.attack_impact", wardenBlowLoud, s.voice(), true)
	p, _ := s.playerOf(s.roomOf(e).ents.ByID(d.other))
	if p == nil || !p.Blocking() {
		strikes(s, e, m, d)
		return
	}
	shield := p.using.st
	p.lastHurt = max(p.lastHurt, math.SmallestNonzeroFloat32) // it is 0 only after a shield has caught something
	if strikes(s, e, m, d); alive(p.Entity) && p.lastHurt == 0 {
		s.SetCooldown(p, s.groupOf(shield), wardenShield)
		s.StopUsing(p)
		s.play(p.Entity, "minecraft:item.shield.break", 0.8, 0.8+s.rand.Float32()*0.4, true)
	}
}

// wardenLives is what goes on in a warden whatever it does.
func wardenLives(t *thought) {
	x := t.m.Nature.(*Warden)
	if x.calm--; t.prey() != nil {
		x.calm = wardenCalm
	} else {
		x.roared, x.hunted, x.busy[wardenRoars] = 0, 0, 0
	}
	x.booms, x.dulled, x.recent = x.booms-1, x.dulled-1, x.recent-1
	if x.sniffed--; x.coming.on {
		if x.coming.ticks--; x.coming.ticks <= 0 {
			t.plan(deed{do: vibrated})
		}
	}
	if t.b.Pose != t.w.s.Types.Pose(x.pose()) {
		t.plan(deed{do: wardenPosed})
	}
	for i := range x.busy {
		x.busy[i] = max(x.busy[i]-1, 0)
	}
	beat := t.e.Age + int32(t.e.ID)
	if beat%perSecond == 0 {
		if len(x.Grudges) > 0 {
			t.plan(deed{do: wardenCools})
		}
		if !x.buried() {
			t.w.room.ents.Around(t.b.Box(), func(o *entity.Entity) bool {
				if o != t.e && wardenMinds(t.e, o) {
					t.plan(deed{do: wardenAngered, other: o.ID, n: wardenNoticed})
				}
				return true
			})
		}
	}
	if beat%wardenDark == 0 {
		t.plan(deed{do: wardenBlinds})
	}
	if x.heard.on {
		t.plan(deed{do: vibrates})
	}
}

// wardenBlinds lets darkness fall over the players around a warden.
func wardenBlinds(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, side := s.roomOf(e), s.team(e)
	dark := Effect{ID: s.data.ID(effectTypes, darkness), Ticks: gloomTicks}
	for _, p := range slices.Clone(r.players) {
		if s.still(r, e, m) && s.in(r, p.Entity) && wardenMinds(e, p.Entity) && between(p.Body.Pos, e.Body.Pos) <= wardenDarkens*wardenDarkens &&
			(side == "" || s.team(p.Entity) != side) {
			s.AddEffect(p.Entity, dark, ByWarden, e)
		}
	}
}

// deep adds the monsters of the deep dark and of the pale garden.
func deep() batch {
	return batch{kinds: map[string]*species{"Warden": newWarden(), "Creaking": creaking()}}
}

// deepRemains reports whether a being has a name or never vanishes by itself.
func (t *thought) deepRemains() bool {
	name, _ := t.e.Meta[t.w.s.known.customName].(*text.Text)
	return name != nil || t.m.Stays
}
