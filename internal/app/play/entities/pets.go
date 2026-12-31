package entities

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// pets adds the beings that belong to somebody or trust somebody: wolves, cats, ocelots and foxes.
func pets() batch {
	f := &petFinds{}
	kinds := map[string]*species{"Wolf": newWolf(f), "Cat": newCat(f), "Ocelot": newOcelot(f), "Fox": newFox(f)}
	return batch{kinds: kinds, learns: func(s *Entities) {
		f.fill(s)
		kinds["Ocelot"].gentle = s.has("minecraft:sulfur_cube")
	}}
}

const (
	petRed      = 14   // color of a new collar
	petLastMeal = 4671 // last version in which the last piece of a stack heals as one point of nutrition
	petTrouble  = 12.0 // blocks to an owner who has just been hurt
	petStrayAge = 2400 // ticks until one that belongs to nobody may go away
)

// petFinds is what pets look for and how they sound in one version of the game.
type petFinds struct {
	wolfPrey, bones, catPrey, ocelotPrey, foxPrey, foxFish []registry.ID // types
	llamas, foxFears, foxSpares, foxCreeps, cubes          []registry.ID
	turtle, maxHealth                                      registry.ID
	foxAims                                                int32            // ticks that foxes crouch before they jump
	perches, berries, drifts                               []registry.State // where cats sit, what foxes pick, and snow
	flags, foxFlags, horses, strength                      entity.Slot      // of pets, foxes, horses and llamas

	wolfVoices, catVoices map[key.Key]petVoice
}

// petVoice are the sounds of one variant. young is nil when little ones have the same, only higher.
type petVoice struct{ grown, young map[string]key.Key }

func (f *petFinds) fill(s *Entities) {
	of := func(classes ...string) []registry.ID {
		return s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return slices.ContainsFunc(classes, x.Is) })
	}
	f.wolfPrey, f.bones = of("Sheep", "Rabbit", "Fox", "Turtle"), of("AbstractSkeleton")
	f.catPrey, f.ocelotPrey = of("Rabbit", "Turtle"), of("Chicken", "Turtle")
	f.foxPrey, f.foxFish = of("Chicken", "Rabbit", "Turtle"), of("Cod", "Salmon", "TropicalFish")
	f.foxCreeps = of("Chicken", "Rabbit")
	f.llamas, f.foxFears = of("Llama"), of("Wolf", "PolarBear")
	f.foxSpares = of("Dolphin", "Goat", "IronGolem", "Bee", "Rabbit", "Slime", "MagmaCube", "Hoglin", "Zoglin")
	if _, known := s.data.TagsOf(damageTypes)["minecraft:no_wolf_retaliation"]; known {
		f.cubes = []registry.ID{s.Types.ID("minecraft:sulfur_cube")}
	}
	f.turtle, f.maxHealth = s.Types.ID("minecraft:turtle"), s.known.maxHealth
	f.perches, f.berries = s.catSeats(), s.foxBerries()
	if f.foxAims = foxAimed; s.data.Version.Protocol >= foxesWait {
		f.foxAims = foxAims
	}
	f.drifts = s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Class == "SnowLayerBlock" })
	f.flags, f.horses = s.Types.Slot("TamableAnimal", "DATA_FLAGS_ID"), s.Types.Slot("AbstractHorse", "DATA_ID_FLAGS")
	f.strength, f.foxFlags = s.Types.Slot("Llama", "DATA_STRENGTH_ID"), s.Types.Slot("Fox", "DATA_FLAGS_ID")
	f.wolfVoices, f.catVoices = s.petVoices("wolf"), s.petVoices("cat")
}

// petVoices reads the sounds of all variants. Under "" is how those sound that have none.
func (s *Entities) petVoices(species string) map[key.Key]petVoice {
	list := func(c *nbt.Compound) map[string]key.Key {
		m := map[string]key.Key{}
		for name, v := range c.All() {
			if kind, ok := strings.CutSuffix(name, "_sound"); ok {
				m[kind], _ = soundOf(v)
			}
		}
		return m
	}
	usual := map[string]key.Key{}
	for _, kind := range [...]string{"ambient", "hurt", "death", "growl", "pant", "whine", "stray_ambient", "purr", "purreow", "hiss", "beg_for_food", "eat"} {
		usual[kind] = key.Key("minecraft:entity." + species + "." + kind)
	}
	all := map[key.Key]petVoice{"": {grown: usual}}
	r := s.data.Reg[key.Key("minecraft:"+species+"_sound_variant")]
	if r == nil {
		return all
	}
	for i, c := range r.Values {
		if c == nil {
			continue
		}
		v := petVoice{grown: list(c)}
		if grown, ok := c.Compound("adult_sounds"); ok {
			v.grown = list(grown)
		}
		if young, ok := c.Compound("baby_sounds"); ok {
			v.young = list(young)
		}
		all[r.Keys[i]] = v
	}
	if v, ok := all["minecraft:classic"]; ok {
		all[""] = v
	}
	return all
}

