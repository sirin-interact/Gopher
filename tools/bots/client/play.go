package client

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	maxBundle      = 4096
	loadedAtLatest = 30 * time.Second
	batchBudget    = 7 * time.Millisecond // that a client spends on chunks in each tick
	maxChunkRate   = 64

	eventGameMode     = 3
	eventChunksFollow = 13
	eventCredits      = 4

	flagFlying       = 2
	flagMayFly       = 4
	flagInstantBuild = 8
)

// session is the state of a player. Everything here is guarded by Bot.mu.
type session struct {
	online       bool // the server checked the account
	uuid         [16]byte
	playedBefore bool
	cookies      map[string][]byte
	config       configuration
	registries   map[key.Key][]key.Key
	given        map[key.Key]any
	dimensions   []layout.Dimension

	playState
}

// playState begins anew with each login packet.
type playState struct {
	joined        bool // the login packet has arrived
	spawned       bool // the bot stands in the world and may act
	joinedAt      time.Time
	chunksFollow  bool
	self          int32
	instantBuild  bool
	mayFly        bool
	health        float32
	deadTicks     int
	bundle        int // packets in the open bundle, -1 outside of one
	chatIndex     int32
	letters       letters
	players       map[[16]byte]string
	bossBars      map[[16]byte]bool
	teams         map[string]map[string]bool
	objectives    map[string]bool
	scores        map[score]int32
	sidebar       string              // the objective there
	messages      []Message           // the latest ones
	messageCount  int                 // of all messages so far
	nextMessage   int                 // that Hear looks at
	questions     map[int32]*question // for completions
	lastQuestion  int32
	pings         map[int64]*ping
	lastPing      int64
	positioned    bool // the server has said where the player is
	view          int32
	center        geom.ChunkPos
	centered      bool
	revived       bool // in the same world, whose far chunks nobody takes back
	awake         bool // the switch to the play state is over, which takes a real client a moment
	batched       bool // a batch has begun since then
	batch         int  // chunks in the open batch, -1 outside of one
	batchStarted  time.Time
	chunkTime     time.Duration // mean time to take in a chunk
	world, former world         // former is the one before the last respawn
	body          body
	windows       windows
	maps          map[int32]*Map
	advancements  map[string]bool // that the client knows
	popped        []string        // advancements that were shown as new
	recipe        int32           // the first one of the last message about the recipe book
	digging       *digging
	sequence      int32 // of the last action on a block in this world
	oldSequence   int32 // of the last action in the former world, which the server may still acknowledge
	aborted       int   // actions without a sequence that the server may acknowledge with 0
	acknowledged  int32
}

type score struct{ objective, owner string }

type ping struct {
	sent, took time.Duration
	answered   bool
}

type question struct {
	words    []string
	answered bool
}

// world is what the bot knows about its surroundings.
type world struct {
	name     string
	dim      layout.Dimension
	columns  map[geom.ChunkPos]*column
	entities map[int32]entity
	written  map[geom.BlockPos]string // data of block entities that came alone

	leftovers map[geom.ChunkPos]bool // columns from before a respawn in the same world
}

type column struct {
	chunk *layout.Chunk
	edits map[int32]registry.State // blocks that changed since, by y<<8 | z<<4 | x
}

type entity struct {
	kind  registry.ID
	uuid  [16]byte
	pos   geom.Vec3
	stale bool // seen before a respawn in the same world, so the server may add it again
}

func newWorld(name string, dim layout.Dimension) world {
	return world{name: name, dim: dim, columns: map[geom.ChunkPos]*column{}, entities: map[int32]entity{}}
}

// handler takes a packet whose form is checked already, so reading it cannot fail.
type handler func(*Bot, *layout.Reader) error

func (b *Bot) resetPlay() {
	b.playState = playState{
		bundle: -1, batch: -1, recipe: -1, players: map[[16]byte]string{}, bossBars: map[[16]byte]bool{}, teams: map[string]map[string]bool{},
		objectives: map[string]bool{}, scores: map[score]int32{}, maps: map[int32]*Map{}, questions: map[int32]*question{}, pings: map[int64]*ping{},
	}
}

