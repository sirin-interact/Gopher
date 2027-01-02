package plugapi

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func truth(v bool) int8 {
	if v {
		return 1
	}
	return 0
}

// packed is a chunk position as plugins number it.
func packed(p geom.ChunkPos) int64 { return int64(p.Z)<<32 | int64(uint32(p.X)) }

func unpacked(v int64) geom.ChunkPos { return geom.ChunkPos{X: int32(v), Z: int32(v >> 32)} }

// generatedAt reads the field that asks whether a chunk exists, on the disk or in the world.
func generatedAt(field string) (geom.ChunkPos, bool) { return chunkIn(field, "generated:") }

// chunkIn reads a field that is about one chunk, such as generated:3,-4.
func chunkIn(field, what string) (p geom.ChunkPos, ok bool) {
	at, ok := strings.CutPrefix(field, what)
	if !ok {
		return p, false
	}
	n, _ := fmt.Sscanf(at, "%d,%d", &p.X, &p.Z)
	return p, n == 2
}

// forcedField is about whether one chunk is kept loaded.
func forcedField(at geom.ChunkPos) worldField {
	return flagField(func(a *API, l *tick.Level) bool { return a.game.Chunks.IsForced(l, at) },
		func(a *API, l *tick.Level, on bool) {
			if checkChunk(at) == nil {
				a.game.Chunks.Force(l, at, on)
			}
		})
}

type worldField struct {
	get func(a *API, l *tick.Level) any         // nil for what only can be set
	set func(a *API, l *tick.Level, v any) bool // nil for what cannot be set, false for a value that does not fit
}

// refreshChunk sends a chunk again to everyone who has it.
func refreshChunk(a *API, l *tick.Level, v any) bool {
	at, ok := v.(int64)
	if ok {
		a.game.Publisher.Refresh(l, unpacked(at))
	}
	return ok
}

const (
	rulePVP  = "minecraft:pvp"
	farthest = 32
)

func flagField(get func(*API, *tick.Level) bool, set func(*API, *tick.Level, bool)) worldField {
	f := worldField{get: func(a *API, l *tick.Level) any { return truth(get(a, l)) }}
	if set != nil {
		f.set = func(a *API, l *tick.Level, v any) bool {
			n, ok := nbt.AsInt64(v)
			if ok {
				set(a, l, n != 0)
			}
			return ok
		}
	}
	return f
}

func numberField(low, high int64, get func(*API, *tick.Level) int32, set func(*API, *tick.Level, int32)) worldField {
	return worldField{
		func(a *API, l *tick.Level) any { return get(a, l) },
		func(a *API, l *tick.Level, v any) bool {
			n, ok := nbt.AsInt64(v)
			if ok = ok && n >= low && n <= high; ok {
				set(a, l, int32(n))
			}
			return ok
		},
	}
}

func skyFlag(part func(*Weather) *bool) worldField {
	return flagField(func(a *API, l *tick.Level) bool { now := a.game.Sky.Weather(l); return *part(&now) },
		func(a *API, l *tick.Level, on bool) { a.changeSky(l, func(w *Weather) { *part(w) = on }) })
}

func skyTicks(part func(*Weather) *int32) worldField {
	return numberField(0, math.MaxInt32, func(a *API, l *tick.Level) int32 { now := a.game.Sky.Weather(l); return *part(&now) },
		func(a *API, l *tick.Level, n int32) { a.changeSky(l, func(w *Weather) { *part(w) = n }) })
}

func (a *API) changeSky(l *tick.Level, change func(*Weather)) {
	now := a.game.Sky.Weather(l)
	change(&now)
	a.game.Sky.SetWeather(l, now)
}

// distance is one of the two that Worlds.Reach returns.
func distance(simulation bool) worldField {
	return numberField(2, farthest, func(a *API, l *tick.Level) int32 {
		view, alive := a.game.Worlds.Reach(l)
		if simulation {
			return alive
		}
		return view
	}, func(a *API, l *tick.Level, n int32) {
		view, alive := a.game.Worlds.Reach(l)
		if simulation {
			alive = n
		} else {
			view = n
		}
		a.game.Worlds.SetReach(l, view, alive)
	})
}

