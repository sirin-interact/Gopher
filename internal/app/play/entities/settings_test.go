package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func decided(change func(*Settings)) func(*Env) {
	return func(e *Env) {
		e.Settings = func(*tick.Level) Settings {
			set := Usual()
			change(&set)
			return set
		}
	}
}

func TestSettingsOfThings(t *testing.T) {
	b := newLab(t, decided(func(set *Settings) {
		set.Merge, set.MergeOrbs, set.ItemLife, set.ItemLives = 3, 4, 200, map[key.Key]int32{"minecraft:bow": 50}
	}))
	floor(b)
	stone, dirt := b.drop("stone", 1, 0.5, 64, 0.5), b.drop("bow", 1, 10.5, 64, 0.5)
	b.pass(60)
	equal(t, "removed after 60 ticks", [2]bool{alive(stone), alive(dirt)}, [2]bool{true, false})
	b.pass(150)
	equal(t, "stone after 210 ticks", alive(stone), false)

	x, y := b.drop("stone", 1, 0.5, 64, 0.5), b.drop("stone", 1, 2.8, 64, 0.5)
	b.pass(60)
	equal(t, "piles of stone", alive(x) != alive(y), true)

	b.Award(b.level, geom.Vec3{X: -5.5, Y: 64, Z: 0.5}, 3)
	b.Award(b.level, geom.Vec3{X: -5.5, Y: 64, Z: 2.5}, 100)
	orbs, points := 0, int32(0)
	for e := range b.rooms[0].ents.All() {
		if o, ok := e.Logic.(*Orb); ok {
			orbs, points = orbs+1, points+o.Value*o.Count
		}
	}
	equal(t, "orbs and points", [2]int32{int32(orbs), points}, [2]int32{1, 103})
}

func TestSettingsOfArrows(t *testing.T) {
	b := newLab(t, decided(func(set *Settings) { set.ArrowLife, set.FreeArrowLife, set.MobArrows, set.TridentLife = 1, 2, 3, 4 }))
	set, arrow, trident := &b.rooms[0].set, &flight{arrow: true}, &flight{arrow: true, kept: true}
	for want, x := range map[int32]Projectile{
		1: {Pickup: Anybody, flight: arrow}, 2: {Pickup: CreativeOnly, flight: trident}, 3: {Pickup: Nobody, flight: arrow}, 4: {Pickup: Anybody, flight: trident},
	} {
		equal(t, "life of an arrow", x.lasts(set), want)
	}
}

func TestSettingsOfHungerAndVoid(t *testing.T) {
	ceiling := 128.0
	b := newLab(t, decided(func(set *Settings) {
		set.Hunger = Hunger{Jump: 1, SprintJump: 2, Walk: 0.5, Sprint: 3}
		set.VoidDamage, set.VoidDepth, set.Ceiling = 7, 0, &ceiling
	}))
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Walk(p, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, true)
	equal(t, "exhaustion of a walk", p.Food.Exhaustion, float32(1))
	b.Walk(p, geom.Vec3{X: 2.5, Y: 64.4, Z: 0.5}, false)
	equal(t, "exhaustion of a jump", p.Food.Exhaustion, float32(2))
	for _, y := range []float64{-65, 128} {
		q, _ := b.join("Bela", 0.5, 64, 5.5)
		b.Move(q.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: y, Z: 5.5}})
		b.pass(1)
		equal(t, "health in the void", q.Health, float32(13))
		damage, ok := b.Void(b.level, y)
		equal(t, "damage of the void", damage, float32(7))
		equal(t, "void", ok, true)
		b.Leave(q)
	}
	if _, ok := b.Void(b.level, 127.9); ok {
		t.Error("the void begins below the ceiling")
	}
}

