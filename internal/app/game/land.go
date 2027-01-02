package game

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	ruleRegistry  = "minecraft:game_rule"
	clockRegistry = "minecraft:world_clock"
)

// land is what a dimension has besides its chunks and entities.
type land struct {
	dim        *world.Dimension
	level      *tick.Level // nil until the chunk service has opened it
	space      *entity.Space
	name       string  // for plugins
	kind       key.Key // the dimension of the game that it is like
	settings   World
	seed       int64
	clientSeed int64 // the seed as clients see it
	generator  *nbt.Compound
	clock      registry.ID  // that day and night follow here
	timed      bool         // false where time stands still
	clocks     []worldClock // by registry id, or the time of day alone

	byPlugin, named, layered bool                       // a plugin makes the chunks, because the settings say so, and changes those of generator
	parts                    atomic.Pointer[port.Parts] // that the game makes for the plugin, nil until the plugin has said so
	asked                    bool                       // whether a plugin does, with refusal as the answer when it cannot
	refusal                  error

	structures, bonusChest bool // as its settings say

	own     *port.WorldState // nil for one that shares the spawn and the difficulty of the level
	search  *chunks.Search   // for the spawn, nil once that has been chosen
	values  *nbt.Compound    // of plugins
	closed  bool
	closing bool   // the threads of plugins go on until its files are written
	gone    uint64 // the tick at which it is forgotten

	ruleIDs  *registry.Registry
	rules    []int32       // by registry id
	ruleData *nbt.Compound // as it was read, with what this version does not know
	border   cmds.Border
	began    float64 // size of the border when it began to change
	takes    int64   // ticks
	wallData *nbt.Compound
	saved    landSnapshot
	sky      sky
	rests    bool // nobody is there and nothing runs
	sleepers int  // players in bed, as everybody was told

	encounters encounters.Files // as they were read
	trader     *nbt.Compound    // when the next one comes, as it was read
	apart      *port.WorldState // of a dimension of the level that has a spawn and a difficulty of its own
	begins     *beginning       // the spawn of one without them, or nil while nobody has chosen or asked
	nowhere    bool             // nobody can find a spawn
}

// beginning is the spawn of a world. Folders of the vanilla server have room for only one, which belongs to the level.
type beginning struct {
	at   geom.BlockPos
	look geom.Rot
}

func (b *beginning) save() *nbt.Compound {
	return nbt.NewCompound().Put("pos", []int32{b.at.X, b.at.Y, b.at.Z}).Put("yaw", b.look.Yaw).Put("pitch", b.look.Pitch)
}

func readBeginning(saved *nbt.Compound) *beginning {
	v, _ := saved.Get("pos")
	pos, _ := v.([]int32)
	yaw, _ := saved.Float64("yaw")
	pitch, _ := saved.Float64("pitch")
	if len(pos) != 3 || math.IsNaN(yaw+pitch) || math.IsInf(yaw+pitch, 0) {
		return nil
	}
	return &beginning{geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}, geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}}
}

// Once a snapshot has a compound, a background save may still be reading it.
// Replace the compound when its inputs change and leave the previous one alone.
type landSnapshot struct {
	rules              []int32
	border             cmds.Border
	ruleData, wallData *nbt.Compound
}

func (g *Game) landOf(d *world.Dimension) *land {
	for _, l := range g.lands {
		if l != nil && l.dim == d {
			return l
		}
	}
	return nil
}

func (g *Game) land(l *tick.Level) *land { return g.lands[l.Index] }

// main is where players begin.
func (g *Game) main() *land { return g.lands[0] }