var sendDistance = worldField{
	func(a *API, l *tick.Level) any { return a.game.Sessions.Sends(l) },
	func(a *API, l *tick.Level, v any) bool {
		n, ok := sendable(v)
		if ok {
			a.game.Sessions.SetSends(l, n)
		}
		return ok
	},
}

// sendable reads how many chunks away players get them, where -1 stands for as far as they see and becomes 0.
func sendable(v any) (int32, bool) {
	n, ok := nbt.AsInt32(v)
	return max(n, 0), ok && (n == -1 || n >= 2 && n <= farthest)
}

func decimalField(part func(*entities.Settings) *float64) worldField {
	return worldField{
		func(a *API, l *tick.Level) any { return *part(a.game.Entities.Decided(l)) },
		func(a *API, l *tick.Level, v any) bool {
			n, ok := nbt.AsFloat64(v)
			if ok = ok && finite(n); ok {
				*part(a.game.Entities.Decided(l)) = n
			}
			return ok
		},
	}
}

func ownFlag(part func(*entities.Settings) *bool) worldField {
	return flagField(func(a *API, l *tick.Level) bool { return !*part(a.game.Entities.Decided(l)) },
		func(a *API, l *tick.Level, on bool) { *part(a.game.Entities.Decided(l)) = !on })
}

// Fields with the name of a category of mobs behind them.
const (
	limitField = "spawnLimit:"
	paceField  = "spawnPace:"
	ruleField  = "usualRule:" // with the name of a game rule
)

// quota finds the field of a category, nil when name is none.
func quota(name string) *worldField {
	category, limits := strings.CutPrefix(name, limitField)
	if !limits {
		var ok bool
		if category, ok = strings.CutPrefix(name, paceField); !ok {
			return nil
		}
	}
	return &worldField{
		func(a *API, l *tick.Level) any {
			limit, every, ok := a.game.Entities.Quota(l, category)
			switch {
			case !ok:
				return nbt.NewCompound()
			case limits:
				return limit
			}
			return every
		},
		func(a *API, l *tick.Level, v any) bool {
			n, ok := nbt.AsInt64(v)
			change := a.game.Entities.SetPace
			if limits {
				change = a.game.Entities.SetLimit
			}
			return ok && change(l, category, int32(min(max(n, -1), math.MaxInt32)))
		},
	}
}

// fluidAt tells about the fluid in a block, as in 3,64,-4, or about the one whose number comes fourth, as if that was there.
func (a *API) fluidAt(l *tick.Level, where string) any {
	var (
		p geom.BlockPos
		n int
	)
	switch read, _ := fmt.Sscanf(where, "%d,%d,%d,%d", &p.X, &p.Y, &p.Z, &n); {
	case read == 3:
		state, _ := l.Blocks.Get(p)
		n = int(a.data.States[state].Fluid)
	case read < 3 || n < 0 || n >= len(a.data.Fluids):
		return nbt.NewCompound()
	}
	f := &a.data.Fluids[n]
	height, flow := a.game.Entities.Stream(l, uint16(n), p)
	return nbt.NewCompound().Put("id", int32(n)).Put("type", string(a.data.Reg["minecraft:fluid"].Key(f.Fluid))).Put("level", int32(f.Amount)).
		PutBool("source", f.Source).PutBool("falling", f.Falling).Put("height", height).Put("flow", nbt.NewList(nbt.Double, flow.X, flow.Y, flow.Z))
}