func (b *Bot) play(id int32) error {
	name := b.game.version.Name(b.state, id)
	if b.state == layout.Configuration {
		return b.configuring(name)
	}
	if !b.joined && name != "login" && name != "disconnect" {
		return unexpected(name, "before login")
	}
	if b.bundle >= 0 && name != "bundle_delimiter" {
		if b.bundle++; b.bundle > maxBundle {
			return unexpected(name, "after more than 4096 packets of a bundle")
		}
	}
	if b.options.Watch != nil {
		b.options.Watch(name, func() []string { return b.reader.Trace(b.state, id, b.entry) })
	}
	h := b.game.handlers[id]
	if h == nil {
		return nil
	}
	err := h(b, b.reader)
	if err == nil || b.options.Lenient && errors.Is(err, errOrder) {
		return nil
	}
	return fmt.Errorf("%s: %w", name, err)
}

var handlers = map[string]handler{
	"login":                     (*Bot).onLogin,
	"respawn":                   (*Bot).onRespawn,
	"bundle_delimiter":          (*Bot).onBundle,
	"start_configuration":       (*Bot).onStartConfiguration,
	"disconnect":                common("disconnect"),
	"keep_alive":                common("keep_alive"),
	"ping":                      common("ping"),
	"cookie_request":            common("cookie_request"),
	"store_cookie":              common("store_cookie"),
	"show_dialog":               common("show_dialog"),
	"custom_payload":            common("custom_payload"),
	"resource_pack_push":        common("resource_pack_push"),
	"transfer":                  common("transfer"),
	"update_tags":               (*Bot).addTags,
	"pong_response":             (*Bot).onPong,
	"game_event":                (*Bot).onGameEvent,
	"player_abilities":          (*Bot).onAbilities,
	"player_position":           (*Bot).onTeleport,
	"player_rotation":           (*Bot).onRotation,
	"set_health":                (*Bot).onHealth,
	"set_chunk_cache_center":    (*Bot).onCenter,
	"set_chunk_cache_radius":    (*Bot).onRadius,
	"chunk_batch_start":         (*Bot).onBatchStart,
	"chunk_batch_finished":      (*Bot).onBatchEnd,
	"level_chunk_with_light":    (*Bot).onChunk,
	"light_update":              (*Bot).onLight,
	"chunks_biomes":             (*Bot).onBiomes,
	"forget_level_chunk":        (*Bot).onForget,
	"block_update":              (*Bot).onBlock,
	"section_blocks_update":     (*Bot).onBlocks,
	"block_entity_data":         (*Bot).onBlockEntity,
	"block_event":               (*Bot).onBlockEvent,
	"block_changed_ack":         (*Bot).onAcknowledge,
	"add_entity":                (*Bot).onEntity,
	"remove_entities":           (*Bot).onRemoveEntities,
	"move_entity_pos":           (*Bot).onEntityStep,
	"move_entity_pos_rot":       (*Bot).onEntityStep,
	"entity_position_sync":      (*Bot).onEntitySync,
	"teleport_entity":           (*Bot).onEntityTeleport,
	"set_entity_data":           (*Bot).onEntityData,
	"map_item_data":             (*Bot).onMap,
	"set_passengers":            (*Bot).onPassengers,
	"take_item_entity":          (*Bot).onPickup,
	"move_entity_rot":           about((*layout.Reader).VarInt),
	"rotate_head":               about((*layout.Reader).VarInt),
	"set_entity_motion":         about((*layout.Reader).VarInt),
	"add_entity_motion":         about((*layout.Reader).VarInt),
	"animate":                   about((*layout.Reader).VarInt),
	"swing_animation":           about((*layout.Reader).VarInt),
	"hurt_animation":            about((*layout.Reader).VarInt),
	"damage_event":              about((*layout.Reader).VarInt),
	"set_equipment":             about((*layout.Reader).VarInt),
	"update_attributes":         about((*layout.Reader).VarInt),
	"update_mob_effect":         about((*layout.Reader).VarInt),
	"remove_mob_effect":         about((*layout.Reader).VarInt),
	"projectile_power":          about((*layout.Reader).VarInt),
	"move_minecart_along_track": about((*layout.Reader).VarInt),
	"set_camera":                about((*layout.Reader).VarInt),
	"entity_event":              about((*layout.Reader).I32),
	"set_entity_link":           about((*layout.Reader).I32),
	"player_info_update":        (*Bot).onPlayerInfo,
	"player_info_remove":        (*Bot).onPlayerInfoRemove,
	"player_chat":               (*Bot).onPlayerChat,
	"disguised_chat":            (*Bot).onServerChat,
	"system_chat":               (*Bot).onServerChat,
	"delete_chat":               (*Bot).onDeleteChat,
	"command_suggestions":       (*Bot).onSuggestions,
	"boss_event":                (*Bot).onBossBar,
	"set_player_team":           (*Bot).onTeam,
	"set_objective":             (*Bot).onObjective,
	"set_display_objective":     (*Bot).onShownObjective,
	"set_score":                 (*Bot).onScore,
	"reset_score":               (*Bot).onResetScore,
	"award_stats":               (*Bot).onUnasked,
	"game_rule_values":          (*Bot).onUnasked,
	"open_screen":               (*Bot).onOpenWindow,
	"mount_screen_open":         (*Bot).onOpenMount,
	"container_close":           (*Bot).onCloseWindow,
	"container_set_content":     (*Bot).onContent,
	"container_set_slot":        (*Bot).onSlot,
	"container_set_data":        (*Bot).onProperty,
	"set_cursor_item":           (*Bot).onCursor,
	"set_player_inventory":      (*Bot).onInventory,
	"set_held_slot":             (*Bot).onHeldSlot,
	"recipe_book_add":           (*Bot).onRecipes,
	"update_advancements":       (*Bot).onAdvancements,
}