func (l *land) load(s *levels, g *Game) (err error) {
	l.clientSeed = veiled(l.seed)
	l.ruleIDs = g.data.Reg[ruleRegistry]
	l.saved = landSnapshot{}
	if l.ruleData, err = s.Saved(l.dim, rulesData); err != nil {
		return err
	}
	l.rules = make([]int32, len(g.data.GameRules))
	for id := range l.rules {
		l.rules[id] = g.data.GameRules[id].Default
		if v, ok := l.ruleData.Int32(string(g.ruleName(registry.ID(id)))); ok {
			l.rules[id] = v
		}
	}
	if l.wallData, err = s.Saved(l.dim, borderData); err != nil {
		return err
	}
	l.loadBorder()
	clocks, err := s.Saved(l.dim, clocksData)
	if err != nil {
		return err
	}
	if clocks == nil && l.own == nil && len(g.lands) > 0 {
		clocks = g.main().saveClocks(g.clockNames())
	}
	l.loadClocks(g.clockNames(), clocks)
	l.encounters = g.encounters.Read(l.dim, func(name key.Key) (*nbt.Compound, error) { return s.Saved(l.dim, name) })
	if l.trader, err = s.Saved(l.dim, traderData); err != nil {
		return err
	}
	if l.values, err = s.Saved(l.dim, valuesData); err != nil {
		return err
	}
	if l.state() == nil {
		saved, err := s.Saved(l.dim, spawnData)
		if err != nil {
			return err
		}
		l.begins = readBeginning(saved)
	}
	if l.sky.open = l.dim.SkyLight && l.dim.Key != theEnd; !l.sky.open {
		return nil
	}
	weather, err := s.Saved(l.dim, weatherData)
	l.sky.load(weather)
	return err
}

func (g *Game) ruleName(id registry.ID) key.Key { return g.data.Reg[ruleRegistry].Key(id) }

func (l *land) saveRules(d *registry.Data) *nbt.Compound {
	if l.saved.ruleData != nil && slices.Equal(l.saved.rules, l.rules) {
		return l.saved.ruleData
	}
	c := l.ruleData.Clone()
	if c == nil {
		c = nbt.NewCompound()
	}
	for id, v := range l.rules {
		r, name := &d.GameRules[id], string(l.ruleIDs.Key(registry.ID(id)))
		switch {
		case r.Hidden:
		case r.Switch:
			c.PutBool(name, v != 0)
		default:
			c.Put(name, v)
		}
	}
	l.saved.rules = append(l.saved.rules[:0], l.rules...)
	l.saved.ruleData = c
	return c
}

// rules answers what the game rules and the difficulty are.
type rules struct{ *Game }

func (r rules) Rule(l *tick.Level, name key.Key) int32 {
	place := r.land(l)
	id := place.ruleIDs.ID(name)
	if id == registry.None || int(id) >= len(place.rules) {
		return 0
	}
	return place.rules[id]
}

const hard = 3

// state returns what a world has of its own, nil when it follows the level.
func (l *land) state() *port.WorldState { return cmp.Or(l.own, l.apart) }

// hardcore is one setting for all worlds of the level, while each world that a plugin has made has its own.
func (g *Game) hardcore(l *land) bool {
	if l.own != nil {
		return l.own.Hardcore
	}
	return g.levels.info.Hardcore
}

// Difficulty is always hard where the level is hardcore, but not in a world that a plugin has made so.
func (r rules) Difficulty(l *tick.Level) uint8 {
	place := r.land(l)
	switch {
	case place.own == nil && r.levels.info.Hardcore:
		return hard
	case place.state() != nil:
		return place.state().Difficulty
	}
	return r.levels.info.Difficulty
}

func (r rules) difficultyOf(l *tick.Level) *out.Difficulty {
	m := &out.Difficulty{Level: r.Difficulty(l), Locked: r.levels.info.Locked}
	if state := r.land(l).state(); state != nil {
		m.Locked = state.Locked
	}
	return m
}

// SetDifficulty also changes one that is locked: that only binds the options of clients.
func (r rules) SetDifficulty(l *tick.Level, d uint8) {
	place := r.land(l)
	if place.own == nil && r.levels.info.Hardcore {
		d = hard
	}
	if state := place.state(); state != nil {
		state.Difficulty = d
	} else {
		r.levels.info.Difficulty = d
	}
	r.tellDifficulty(l)
}