func (a *API) worldField(name string) worldField {
	if at, ok := chunkIn(name, "forced:"); ok {
		return forcedField(at)
	}
	if at, ok := strings.CutPrefix(name, "fluid:"); ok {
		return worldField{get: func(a *API, l *tick.Level) any { return a.fluidAt(l, at) }}
	}
	if f := quota(name); f != nil {
		return *f
	}
	if rule, ok := strings.CutPrefix(name, ruleField); ok {
		return worldField{get: func(a *API, _ *tick.Level) any {
			if id := a.data.ID("minecraft:game_rule", key.Key(rule)); id != registry.None {
				return a.data.GameRules[id].Default
			}
			return nbt.NewCompound()
		}}
	}
	if bar, ok := strings.CutPrefix(name, barField); ok && a.game.Commands != nil {
		return worldField{get: func(a *API, _ *tick.Level) any {
			if about := a.game.Commands.Bar(key.Key(bar)); about != nil {
				return about
			}
			return nbt.NewCompound()
		}}
	}
	if clock, ok := strings.CutPrefix(name, clockField); ok {
		return a.clockOf(key.Key(clock))
	}
	if a.game.Encounters == nil {
		return worldFields[name]
	}
	if id, ok := strings.CutPrefix(name, raidField); ok {
		return worldField{set: func(a *API, l *tick.Level, v any) bool { return setRaid(a, l, id, v) }}
	}
	if of, ok := strings.CutPrefix(name, fightBarField); ok {
		return worldField{func(a *API, l *tick.Level) any { return a.fightBarOf(l, of) }, func(a *API, l *tick.Level, v any) bool { return setFightBar(a, l, of, v) }}
	}
	switch name {
	case "raids":
		return worldField{get: (*API).raidsOf}
	case "dragonFight":
		return worldField{(*API).dragonFight, setDragonFight}
	}
	return worldFields[name]
}

const lootField = "lootValues:" // with the name of a loot table behind it

const barField = "bossBar:" // with the name of the bar behind it

func (a *API) barNames(*tick.Level) any {
	names := nbt.NewList(nbt.String)
	if a.game.Commands != nil {
		for _, name := range a.game.Commands.Bars() {
			names.Append(string(name))
		}
	}
	return names
}

// setBar changes, makes or removes a bar that has a name.
func setBar(a *API, v any) bool {
	change, ok := v.(*nbt.Compound)
	name, named := change.String("name")
	if !ok || !named || a.game.Commands == nil {
		return false
	}
	if gone, _ := change.Bool("Gone"); gone {
		a.game.Commands.RemoveBar(key.Key(name))
	} else {
		a.game.Commands.ChangeBar(key.Key(name), change)
	}
	return true
}

// worldFields are the values of world.get and world.set.
var worldFields = map[string]worldField{
	"difficulty": numberField(0, 3, func(a *API, l *tick.Level) int32 { return int32(a.game.Difficulty.Difficulty(l)) },
		func(a *API, l *tick.Level, v int32) {
			if a.game.Difficulty.Difficulty(l) != uint8(v) {
				a.Hardening(nil, l, uint8(v))
			}
			a.game.Difficulty.SetDifficulty(l, uint8(v))
		}),
	"gameTime": {get: func(a *API, l *tick.Level) any { return a.game.Clocks.GameTime(l) }},
	"darkness": {get: func(a *API, l *tick.Level) any {
		if a.game.Sky == nil {
			return int32(0)
		}
		return int32(a.game.Sky.Darkness(l))
	}},
	"hardcore": flagField(func(a *API, l *tick.Level) bool { return a.game.Worlds.Hardcore(l) },
		func(a *API, l *tick.Level, on bool) { a.game.Worlds.SetHardcore(l, on) }),
	"pvp": flagField(func(a *API, l *tick.Level) bool { return a.game.Rules.Rule(l, rulePVP) != 0 },
		func(a *API, l *tick.Level, on bool) { a.game.Rules.SetRule(l, rulePVP, int32(truth(on))) }),
	"autoSave": flagField(func(a *API, l *tick.Level) bool { return a.game.Worlds.AutoSave(l) },
		func(a *API, l *tick.Level, on bool) { a.game.Worlds.SetAutoSave(l, on) }),
	"animals":     ownFlag(func(s *entities.Settings) *bool { return &s.NoAnimals }),
	"voidEnabled": ownFlag(func(s *entities.Settings) *bool { return &s.NoVoid }),
	"voidDepth":   decimalField(func(s *entities.Settings) *float64 { return &s.VoidDepth }),
	"voidDamage": {
		func(a *API, l *tick.Level) any { return a.game.Entities.Decided(l).VoidDamage },
		func(a *API, l *tick.Level, v any) bool {
			n, ok := nbt.AsFloat64(v)
			if ok = ok && n >= 0 && n <= math.MaxFloat32; ok {
				a.game.Entities.Decided(l).VoidDamage = float32(n)
			}
			return ok
		},
	},
	"rain":               skyFlag(func(w *Weather) *bool { return &w.Raining }),
	"thunder":            skyFlag(func(w *Weather) *bool { return &w.Thundering }),
	"rainTicks":          skyTicks(func(w *Weather) *int32 { return &w.RainFor }),
	"thunderTicks":       skyTicks(func(w *Weather) *int32 { return &w.ThunderFor }),
	"clearTicks":         skyTicks(func(w *Weather) *int32 { return &w.ClearFor }),
	"viewDistance":       distance(false),
	"simulationDistance": distance(true),
	"sendViewDistance":   sendDistance,
	"spawn":              {(*API).spawnField, (*API).setSpawnField},
	"begun":              flagField(func(a *API, l *tick.Level) bool { return a.game.Worlds.About(l).Begun }, nil),
	"natural":            flagField(func(a *API, l *tick.Level) bool { return a.game.Worlds.About(l).Natural }, nil),
	"biomeProvider":      {get: func(a *API, l *tick.Level) any { return a.game.Worlds.About(l).BiomeProvider }},
	"parts":              {func(a *API, l *tick.Level) any { return int32(a.game.Worlds.Parts(l)) }, setParts},
	"data":               {(*API).worldValues, (*API).setWorldValues},
	"folder":             {get: func(a *API, l *tick.Level) any { return a.game.Worlds.About(l).Folder }},
	"type":               {get: func(a *API, l *tick.Level) any { return a.game.Worlds.About(l).Type }},
	"loadedChunks":       {get: loadedChunks},
	"blockEntities":      {get: blockEntities},
	"tickingBlocks":      {get: tickingBlocks},
	"forcedChunks":       {(*API).forcedChunks, (*API).forceChunks},
	"refresh":            {set: refreshChunk},
	"bossBars":           {get: (*API).barNames},
	"dimension":          {get: (*API).dimension},
	"defaultClock":       {get: (*API).defaultClock},
	"noise":              {set: makeNoise},
}