func TestSettingsOfSpawning(t *testing.T) {
	monsters := func(change func(*Settings)) (n int, farthest int32) {
		b, set := newWild(t, oldBiome, &testSky{darkness: night}), Usual()
		change(&set)
		b.rooms[0].settle(b.Entities, set)
		b.place(-192, 63, -192, 191, 63, 191, "stone")
		b.light(64)
		b.join("Anna", 0.5, 64, 0.5)
		b.appearFor(1600)
		for _, e := range append(b.of("zombie"), b.of("spider")...) {
			at := e.Body.Pos
			n, farthest = n+1, max(farthest, abs(int32(at.X)>>4), abs(int32(at.Z)>>4))
		}
		return n, farthest
	}
	group := func(limit, every int32) func(*Settings) {
		return func(set *Settings) {
			set.Groups = map[string]Group{"monster": {Limit: limit, Every: every, Stay: -1, Gone: -1}}
		}
	}
	if n, _ := monsters(group(12, 1)); n < 8 || n > 12+overfull {
		t.Errorf("%d monsters with a limit of 12", n)
	}
	if n, _ := monsters(group(0, 1)); n != 0 {
		t.Errorf("%d monsters with a limit of 0", n)
	}
	if n, _ := monsters(group(70, 0)); n != 0 {
		t.Errorf("%d monsters although there is no attempt", n)
	}
	if n, far := monsters(func(set *Settings) { set.SpawnReach = 3 }); n < 30 || n > 70+overfull || far > 4 {
		t.Errorf("%d monsters up to %d chunks away with a range of 3", n, far)
	}
}

func TestAttempts(t *testing.T) {
	b := newLab(t, nil)
	r := b.rooms[0]
	for _, every := range []int32{1, 2, 3, 4, 7, 400} {
		r.every[0] = every
		n := 0
		for now := uint64(4); now < 4+2800; now += spawnTurns {
			n += r.attempts(0, now)
		}
		equal(t, "attempts in 2800 ticks", n, int(2800/every))
	}
}

type originWatch struct {
	Quiet
	reason string
	caged  bool
}

func (w *originWatch) Releasing(e *entity.Entity, _ *tick.Level, _ geom.BlockPos) bool {
	w.reason, _ = e.Extra.String(savedReason)
	w.caged, _ = e.Extra.Bool("Paper.FromMobSpawner")
	return true
}

func TestSpawnerOrigin(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.DullCaged = false }))
	w := &originWatch{}
	b.env.Listener = w
	c := &Caged{Being: nbt.NewCompound().Put("id", "minecraft:zombie"), Rules: anywhere(), Reach: 2, Crowd: 6, Why: FromCage}
	var mob *entity.Entity
	for attempts := 0; mob == nil && attempts < 64; attempts++ {
		mob, _ = b.Uncage(b.level, geom.BlockPos{X: 5, Y: 64}, c)
	}
	if mob == nil {
		t.Fatal("the spawner did not release a zombie")
	}
	equal(t, "reason during release", w.reason, string(FromCage))
	equal(t, "flag during release", w.caged, true)
	stored := b.Save(mob)
	flag, _ := stored.Bool("Paper.FromMobSpawner")
	equal(t, "from a spawner", flag, true)
	again, err := b.Load(stored)
	if err != nil {
		t.Fatal(err)
	}
	flag, _ = again.Extra.Bool("Paper.FromMobSpawner")
	equal(t, "after loading", flag, true)
	other, _ := b.put("zombie", 10.5, 64, 0.5)
	Arrived(other, FromCage)
	flag, _ = other.Extra.Bool("Paper.FromMobSpawner")
	equal(t, "spawn reason only", flag, false)
}

func TestMobsOfSpawnersWithoutWill(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.DullCaged = true }))
	b.join("Anna", 0.5, 64, 0.5)
	var e *entity.Entity
	for e == nil {
		e, _ = b.Uncage(b.level, geom.BlockPos{X: 5, Y: 64}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:zombie"), Rules: anywhere(), Reach: 2, Crowd: 6, Why: FromCage})
	}
	b.pass(60)
	at := e.Body.Pos
	b.pass(200)
	equal(t, "place of a zombie near a player", e.Body.Pos, at)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: b.Players()[0].Entity}, 1)
	b.shove(e, b.Players()[0].Entity, 1)
	b.pass(20)
	equal(t, "it can be pushed", e.Body.Pos != at, true)
	back, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "after a restart", back.Logic.(*Mob).Dull, true)
	wild, _ := b.put("zombie", 8.5, 64, 0.5)
	equal(t, "others", wild.Logic.(*Mob).Dull, false)
}

func TestMobsOfPortalsWithoutWill(t *testing.T) {
	for _, dull := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.DullLeaked = dull }))
		for why, want := range map[Reason]bool{FromPortal: dull, ByDefault: false} {
			e := b.Spawn(b.level, b.Types.ID("minecraft:zombie"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, why)
			equal(t, "without a will because of "+string(why), e.Logic.(*Mob).Dull, want)
			back, err := b.Load(b.Save(e))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "the same after a restart", back.Logic.(*Mob).Dull, want)
		}
	}
}