func common(packet string) handler {
	return func(b *Bot, r *layout.Reader) error { return b.common(packet, r) }
}

// entry names what the server has put into a registry.
func (b *Bot) entry(registry key.Key, id int32) string {
	if known := b.registries[registry]; int(id) < len(known) {
		return string(known[id])
	}
	return fmt.Sprint(id)
}

func (b *Bot) onUnasked(*layout.Reader) error { return errOrder }

func (b *Bot) onLogin(r *layout.Reader) error {
	if b.joined {
		return fmt.Errorf("%w: twice", errOrder)
	}
	self := r.I32()
	r.Bool()
	var worlds []string
	for range r.VarInt() {
		worlds = append(worlds, r.Identifier())
	}
	r.VarInt()
	view := r.VarInt()
	r.VarInt()
	r.Take(3)
	b.resetPlay()
	b.joined, b.joinedAt, b.self, b.view, b.playedBefore = true, time.Now(), self, view, true
	if b.online && !b.options.Silent {
		b.introduceInPlay()
	}
	if err := b.spawnIn(r); err != nil {
		return err
	}
	rest := r.Rest()
	b.letters.strict = len(rest) > 0 && rest[len(rest)-1] != 0 // the last of the fields
	if !slices.Contains(worlds, b.world.name) {
		return fmt.Errorf("spawns in %s, which is not in the list of worlds", b.world.name)
	}
	return nil
}

// spawnIn reads where the player spawns, in the form that login and respawn share.
func (b *Bot) spawnIn(r *layout.Reader) error {
	dim, name := b.dimensions[r.VarInt()], r.Identifier()
	b.spawned, b.chunksFollow, b.positioned, b.joinedAt = false, false, false, time.Now()
	b.body, b.health, b.digging = body{}, 1, nil
	if b.world.name != name || b.world.dim != dim {
		b.former, b.world, b.centered = b.world, newWorld(name, dim), false
		b.oldSequence, b.sequence, b.acknowledged = b.sequence, 0, 0
		return nil
	}
	for id, e := range b.world.entities {
		e.stale = true
		b.world.entities[id] = e
	}
	// Nobody takes back what a player saw where it died.
	b.world.leftovers = map[geom.ChunkPos]bool{}
	for p := range b.world.columns {
		b.world.leftovers[p] = true
	}
	b.revived = true
	return nil
}

func (b *Bot) onRespawn(r *layout.Reader) error {
	if b.bundle >= 0 {
		return fmt.Errorf("%w: in a bundle", errOrder)
	}
	b.windows.close()
	return b.spawnIn(r)
}

func (b *Bot) onBundle(*layout.Reader) error {
	if b.bundle < 0 {
		b.bundle = 0
	} else {
		b.bundle = -1
	}
	return nil
}

