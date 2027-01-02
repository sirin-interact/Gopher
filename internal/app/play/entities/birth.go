package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Reason says why a being appears, in the words of the plugin API.
type Reason string

const (
	Naturally Reason = "NATURAL"
	Bred      Reason = "BREEDING"
	Divided   Reason = "SLIME_SPLIT"
	Hatched   Reason = "SPAWNER_EGG"
	Thrown    Reason = "EGG"
	Summoned  Reason = "COMMAND"
	Dispensed Reason = "DISPENSE_EGG"
	ByPlugin  Reason = "CUSTOM"
	FromCage  Reason = "SPAWNER"
	FromTrial Reason = "TRIAL_SPAWNER"
	ByDefault Reason = "DEFAULT"

	FromPortal    Reason = "NETHER_PORTAL"
	ByEnchantment Reason = "ENCHANTMENT"
)

// isMob reports whether a type is a being that is no player. Armor stands are none.
func (s *Entities) isMob(kind registry.ID) bool { return s.data.Entities[kind].Is("Mob") }

// newLogic gives an entity of a living type its logic, with full health.
func (s *Entities) newLogic(e *entity.Entity) *Mob {
	m := &Mob{Living: newLiving(s.data, e.Type), kind: s.kinds[e.Type], reins: reins{driven: neverDriven}}
	m.mind.dice, m.awake, m.wild = dice(s.rand.Uint64()), s.clock, true
	e.Logic = m
	_, m.eyes = s.Types.Size(e.Type, e.Body.Pose, false)
	if m.kind != nil {
		if m.kind.nature != nil {
			m.Nature = m.kind.nature()
		}
	}
	s.SetHealth(e, float32(m.Value(s.known.maxHealth)))
	s.reserve(e)
	return m
}

// reserve keeps the ids free that clients give to the parts of a dragon, which follow its own.
func (s *Entities) reserve(e *entity.Entity) {
	if s.Types.Info(e.Type).Class == "EnderDragon" {
		s.last += 8
	}
}

// newMob returns a being that is in no level yet.
func (s *Entities) newMob(kind registry.ID, at geom.Vec3) *entity.Entity {
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	e.Body.Pos = bounded(at)
	e.Body.Rot.Yaw = s.rand.Float32()*360 - 180
	e.Body.HeadYaw = e.Body.Rot.Yaw
	e.Next = e.Body
	m := s.newLogic(e)
	if x, ok := m.Nature.(*Chicken); ok {
		x.Egg = layEvery + s.rand.Int32N(layEvery)
	}
	return e
}

// welcome asks whether a new being may appear in a level. Whoever is asked can see already where it is going to be.
func (s *Entities) welcome(e *entity.Entity, l *tick.Level, why Reason) bool {
	e.Dim = l.Dim.Key
	Arrived(e, why)
	if of := s.frame; of != nil {
		if s.frame = nil; !s.env.Listener.Constructing(e, l, of) || !alive(e) {
			return false
		}
	}
	return s.env.Listener.Spawning(e, l, why) && alive(e)
}

// Built is told what the being is made of that do brings into the world, also about the places that have to be empty.
func (s *Entities) Built(of []geom.BlockPos, do func()) {
	s.frame = of
	do()
	s.frame = nil
}

// Arrived takes down how something came into the world, and where.
func Arrived(e *entity.Entity, why Reason) {
	if e.Extra != nil {
		e.Extra.Put(savedReason, string(why))
		began(e)
	}
	if m, ok := e.Logic.(*Mob); ok {
		m.wild = appears(why)
	}
}

func began(e *entity.Entity) {
	if !e.Extra.Has(savedOrigin) {
		e.Extra.Put(savedOrigin, doubles(e.Body.Pos))
	}
}

// Settled takes down what nobody has said about something that came with its chunk. Animals have appeared by themselves, unless somebody keeps them.
func (s *Entities) Settled(e *entity.Entity) {
	if e.Extra == nil {
		return
	}
	began(e)
	if m, ok := e.Logic.(*Mob); ok && !m.Stays && !e.Extra.Has(savedReason) && s.Types.Info(e.Type).Is("Animal") {
		e.Extra.Put(savedReason, string(Naturally))
	}
}