func (r rules) lockDifficulty(l *tick.Level, on bool) {
	if state := r.land(l).state(); state != nil {
		state.Locked = on
	} else {
		r.levels.info.Locked = on
	}
	r.tellDifficulty(l)
}

func (r rules) tellDifficulty(l *tick.Level) {
	m, same := r.difficultyOf(l), r.land(l).state()
	for _, p := range r.people {
		if p.session != nil && (p.session.Level() == l || same == nil && r.land(p.session.Level()).state() == nil) {
			p.Send(m)
		}
	}
}

func (r rules) Rules() []cmds.Rule {
	list := make([]cmds.Rule, 0, len(r.data.GameRules))
	for id := range r.data.GameRules {
		if one, ok := r.shown(registry.ID(id)); ok {
			list = append(list, one)
		}
	}
	return list
}

func (r rules) Find(name key.Key) (cmds.Rule, bool) { return r.shown(r.data.ID(ruleRegistry, name)) }

// shown is what commands and plugins learn about a rule, unless it is hidden from them.
func (r rules) shown(id registry.ID) (cmds.Rule, bool) {
	if id == registry.None || int(id) >= len(r.data.GameRules) || r.data.GameRules[id].Hidden {
		return cmds.Rule{}, false
	}
	d := &r.data.GameRules[id]
	return cmds.Rule{Name: r.ruleName(id), Switch: d.Switch, Min: d.Min, Max: d.Max, Default: d.Default}, true
}

// Game events of out.Event and the codes of out.EntityStatus that follow game rules.
const (
	eventRain            = 1
	eventNoRain          = 2
	eventRainLevel       = 7
	eventThunderLevel    = 8
	eventInstantRespawn  = 11
	eventLimitedCrafting = 12
)

// SetRule also tells the clients what they have to know.
func (r rules) SetRule(l *tick.Level, name key.Key, value int32) {
	id := r.data.ID(ruleRegistry, name)
	if id == registry.None || int(id) >= len(r.data.GameRules) {
		return
	}
	r.land(l).rules[id] = value
	switch name {
	case "minecraft:advance_time":
		r.publisher.Everywhere(l, r.allClocks(r.land(l)))
		r.drawCurtains(r.drawTime)
	case "minecraft:immediate_respawn":
		r.publisher.Everywhere(l, &out.Event{Code: eventInstantRespawn, Value: float32(value)})
	case "minecraft:limited_crafting":
		r.publisher.Everywhere(l, &out.Event{Code: eventLimitedCrafting, Value: float32(value)})
	case "minecraft:reduced_debug_info":
		event := "FULL_DEBUG_INFO"
		if value != 0 {
			event = "REDUCED_DEBUG_INFO"
		}
		if code, err := r.data.EntityEvent(event); err == nil {
			for _, p := range r.people {
				if p.session.Level() == l {
					p.Send(&out.EntityStatus{ID: int32(p.body.ID), Code: code})
				}
			}
		}
	}
}

func (r rules) on(l *tick.Level, name key.Key) bool { return r.Rule(l, name) != 0 }

const (
	largestBorder = 59999968
	borderLimit   = 29999984 // where clients stop drawing one
)

func number(c *nbt.Compound, name string, usual float64) float64 {
	if v, ok := c.Float64(name); ok && math.Abs(v) <= math.MaxFloat32 {
		return v
	}
	return usual
}

func (l *land) loadBorder() {
	c, b := l.wallData, &l.border
	b.X, b.Z, b.Size = number(c, "center_x", 0), number(c, "center_z", 0), number(c, "size", largestBorder)
	b.Target, b.Ticks = number(c, "lerp_target", b.Size), int64(number(c, "lerp_time", 0))
	b.Damage, b.Buffer = number(c, "damage_per_block", 0.2), number(c, "safe_zone", 5)
	b.Warn, b.WarnTicks = int32(number(c, "warning_blocks", 5)), int32(number(c, "warning_time", 300))
}