func anywhere() *nbt.Compound {
	all := nbt.NewCompound().Put("min_inclusive", int32(0)).Put("max_inclusive", int32(15))
	return nbt.NewCompound().Put("block_light_limit", all).Put("sky_light_limit", all)
}

func TestReasonsAreSaved(t *testing.T) {
	b := newMeadow(t, nil)
	e := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Hatched)
	saved := b.Save(e)
	why, _ := saved.String("Paper.SpawnReason")
	origin, _ := vector(saved, "Paper.Origin")
	equal(t, "reason", why, string(Hatched))
	equal(t, "origin", origin, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
}

func TestLimitsDoNotCountSpawners(t *testing.T) {
	for all, want := range map[bool]int32{false: 3, true: 4} {
		b := newMeadow(t, decided(func(set *Settings) { set.CountAll = all }))
		b.join("Anna", 0.5, 64, 0.5)
		kind := b.Types.ID("minecraft:zombie")
		b.Spawn(b.level, kind, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, Naturally)
		b.Spawn(b.level, kind, geom.Vec3{X: 7.5, Y: 64, Z: 0.5}, FromCage)
		b.Spawn(b.level, kind, geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, Summoned)
		old, err := b.Load(nbt.NewCompound().Put("id", "minecraft:zombie").Put("Pos", doubles(geom.Vec3{X: 9.5, Y: 64, Z: 0.5})))
		if err != nil || b.Enter(old, b.level) != nil {
			t.Fatal(err)
		}
		r := b.rooms[0]
		r.zone.move(r)
		b.count(r)
		equal(t, "zombies that count", r.census.total[b.data.Entities[kind].Category], want)
	}
}

// TestWithersFillTheLimits is about beings that others lead. They count like those that we lead ourselves, so not with PersistenceRequired.
func TestWithersFillTheLimits(t *testing.T) {
	for _, version := range versions {
		b := newPackLab(t, version, &testSky{})
		b.join("Anna", 0.5, 64, 0.5)
		for i, c := range []*nbt.Compound{nbt.NewCompound(), nbt.NewCompound().PutBool("PersistenceRequired", true), nbt.NewCompound().Put("Paper.SpawnReason", string(FromCage))} {
			e, err := b.Load(c.Put("id", "minecraft:wither").Put("Pos", doubles(geom.Vec3{X: 5.5 + float64(i)*2, Y: 64, Z: 0.5})))
			if err != nil || b.Enter(e, b.level) != nil {
				t.Fatal(err)
			}
		}
		r := b.rooms[0]
		r.zone.move(r)
		for all, want := range map[bool]int32{false: 1, true: 2} {
			r.set.CountAll = all
			b.count(r)
			equal(t, version+": withers that count", r.census.total[b.data.Entities[b.Types.ID("minecraft:wither")].Category], want)
		}
	}
}

func TestSettingsOfPlayersInAFight(t *testing.T) {
	for _, off := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.NoCrits, set.KeepSprint = off, off }))
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, m := b.put("cow", 2, 64, 0.5)
		m.Still = true
		b.pass(40)
		p.Fallen, p.Body.OnGround = 1, false
		equal(t, "critical", b.blowOf(p, cow).crit, !off)
		p.Fallen, p.Body.OnGround = 0, true
		b.SetSprinting(p, true)
		b.Attack(p, cow)
		equal(t, "still runs", p.Flag(b.known.flags, flagSprinting), off)
	}
}

func TestZombiesLeaveVillagersAlone(t *testing.T) {
	for _, mild := range []bool{false, true} {
		b := newMeadow(t, decided(func(set *Settings) { set.MildZombies = mild }))
		v, m := b.put("villager", 6.5, 64, 0.5)
		m.Still = true
		_, z := b.put("zombie", 0.5, 64, 0.5)
		for range 200 {
			if b.pass(1); z.mind.target == v.ID {
				break
			}
		}
		equal(t, "hunts the villager", z.mind.target == v.ID, !mild)
	}
}

func TestSettingsOfLeadsAndStands(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.Lead, set.StillStands = 20, true }))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 16.5, 64, 0.5)
	m.Still = true
	b.Lead(cow, p.Entity)
	b.pass(1)
	b.tickLeads(&tick.Tick{})
	equal(t, "holder at 16 blocks", b.HolderOf(cow), p.Entity)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -10.5, Y: 64, Z: 0.5}})
	b.tickLeads(&tick.Tick{})
	equal(t, "holder at 27 blocks", b.HolderOf(cow), (*entity.Entity)(nil))

	still, _ := b.stand(t, geom.Vec3{X: 5.5, Y: 70, Z: 5.5})
	lively, _ := b.stand(t, geom.Vec3{X: 7.5, Y: 70, Z: 5.5}, "Paper.CanTickOverride", int8(1))
	b.pass(60)
	equal(t, "heights", [2]bool{still.Body.Pos.Y == 70, lively.Body.Pos.Y == 64}, [2]bool{true, true})
	if still.Age < 60 {
		t.Errorf("a stand that does nothing is %d ticks old", still.Age)
	}
}