// setParts chooses what the game makes of the land of a plugin.
func setParts(a *API, l *tick.Level, v any) bool {
	n, ok := nbt.AsInt64(v)
	if ok = ok && n >= 0 && n <= int64(port.AllParts); ok {
		a.game.Worlds.SetParts(l, port.Parts(n))
	}
	return ok
}

func (o ops) WorldGet(w int32, field string) (any, error) {
	l, err := o.api.level(w)
	if err != nil {
		return nil, err
	}
	if at, ok := generatedAt(field); ok {
		return o.api.generated(l, at)
	}
	f := o.api.worldField(field)
	if f.get == nil {
		return nil, fmt.Errorf("%w: worlds have no field %q", ErrUnsupported, field)
	}
	return f.get(o.api, l), nil
}

func (o ops) WorldSet(w int32, field string, v any) error {
	l, err := o.api.level(w)
	if err != nil {
		return err
	}
	f := o.api.worldField(field)
	if f.set == nil {
		return fmt.Errorf("%w: worlds have no field %q that can be set", ErrUnsupported, field)
	}
	if !f.set(o.api, l, v) {
		return fmt.Errorf("%w: %v for the field %q of a world", ErrArgument, v, field)
	}
	return nil
}

// generated looks on the disk without bringing the chunk into the world.
func (a *API) generated(l *tick.Level, at geom.ChunkPos) (any, error) {
	if l.Blocks.Column(at) != nil {
		return truth(true), nil
	}
	if checkChunk(at) != nil {
		return truth(false), nil
	}
	found, err := aside(a, "a look at the saved chunks", func(ctx context.Context) (bool, error) {
		c, err := a.game.Chunks.Peek(ctx, l, at, false)
		if err != nil {
			return false, nil
		}
		c.Release()
		return true, nil
	})
	return truth(found || l.Blocks.Column(at) != nil), err
}

func (a *API) spawnField(l *tick.Level) any {
	at, look := a.game.Worlds.Spawn(l)
	return nbt.NewCompound().Put("pos", []int32{at.X, at.Y, at.Z}).Put("yaw", look.Yaw).Put("pitch", look.Pitch)
}

func (a *API) setSpawnField(l *tick.Level, v any) bool {
	c, _ := v.(*nbt.Compound)
	at, _ := c.Get("pos")
	pos, ok := at.([]int32)
	yaw, _ := c.Float64("yaw")
	pitch, _ := c.Float64("pitch")
	if !ok || len(pos) != 3 || !finite(yaw, pitch) {
		return false
	}
	a.game.Spawns.SetWorldSpawn(l, geom.BlockPos{X: pos[0], Y: pos[1], Z: pos[2]}, geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)})
	return true
}

