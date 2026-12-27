package codec

import (
	"fmt"
	"slices"
	"strings"
)

// Enums that are sent by ordinal, and one class of numbered constants, named as in the version pack.
const (
	digActions      = "ServerboundPlayerActionPacket$Action"
	playerActions   = "ServerboundPlayerCommandPacket$Action"
	clientCommands  = "ServerboundClientCommandPacket$Action"
	packStatuses    = "ServerboundResourcePackPacket$Action"
	infoActions     = "ClientboundPlayerInfoUpdatePacket$Action"
	bossBarActions  = "ClientboundBossEventPacket$OperationType"
	animations      = "ClientboundAnimatePacket"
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
	playerActions:  {"STOP_SLEEPING", "START_SPRINTING", "STOP_SPRINTING", "START_RIDING_JUMP", "STOP_RIDING_JUMP", "OPEN_INVENTORY", "START_FALL_FLYING"},
	clientCommands: {"PERFORM_RESPAWN", "REQUEST_STATS", "REQUEST_GAMERULE_VALUES"},
	packStatuses:   {"SUCCESSFULLY_LOADED", "DECLINED", "FAILED_DOWNLOAD", "ACCEPTED", "DOWNLOADED", "INVALID_URL", "FAILED_RELOAD", "DISCARDED"},
	infoActions: {"ADD_PLAYER", "INITIALIZE_CHAT", "UPDATE_GAME_MODE", "UPDATE_LISTED", "UPDATE_LATENCY", "UPDATE_DISPLAY_NAME",
		"UPDATE_LIST_ORDER", "UPDATE_HAT"},
	bossBarActions:  {"ADD", "REMOVE", "UPDATE_PROGRESS", "UPDATE_NAME", "UPDATE_STYLE", "UPDATE_PROPERTIES"},
	animations:      {"SWING_MAIN_HAND", "SWING_OFF_HAND", "WAKE_UP", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"},
	soundSources:    {"MASTER", "MUSIC", "RECORDS", "WEATHER", "BLOCKS", "HOSTILE", "NEUTRAL", "PLAYERS", "AMBIENT", "VOICE", "UI"},
	equipmentSlots:  {"MAINHAND", "OFFHAND", "FEET", "LEGS", "CHEST", "HEAD", "BODY", "SADDLE"},
	bossBarColors:   {"PINK", "BLUE", "RED", "GREEN", "YELLOW", "PURPLE", "WHITE"},
	bossBarOverlays: {"PROGRESS", "NOTCHED_6", "NOTCHED_10", "NOTCHED_12", "NOTCHED_20"},
	renderTypes:     {"INTEGER", "HEARTS"},
}

// bindEnums takes every number from the pack: a wrong one would be read or written without any error.
func (c *Codec) bindEnums() (problems []error) {
	c.toWire, c.fromWire = map[string][]int16{}, map[string][]int16{}
	for name, constants := range neutral {
		order := c.data.Enums[name]
		if order == nil {
			problems = append(problems, fmt.Errorf("no enum %s", name))
			continue
		}
		to, from := slices.Repeat([]int16{-1}, len(constants)), slices.Repeat([]int16{-1}, len(order))
		for i, constant := range order {
			at := slices.IndexFunc(constants, func(s string) bool { return strings.EqualFold(s, constant) })
			if at >= 0 {
				to[at], from[i] = int16(i), int16(at)
			} else if constant != "" {
				problems = append(problems, fmt.Errorf("unknown constant %s.%s", name, constant))
			}
		}
		c.toWire[name], c.fromWire[name] = to, from
	}
	return problems
}