func TestSettingsOfMerging(t *testing.T) {
	heaps := func(flat bool) bool {
		b := newLab(t, decided(func(set *Settings) { set.Merge, set.FlatMerge = 2.5, flat }))
		floor(b)
		b.blocks.Fill(3, 64, -3, 3, 65, 3, "stone")
		x, y := b.drop("stone", 1, 2.5, 64, 0.5), b.drop("stone", 1, 3.5, 66, 0.5)
		b.pass(90)
		return alive(x) != alive(y)
	}
	equal(t, "items of different heights flow together", heaps(false), true)
	equal(t, "without that", heaps(true), false)

	b := newLab(t, decided(func(set *Settings) { set.MergeOrbs, set.MostInOrb = 4, 50 }))
	b.Award(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 120)
	most := int32(0)
	for e := range b.rooms[0].ents.All() {
		most = max(most, e.Logic.(*Orb).Value)
	}
	equal(t, "points in the largest of the orbs", most, 50)
}

func TestLimitOfWhatIsSaved(t *testing.T) {
	b := newMeadow(t, decided(func(set *Settings) { set.Saved = map[key.Key]int32{"minecraft:cow": 3} }))
	for i := range 6 {
		b.put("cow", float64(i)+1.5, 64, 0.5)
		b.put("pig", float64(i)+1.5, 64, 2.5)
	}
	count := map[string]int{}
	for _, c := range b.SaveChunk(b.level, geom.ChunkPos{}) {
		name, _ := c.String("id")
		count[name]++
	}
	equal(t, "cows and pigs", [2]int{count["minecraft:cow"], count["minecraft:pig"]}, [2]int{3, 6})
}

func TestSettingsOfSlimes(t *testing.T) {
	count := func(set Slimes) (n int) {
		b := newWild(t, oldBiome, &testSky{darkness: night})
		b.rooms[0].set.Slimes = set
		b.look(b.rooms[0])
		w, d := &b.workers[0], dice(3)
		w.enter(b.Entities, b.rooms[0])
		for x := range int32(100) {
			for range 20 {
				if w.slimes(&d, geom.BlockPos{X: x*16 - 800, Y: 20}) {
					n++
					break
				}
			}
		}
		return n
	}
	usual := Usual().Slimes
	some := count(usual)
	usual.Everywhere = true
	all := count(usual)
	usual.Deep = 10
	if none := count(usual); some == 0 || some > 30 || all < 70 || none != 0 {
		t.Errorf("slimes in %d, %d and %d of 100 chunks", some, all, none)
	}
}

func TestSettingsOfDespawning(t *testing.T) {
	left := func(stay, gone int32) bool {
		b := newMeadow(t, decided(func(set *Settings) {
			set.Groups = map[string]Group{"monster": {Limit: -1, Every: -1, Stay: stay, Gone: gone}}
		}))
		b.join("Anna", 0.5, 64, 0.5)
		b.put("zombie", 40.5, 64, 0.5)
		b.pass(8)
		return len(b.of("zombie")) > 0
	}
	equal(t, "a zombie 40 blocks away", [2]bool{left(-1, -1), left(-1, 36)}, [2]bool{true, false})
}

func TestAgeIsSaved(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	horse, _ := b.put("horse", 5.5, 64, 0.5)
	b.pass(30)
	for name, saved := range map[string]*nbt.Compound{"horse": b.Save(horse), "player": b.SavePlayer(p)} {
		equal(t, "age of the "+name, number(saved, "Spigot.ticksLived", 0), 30)
	}
	old, err := b.Load(nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", doubles(geom.Vec3{X: 9.5, Y: 64, Z: 0.5})).Put("Spigot.ticksLived", int32(5000)))
	if err != nil || b.Enter(old, b.level) != nil {
		t.Fatal(err)
	}
	b.pass(5)
	equal(t, "age of a cow", number(b.Save(old), "Spigot.ticksLived", 0), 5005)
}