func (b *Bot) onStartConfiguration(*layout.Reader) error {
	if b.bundle >= 0 {
		return fmt.Errorf("%w: in a bundle", errOrder)
	}
	b.send("configuration_acknowledged", nil)
	b.enterConfiguration()
	return nil
}

func (b *Bot) onPong(r *layout.Reader) error {
	id := r.I64()
	p := b.pings[id]
	if p == nil {
		return fmt.Errorf("%w: no ping with id %d", errOrder, id)
	}
	delete(b.pings, id)
	p.took, p.answered = clock.Now()-p.sent, true
	b.stats.Latency = p.took
	return nil
}

func (b *Bot) onGameEvent(r *layout.Reader) error {
	switch event, value := r.U8(), r.F32(); event {
	case eventGameMode:
		if value != float32(int32(value)) || value < 0 || value > 3 {
			return fmt.Errorf("game mode %v", value)
		}
	case eventChunksFollow:
		b.chunksFollow = true
	case eventCredits: // nobody reads them
		b.send("client_command", func(w *wire.Writer) { w.VarInt(performRespawn) })
	}
	return nil
}

func (b *Bot) onAbilities(r *layout.Reader) error {
	flags := r.U8()
	b.instantBuild, b.mayFly = flags&flagInstantBuild != 0, flags&flagMayFly != 0
	b.body.flying = flags&flagFlying != 0
	return nil
}

func (b *Bot) onHealth(r *layout.Reader) error {
	health, food := r.F32(), r.VarInt()
	if food < 0 || food > 20 {
		return fmt.Errorf("food is %d", food)
	}
	b.health = health
	return nil
}

const (
	relativeX = 1 << iota
	relativeY
	relativeZ
	relativeYaw
	relativePitch
	relativeVelocityX
	relativeVelocityY
	relativeVelocityZ
)

func (b *Bot) onTeleport(r *layout.Reader) error {
	id := r.VarInt()
	pos, vel := vec(r), vec(r)
	rot := geom.Rot{Yaw: r.F32(), Pitch: r.F32()}
	relative := r.I32()
	if b.spawned {
		b.stats.Corrections++
	}
	if b.body.goal != nil {
		b.body.goal.nearest = math.Inf(1)
	}
	b.positioned = true
	at := &b.body
	add := func(flag int32, v *float64, change float64) {
		if relative&flag == 0 {
			*v = 0
		}
		*v += change
	}
	add(relativeX, &at.pos.X, pos.X)
	add(relativeY, &at.pos.Y, pos.Y)
	add(relativeZ, &at.pos.Z, pos.Z)
	add(relativeVelocityX, &at.vel.X, vel.X)
	add(relativeVelocityY, &at.vel.Y, vel.Y)
	add(relativeVelocityZ, &at.vel.Z, vel.Z)
	if relative&relativeYaw != 0 {
		rot.Yaw += at.rot.Yaw
	}
	if relative&relativePitch != 0 {
		rot.Pitch += at.rot.Pitch
	}
	at.rot = geom.Rot{Yaw: rot.Yaw, Pitch: min(max(rot.Pitch, -90), 90)}
	at.sentPos, at.sentRot = at.pos, at.rot
	later := b.game.habits.movesAfterwards
	b.send("accept_teleportation", func(w *wire.Writer) {
		if w.VarInt(id); !later {
			at.write(w)
		}
	})
	if later {
		b.send("move_player_pos_rot", func(w *wire.Writer) {
			at.write(w)
			w.U8(0)
		})
	}
	return nil
}

func (b *Bot) onRotation(r *layout.Reader) error {
	yaw, relativeYaw, pitch, relativePitch := r.F32(), r.Bool(), r.F32(), r.Bool()
	if relativeYaw {
		yaw += b.body.rot.Yaw
	}
	if relativePitch {
		pitch += b.body.rot.Pitch
	}
	b.body.rot = geom.Rot{Yaw: yaw, Pitch: min(max(pitch, -90), 90)}
	return nil
}

func vec(r *layout.Reader) geom.Vec3 { return geom.Vec3{X: r.F64(), Y: r.F64(), Z: r.F64()} }

func blockPos(r *layout.Reader) geom.BlockPos {
	x, y, z := r.BlockPos()
	return geom.BlockPos{X: x, Y: y, Z: z}
}

func floor(v float64) int32 { return int32(math.Floor(v)) }