// worldValues returns what plugins keep with a world.
func (a *API) worldValues(l *tick.Level) any {
	if values := a.game.Worlds.Values(l); values != nil {
		return values
	}
	return nbt.NewCompound()
}

func (a *API) setWorldValues(l *tick.Level, v any) bool {
	c, ok := v.(*nbt.Compound)
	if ok {
		a.game.Worlds.SetValues(l, c)
	}
	return ok
}

func loadedChunks(_ *API, l *tick.Level) any {
	w, ok := l.Blocks.(*world.World)
	if !ok {
		return []int64{}
	}
	list := make([]int64, 0, w.Len())
	for c := range w.All() {
		list = append(list, packed(c.Pos))
	}
	return list
}

func blockEntities(_ *API, l *tick.Level) any {
	n := 0
	if w, ok := l.Blocks.(*world.World); ok {
		for c := range w.All() {
			n += len(c.Entities)
		}
	}
	return int32(n)
}

// Measured: block entities of these types have something to do in every tick, those with a state only as long as their block has it.
var tickingTypes = map[key.Key]struct{ property, value, except string }{
	"minecraft:beacon": {}, "minecraft:beehive": {}, "minecraft:bell": {}, "minecraft:blast_furnace": {}, "minecraft:brewing_stand": {},
	"minecraft:calibrated_sculk_sensor": {}, "minecraft:campfire": {}, "minecraft:conduit": {}, "minecraft:crafter": {}, "minecraft:end_gateway": {},
	"minecraft:furnace": {}, "minecraft:hanging_sign": {}, "minecraft:hopper": {}, "minecraft:mob_spawner": {}, "minecraft:piston": {},
	"minecraft:sculk_catalyst": {}, "minecraft:sculk_sensor": {}, "minecraft:sculk_shrieker": {}, "minecraft:shulker_box": {}, "minecraft:sign": {},
	"minecraft:smoker": {}, "minecraft:trial_spawner": {}, "minecraft:vault": {},
	"minecraft:jukebox":        {property: "has_record", value: "true"},
	"minecraft:creaking_heart": {property: "creaking_heart_state", except: "uprooted"},
	"minecraft:potent_sulfur":  {property: "potent_sulfur_state", except: "dry"},
}

func tickingBlocks(a *API, l *tick.Level) any {
	n := 0
	w, ok := l.Blocks.(*world.World)
	if !ok {
		return int32(0)
	}
	for c := range w.All() {
		for _, e := range c.Entities {
			kind := a.data.Reg["minecraft:block_entity_type"].Key(e.Type)
			when, ticks := tickingTypes[kind]
			if kind == "minecraft:daylight_detector" {
				ticks = l.Dim.SkyLight
			}
			if ticks && when.property != "" {
				s, _ := w.Get(e.Pos)
				now, _ := a.data.BlockOf(s).Value(s, when.property)
				ticks = now != when.except && (when.value == "" || now == when.value)
			}
			if ticks {
				n++
			}
		}
	}
	return int32(n)
}

func (a *API) forcedChunks(l *tick.Level) any {
	list := []int64{}
	for _, at := range a.game.Chunks.Forced(l) {
		list = append(list, packed(at))
	}
	return list
}

func (a *API) forceChunks(l *tick.Level, v any) bool {
	list, ok := v.([]int64)
	if !ok {
		return false
	}
	wanted := map[geom.ChunkPos]bool{}
	for _, p := range list {
		if at := unpacked(p); checkChunk(at) == nil {
			wanted[at] = true
			a.game.Chunks.Force(l, at, true)
		}
	}
	for _, at := range a.game.Chunks.Forced(l) {
		if !wanted[at] {
			a.game.Chunks.Force(l, at, false)
		}
	}
	return true
}

const mostIdle = math.MaxInt32 / 60 // minutes

type serverField struct {
	get func(a *API) any         // nil for what only can be set
	set func(a *API, v any) bool // nil for what cannot be set, false for a value that does not fit
}