func petVoiceOf(e *entity.Entity, all map[key.Key]petVoice) petVoice {
	name, _ := e.Extra.String("sound_variant")
	if v, ok := all[canonical(name)]; ok {
		return v
	}
	return all[""]
}

func (v *petVoice) of(m *Mob, sound string) key.Key {
	if m.Baby() && v.young != nil {
		return v.young[sound]
	}
	return v.grown[sound]
}

// Pet is what wolves and cats have in common. Natures embed it first.
type Pet struct {
	Tame
	Collar uint8 // index into the dye colors

	finds *petFinds
	down  bool // shows that it sits as it was told
	voice petVoice
}

// petOwn is a Nature with a Pet in it.
type petOwn interface{ own() *Pet }

func (x *Pet) own() *Pet { return x }

func petOf(m *Mob) *Pet { return m.Nature.(petOwn).own() }

func (x *Pet) load(c *nbt.Compound) {
	x.Tame.load(c)
	x.down, x.Collar = x.Sits, uint8(number(c, "CollarColor", petRed))&woolBits
}

func (x *Pet) save(c *nbt.Compound) {
	x.Tame.save(c)
	c.Put("CollarColor", int8(x.Collar))
}

// show makes a pet look as if it sits when it does so because of an order, or by itself.
func (x *Pet) show(s *Entities, e *entity.Entity, byItself bool) {
	x.Tame.show(s, e)
	x.looks(s, e, x.down || byItself)
}

// mourn is called when a pet has died. It tells its owner.
func (x *Pet) mourn(s *Entities, e *entity.Entity) { x.mourned(s, e) }

// suffers remembers what killed a pet, and lets the armor fall that nobody has said more about.
func (x *Pet) suffers(e *entity.Entity, m *Mob, h *Hit) {
	if x.remembers(m, h); m.Dead() && m.Gear[BodyArmor].Count > 0 {
		SetDropChance(e, BodyArmor, alwaysDropped)
	}
}

// --- goals of pets ------------------------------------------------------------------------------------------------------

// petWhen lets a goal begin and go on only while something is so.
func petWhen(g goal, so func(*thought) bool) goal {
	begin, stay := g.begin, g.stay
	g.begin = func(t *thought) bool { return so(t) && begin(t) }
	g.stay = func(t *thought) bool { return so(t) && stay(t) }
	return g
}

func petStray(t *thought) bool { return !petOf(t.m).owned() }

// petSits is sits that shows itself. A pet does not sit down while whoever has just hurt its owner is alive.
func petSits(rank int8) goal {
	g := sits(rank)
	told := g.begin
	g.begin = func(t *thought) bool {
		if !told(t) || petAlarmed(t) {
			return false
		}
		t.plan(deed{do: petPoses, n: 1})
		return true
	}
	g.end = func(t *thought) {
		if x := petOf(t.m); x.down && (t.e.Age >= t.m.seated || !x.barred(t)) {
			t.plan(deed{do: petPoses})
		}
	}
	return g
}

func petAlarmed(t *thought) bool {
	o := t.master()
	if o == nil || between(o.Body.Pos, t.b.Pos) > petTrouble*petTrouble {
		return false
	}
	l := LivingOf(o)
	if l == nil || l.attacker == 0 || o.Age-l.blamedAt >= blameTicks {
		return false
	}
	_, by := t.mob(l.attacker)
	return by != nil
}

func petPoses(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	switch x, down := petOf(m), d.n > 0; {
	case x.down == down:
	case !down:
		asksToRise(s, e, m, d)
	default:
		may := x.shown&sitting != 0 || s.env.Listener.Sitting(e, true)
		if m = e.Logic.(*Mob); may && alive(e) { // which may have been rewritten
			petOf(m).down = true
			m.Nature.show(s, e)
		}
	}
}

func (x *Pet) barred(*thought) bool { return x.down && (x.Sits || x.alone) }

// rises lets a pet stand. One that is told to sit does so again once it is calm.
func (x *Pet) rises() { x.down = false }

// stays makes a pet that may not get up sit as if it was told to, so that its owner can call it.
func (x *Pet) stays() { x.Sits, x.down = x.Sits || !x.alone, true }