// appears reports whether somebody has come by itself. Only those fill the limits, as on Paper.
func appears(why Reason) bool { return why == Naturally || why == grownWith }

// What Paper saves about how something came into the world.
const (
	savedReason = "Paper.SpawnReason"
	savedOrigin = "Paper.Origin"
	grownWith   = "CHUNK_GEN" // the land
	savedAware  = "Bukkit.Aware"
)

// appear puts a new being into a level unless somebody objects.
func (s *Entities) appear(e *entity.Entity, l *tick.Level, why Reason) bool {
	return s.bring(nil, e, l, why)
}

// bring is appear for what a player pays for with an item.
func (s *Entities) bring(costs *price, e *entity.Entity, l *tick.Level, why Reason) bool {
	if !s.welcome(e, l, why) || l.Ents.ByID(e.ID) != nil || !costs.paid() {
		return false
	}
	s.moveIn(e)
	s.enter(e, l)
	s.landed(e)
	return alive(e)
}

// landed does what has to wait until a new being is in a level. For one that was saved there is nothing left to do.
func (s *Entities) landed(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil && m.kind.lands != nil {
		m.kind.lands(s, e, m)
	}
}

// price is the item that a player uses up for something. Nil is free.
type price struct {
	by   *Player
	slot int
	item item.Stack
}

// paid takes the item away, and is false when the player has gone or has the item no longer. It is asked when nobody can refuse any more, but before
// anybody can react to what is paid for: a listener may kill or kick the player, whose items lie around or are saved then, or put the item elsewhere.
func (x *price) paid() bool { return x == nil || !x.by.gone() && x.by.use(x.slot, x.item) }

// gone reports whether nobody is there any more who could pay.
func (p *Player) gone() bool { return p.Dead() || !alive(p.Entity) }

// Become puts what a block has turned into into a level, unless somebody objects.
func (s *Entities) Become(e *entity.Entity, l *tick.Level) bool { return s.appear(e, l, ByDefault) }

// Loosen is Become for a block that begins to fall. Before the block leaves its place somebody may object to what it becomes there. Whoever removes the entity at that
// moment takes the block along.
func (s *Entities) Loosen(e *entity.Entity, l *tick.Level, from geom.BlockPos, to registry.State, leave func()) bool {
	e.Dim = l.Dim.Key
	if !s.env.Listener.Changing(e, from, to) {
		return false
	}
	leave()
	return alive(e) && s.Become(e, l)
}

// Introduce is Enter for an entity that is new to the world. It asks whether anybody minds a being, and returns false for that.
func (s *Entities) Introduce(e *entity.Entity, l *tick.Level, why Reason) (bool, error) {
	if l.Ents.ByUUID(e.UUID) != nil {
		return false, ErrDuplicate
	}
	bolt := s.isBolt(e.Type)
	if bolt {
		cause := BoltByPlugin
		if why == Summoned {
			cause = BoltByCommand
		}
		if e.Dim = l.Dim.Key; !s.env.Listener.Flashing(e, cause) {
			return false, nil
		}
	}
	if !bolt && !s.welcome(e, l, why) || !alive(e) || l.Ents.ByID(e.ID) != nil {
		return false, nil
	}
	s.moveIn(e)
	e.Stored = false
	if err := s.Enter(e, l); err != nil {
		return true, err
	}
	return true, nil
}

// Spawn makes a new being of a type the way it would appear by itself. It returns nil when the type is none, or somebody objects.
func (s *Entities) Spawn(l *tick.Level, kind registry.ID, at geom.Vec3, why Reason) *entity.Entity {
	if kind < 0 || int(kind) >= len(s.data.Entities) || !s.isMob(kind) {
		return nil
	}
	e := s.newMob(kind, at)
	if s.finish(e, l, why); why == FromPortal && s.rooms[l.Index].set.DullLeaked {
		dull(e)
	}
	if !s.appear(e, l, why) {
		return nil
	}
	return e
}