// serverFields are the values of server.get and server.set.
var serverFields = map[string]serverField{
	"bossBar": {set: setBar},
	"whitelist": {settingFlag(func(s *session.Settings) bool { return s.Whitelist }),
		switchOf(func(s *session.Settings) *bool { return &s.Whitelist })},
	"enforceWhitelist": {ownSetting(func(p Properties) any { return truth(p.EnforceWhitelist) }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok {
			a.game.Enforce(n != 0)
		}
		return ok
	}},
	"gameMode": {ownSetting(func(p Properties) any { return int32(p.Mode) }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok = ok && n >= 0 && n <= int64(entities.Spectator); ok {
			a.game.WelcomeAs(entities.Mode(n))
		}
		return ok
	}},
	"pauseWhenEmpty": {ownSetting(func(p Properties) any { return p.PauseAfter }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok = ok && n >= math.MinInt32 && n <= math.MaxInt32/60; ok {
			a.game.PauseAfter(int(n))
		}
		return ok
	}},
	"awake": {set: func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok {
			a.game.Awake(n != 0)
		}
		return ok
	}},
	"spawnProtection": {ownSetting(func(p Properties) any { return p.SpawnProtection }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok = ok && n >= 0 && n <= math.MaxInt32; ok {
			a.game.Protect(int(n))
		}
		return ok
	}},
	"maxPlayers": {setting(func(s *session.Settings) any { return int32(s.Max) }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok = ok && n >= 0 && n <= math.MaxInt32; ok {
			a.game.Sessions.Change(func(s *session.Settings) { s.Max = int(n) })
		}
		return ok
	}},
	"idleTimeout": {setting(func(s *session.Settings) any { return int32(s.IdleTimeout.Minutes()) }), func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok = ok && n >= 0 && n <= mostIdle; ok {
			a.game.Sessions.Change(func(s *session.Settings) { s.IdleTimeout = time.Duration(n) * time.Minute })
		}
		return ok
	}},
	"respawnWorld": {func(a *API) any {
		if l := a.game.Worlds.Haven(); l != nil {
			return int32(l.Index)
		}
		return int32(0)
	}, func(a *API, v any) bool {
		n, ok := nbt.AsInt32(v)
		l, err := a.level(n)
		if ok = ok && err == nil; ok {
			a.game.Worlds.SetHaven(l)
		}
		return ok
	}},
	"motd": {func(a *API) any {
		if a.motd != nil {
			return *a.motd
		}
		return a.game.Properties().MOTD
	}, func(a *API, v any) bool {
		line, ok := v.(string)
		if ok {
			a.motd = &line
			a.game.Sessions.Change(func(s *session.Settings) { s.MOTD = text.Plain(line) })
		}
		return ok
	}},
	"viewDistance":       {get: setting(func(s *session.Settings) any { return s.View })},
	"simulationDistance": {get: setting(func(s *session.Settings) any { return s.Simulation })},
	"onlineMode":         {get: settingFlag(func(s *session.Settings) bool { return s.Online })},
	"allowFlight":        {get: settingFlag(func(s *session.Settings) bool { return s.AllowFlight })},
	"secureChat":         {get: func(a *API) any { return truth(a.game.Sessions.Enforced()) }},
	"tickTimes":          {get: func(a *API) any { return a.opt.Loop.TickTimes() }},
	"ticking":            {get: func(a *API) any { return truth(a.opt.Loop.Ticking()) }},
	"level":              {get: func(a *API) any { return a.levelInfo().Name }},
	"hardcore":           {get: func(a *API) any { return truth(a.levelInfo().Hardcore) }},
	"port":               {get: ownSetting(func(p Properties) any { return p.Port })},
	"ip":                 {get: ownSetting(func(p Properties) any { return p.IP })},
	"paused":             {get: ownSetting(func(p Properties) any { return truth(p.Paused) })},
	"proxyOnlineMode":    {get: ownSetting(func(p Properties) any { return truth(p.ProxyOnline) })},
	"velocity":           {get: ownSetting(func(p Properties) any { return truth(p.Velocity) })},
	"bungee":             {get: ownSetting(func(p Properties) any { return truth(p.Bungee) })},
	"allowNether":        {get: ownSetting(func(p Properties) any { return truth(p.AllowNether) })},
	"allowEnd":           {get: ownSetting(func(p Properties) any { return truth(p.AllowEnd) })},
}