func (x *Pet) takesOver(_ *Entities, was nature) {
	if old, ok := was.(petOwn); ok && x.resumes(&old.own().Tame) {
		x.down = old.own().down
	}
}

// petCalm reports whether nothing keeps a pet from sitting where it is.
func petCalm(t *thought) bool {
	return t.b.OnGround && t.m.fluids.Water <= 0 && t.m.Fire <= 0 && t.e.Age >= t.m.scared
}

// petStaysDown is keepsSeat for those that get up when nobody tells them to sit any more.
func petStaysDown() goal {
	g := keepsSeat(petCalm)
	g.end = func(t *thought) {
		if x := petOf(t.m); x.down && !x.Sits && !x.alone {
			t.plan(deed{do: petPoses})
		}
	}
	return g
}

// petFollows is follows for those that no lead holds.
func petFollows(rank int8, pace, near, far float64) goal {
	return petWhen(follows(rank, pace, near, far), func(t *thought) bool { return t.w.room.leads[t.e.ID] == nil })
}

// petPanics is panics for those that would rather be with their owner when that is far away.
func petPanics(rank int8, pace float64) goal {
	g := panics(rank, pace)
	g.run = func(t *thought) {
		if o := t.leader(); o != nil && !petNear(o.Body.Pos, t.b.Pos, teleportsFrom) && t.w.room.leads[t.e.ID] == nil {
			t.rejoins(o)
		}
	}
	return g
}

// petShuns is shuns for some types and only those of them that it fears.
func petShuns(rank int8, reach, slow, fast float64, kinds *[]registry.ID, fears func(t *thought, o *entity.Entity) bool) goal {
	return goal{name: "avoid_entity", rank: rank, uses: walks, begin: func(t *thought) bool {
		if !t.w.room.has(*kinds) {
			return false
		}
		var o *entity.Entity
		most, set := math.Inf(1), entity.KindsOf(*kinds)
		t.w.room.ents.AroundOf(&set, entity.Grow(t.e.Body.Box(), reach, 4, reach), func(x *entity.Entity) bool {
			m, ok := x.Logic.(*Mob)
			if d := between(x.Body.Pos, t.e.Body.Pos); ok && d < most && x != t.e && !m.Dead() && fears(t, x) && t.sees(x) {
				o, most = x, d
			}
			return true
		})
		if o == nil || !t.mayLook() {
			return false
		}
		from := o.Body.Pos
		to, ok := t.place(16, 7, &from)
		if !ok || between(to, from) < between(t.b.Pos, from) {
			return false
		}
		t.m.mind.feared = o.ID
		return t.leave(to, slow)
	}, stay: walking, run: func(t *thought) {
		t.m.mind.pace = slow
		if o := t.w.room.ents.ByID(t.m.mind.feared); o != nil && between(o.Body.Pos, t.b.Pos) < 49 {
			t.m.mind.pace = fast
		}
	}, end: halts}
}

// petHeeds takes over what somebody else has set in the flags of a pet since they were shown, and notices when its owner is gone.
func petHeeds(t *thought) {
	x := petOf(t.m)
	if t.e.Flag(x.finds.flags, sitting) != (x.shown&sitting != 0) {
		t.plan(deed{do: petAdopts})
		return
	}
	x.minds(t)
}

func petAdopts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := petOf(m)
	if now := e.Flag(x.finds.flags, sitting); now != (x.shown&sitting != 0) {
		x.Sits, x.down = now, now
	}
	m.Nature.show(s, e)
}

// petStrays lets a being go away for good that belongs to nobody and that no player is close to.
func petStrays(t *thought) {
	m := t.m
	if t.e.Age < petStrayAge || (t.e.Age+int32(t.e.ID))%watchEvery != 0 || m.remains(t.e) || t.tied() {
		return
	}
	if p, far := t.nearest(); p != nil && (t.forsaken(p, far) || m.mind.idle > boredAfter && m.mind.dice.below(vanishOdds) == 0) {
		t.dst = append(t.dst, removeLater(t.e.ID, Despawned))
	}
}

// petBabies reports whether a turtle is a small one on land. Others always fit.
func (f *petFinds) petBabies(t *thought, o *entity.Entity, m *Mob) bool {
	return o.Type != f.turtle || m.Baby() && !t.w.wet(blockAt(o.Body.Pos))
}

// --- what players do with pets ------------------------------------------------------------------------------------------