// dull takes the will of its own away from a mob.
func dull(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.Dull = true
		e.Extra.PutBool(savedAware, false)
	}
}

const (
	sightBonus  = 0.11485 // spread of the bonus to how far a being sees
	leftHanded  = 0.05
	babyZombies = 0.05
	babySpeed   = 0.5
	mostSpawned = 3 // powers of two of the size of a new slime
)

var bonusKey, babyKey key.Key = "minecraft:random_spawn_bonus", "minecraft:baby"

// finish gives a new being everything that is up to chance.
func (s *Entities) finish(e *entity.Entity, l *tick.Level, why Reason) {
	s.finishOneOf(e, l, why, alone)
}

func (s *Entities) finishOneOf(e *entity.Entity, l *tick.Level, why Reason, lot float64) {
	m := e.Logic.(*Mob)
	if m.kind == nil || !m.kind.alike {
		m.Modify(s.known.followRange, out.Modifier{Key: bonusKey, Amount: (s.rand.Float64() - s.rand.Float64()) * sightBonus, Op: addBase}, false)
		if s.rand.Float64() < leftHanded {
			e.Extra.PutBool("LeftHanded", true)
		}
	}
	at := blockAt(e.Body.Pos)
	biome := registry.None
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		biome = c.Biome(at.X, at.Y, at.Z)
	}
	s.pickBreed(e.Type, biome, l, at, e.Extra)
	hard := s.Harshness(l, at)
	switch x := m.Nature.(type) {
	case *Sheep:
		x.Color = s.wool(biome)
	case *Slime:
		x.become(s, e, s.cubeSize(hard))
	case *SulfurCube:
		x.size, x.young = sulfurLarge, false
		x.rates(s, m)
		s.resize(e, m)
	case *Villager:
		x.settleIn(s, biome, why)
	}
	s.vary(e, m, l, biome, hard)
	if s.data.Entities[e.Type].Class == "Skeleton" {
		s.charms(m, hard)
	}
	s.born(e, m, &birth{l, biome, hard, why, lot})
	s.masks(e, m)
	s.SetHealth(e, s.firstHealth(m))
	s.present(e, m)
}

// forever is the age of babies that never grow up.
const forever = math.MinInt32

// present brings everything one can see of a being up to date.
func (s *Entities) present(e *entity.Entity, m *Mob) {
	s.dressUp(e)
	if m.Nature != nil {
		m.Nature.show(s, e)
	}
	gear := m.Gear
	m.Gear = [gearSlots]item.Stack{}
	s.dress(e, &m.Living, func(slot uint8) item.Stack { return gear[slot] })
	left, _ := e.Extra.Bool("LeftHanded")
	e.SetFlag(s.known.mobFlags, mobStill, m.Still)
	e.SetFlag(s.known.mobFlags, mobLeft, left)
}

// Bits of the flags of all mobs, and one of those of all beings.
const (
	mobStill = 1
	mobLeft  = 2
	mobAngry = 4
	usesItem = 1
)

func (s *Entities) one(name key.Key) item.Stack {
	id := s.data.ID(itemTypes, name)
	if id == registry.None {
		return item.Stack{}
	}
	return item.Stack{Item: id, Count: 1}
}

// Harshness returns how much a place favours strong monsters, from 0 to 1.
func (s *Entities) Harshness(l *tick.Level, at geom.BlockPos) float32 {
	return entity.Harshness(s.adversity(l, at))
}

// adversity is the difficulty of a place. It grows with the age of the world and the time that players spent there.
func (s *Entities) adversity(l *tick.Level, at geom.BlockPos) float32 {
	lived := int64(0)
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		lived = s.Lived(l, c)
	}
	day, moon := s.age(l)
	return entity.Adversity(s.env.Rules.Difficulty(l), day, lived, moon)
}