func setting(of func(*session.Settings) any) func(*API) any {
	return func(a *API) any { return of(a.game.Sessions.Settings()) }
}

func settingFlag(of func(*session.Settings) bool) func(*API) any {
	return setting(func(s *session.Settings) any { return truth(of(s)) })
}

func ownSetting(of func(Properties) any) func(*API) any {
	return func(a *API) any { return of(a.game.Properties()) }
}

func switchOf(part func(*session.Settings) *bool) func(*API, any) bool {
	return func(a *API, v any) bool {
		n, ok := nbt.AsInt64(v)
		if ok {
			a.game.Sessions.Change(func(s *session.Settings) { *part(s) = n != 0 })
		}
		return ok
	}
}

// ServerSettings takes a snapshot for the typed Bukkit getters in one call.
// ServerGet remains available to callers that ask for a field by name.
func (o ops) ServerSettings() (ServerSettings, error) {
	a := o.api
	p, s, level := a.game.Properties(), a.game.Sessions.Settings(), a.levelInfo()
	if a.motd != nil {
		p.MOTD = *a.motd
	}
	return ServerSettings{
		Level: level.Name, Ip: p.IP, Motd: p.MOTD, ListenPort: p.Port,
		MaxPlayers: int32(s.Max), IdleTimeout: int32(s.IdleTimeout.Minutes()), PauseWhenEmpty: p.PauseAfter,
		SpawnProtection: p.SpawnProtection, ViewDistance: s.View, SimulationDistance: s.Simulation, GameMode: p.Mode,
		Whitelist: s.Whitelist, EnforceWhitelist: p.EnforceWhitelist, OnlineMode: s.Online,
		SecureChat: a.game.Sessions.Enforced(), ProxyOnlineMode: p.ProxyOnline, Velocity: p.Velocity, Bungee: p.Bungee,
		Paused: p.Paused, Hardcore: level.Hardcore, AllowFlight: s.AllowFlight, AllowNether: p.AllowNether, AllowEnd: p.AllowEnd,
	}, nil
}

func (o ops) ServerGet(field string) (any, error) {
	if table, ok := strings.CutPrefix(field, lootField); ok && o.api.game.Works != nil {
		values, known := o.api.game.Works.LootValues(key.Key(table))
		if !known {
			return nbt.NewCompound(), nil
		}
		list := nbt.NewList(nbt.String)
		for _, name := range values {
			list.Append(name)
		}
		return list, nil
	}
	get := serverFields[field].get
	if get == nil {
		return nil, fmt.Errorf("%w: the server has no field %q", ErrUnsupported, field)
	}
	return get(o.api), nil
}

// ServerSet changes a setting. The whitelist and the idle timeout outlast the server.
func (o ops) ServerSet(field string, v any) error {
	set := serverFields[field].set
	if set == nil {
		return fmt.Errorf("%w: the server has no field %q that can be set", ErrUnsupported, field)
	}
	if !set(o.api, v) {
		return fmt.Errorf("%w: %v for the field %q of the server", ErrArgument, v, field)
	}
	return nil
}

// savedChunkValues is the key of a chunk under which Paper saves what plugins keep with it.
const savedChunkValues = "ChunkBukkitValues"

func chunkValues(c *world.Column) *nbt.Compound {
	if v, ok := c.Extra.Compound(savedChunkValues); ok {
		return v
	}
	return nbt.NewCompound()
}

func (o ops) WorldChunkData(w, x, z int32) (any, error) {
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return nil, err
	}
	return chunkValues(c), nil
}

func (o ops) WorldSetChunkData(w, x, z int32, data any) error {
	values, ok := data.(*nbt.Compound)
	if !ok {
		return fmt.Errorf("%w: the data of a chunk is a compound, not a %T", ErrArgument, data)
	}
	_, c, err := o.api.chunk(w, geom.ChunkPos{X: x, Z: z})
	if err != nil {
		return err
	}
	if c.Status != world.Full {
		return unfinished(c)
	}
	if c.Extra == nil {
		c.Extra = nbt.NewCompound()
	}
	if c.Dirty = true; values.Len() == 0 {
		c.Extra.Delete(savedChunkValues)
	} else {
		c.Extra.Put(savedChunkValues, values)
	}
	return nil
}