func (l *land) saveBorder() *nbt.Compound {
	if l.saved.wallData != nil && l.saved.border == l.border {
		return l.saved.wallData
	}
	c, b := l.wallData.Clone(), &l.border
	if c == nil {
		c = nbt.NewCompound()
	}
	c.Put("center_x", b.X).Put("center_z", b.Z).Put("size", b.Size).Put("lerp_target", b.Target).Put("lerp_time", b.Ticks)
	c.Put("damage_per_block", b.Damage).Put("safe_zone", b.Buffer).Put("warning_blocks", b.Warn).Put("warning_time", b.WarnTicks)
	l.saved.border, l.saved.wallData = *b, c
	return c
}

func (l *land) wall() *out.Border {
	b := &l.border
	return &out.Border{X: b.X, Z: b.Z, From: b.Size, To: b.Target, Millis: b.Ticks, MaxSize: int32(l.settings.farthest()), Warn: b.Warn, WarnTime: b.WarnTicks}
}

func (l *land) turnBorder() {
	b := &l.border
	if b.Ticks <= 0 {
		return
	}
	b.Size += (b.Target - b.Size) / float64(b.Ticks)
	if b.Ticks--; b.Ticks == 0 {
		b.Size = b.Target
	}
}

// settled reports whether a border has got its size in this tick.
func (l *land) settled(before int64) bool { return before > 0 && l.border.Ticks <= 0 }

// clockName is the name of a clock, also of the only one of versions that do not have a registry of them.
func (g *Game) clockName(id registry.ID) key.Key {
	if g.dayOnly() || id == registry.None {
		return overworld
	}
	return g.data.Reg[clockRegistry].Key(id)
}

type borders struct{ *Game }

func (b borders) Border(l *tick.Level) cmds.Border { return b.land(l).border }

func (b borders) SetBorder(l *tick.Level, to cmds.Border) {
	if to.Ticks <= 0 {
		to.Target = to.Size
	}
	place := b.land(l)
	if b.api != nil && !b.api.Bordering(l, place.border, &to) && to == place.border {
		return
	}
	if to.Ticks > 0 && (to.Target != place.border.Target || to.Ticks != place.border.Ticks) {
		place.began, place.takes = to.Size, to.Ticks
	}
	place.border = to
	b.publisher.Everywhere(l, b.land(l).wall())
}

// worldClock is a clock of the version, which day and night follow.
type worldClock struct {
	cmds.Clock
	partial float32
	raw     *nbt.Compound
}

// defaultClock returns the clock that day and night follow in a dimension. Without one it reports false: time stands still there.
func (g *Game) defaultClock(d *world.Dimension) (id registry.ID, ok bool) {
	if !g.dayOnly() {
		id = g.data.DefaultClock(d.Type)
		return id, id != registry.None
	}
	types := g.data.Reg["minecraft:dimension_type"]
	if types == nil || d.Type < 0 || int(d.Type) >= len(types.Values) {
		return registry.None, false
	}
	still, _ := types.Values[d.Type].Bool("has_fixed_time")
	return registry.None, !still
}

// dayOnly tells that the version has no registry of clocks. The time of day is then its only one, registry.None.
func (g *Game) dayOnly() bool { return g.data.Reg[clockRegistry] == nil }

// clockNames are the names in the saved data.
func (g *Game) clockNames() []key.Key {
	if g.dayOnly() {
		return []key.Key{overworld}
	}
	return g.data.Reg[clockRegistry].Keys
}

func (l *land) clockOf(id registry.ID) *worldClock {
	if id == registry.None {
		id = 0
	}
	return &l.clocks[id]
}

func (l *land) loadClocks(names []key.Key, saved *nbt.Compound) {
	l.clocks = make([]worldClock, len(names))
	for i := range l.clocks {
		c := &l.clocks[i]
		c.raw, _ = saved.Compound(string(names[i]))
		c.Ticks, _ = c.raw.Int64("total_ticks")
		c.Rate, c.partial = float32(number(c.raw, "rate", 1)), float32(number(c.raw, "partial_tick", 0))
		c.Paused, _ = c.raw.Bool("paused")
	}
}