// petEats takes one meal from the hand of a player and gives back what is left of it, such as a bowl.
func (s *Entities) petEats(c *click) bool {
	left := s.petScraps(c.st)
	if left.Count <= 0 {
		return s.takeOne(c)
	}
	return c.p.Inventory.Get(c.slot) == c.st && s.swap(c.p, c.slot, left)
}

func (s *Entities) petScraps(st item.Stack) item.Stack {
	if c := s.compoundPart(st, remainderPart); c != nil {
		if left, err := s.env.Items.Decode(c); err == nil {
			return left
		}
	}
	return item.Stack{}
}

// petHeals feeds a pet that is not well. points is what it gets back for each point of nutrition.
func (s *Entities) petHeals(c *click, points float32) bool {
	last := c.st.Count == 1 && c.p.Mode != Creative
	if !c.m.kind.eats(c.st) || c.m.Health >= float32(c.m.Value(s.known.maxHealth)) || !s.petEats(c) {
		return false
	}
	s.munches(c.e, c.m)
	if food := s.compoundPart(c.st, foodPart); food != nil && !(last && s.data.Version.Data <= petLastMeal) {
		points *= float32(number(food, "nutrition", 0))
	}
	s.Heal(c.e, points, Eating)
	return true
}

// petFeeds makes a being look for a partner, or a baby grow.
func (s *Entities) petFeeds(c *click) bool {
	if !c.m.kind.eats(c.st) || !s.feed(c.e, c.m, c.price()) {
		return false
	}
	s.givesBack(c, s.petScraps(c.st))
	return true
}

// petDyes gives a collar another color. It returns false when the item does not do that.
func (s *Entities) petDyes(c *click, tag key.Key) bool {
	color, x := s.petDye(c.st, tag), petOf(c.m)
	if color == registry.None || uint8(color) == x.Collar {
		return false
	}
	r, wants := s.roomOf(c.e), uint8(color)
	if !s.env.Listener.Dyeing(c.e, c.p, &wants) || !s.still(r, c.e, c.m) || c.p.gone() || !s.takeOne(c) {
		return true // it does not sit down either
	}
	x.Collar = wants & woolBits
	c.m.Nature.show(s, c.e)
	if s.has("minecraft:frostbite") {
		s.play(c.e, "minecraft:item.dye.use", 1, 1, true)
	}
	return true
}

// petDye returns the color that an item gives to collars, or None.
func (s *Entities) petDye(st item.Stack, tag key.Key) registry.ID {
	if list, named := s.data.TagsOf(itemTypes)[tag]; st.Count <= 0 || named && !contains(list, st.Item) {
		return registry.None
	}
	return s.data.Items[st.Item].Dye
}

// petToggles tells a pet to sit, or to get up. Before 26.4 the arm does not move with a dye in the hand.
func (s *Entities) petToggles(c *click, tag key.Key) (done, swings bool) {
	x := petOf(c.m)
	if c.Off || x.Owner != c.p.UUID {
		return c.m.kind.eats(c.st), false
	}
	x.Sits, c.m.mind.target = !x.Sits, 0
	c.m.Nature.show(s, c.e)
	return true, s.petDye(c.st, tag) == registry.None || s.has("minecraft:frostbite")
}

// petBears makes a child belong to the owner of a parent, with a collar of the colors of both.
func (s *Entities) petBears(child *entity.Entity, heir, a, b *Pet) {
	m := child.Logic.(*Mob)
	x := petOf(m)
	if voices := s.breeds[child.Type]; voices != nil && len(voices.voices) > 0 {
		voice := voices.voices[s.rand.IntN(len(voices.voices))]
		if _, cat := m.Nature.(*Cat); cat {
			voice = "minecraft:classic" // whatever voices its parents have
		}
		child.Extra.Put("sound_variant", string(voice))
	}
	if x.Owner = heir.Owner; x.owned() {
		m.Stays, x.Collar = true, s.petBlends(a.Collar, b.Collar)
	}
}

// petBlends mixes two colors as a dye would, or takes one of them.
func (s *Entities) petBlends(a, b uint8) uint8 {
	names := s.data.Enums["DyeColor"]
	if max(int(a), int(b)) < len(names) {
		for _, m := range mixes {
			if m[0] == names[a] && m[1] == names[b] || m[0] == names[b] && m[1] == names[a] {
				return uint8(max(slices.Index(names, m[2]), 0))
			}
		}
	}
	if s.rand.IntN(2) == 0 {
		return b
	}
	return a
}

// petNear reports whether a place is within some blocks.
func petNear(a, b geom.Vec3, reach float64) bool { return between(a, b) <= reach*reach }
