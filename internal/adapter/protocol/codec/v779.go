package codec

import (
	"maps"
	"reflect"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Enums that are sent by ordinal, named as in the version pack.
const (
	digActions      = "ServerboundPlayerActionPacket$Action"
	playerActions   = "ServerboundPlayerCommandPacket$Action"
	clientCommands  = "ServerboundClientCommandPacket$Action"
	packStatuses    = "ServerboundResourcePackPacket$Action"
	soundSources    = "SoundSource"
	equipmentSlots  = "EquipmentSlot"
	bossBarColors   = "BossEvent$BossBarColor"
	bossBarOverlays = "BossEvent$BossBarOverlay"
	renderTypes     = "ObjectiveCriteria$RenderType"
)

// neutral lists the constants in the order of the numbers used in packages in and out.
var neutral = map[string][]string{
	digActions: {"START_DESTROY_BLOCK", "CHANGE_DESTROY_DIRECTION", "ABORT_DESTROY_BLOCK", "STOP_DESTROY_BLOCK", "DROP_ALL_ITEMS",
		"DROP_ITEM", "RELEASE_USE_ITEM", "CANCEL_USE_ITEM", "SWAP_ITEM_WITH_OFFHAND", "STAB"},
	playerActions:   {"STOP_SLEEPING", "START_SPRINTING", "STOP_SPRINTING", "START_RIDING_JUMP", "STOP_RIDING_JUMP", "OPEN_INVENTORY", "START_FALL_FLYING"},
	clientCommands:  {"PERFORM_RESPAWN", "REQUEST_STATS", "REQUEST_GAMERULE_VALUES"},
	packStatuses:    {"SUCCESSFULLY_LOADED", "DECLINED", "FAILED_DOWNLOAD", "ACCEPTED", "DOWNLOADED", "INVALID_URL", "FAILED_RELOAD", "DISCARDED"},
	soundSources:    {"MASTER", "MUSIC", "RECORDS", "WEATHER", "BLOCKS", "HOSTILE", "NEUTRAL", "PLAYERS", "AMBIENT", "VOICE", "UI"},
	equipmentSlots:  {"MAINHAND", "OFFHAND", "FEET", "LEGS", "CHEST", "HEAD", "BODY", "SADDLE"},
	bossBarColors:   {"PINK", "BLUE", "RED", "GREEN", "YELLOW", "PURPLE", "WHITE"},
	bossBarOverlays: {"PROGRESS", "NOTCHED_6", "NOTCHED_10", "NOTCHED_12", "NOTCHED_20"},
	renderTypes:     {"INTEGER", "HEARTS"},
}

// V779 is the dialect of 26.4.1.
func V779() *Table {
	t := &Table{
		Protocol:   779,
		out:        map[reflect.Type]outEntry{},
		in:         map[string]func(*Decoder) in.Message{},
		components: map[key.Key]Shape{},
		particles:  map[key.Key]Shape{},
		metadata:   map[string]func(*Encoder, any){},
		enums:      maps.Clone(neutral),
		chunk:      chunk,
	}
	addComponents(t)
	addParticles(t)
	addMetadata(t)
	addWorld(t)
	addEntities(t)
	addContainers(t)
	addPlayer(t)
	addInterface(t)
	addServerbound(t)
	return t
}