func (l *land) saveClocks(names []key.Key) *nbt.Compound {
	all := nbt.NewCompound()
	for i, c := range l.clocks {
		one := c.raw.Clone()
		if one == nil {
			one = nbt.NewCompound()
		}
		one.Put("total_ticks", c.Ticks).Put("rate", c.Rate).Put("partial_tick", c.partial).PutBool("paused", c.Paused)
		all.Put(string(names[i]), one)
	}
	return all
}

const heartbeat = 20 // ticks between two messages with the time

func (g *Game) turnClocks() {
	for l := range g.all() {
		if l.level == nil || !(rules{g}).on(l.level, "minecraft:advance_time") {
			continue
		}
		for i := range l.clocks {
			if c := &l.clocks[i]; !c.Paused {
				c.partial += c.Rate
				whole := math.Floor(float64(c.partial))
				c.Ticks += int64(whole)
				c.partial -= float32(whole)
			}
		}
	}
	if now := g.levels.info.GameTime; now%heartbeat == 0 {
		if g.dayOnly() { // no message goes out without it
			g.tellClocks()
		} else {
			g.publisher.Everyone(&out.Time{Game: now})
		}
		g.drawCurtains(g.drawTime)
	}
}

// tellClocks sends the time to everybody, because every world has its own.
func (g *Game) tellClocks() {
	for l := range g.all() {
		if l.level != nil {
			g.publisher.Everywhere(l.level, g.allClocks(l))
		}
	}
}

func (g *Game) clockMessage(l *land, id registry.ID) out.Clock {
	c := l.clockOf(id)
	m := out.Clock{ID: id, Ticks: c.Ticks, Partial: c.partial, Rate: c.Rate}
	if c.Paused || !(rules{g}).on(l.level, "minecraft:advance_time") {
		m.Rate = 0
	}
	return m
}

func (g *Game) allClocks(l *land) *out.Time {
	m := &out.Time{Game: g.levels.info.GameTime}
	for i := range l.clocks {
		id := registry.ID(i)
		if g.dayOnly() {
			id = registry.None
		}
		m.Clocks = append(m.Clocks, g.clockMessage(l, id))
	}
	return m
}

// timepiece sets clocks for a reason.
type timepiece struct {
	*Game
	why plugapi.Skip
}

func (t timepiece) GameTime(*tick.Level) int64 { return t.levels.info.GameTime }

func (t timepiece) placeOf(l *tick.Level) *land {
	if l == nil {
		return t.main()
	}
	return t.land(l)
}

func (t timepiece) Clock(l *tick.Level, id registry.ID) cmds.Clock {
	return t.placeOf(l).clockOf(id).Clock
}

func (t timepiece) SetClock(l *tick.Level, id registry.ID, to cmds.Clock) {
	if !t.opt.SharedTime {
		t.turn(t.placeOf(l), id, to)
		return
	}
	for place := range t.all() {
		if place.level != nil {
			t.turn(place, id, to)
		}
	}
}

func (t timepiece) turn(place *land, id registry.ID, to cmds.Clock) {
	c := place.clockOf(id)
	if skip := to.Ticks - c.Ticks; skip != 0 {
		if t.api != nil && !t.api.Skipping(place.level, t.clockName(id), id == place.clock, t.why, &skip) {
			skip = 0
		}
		if to.Ticks = c.Ticks + skip; skip != 0 {
			c.partial = 0
		}
	}
	c.Clock = to
	t.publisher.Everywhere(place.level, &out.Time{Game: t.levels.info.GameTime, Clocks: []out.Clock{t.clockMessage(place, id)}})
	t.drawCurtains(t.drawTime)
}