// age returns how old a level is and how much of the moon is visible there. In every dimension its own clock with the name of the overworld counts, which goes on also where no day and night follow it: on Paper
// new zombies of the nether and of the end are strong when this clock of theirs is late, and not when that of the overworld or that of the end is. Other dimensions always have a full moon there.
func (s *Entities) age(l *tick.Level) (day int64, moon float32) {
	if s.env.Sky == nil {
		return 0, 1
	}
	day = s.DayTime(l, Days)
	if r := s.byName[Days]; r != nil && r.Dim.Type != l.Dim.Type {
		return day, 1
	}
	return day, entity.Moon(day)
}

var tiers = [...]string{"leather", "copper", "golden", "chainmail", "iron", "diamond"}

var pieces = [...]struct {
	slot uint8
	name string
}{{Head, "helmet"}, {Chest, "chestplate"}, {Legs, "leggings"}, {Feet, "boots"}}

// armor dresses some monsters.
func (s *Entities) armor(m *Mob, l *tick.Level, harsh float32) {
	if s.rand.Float32() >= 0.15*harsh {
		return
	}
	tier := s.rand.IntN(3)
	for range 3 {
		if s.rand.Float32() < 0.1087 {
			tier++
		}
	}
	stop := float32(0.25)
	if s.env.Rules.Difficulty(l) == hard {
		stop = 0.1
	}
	for i, p := range pieces {
		if i > 0 && s.rand.Float32() < stop {
			return
		}
		if m.Gear[p.slot].Count <= 0 {
			m.Gear[p.slot] = s.one(key.Key("minecraft:" + tiers[tier] + "_" + p.name))
		}
	}
}

func (s *Entities) arm(m *Mob, l *tick.Level, harsh float32) {
	s.armor(m, l, harsh)
	odds := float32(0.01)
	if s.env.Rules.Difficulty(l) == hard {
		odds = 0.05
	}
	if s.rand.Float32() < odds {
		name := key.Key("minecraft:iron_shovel")
		switch s.rand.IntN(6) {
		case 0:
			name = "minecraft:iron_sword"
		case 1:
			name = ironSpear
		}
		m.Gear[MainHand] = s.one(name)
	}
	s.charms(m, harsh)
}

const armorMagic = 0.5 // of the armor in the hardest places

// charms enchants some of the gear of a new being.
func (s *Entities) charms(m *Mob, harsh float32) {
	m.Gear[MainHand] = forge(s, m.Gear[MainHand], harsh)
	for i := Feet; i <= Head; i++ {
		if m.Gear[i].Count > 0 && s.rand.Float32() < armorMagic*harsh {
			m.Gear[i] = s.imbue(ofMonster, m.Gear[i], harsh)
		}
	}
}

const (
	commonWool = 82
	pinkWool   = 500 // one of so many common ones
)

// flocks are the colors of new sheep in usual, warm and cold places: the common one, three with 5 of 100 and one with 3.
var flocks = [...][5]string{
	{"WHITE", "BLACK", "GRAY", "LIGHT_GRAY", "BROWN"}, {"BROWN", "GRAY", "LIGHT_GRAY", "WHITE", "BLACK"}, {"BLACK", "LIGHT_GRAY", "GRAY", "WHITE", "BROWN"},
}

func (s *Entities) wool(biome registry.ID) uint8 {
	flock := &flocks[0]
	if s.data.Tagged(biomes, "minecraft:spawns_warm_variant_farm_animals", biome) {
		flock = &flocks[1]
	} else if s.data.Tagged(biomes, "minecraft:spawns_cold_variant_farm_animals", biome) {
		flock = &flocks[2]
	}
	name := flock[0]
	switch n := s.rand.IntN(100); {
	case n < 15:
		name = flock[1+n/5]
	case n < 100-commonWool:
		name = flock[4]
	case s.rand.IntN(pinkWool) == 0:
		name = "PINK"
	}
	return uint8(max(slices.Index(s.data.Enums["DyeColor"], name), 0))
}

const (
	usualDrop  = 0.085 // chance that a worn piece is dropped
	gearPoints = 3     // most experience for one
)

// battered returns a piece of equipment as it is after the fights of its owner. One that they have used up is gone since 26.4.
func (s *Entities) battered(st item.Stack) item.Stack {
	if !s.env.Items.Damageable(st) {
		return st
	}
	most := s.env.Items.MaxDamage(st)
	left := s.rand.Int32N(1 + s.rand.Int32N(max(most-3, 1)))
	if left == 0 && s.has("minecraft:frostbite") {
		return item.Stack{}
	}
	return s.env.Items.WithDamage(st, most-left)
}

// worth returns the points that a mob is worth, with worn of them for its gear. For most animals it is drawn by lot.
func (s *Entities) worth(e *entity.Entity, m *Mob, worn int32) int32 {
	if m.kind != nil && m.kind.pays != nil {
		if own := m.kind.pays(s, m); own != usually {
			return own
		}
	}
	if x, ok := m.Nature.(*Slime); ok {
		return x.Size
	}
	if m.kind == nil || m.kind.worth <= 0 || m.Baby() && !s.Types.Info(e.Type).Is("Monster") {
		return 0
	}
	points := m.kind.worth
	if points == 1 {
		points += s.rand.Int32N(3)
	} else if m.Baby() {
		points = points * 5 / 2
	}
	return points + worn
}

// MayPay draws the points that a mob leaves when a player kills it while nothing of its gear falls that need not.
func (s *Entities) MayPay(e *entity.Entity) (points int32, ok bool) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return 0, false
	}
	worn := int32(0)
	for slot, st := range m.Gear[:BodyArmor] {
		if st.Count > 0 && (DropChance(e, uint8(slot)) <= 1 || s.env.Spells.Vanishes(st)) {
			worn += 1 + s.rand.Int32N(gearPoints)
		}
	}
	return s.worth(e, m, worn), true
}

// leave fills in what a dead being that is no player leaves behind.
func (s *Entities) leave(e *entity.Entity, m *Mob, src Source, d *Death) {
	l, info := s.Level(e), s.Types.Info(e.Type)
	byPlayer := m.ByPlayer(e)
	d.Drops = s.holdings(e, m)
	if !s.rule(l, "minecraft:mob_drops") {
		return
	}
	young := m.Baby() && !info.Is("Monster")
	table := info.Loot
	if own, ok := e.Extra.String("DeathLootTable"); ok {
		table = key.Full(own)
	}
	var tool item.Stack
	if src.By != nil {
		tool = held(src.By)
	}
	if !young {
		d.Drops = append(d.Drops, s.roll(e, table, Occasion{Source: src, Damage: true, ByPlayer: byPlayer, Tool: tool})...)
	}
	s.skulls(e, src, d)
	chances, _ := e.Extra.Compound(savedChances)
	worn := int32(0)
	for slot, st := range m.Gear {
		if st.Count <= 0 {
			continue
		}
		vanishes := s.env.Spells.Vanishes(st)
		chance := decimal(chances, gearNames[slot], usualDrop)
		if chance > 0 && chance <= 1 && tool.Patch != nil {
			chance = min(float64(s.env.Spells.Change(loot.GearDrop, gearNames[MainHand], tool, float32(chance), s.hitContext(e, src))), 1)
		}
		switch {
		case !vanishes && chance > 1:
			d.Drops, d.shed[slot] = append(d.Drops, st), true
		case !vanishes && byPlayer && !young && s.rand.Float64() < chance:
			if st, d.shed[slot] = s.battered(st), true; st.Count > 0 {
				d.Drops = append(d.Drops, st)
			}
		case slot < int(BodyArmor): // only what does not fall gives points, and nothing of what is for animals
			worn += 1 + s.rand.Int32N(gearPoints)
		}
	}
	d.worth = s.worth(e, m, worn)
	if byPlayer {
		d.Experience = d.worth
		if tool.Patch != nil {
			d.Experience = int32(s.env.Spells.Change(loot.MobExperience, gearNames[MainHand], tool, float32(d.worth), s.hitContext(e, src)))
		}
	}
}