// turnSky moves on what changes by itself.
func (g *Game) turnSky(t *tick.Tick) {
	g.now = t.Number
	g.pulse.beat(t.Number)
	if len(g.lands) == 0 || g.main().level == nil {
		return
	}
	g.turnClocks()
	for l := range g.all() {
		before := l.border.Ticks
		if l.turnBorder(); l.settled(before) && g.api != nil && l.level != nil {
			g.api.Bordered(l.level, l.began, l.border.Size, l.takes)
		}
		if l.sky.open {
			g.turnWeather(l)
		}
	}
}

// scenery describes levels to the clients that enter them.
type scenery struct{ *Game }

func (s scenery) Login(l *tick.Level) out.Login {
	r, place := rules{s.Game}, s.land(l)
	kind, _ := place.generator.String("type")
	m := out.Login{
		Hardcore: s.levels.info.Hardcore, ReducedDebug: r.on(l, "minecraft:reduced_debug_info"),
		DeathScreen: !r.on(l, "minecraft:immediate_respawn"), Crafting: r.on(l, "minecraft:limited_crafting"),
		Spawn: out.Spawn{Dimension: l.Dim.Type, World: l.Dim.Key, Flat: kind == "minecraft:flat", Debug: kind == debugLand, SeaLevel: s.seaLevel(place), Seed: place.clientSeed},
	}
	for other := range s.all() {
		m.Worlds = append(m.Worlds, other.dim.Key)
	}
	return m
}

// veiled is what clients learn about a seed. They need it to blend biomes like the server.
func veiled(seed int64) int64 {
	sum := sha256.Sum256(binary.LittleEndian.AppendUint64(nil, uint64(seed)))
	return int64(binary.LittleEndian.Uint64(sum[:]))
}

func (s scenery) Scene(l *tick.Level, dst []out.Message) []out.Message {
	place := s.land(l)
	dst = append(dst, rules(s).difficultyOf(l), place.wall(), s.allClocks(place), s.spawnMessage(place))
	return place.sky.messages(dst)
}

func (g *Game) spawnMessage(l *land) *out.SpawnPoint {
	if l.own == nil {
		l = g.spawnLand()
	}
	at, look := g.heartOf(l)
	return &out.SpawnPoint{World: l.dim.Key, Pos: at, Rot: look}
}

// heartOf is the spawn of a land for its protection and for compasses: the ground in the middle of the border while the spawn is beyond it, or the
// bottom of the world where no land is loaded. Players appear at the spawn all the same.
func (g *Game) heartOf(l *land) (geom.BlockPos, geom.Rot) {
	at, look := g.spawnIn(l)
	if l.holds(at) {
		return at, look
	}
	at = geom.BlockPos{X: int32(math.Floor(l.border.X)), Y: l.dim.MinY, Z: int32(math.Floor(l.border.Z))}
	if l.level != nil {
		if c := l.level.Blocks.Column(at.Chunk()); c != nil && c.Status == world.Full {
			at.Y = c.Height(world.MotionBlocking, at.X, at.Z)
		}
	}
	return at, look
}

const loudReach = 32 // blocks from a player at which it hears what is farther away

// loud lets everybody hear an event from the direction it comes from, when the rules want that.
func (g *Game) loud(l *tick.Level, event string, at geom.BlockPos) bool {
	code, known := g.data.LevelEvents[event]
	if !known || !(rules{g}).on(l, "minecraft:global_sound_events") {
		return false
	}
	for _, p := range g.people {
		if p.session == nil || p.session.Gone() {
			continue
		}
		here := p.body.Body.Pos
		if p.session.Level() == l {
			to := block.Middle(at)
			d := geom.Vec3{X: to.X - here.X, Y: to.Y - here.Y, Z: to.Z - here.Z}
			if n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z); n < loudReach {
				here = to
			} else {
				here = geom.Vec3{X: here.X + d.X/n*loudReach, Y: here.Y + d.Y/n*loudReach, Z: here.Z + d.Z/n*loudReach}
			}
		}
		p.Send(&out.WorldEvent{Code: code, Pos: block.At(here), Global: true})
	}
	return true
}
