package codec

import (
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func plainText(s string) *text.Text { t := text.Plain(s); return &t }

func ptr[T any](v T) *T { return &v }

var (
	testID    = [16]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}
	overworld = key.MC("overworld")
	origin    = geom.Vec3{X: 1, Y: 2, Z: 3}
	far       = geom.Vec3{X: 1.5, Y: 64, Z: -2.5}
	far2      = geom.BlockPos{X: 18357644, Y: 831, Z: -20882616}
	near      = geom.BlockPos{X: 1, Y: 2, Z: 3}
	nether    = &out.Death{World: key.MC("the_nether"), Pos: near}
	blade     = item.Stack{Item: 1073, Count: 1, Patch: &item.Patch{
		Set: []item.Value{{Type: 3, Data: int32(5)}, {Type: 6, Data: "Blade"}}, Removed: []registry.ID{12}}}
)

// outVectors come from the codec of the official server. The name is that of the golden case, "" for a case built here by hand.
var outVectors = []struct {
	golden, packet string
	message        out.Message
	hex            string
}{
	{"minecraft:add_entity", "add_entity", &out.AddEntity{ID: 300, UUID: testID, Type: 103, Pos: far, Vel: geom.Vec3{X: 0.1, Y: -0.25, Z: 1.5},
		Rot: geom.Rot{Yaw: 90, Pitch: 10}, HeadYaw: 45}, "ac0200112233445566778899aabbccddeeff673ff80000000000004050000000000000c0040000000000009219dffcdffe07402000"},
	{"minecraft:add_entity [zero motion, data]", "add_entity", &out.AddEntity{ID: 301, UUID: testID, Type: 52, Data: 1}, "ad0200112233445566778899aabbccddeeff340000000000000000000000000000000000000000000000000000000001"},
	{"minecraft:add_entity_motion", "add_entity_motion", &out.EntityImpulse{ID: 300, Vel: geom.Vec3{Y: 0.42}}, "ac02f9ff7fff6b81"},
	{"minecraft:animate [action 0]", "animate", &out.Animation{ID: 300, Code: out.WakeUp}, "ac0200"},
	{"minecraft:animate [action 1]", "animate", &out.Animation{ID: 300, Code: out.CriticalHit}, "ac0201"},
	{"minecraft:animate [action 2]", "animate", &out.Animation{ID: 300, Code: out.MagicCriticalHit}, "ac0202"},
	{"minecraft:swing_animation", "swing_animation", &out.Animation{ID: 300, Code: out.SwingMain}, "ac02000106"},
	{"swing_animation [hand]", "swing_animation", &out.Animation{ID: 300, Code: out.SwingOff}, "ac02010106"},
	{"", "swing_animation", &out.ArmSwing{ID: 300, Kind: 1, Ticks: 6}, "ac02000106"},
	{"", "swing_animation", &out.ArmSwing{ID: 300, Off: true, Kind: 2, Ticks: 300}, "ac020102ac02"},
	{"minecraft:entity_position_sync [linear]", "entity_position_sync", &out.EntitySync{ID: 300, Pos: far, Rot: geom.Rot{Yaw: 90, Pitch: 10}, HeadYaw: 45, OnGround: true}, "ac02003ff80000000000004050000000000000c00400000000000042b40000412000004234000001"},
	{"minecraft:move_entity_pos", "move_entity_pos", &out.EntityMove{ID: 300, DX: 0x1000, DY: -1, DZ: 0x800, HasPos: true, OnGround: true}, "ac02011000ffff0800"},
	{"minecraft:move_entity_pos_rot", "move_entity_pos_rot", &out.EntityMove{ID: 300, DX: 0x1000, DY: -1, DZ: 0x800, Rot: geom.Rot{Yaw: 90, Pitch: -9.84375}, HasPos: true, HasRot: true, OnGround: true}, "ac02011000ffff080040f9"},
	{"minecraft:move_entity_rot", "move_entity_rot", &out.EntityMove{ID: 300, Rot: geom.Rot{Yaw: 90, Pitch: -9.84375}, HasRot: true}, "ac020040f9"},
	{"minecraft:rotate_head", "rotate_head", &out.EntityHead{ID: 300, Yaw: 45}, "ac0220"},
	{"minecraft:set_entity_motion", "set_entity_motion", &out.EntityVelocity{ID: 300, Vel: geom.Vec3{X: 0.1, Y: -0.25, Z: 1.5}}, "ac029219dffcdffe"},
	{"", "move_minecart_along_track", &out.CartPath{ID: 300, Steps: []out.CartStep{{Pos: origin, Vel: geom.Vec3{X: 1, Z: -2}, Rot: geom.Rot{Yaw: 90, Pitch: -45}, Weight: 0.5}}},
		"ac0201" + "3ff000000000000040000000000000004008000000000000" + "3ff00000000000000000000000000000c000000000000000" + "40e03f000000"},
	{"minecraft:remove_entities", "remove_entities", &out.RemoveEntities{IDs: []int32{1, 300}}, "0201ac02"},
	{"minecraft:set_entity_data [empty]", "set_entity_data", &out.EntityData{ID: 300, Type: 103}, "ac02ff"},
	{"minecraft:set_equipment", "set_equipment", &out.Equipment{ID: 300, Slots: []out.EquipmentSlot{{Slot: 0, Item: item.Stack{Item: 1, Count: 1}}, {Slot: 5}}}, "ac0280010100000500"},
	{"minecraft:update_attributes", "update_attributes", &out.Attributes{ID: 300, Values: []out.Attribute{{ID: 26, Base: 0.25,
		Modifiers: []out.Modifier{{Key: key.MC("sprinting"), Amount: 0.3, Op: 2}}}}}, "ac02011a3fd000000000000001136d696e6563726166743a737072696e74696e673fd333333333333302"},
	{"minecraft:update_mob_effect [blend]", "update_mob_effect", &out.Effect{ID: 300, Amplifier: 1, Duration: 600, Flags: 14}, "ac020001d8040e"},
	{"minecraft:update_mob_effect [infinite ambient]", "update_mob_effect", &out.Effect{ID: 300, Amplifier: 255, Duration: -1, Flags: 1}, "ac0200ff01ffffffff0f01"},
	{"minecraft:remove_mob_effect", "remove_mob_effect", &out.RemoveEffect{ID: 300}, "ac0200"},
	{"minecraft:damage_event [no source]", "damage_event", &out.Hurt{ID: 300, Type: 10, Cause: -1, Direct: -1}, "ac020a000000"},
	{"minecraft:damage_event [entity + pos]", "damage_event", &out.Hurt{ID: 300, Cause: 5, Direct: 6, At: &origin}, "ac02000607013ff000000000000040000000000000004008000000000000"},
	{"minecraft:entity_event", "entity_event", &out.EntityStatus{ID: 300, Code: registry.EntityEvent{Number: 35}}, "0000012c23"},
	{"minecraft:set_passengers [empty]", "set_passengers", &out.Passengers{ID: 300}, "ac0200"},
	{"minecraft:set_entity_link [leash]", "set_entity_link", &out.Leash{ID: 300, Holder: 5}, "0000012c00000005"},
	{"minecraft:take_item_entity", "take_item_entity", &out.Pickup{Item: 7, By: 300, Count: 64}, "07ac0240"},
	{"minecraft:open_screen", "open_screen", &out.OpenScreen{Container: 1, Menu: 2, Title: text.Text{Value: nbt.NewCompound().Put("translate", "container.chest")}}, "01020a0800097472616e736c617465000f636f6e7461696e65722e636865737400"},
	{"", "mount_screen_open", &out.MountScreen{Container: 1, Columns: 5, Mount: 300}, "01050000012c"},
	{"minecraft:container_close", "container_close", &out.CloseScreen{Container: 1}, "01"},
	{"minecraft:container_set_content", "container_set_content", &out.Contents{State: 5, Items: []item.Stack{{Item: 1, Count: 64}, {}, blade}}, "000503400100000001b1080201030506080005426c6164650c00"},
	{"minecraft:container_set_slot", "container_set_slot", &out.Slot{Container: 1, State: 6, Slot: 36, Item: item.Stack{Item: 1, Count: 3}}, "0106002403010000"},
	{"minecraft:container_set_data", "container_set_data", &out.ContainerProperty{Container: 1, Prop: 2, Value: 200}, "01000200c8"},
	{"minecraft:set_cursor_item", "set_cursor_item", &out.CursorItem{Item: item.Stack{Item: 1, Count: 2}}, "02010000"},
	{"minecraft:merchant_offers", "merchant_offers", &out.Offers{Container: 1, List: []item.Offer{{First: item.Stack{Item: 1036, Count: 3},
		Second: item.Stack{Item: 1170, Count: 1}, Result: item.Stack{Item: 1090, Count: 6}, MaxUses: 16, XP: 2, PriceFactor: 0.05}}, Level: 2, XP: 10, Progress: true},
		"01018c08030006c2080000019209010000000000000000001000000002000000003d4ccccd00000000020a0100"},
	{"", "merchant_offers", &out.Offers{Container: 1, List: []item.Offer{{First: blade, Result: item.Stack{Item: 1, Count: 1}, Uses: 7, MaxUses: 7, Discount: -2, Demand: 3}}, Restock: true},
		"0101" + "b10801" + "02" + "0305" + "06080005426c616465" + "01010000" + "0001" + "00000007" + "00000007" + "00000000" + "fffffffe" + "00000000" + "00000003" + "00000001"},
	{"minecraft:set_held_slot", "set_held_slot", &out.HeldSlot{Slot: 3}, "03"},
	{"minecraft:open_book", "open_book", &out.OpenBook{}, "00"},
	{"", "tag_query", &out.QueriedData{ID: 300}, "ac0200"},
	{"", "tag_query", &out.QueriedData{ID: 1, Data: nbt.NewCompound().Put("a", int8(1))}, "010a0100016101" + "00"},
	{"", "ticking_state", &out.TickRate{Rate: 20, Frozen: true}, "41a0000001"},
	{"", "ticking_step", &out.TickSteps{Steps: 300}, "ac02"},
	{"", "set_camera", &out.Camera{ID: 300}, "ac02"},
	{"", "update_tags", &out.Tags{Tags: map[key.Key]map[key.Key][]registry.ID{"minecraft:item": {"a:b": {1, 300}, "a:a": {}}, "a:unknown": {"a:b": {1}}}},
		"010e6d696e6563726166743a6974656d02" + "03613a6100" + "03613a620201ac02"},
	{"minecraft:set_health", "set_health", &out.Health{Health: 17.5, Food: 18, Saturation: 4.5}, "418c00001240900000"},
	{"", "cooldown", &out.Cooldown{Group: "a:b", Ticks: 100}, "03613a6264"},
	{"move_vehicle [hand]", "move_vehicle", &out.VehicleMove{Pos: geom.Vec3{X: 1, Y: 2, Z: 3}, Rot: geom.Rot{Yaw: 90, Pitch: 10}}, "3ff00000000000004000000000000000400800000000000042b4000041200000"},
	{"minecraft:set_experience", "set_experience", &out.Experience{Bar: 0.5, Level: 7, Total: 100}, "3f0000000764"},
	{"minecraft:player_abilities [creative]", "player_abilities", &out.Abilities{Flags: 13, Fly: 0.05, Walk: 0.1}, "0d3d4ccccd3dcccccd"},
	{"", "update_recipes", &out.Recipes{Data: out.RecipeData{Sets: map[key.Key][]registry.ID{"a:b": {1, 67}},
		Stonecutter: []out.StonecutterRecipe{{Input: []registry.ID{6}, Result: item.Stack{Item: 838, Count: 2}}}}}, "0103613a62020143" + "01" + "020605c606020000"},
	{"minecraft:block_changed_ack", "block_changed_ack", &out.BlockAck{Seq: 17}, "11"},
	{"minecraft:block_destruction", "block_destruction", &out.BreakProgress{Entity: 300, Pos: far2, Stage: 5}, "ac024607632c15b4833f05"},
	{"minecraft:block_entity_data", "block_entity_data", &out.BlockEntityData{Pos: far2, Type: 1, Data: nbt.NewCompound().Put("s", "hi").Put("n", int32(7))}, "4607632c15b4833f010a08000173000268690300016e0000000700"},
	{"minecraft:block_event", "block_event", &out.BlockEvent{Pos: far2, A: 1, B: 1, Block: 245}, "4607632c15b4833f0101f501"},
	{"minecraft:block_update", "block_update", &out.BlockChange{Pos: far2, State: 5474}, "4607632c15b4833fe22a"},
	{"minecraft:level_event", "level_event", &out.WorldEvent{Code: registry.LevelEvent{Number: 2001}, Pos: far2, Data: 1}, "000007d14607632c15b4833f0000000100"},
	{"minecraft:forget_level_chunk", "forget_level_chunk", &out.ForgetChunk{Pos: geom.ChunkPos{X: -3, Z: 5}}, "00000005fffffffd"},
	{"minecraft:set_chunk_cache_center", "set_chunk_cache_center", &out.Center{X: -3, Z: 5}, "fdffffff0f05"},
	{"minecraft:set_chunk_cache_radius", "set_chunk_cache_radius", &out.ViewDistance{Chunks: 12}, "0c"},
	{"minecraft:set_simulation_distance", "set_simulation_distance", &out.SimulationDistance{Chunks: 10}, "0a"},
	{"minecraft:chunk_batch_finished", "chunk_batch_finished", &out.BatchEnd{Chunks: 9}, "09"},
	{"minecraft:chunk_batch_start", "chunk_batch_start", &out.BatchStart{}, ""},
	{"minecraft:section_blocks_update [decoded from hand-built bytes]", "section_blocks_update", &out.SectionChange{X: -3, Y: 4, Z: 5, Cells: []out.Cell{{Index: 0x123, State: 1}, {Index: 0xFFF, State: 5474}}}, "fffff4000050000402a322ffdfd80a"},
	{"minecraft:explode [silent]", "explode", &out.Explosion{At: origin, Radius: 4, Particle: registry.None, Sound: registry.None}, "3ff0000000000000400000000000000040080000000000004080000000000000000000"},
	{"", "explode", &out.Explosion{At: origin, Radius: 4, Blocks: 12, Particle: 29, Sound: 501},
		"3ff000000000000040000000000000004008000000000000" + "40800000" + "0000000c" + "011d" + "01f603" + "00"},
	{"", "explode", &out.Explosion{At: origin, Radius: 4, Blocks: 12, Particle: 29, Sound: 501, Debris: true},
		"3ff000000000000040000000000000004008000000000000" + "40800000" + "0000000c" + "011d" + "01f603" + "02" + "45" + "3f0000003f80000001" + "48" + "3f8000003f80000001"},
	{"", "level_particles", &out.Particles{Type: 40, Force: true, At: origin, Spread: [3]float32{0.1, 0.2, 0.3}, Speed: 0.5, Count: 10},
		"280100" + "3ff000000000000040000000000000004008000000000000" + "3dcccccd3e4ccccd3e99999a" + "3f0000003f0000003f000000" + "0a00"},
	{"minecraft:sound [registered]", "sound", &out.Sound{ID: 1145, At: far, Entity: -1, Volume: 1, Pitch: 1, Seed: 7}, "fa08000000000c00000200ffffffec3f8000003f8000000000000000000007"},
	{"minecraft:sound [direct with fixed range]", "sound", &out.Sound{ID: registry.None, Name: "my:sound", Range: 16, Source: 7, At: far, Entity: -1, Volume: 1, Pitch: 0.5, Seed: 7}, "00086d793a736f756e640141800000070000000c00000200ffffffec3f8000003f0000000000000000000007"},
	{"minecraft:sound_entity", "sound_entity", &out.Sound{ID: 1145, Source: 10, Entity: 300, Volume: 1, Pitch: 1, Seed: 7}, "fa080aac023f8000003f8000000000000000000007"},
	{"minecraft:stop_sound [all]", "stop_sound", &out.StopSound{Source: -1}, "00"},
	{"minecraft:stop_sound [source]", "stop_sound", &out.StopSound{Source: 1}, "0101"},
	{"minecraft:stop_sound [name]", "stop_sound", &out.StopSound{Source: -1, Name: "a:b"}, "0203613a62"},
	{"minecraft:stop_sound [both]", "stop_sound", &out.StopSound{Source: 1, Name: "a:b"}, "030103613a62"},
	{"minecraft:map_item_data [patch + decoration]", "map_item_data", &out.MapData{ID: 3, Scale: 1, Marked: true, Marks: []chart.Mark{{X: -5, Y: 7, Turn: 8, Name: "x"}},
		Areas: []chart.Area{{X: 1, Y: 2, W: 2, H: 1}}, Pixels: &chart.Pixels{2*chart.Side + 1: 4, 2*chart.Side + 2: 5}}, "030100010100fb0708010800017802010102020405"},
	{"minecraft:map_item_data [no changes]", "map_item_data", &out.MapData{ID: 3, Scale: 1, Locked: true}, "0301010000"},
	{"minecraft:initialize_border", "initialize_border", &out.Border{From: 5.9999968e7, To: 5.9999968e7, MaxSize: 29999984, Warn: 5, WarnTime: 15}, "00000000000000000000000000000000418c9c3700000000418c9c370000000000f086a70e050f"},
	{"minecraft:game_event", "game_event", &out.Event{Code: 7, Value: 0.5}, "073f000000"},
	{"minecraft:set_time", "set_time", &out.Time{Game: 1000, Clocks: []out.Clock{{Ticks: 6000, Rate: 1}}}, "00000000000003e80100f02e000000003f800000"},
	{"set_time [heartbeat]", "set_time", &out.Time{Game: 1000}, "00000000000003e800"},
	{"minecraft:open_sign_editor", "open_sign_editor", &out.OpenSign{Pos: far2}, "4607632c15b4833f00"},
	{"open_sign_editor [front hand]", "open_sign_editor", &out.OpenSign{Pos: near, Front: true}, "000000400000300201"},
	{"minecraft:set_default_spawn_position", "set_default_spawn_position", &out.SpawnPoint{World: overworld, Pos: geom.BlockPos{X: 1, Y: 64, Z: 3}, Rot: geom.Rot{Yaw: 90}}, "136d696e6563726166743a6f766572776f726c64000000400000304042b4000000000000"},
	{"minecraft:boss_event [add]", "boss_event", &out.BossBar{ID: testID, Title: text.Plain("Boss"), Value: 0.5, Color: 5, Style: 2, Flags: 5}, "00112233445566778899aabbccddeeff00080004426f73733f000000050205"},
	{"minecraft:boss_event [remove]", "boss_event", &out.BossBar{ID: testID, Op: 1}, "00112233445566778899aabbccddeeff01"},
	{"minecraft:boss_event [progress]", "boss_event", &out.BossBar{ID: testID, Op: 2, Value: 0.5}, "00112233445566778899aabbccddeeff023f000000"},
	{"minecraft:boss_event [name]", "boss_event", &out.BossBar{ID: testID, Op: 3, Title: text.Plain("Boss")}, "00112233445566778899aabbccddeeff03080004426f7373"},
	{"minecraft:boss_event [style]", "boss_event", &out.BossBar{ID: testID, Op: 4, Color: 5, Style: 2}, "00112233445566778899aabbccddeeff040502"},
	{"minecraft:boss_event [properties]", "boss_event", &out.BossBar{ID: testID, Op: 5, Flags: 5}, "00112233445566778899aabbccddeeff0505"},
	{"minecraft:waypoint [track position]", "waypoint", &out.Waypoint{ID: testID, Kind: 1, Color: 0x123456, Place: geom.BlockPos{X: 1, Y: -64, Z: 3}}, "000100112233445566778899aabbccddeeff116d696e6563726166743a64656661756c74011234560101c0ffffff0f03"},
	{"minecraft:waypoint [update chunk]", "waypoint", &out.Waypoint{ID: testID, Op: 2, Kind: 2, Color: 0x123456, Place: geom.BlockPos{X: -3, Z: 5}}, "020100112233445566778899aabbccddeeff116d696e6563726166743a64656661756c740112345602fdffffff0f05"},
	{"minecraft:waypoint [track azimuth]", "waypoint", &out.Waypoint{ID: testID, Kind: 3, Color: -1, Angle: 1.5}, "000100112233445566778899aabbccddeeff116d696e6563726166743a64656661756c7400033fc00000"},
	{"minecraft:waypoint [untrack]", "waypoint", &out.Waypoint{ID: testID, Op: 1, Color: -1}, "010100112233445566778899aabbccddeeff116d696e6563726166743a64656661756c740000"},
	{"minecraft:set_objective [remove]", "set_objective", &out.Objective{Name: "kills", Op: 1}, "056b696c6c7301"},
	{"minecraft:set_objective [change, no format]", "set_objective", &out.Objective{Name: "kills", Op: 2, Title: text.Plain("Kills"), Hearts: true}, "056b696c6c73020800054b696c6c730100"},
	{"minecraft:set_display_objective [sidebar]", "set_display_objective", &out.ShowObjective{Slot: 1, Name: "kills"}, "01056b696c6c73"},
	{"minecraft:set_display_objective [clear]", "set_display_objective", &out.ShowObjective{}, "0000"},
	{"minecraft:set_score [plain]", "set_score", &out.Score{Owner: "Steve", Objective: "kills", Value: 5}, "055374657665056b696c6c73050000"},
	{"minecraft:reset_score [one]", "reset_score", &out.Score{Owner: "Steve", Objective: "kills", Remove: true}, "05537465766501056b696c6c73"},
	{"minecraft:reset_score [all]", "reset_score", &out.Score{Owner: "Steve", Remove: true}, "05537465766500"},
	{"minecraft:set_objective [add, blank format]", "set_objective", &out.Objective{Name: "kills", Title: text.Plain("Kills"), Hearts: true, Format: nbt.NewCompound().Put("type", "blank")}, "056b696c6c73000800054b696c6c73010100"},
	{"minecraft:set_score [display + fixed]", "set_score", &out.Score{Owner: "Steve", Objective: "kills", Value: -5, Shown: plainText("S"),
		Format: nbt.NewCompound().Put("type", "minecraft:fixed").Put("value", "five")}, "055374657665056b696c6c73fbffffff0f0108000153010208000466697665"},
	{"minecraft:set_score [styled]", "set_score", &out.Score{Owner: "Steve", Objective: "kills", Value: 5,
		Format: nbt.NewCompound().Put("type", "styled").PutBool("bold", true)}, "055374657665056b696c6c73050001010a010004626f6c640100"},
	{"minecraft:show_dialog [registry holder]", "show_dialog", &out.Dialog{ID: 2}, "03"},
	{"minecraft:show_dialog [inline notice]", "show_dialog", &out.Dialog{ID: registry.None, Body: nbt.NewCompound().Put("action", nbt.NewCompound().Put("label", "OK")).
		Put("title", "Hi").Put("type", "minecraft:notice")}, "000a0a0006616374696f6e0800056c6162656c00024f4b000800057469746c65000248690800047479706500106d696e6563726166743a6e6f7469636500"},
	{"minecraft:clear_dialog", "clear_dialog", &out.Dialog{ID: registry.None}, ""},
	{"minecraft:game_rule_values", "game_rule_values", &out.Rules{Values: []out.Rule{{Name: "minecraft:advance_time", Value: "true"}}}, "01166d696e6563726166743a616476616e63655f74696d650474727565"},
	{"minecraft:award_stats", "award_stats", &out.Statistics{Values: []out.Statistic{{Kind: 8, Entry: 23, Value: 12}}}, "0108170c"},
	{"minecraft:award_stats [item stat]", "award_stats", &out.Statistics{Values: []out.Statistic{{Kind: 2, Entry: 1, Value: 300}}}, "010201ac02"},
	{"minecraft:set_player_team [create]", "set_player_team", &out.Team{Name: "red", Title: text.Plain("red"), Prefix: text.Plain("[R]"), Color: 12, Flags: 3, Members: []string{"Steve"}}, "03726564000800037265640800035b525d0800000000010c0301055374657665"},
	{"set_player_team [modify, no colour]", "set_player_team", &out.Team{Name: "red", Op: 2, Title: text.Plain("red"), Tags: 2, Collision: 3, Color: -1, Flags: 1}, "037265640208000372656408000008000002030001"},
	{"minecraft:set_player_team [remove]", "set_player_team", &out.Team{Name: "red", Op: 1}, "0372656401"},
	{"minecraft:set_player_team [join]", "set_player_team", &out.Team{Name: "red", Op: 3, Members: []string{"Alex"}}, "03726564030104416c6578"},
	{"minecraft:set_player_team [leave]", "set_player_team", &out.Team{Name: "red", Op: 4, Members: []string{"Alex"}}, "03726564040104416c6578"},
	{"minecraft:tab_list", "tab_list", &out.TabHeader{Header: text.Plain("h"), Footer: text.Plain("f")}, "0800016808000166"},
	{"minecraft:keep_alive", "keep_alive", &out.KeepAlive{ID: 123456789}, "00000000075bcd15"},
	{"minecraft:pong_response", "pong_response", &out.Pong{Time: 99}, "0000000000000063"},
	{"minecraft:disconnect", "disconnect", &out.Disconnect{Reason: text.Plain("bye")}, "080003627965"},
	{"minecraft:system_chat", "system_chat", &out.SystemChat{Text: text.Plain("hi")}, "080002686900"},
	{"minecraft:set_action_bar_text", "set_action_bar_text", &out.ActionBar{Text: text.Text{Value: nbt.NewCompound().Put("color", "red").Put("text", "A")}},
		"0a080005636f6c6f7200037265640800047465787400014100"},
	{"minecraft:custom_payload [brand]", "custom_payload", &out.Payload{Channel: key.MC("brand"), Data: []byte("\x07vanilla")}, "0f6d696e6563726166743a6272616e640776616e696c6c61"},
	{"minecraft:resource_pack_pop", "resource_pack_pop", &out.Pack{ID: testID}, "0100112233445566778899aabbccddeeff"},
	{"minecraft:resource_pack_push", "resource_pack_push", &out.Pack{ID: testID, URL: "https://a.b/p.zip", Required: true, Prompt: plainText("p")}, "00112233445566778899aabbccddeeff1168747470733a2f2f612e622f702e7a697000010108000170"},
	{"minecraft:player_position", "player_position", &out.Position{ID: 3, Pos: origin, Rot: geom.Rot{Yaw: 90, Pitch: 10}, Relative: 24}, "033ff00000000000004000000000000000400800000000000000000000000000000000000000000000000000000000000042b400004120000000000018"},
	{"minecraft:player_info_remove", "player_info_remove", &out.PlayerInfoRemove{IDs: [][16]byte{testID}}, "0100112233445566778899aabbccddeeff"},
	{"minecraft:player_info_update [all 8 actions, decoded from hand-built bytes]", "player_info_update", &out.PlayerInfo{Mask: 0xFF, Entries: []out.InfoEntry{{ID: testID, Name: "Steve",
		Properties: []out.Property{{Name: "textures", Value: "dmFsdWU="}}, Mode: 1, Listed: true, Latency: 42, Order: 5, Hat: true}}}, "ff0100112233445566778899aabbccddeeff0553746576650108746578747572657308646d46736457553d000001012a000501"},
	{"minecraft:login", "login", &out.Login{Entity: 300, Worlds: []key.Key{overworld}, MaxPlayers: 20, View: 12, Simulation: 10, DeathScreen: true,
		Spawn: out.Spawn{World: overworld, Previous: -1, Death: nether, SeaLevel: 63}, Online: true}, "0000012c0001136d696e6563726166743a6f766572776f726c64140c0a00010000136d696e6563726166743a6f766572776f726c6400000001146d696e6563726166743a7468655f6e65746865720000004000003002003f0100"},
	{"minecraft:respawn", "respawn", &out.Respawn{Spawn: out.Spawn{World: overworld, Previous: -1, Death: nether, SeaLevel: 63}, Keep: 3}, "00136d696e6563726166743a6f766572776f726c6400000001146d696e6563726166743a7468655f6e65746865720000004000003002003f03"},
	{"respawn", "respawn", &out.Respawn{Spawn: out.Spawn{World: overworld, Seed: 1234, Mode: 1, Death: nether, SeaLevel: 63}, Keep: 3}, "00136d696e6563726166743a6f766572776f726c6401010001146d696e6563726166743a7468655f6e65746865720000004000003002003f03"},
	{"minecraft:start_configuration", "start_configuration", &out.Reconfigure{}, ""},
	{"", "store_cookie", &out.StoreCookie{Key: "a:b", Data: []byte{1, 2}}, "03613a62020102"},
	{"", "cookie_request", &out.AskCookie{Key: "a:b"}, "03613a62"},
	{"", "transfer", &out.Transfer{Host: "a.b", Port: 300}, "03612e62ac0200"},
	{"", "server_links", &out.Links{List: []out.Link{{Kind: 6, URL: "u"}, {Title: plainText("t"), URL: "v"}}}, "02010601750008000174" + "0176"},
	{"", "custom_report_details", &out.ReportDetails{List: []out.Detail{{Title: "a", Text: "b"}}}, "0101610162"},
	{"", "post_effects", &out.PostEffects{List: []key.Key{"a:b"}}, "0103613a62"},
	{"", "player_look_at", &out.LookAt{FromEyes: true, At: origin, Entity: 7, ToEyes: true}, "013ff000000000000040000000000000004008000000000000010701"},
	{"", "custom_chat_completions", &out.ChatWords{Op: 2, List: []string{"hi"}}, "0201026869"},
	{"", "waypoint", &out.Waypoint{ID: testID, Kind: 1, Color: -1, Style: "a:b", Place: near}, "000100112233445566778899aabbccddeeff03613a620001010203"},
	{"", "player_chat", &out.PlayerChat{Sender: testID, Content: "hi", Time: 1700000000000, Name: text.Plain("Steve"), Shown: plainText("HI"), Target: plainText("x")},
		"00" + "00112233445566778899aabbccddeeff" + "0000" + "026869" + "0000018bcfe56800" + "0000000000000000" + "00" + "0108000248" + "49" + "00" + "01" + "0800055374657665" + "0108000178"},
	{"", "player_chat", &out.PlayerChat{Sender: testID, Content: "HI", Name: text.Plain("Steve"), Type: registry.None, Shown: plainText("HI"),
		Proof: &signed.Message{Index: 300, Content: "hi", Time: 1700000000000, Salt: 1, Signature: new(signed.Signature), Seen: []*signed.Signature{new(signed.Signature)}}},
		"00" + "00112233445566778899aabbccddeeff" + "ac02" + "01" + strings.Repeat("00", 256) + "026869" + "0000018bcfe56800" + "0000000000000001" + "0100" + strings.Repeat("00", 256) + "010800024849" +
			"00" + "00" + strings.Repeat("02257301020a00", 2) + "0800055374657665" + "00"},
	{"", "disguised_chat", &out.DisguisedChat{Text: text.Plain("hi"), Name: text.Plain("x"), Target: plainText("y")}, "0800026869" + "01" + "08000178" + "0108000179"},
	{"", "delete_chat", &out.DeleteChat{Signature: new(signed.Signature)}, "00" + strings.Repeat("00", 256)},
	{"", "player_info_update", &out.PlayerInfo{Mask: 2, Entries: []out.InfoEntry{{ID: testID, Session: &signed.Session{ID: testID, Expires: 1, Key: []byte{2}, Voucher: []byte{3, 4}}}, {ID: testID}}},
		"02" + "02" + "00112233445566778899aabbccddeeff" + "01" + "00112233445566778899aabbccddeeff" + "0000000000000001" + "0102" + "020304" + "00112233445566778899aabbccddeeff" + "00"},
	{"minecraft:command_suggestions", "command_suggestions", &out.Suggestions{ID: 7, Start: 1, Length: 3, List: []out.Suggestion{{Text: "game", Tip: plainText("tip")}}}, "070103010467616d6501080003746970"},
	{"commands [hand, integer min 0 with ask_server suggestions]", "commands", &out.Commands{Nodes: []out.CommandNode{
		{Children: []int32{1}, Redirect: -1},
		{Kind: 1, Name: "foo", Executable: true, Children: []int32{2}, Redirect: -1},
		{Kind: 2, Name: "n", Executable: true, Redirect: -1, Parser: out.Parser{Type: key.MC("integer"), Min: ptr(0.0)}, AskServer: true},
	}}, "0300010105010203666f6f1600016e1801000000000000"},
}

func TestOutVectors(t *testing.T) {
	checkOut(t, small(t))
}

func TestGoldenOut(t *testing.T) {
	newest := full(t, latest)
	checkOut(t, newest)
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		official, n := golden(t, r, "play/packets_clientbound.json"), 0
		check := func(name string, m out.Message) {
			n++
			b, err := c.Append(nil, m)
			got, want := hex.EncodeToString(b[wire.VarIntSize(wire.NewReader(b).VarInt()):]), official[name]
			if _, bar := m.(*out.BossBar); bar { // its id was random in some versions
				got, want = got[2*len(testID):], want[2*len(testID):]
			}
			if err != nil || got != want {
				t.Errorf("%s: got %s, %v, want %s", name, got, err, want)
			}
		}
		for _, v := range outVectors {
			if r == latest && v.golden != "" && official[v.golden] != v.hex {
				t.Errorf("%s is %s in the golden file, not %s", v.golden, official[v.golden], v.hex)
			}
			if _, ok := official[v.golden]; ok {
				check(v.golden, translated(newest, c, v.message))
			}
		}
		for _, v := range olderOut {
			if v.golden == "" || r.protocol < v.first || r.protocol > v.last {
				continue
			}
			if official[v.golden] != v.hex {
				t.Errorf("%s is %s in the golden file, not %s", v.golden, official[v.golden], v.hex)
			}
			check(v.golden, v.message)
		}
		if n < 95 {
			t.Errorf("only %d messages", n)
		}
	})
}

// owners tells to which registry the ids in the messages belong.
var owners = map[string]key.Key{
	"AddEntity.Type": entityTypes, "EntityData.Type": entityTypes, "Attribute.ID": attributes, "Effect.Effect": effects, "RemoveEffect.Effect": effects,
	"Hurt.Type": damageTypes, "OpenScreen.Menu": "minecraft:menu", "Stack.Item": items, "Value.Type": componentTypes, "Patch.Removed": componentTypes,
	"BlockEntityData.Type": blockEntityTypes, "BlockEvent.Block": blocks, "Explosion.Particle": particleTypes, "Explosion.Sound": sounds,
	"Particles.Type": particleTypes, "Sound.ID": sounds, "Clock.ID": worldClocks, "Spawn.Dimension": dimensionTypes, "PlayerChat.Type": "minecraft:chat_type",
	"RecipeData.Sets": items, "StonecutterRecipe.Input": items, "StonecutterRecipe.Result": items, "Claim.Item": items, "Claim.Added": componentTypes,
	"Dialog.ID": "minecraft:dialog", "Mark.Type": "minecraft:map_decoration_type", "Statistic.Kind": "minecraft:stat_type", "Statistic.Entry": "minecraft:custom_stat",
	"Claim.Removed": componentTypes, "Beacon.Primary": effects, "Beacon.Secondary": effects,
}

// chests is the state that the golden block changes use.
var chests = map[int32]registry.State{774: 3717, 775: 3918, 776: 3918, 777: 5474, 779: 5474}

// translated gives a copy of a message the ids of another version.
func translated[M any](from, to *Codec, m M) M {
	v := reflect.New(reflect.TypeFor[M]()).Elem()
	v.Set(translate(from, to, "", reflect.ValueOf(&m).Elem()))
	return v.Interface().(M)
}

func translate(from, to *Codec, owner string, v reflect.Value) reflect.Value {
	switch x := v.Interface().(type) {
	case registry.ID:
		if x == registry.None {
			return v
		}
		name := from.data.Reg[owners[owner]].Keys[x]
		return reflect.ValueOf(to.data.Reg[owners[owner]].ByKey[name])
	case registry.State:
		if x == chests[from.data.Version.Protocol] {
			return reflect.ValueOf(chests[to.data.Version.Protocol])
		}
		return v
	case *nbt.Compound, *nbt.List:
		return v
	}
	copied := reflect.New(v.Type()).Elem()
	copied.Set(v)
	switch {
	case v.Kind() == reflect.Interface && !v.IsNil():
		copied.Set(translate(from, to, owner, v.Elem()))
	case v.Kind() == reflect.Pointer && !v.IsNil():
		copied.Set(reflect.New(v.Type().Elem()))
		copied.Elem().Set(translate(from, to, owner, v.Elem()))
	case v.Kind() == reflect.Slice && !v.IsNil():
		copied.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
		for i := range v.Len() {
			copied.Index(i).Set(translate(from, to, owner, v.Index(i)))
		}
	case v.Kind() == reflect.Map && !v.IsNil():
		copied.Set(reflect.MakeMap(v.Type()))
		for k, x := range v.Seq2() {
			copied.SetMapIndex(translate(from, to, owner, k), translate(from, to, owner, x))
		}
	case v.Kind() == reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				copied.Field(i).Set(translate(from, to, v.Type().Name()+"."+f.Name, v.Field(i)))
			}
		}
	}
	return copied
}

func checkOut(t *testing.T, c *Codec) {
	t.Helper()
	_, packets := smallData()
	for _, v := range outVectors {
		id := slices.Index(packets["play.clientbound"], v.packet)
		want := hex.EncodeToString(wireVarInt(int32(id))) + v.hex
		b, err := c.Append([]byte{0xEE}, v.message)
		if err != nil || hex.EncodeToString(b) != "ee"+want {
			t.Errorf("%s %s: got %x, %v, want %s", v.packet, v.golden, b[1:], err, want)
		}
	}
}

func split(t *testing.T, c *Codec, m out.Message) []string {
	t.Helper()
	b, err := c.Append(nil, m)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for p := range wire.Packets(b) {
		parts = append(parts, hex.EncodeToString(p))
	}
	return parts
}

func TestMapsOfSeveralAreas(t *testing.T) {
	m := &out.MapData{ID: 3, Marked: true, Areas: []chart.Area{{W: 1, H: 2}, {X: 9, Y: 9, W: 1, H: 1}}, Pixels: &chart.Pixels{0: 7, chart.Side: 8, 9*chart.Side + 9: 6}}
	got := split(t, small(t), m)
	if len(got) != 2 || !strings.HasSuffix(got[0], "0300000100"+"010200000207"+"08") || !strings.HasSuffix(got[1], "03000000"+"010109090106") {
		t.Errorf("a map with two changes: %v", got)
	}
}

func TestMessagesOfSeveralPackets(t *testing.T) {
	c := small(t)
	title := &out.Title{Title: plainText("T"), Subtitle: plainText("S"), In: 10, Stay: 70, Out: 20, Times: true, Reset: true}
	parts := []string{"0f01", "760000000a0000004600000014", "7308000153", "7508000154"}
	if got := split(t, c, title); !slices.Equal(got, parts) {
		t.Errorf("title: %v", got)
	}
	bundle := &out.Bundle{Items: []out.Message{&out.KeepAlive{ID: 1}, title, &out.EntityMove{ID: 1}, &out.Bundle{Items: []out.Message{&out.HeldSlot{Slot: 3}}}, &out.Raw{Data: []byte{1, 2}}, &out.Raw{}}}
	want := slices.Concat([]string{"00", "2e0000000000000001"}, parts, []string{"6c03", "0102", "00"})
	if got := split(t, c, bundle); !slices.Equal(got, want) {
		t.Errorf("bundle: %v, want %v", got, want)
	}
	for _, m := range []out.Message{&out.Title{}, &out.EntityMove{ID: 5}, &out.Raw{}} {
		if got := split(t, c, m); len(got) != 0 {
			t.Errorf("%T: %v, want nothing", m, got)
		}
	}
	full := &out.Bundle{Items: slices.Repeat([]out.Message{&out.HeldSlot{}}, maxBundle-len(parts)+1)}
	full.Items[7] = title
	if got := split(t, c, full); len(got) != maxBundle+2 {
		t.Errorf("a full bundle has %d packets", len(got))
	}
	full.Items = append(full.Items, &out.HeldSlot{})
	if _, err := c.Append(nil, full); err == nil {
		t.Error("a bundle with too many packets was accepted")
	}
}

func TestInvalidMessages(t *testing.T) {
	c := small(t)
	for name, m := range map[string]out.Message{
		"unknown item":        &out.CursorItem{Item: item.Stack{Item: 5000, Count: 1}},
		"negative menu":       &out.OpenScreen{Menu: -1},
		"unknown entity type": &out.EntityData{Type: 163},
		"unknown metadata":    &out.EntityData{Type: 103, Fields: []out.Field{{Index: 200, Value: int8(1)}}},
		"gap in metadata":     &out.EntityData{Type: 103, Fields: []out.Field{{Index: 5, Value: int8(1)}}},
		"metadata type":       &out.EntityData{Type: 103, Fields: []out.Field{{Index: 0, Value: int32(1)}}},
		"long name":           &out.PlayerInfo{Mask: 1, Entries: []out.InfoEntry{{Name: strings.Repeat("x", 17)}}},
		"no equipment":        &out.Equipment{ID: 1},
		"equipment slot":      &out.Equipment{ID: 1, Slots: []out.EquipmentSlot{{Slot: 8}}},
		"sound source":        &out.Sound{ID: 1, Source: 11, Entity: -1},
		"boss bar operation":  &out.BossBar{Op: 6},
		"animation":           &out.Animation{Code: 5},
		"recipes":             &out.Recipes{Data: 7},
		"block entity data":   &out.BlockEntityData{Type: 1, Data: 7},
		"light array":         &out.Light{SkyMask: []uint64{1}, Sky: [][]byte{{1}}},
		"missing light":       &out.Light{GlowMask: []uint64{0, 3}, Glow: [][]byte{make([]byte, lightSize)}},
		"particle state":      &out.Particles{Type: 21, Options: registry.State(1)},
		"particle item":       &out.Particles{Type: 1, Options: item.Stack{Item: 1, Count: 1}},
		"particle of air":     &out.Particles{Type: 58, Options: item.Stack{Count: 1}},
		"random metadata":     &out.EntityData{Type: 103, Fields: []out.Field{{Index: 20}}},
		"profile properties":  &out.PlayerInfo{Mask: 1, Entries: []out.InfoEntry{{Properties: make([]out.Property, 17)}}},
		"attributes":          &out.Attributes{Values: make([]out.Attribute, 129)},
		"sound name":          &out.Sound{ID: registry.None, Name: "a:Not A Key", Entity: -1},
		"payload":             &out.Payload{Channel: "a:b", Data: make([]byte, maxPayload+1)},
		"argument type":       &out.Commands{Nodes: []out.CommandNode{{Kind: 2, Name: "x", Redirect: -1, Parser: out.Parser{Type: "minecraft:nonsense"}}}},
		"pattern argument":    &out.Commands{Nodes: []out.CommandNode{{Kind: 2, Name: "x", Redirect: -1, Parser: out.Parser{Type: "minecraft:pattern"}}}},
	} {
		if b, err := c.Append([]byte{7}, m); err == nil || len(b) != 1 {
			t.Errorf("%s: got %x, %v", name, b, err)
		}
	}
}

func TestBrokenComponentIsLeftOut(t *testing.T) {
	d, packets := smallData()
	var warnings []error
	c, err := New(Config{Table: NewTable(), Data: d, Packets: packets, Warn: func(err error) { warnings = append(warnings, err) }})
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{Item: 1, Count: 1, Patch: &item.Patch{
		Set:     []item.Value{{Type: 3, Data: int32(5)}, {Type: 12, Data: "legendary"}, {Type: 6, Data: "x"}, {Type: 999, Data: "x"}},
		Removed: []registry.ID{4},
	}}
	b, err := c.Append(nil, &out.CursorItem{Item: stack})
	if want := "63" + "0101" + "0201" + "0305" + "0608000178" + "04"; err != nil || hex.EncodeToString(b) != want {
		t.Errorf("got %x, %v, want %s", b, err, want)
	}
	if len(warnings) != 2 || !strings.Contains(warnings[0].Error(), "minecraft:rarity") {
		t.Errorf("warnings: %v", warnings)
	}
}

// A name that somebody wrote with a command must not disconnect everybody who sees it.
func TestBrokenTextsStayReadable(t *testing.T) {
	d, packets := smallData()
	c, err := New(Config{Table: NewTable(), Data: d, Packets: packets, Warn: func(error) {}})
	if err != nil {
		t.Fatal(err)
	}
	for broken, want := range map[string]string{
		`5`: "5", `{foo:1}`: "", `{text:5}`: "", `[]`: "", `{text:"a",extra:[]}`: "a", `{text:"a",color:"loud"}`: "a", `[{text:"a",color:"red"},{text:"b",click_event:{action:"none"}}]`: "ab",
	} {
		v, err := nbt.Parse(broken)
		if err != nil {
			t.Fatal(broken, err)
		}
		b, err := encoded(c, func(e *Encoder) { e.OptComponent(&text.Text{Value: v}) })
		if want := nbt.EncodeNetwork([]byte{1}, want); err != nil || !slices.Equal(b, want) {
			t.Errorf("%s: wrote %x, want %x, %v", broken, b, want, err)
		}
	}
}

func TestEveryMessageHasAnEncoder(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "app", "out")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for m := range NewTable().out {
		registered[m.Elem().Name()] = true
	}
	n := 0
	count := func(node ast.Node) bool {
		spec, ok := node.(*ast.TypeSpec)
		if !ok {
			return true
		}
		s, ok := spec.Type.(*ast.StructType)
		if !ok || len(s.Fields.List) == 0 || len(s.Fields.List[0].Names) != 0 {
			return true
		}
		if n++; !registered[spec.Name.Name] {
			t.Errorf("no encoder for %s", spec.Name.Name)
		}
		return true
	}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, file.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, count)
	}
	if n != len(registered) {
		t.Errorf("%d messages, %d encoders", n, len(registered))
	}
}

var metadataValues = map[string]any{
	"byte": int8(-2), "int": int32(300), "long": int64(300), "float": float32(1.5), "string": "hi",
	"component": text.Plain("hi"), "optional_component": plainText("hi"), "item_stack": item.Stack{Item: 1, Count: 3}, "boolean": true,
	"rotations": [3]float32{1, 2, 3}, "block_pos": near, "optional_block_pos": &near, "direction": geom.West,
	"optional_living_entity_reference": (*entity.UUID)(&testID), "block_state": registry.State(1), "optional_block_state": registry.State(1),
	"particle":      nbt.NewCompound().Put("type", "flame"),
	"particles":     []*nbt.Compound{nbt.NewCompound().Put("type", "entity_effect").Put("color", int32(-0xEDCBAA))},
	"villager_data": [3]int32{0, 5, 3}, "optional_unsigned_int": int32(5), "pose": uint8(10),
	"cat_variant": registry.ID(9), "cat_sound_variant": registry.ID(1), "cow_variant": registry.ID(0), "cow_sound_variant": registry.ID(1),
	"wolf_variant": registry.ID(0), "wolf_sound_variant": registry.ID(0), "frog_variant": registry.ID(0), "pig_variant": registry.ID(0),
	"pig_sound_variant": registry.ID(0), "chicken_variant": registry.ID(0), "chicken_sound_variant": registry.ID(1), "zombie_nautilus_variant": registry.ID(1),
	"optional_global_pos": nbt.NewCompound().Put("dimension", "overworld").Put("pos", []int32{1, 2, 3}),
	"painting_variant":    registry.ID(24), "sniffer_state": uint8(5), "armadillo_state": uint8(2), "copper_golem_state": uint8(1),
	"weathering_copper_state": uint8(3), "vector3": [3]float32{1, 2, 3}, "quaternion": [4]float32{0, 0, 0, 1},
	"resolvable_profile": nbt.NewCompound().Put("name", "Steve"), "humanoid_arm": uint8(0), "dye_color": uint8(14),
}

func TestGoldenMetadata(t *testing.T) {
	newest := full(t, latest)
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		layouts, _ := NewTable().metadata.at(r.protocol)
		golden := vectors(t, r, "play/entity_data_serializers.json")
		if len(golden) != len(layouts) || r == latest && len(golden) != len(metadataValues) {
			t.Errorf("%d vectors, %d layouts, %d values", len(golden), len(layouts), len(metadataValues))
		}
		for _, v := range golden {
			name := v.Name[strings.IndexByte(v.Name, ' ')+1:]
			value := metadataValues[name]
			if name == "item_stack" {
				value = translated(newest, c, value)
			}
			b, err := encoded(c, func(e *Encoder) { layouts[name](e, value) })
			if err != nil || hex.EncodeToString(b) != v.Hex {
				t.Errorf("%s: got %x, %v, want %s", name, b, err, v.Hex)
			}
		}
		for _, entity := range c.data.Entities {
			for _, f := range entity.Fields {
				if len(f.Default) == 0 {
					t.Errorf("%s has no default for %s", entity.Key, f.Name)
				}
			}
		}
	})
}

func TestGoldenLight(t *testing.T) {
	dark := make([]byte, 2048)
	m := &out.Light{Pos: geom.ChunkPos{X: -3, Z: 5}, SkyMask: []uint64{1<<9 | 1<<1, 0}, SkyEmpty: []uint64{1}, GlowEmpty: []uint64{1, 2}, Sky: [][]byte{dark, dark}}
	for _, r := range releases {
		b, err := smallOf(t, r).Append(nil, m)
		if want := golden(t, r, "play/packets_clientbound.json")["light_update [hand, bit 65 set]"]; err != nil || hex.EncodeToString(b[1:]) != want {
			t.Errorf("%s: got %.80x, %v, want %.80s", r.name, b, err, want)
		}
	}
}

func TestEntityData(t *testing.T) {
	c := small(t)
	b, err := c.Append(nil, &out.EntityData{ID: 300, Type: 103, Fields: []out.Field{
		{Index: 0, Value: int8(2)}, {Index: 1, Value: int32(300)}, {Index: 2, Value: plainText("hi")}, {Index: 3}, {Index: 2, Value: (*text.Text)(nil)}, {Index: 19, Value: registry.ID(2)}}})
	if want := "66ac02" + "000002" + "0101ac02" + "0206010800026869" + "030800" + "020600" + "131c02" + "ff"; err != nil || hex.EncodeToString(b) != want {
		t.Errorf("got %x, %v, want %s", b, err, want)
	}
}

func TestGoldenEntityData(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		m := &out.EntityData{ID: 300, Type: c.data.ID(entityTypes, "minecraft:pig")}
		for _, f := range c.data.Entities[m.Type].Fields {
			field := out.Field{Index: f.Index}
			if f.Name == "DATA_HEALTH_ID" {
				field.Value = float32(10)
			}
			m.Fields = append(m.Fields, field)
		}
		b, err := c.Append(nil, m)
		if want := golden(t, r, "play/packets_clientbound.json")["minecraft:set_entity_data [all pig values]"]; err != nil || hex.EncodeToString(b[1:]) != want {
			t.Errorf("got %x, %v, want %s", b, err, want)
		}
	})
}

func TestBlockParticles(t *testing.T) {
	c := small(t)
	write := func(options any) string {
		b, err := encoded(c, func(e *Encoder) { e.Particle(1, options) })
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(b)
	}
	for state := range registry.State(5) {
		name, ok := stateName(c.data, state)
		if !ok {
			t.Fatal(state)
		}
		direct, named := write(state), write(nbt.NewCompound().Put("block_state", name))
		if direct != named {
			t.Errorf("state %d: %s and %s", state, direct, named)
		}
		if got, err := encoded(c, func(e *Encoder) { e.Particle(1, c.particles[1].Read(decoder(c, []byte{byte(state)}))) }); err != nil || hex.EncodeToString(got) != direct {
			t.Errorf("state %d reads back as %x, %v", state, got, err)
		}
	}
	old := nbt.NewCompound().Put("block_state", nbt.NewCompound().Put("Name", "lamp").Put("Properties", nbt.NewCompound().Put("axis", "y").Put("lit", "true")))
	if got := write(old); got != "0103" {
		t.Errorf("old notation: %s", got)
	}
	if got, err := encoded(c, func(e *Encoder) { e.Particle(58, item.Stack{Item: 1, Count: 1}) }); err != nil || hex.EncodeToString(got) != "3a01010000" {
		t.Errorf("item: %x, %v", got, err)
	}
}

func TestGoldenParticles(t *testing.T) {
	options := map[string]string{
		"geyser": "{water_blocks:3}", "geyser_plume": "{water_blocks:3}", "geyser_base": "{water_blocks:3,burst_impulse_base:0.5f}",
		"geyser_poof": "{water_blocks:3,burst_impulse_base:0.5f}", "dragon_breath": "{power:0.5f}", "dust": "{color:16711680,scale:1.5f}",
		"dust_color_transition": "{from_color:16711680,to_color:65280,scale:1f}", "effect": "{color:1193046,power:0.5f}",
		"instant_effect": "{color:1193046,power:0.5f}", "entity_effect": "{color:-2146290602}", "tinted_leaves": "{color:-2146290602}", "flash": "{color:-2146290602}",
		"sculk_charge": "{roll:0.5f}", "item": `{item:{id:"apple"}}`, "item hand": `{item:{id:"apple"}}`,
		"vibration":          `{destination:{type:"block",pos:[I;1,2,3]},arrival_in_ticks:20}`,
		"vibration (entity)": `{destination:{type:"entity",source_entity:300,y_offset:0.5f},arrival_in_ticks:20}`,
		"trail":              "{target:[1d,2d,3d],color:1193046,duration:30}", "shriek": "{delay:40}", "current_down": "{radius:0.5f}",
		"bubble_column_up": "{pop_chance:0.25f}", "flame": "{}",
	}
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		for _, v := range vectors(t, r, "play/particles.json") {
			text, ok := options[v.Name]
			if needsBlocks[v.Name] {
				continue
			}
			if !ok {
				t.Errorf("no options for %s", v.Name)
				continue
			}
			x, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			name, _, _ := strings.Cut(v.Name, " ")
			b, err := encoded(c, func(e *Encoder) { e.persistentParticle(x.(*nbt.Compound).Put("type", name)) })
			if err != nil || hex.EncodeToString(b) != v.Hex {
				t.Errorf("%s: got %x, %v, want %s", v.Name, b, err, v.Hex)
			}
		}
	})
}

// TestTypedParticles has options as people write them in commands.
func TestTypedParticles(t *testing.T) {
	eachRelease(t, func(t *testing.T, _ release, c *Codec) {
		for name, want := range map[string]string{
			"flame{}": "", "flame{more:1}": "", "effect{}": "", "dragon_breath{}": "", "dust{color:[1.0,0.0,0.0],scale:1.0}": "", "dust{color:16711680,scale:1}": "",
			"dust_color_transition{from_color:[1,0,0],scale:1,to_color:[0,0,1]}": "", "entity_effect{color:[0.5,0.5,0.5,1.0]}": "", "sculk_charge{roll:0}": "",
			`item{item:"apple"}`: "", `item{item:{id:"minecraft:apple"}}`: "", "shriek{delay:0}": "", "trail{color:[0,0,1],target:[0,0,0],duration:20}": "",
			`vibration{destination:{type:"block",pos:[0,0,0]},arrival_in_ticks:20}`: "",
			"dust{}": "field color is missing", "dust{color:1}": "field scale is missing", `dust{color:"red",scale:1}`: "red", "item{}": "field item is missing",
			`item{item:"nothing"}`: "nothing", "trail{color:1}": "field target is missing",
		} {
			kind, text, _ := strings.Cut(name, "{")
			options, err := nbt.Parse("{" + text)
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.Append(nil, &out.Particles{Type: must(c.lookup(particleTypes, kind)), Options: options})
			if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

func TestEnumsFollowTheVersion(t *testing.T) {
	d, packets := smallData()
	d.Enums[equipmentSlots] = []string{"head", "mainhand"}
	d.Enums[infoActions] = []string{"UPDATE_HAT", "UPDATE_LATENCY", "ADD_PLAYER"}
	d.Enums[bossBarActions] = []string{"REMOVE", "ADD"}
	d.Enums[animations] = []string{"SWING_MAIN_HAND", "", "WAKE_UP", "SWING_OFF_HAND", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"}
	c := newCodec(t, d, packets, Views{})
	for _, v := range []struct {
		message out.Message
		hex     string
	}{
		{&out.Equipment{ID: 1, Slots: []out.EquipmentSlot{{Slot: 0}, {Slot: 5}}}, "6901" + "8100" + "0000"},
		{&out.PlayerInfo{Mask: 1 | 1<<4 | 1<<7, Entries: []out.InfoEntry{{Name: "a", Latency: 9, Hat: true}}}, "480701" + strings.Repeat("00", 16) + "01" + "09" + "016100"},
		{&out.BossBar{Op: 1}, "0a" + strings.Repeat("00", 16) + "00"},
		{&out.Animation{ID: 1, Code: out.CriticalHit}, "030104"},
	} {
		if b, err := c.Append(nil, v.message); err != nil || hex.EncodeToString(b) != v.hex {
			t.Errorf("%T: got %x, %v, want %s", v.message, b, err, v.hex)
		}
	}
	for _, m := range []out.Message{&out.Equipment{ID: 1, Slots: []out.EquipmentSlot{{Slot: 1}}}, &out.BossBar{Op: 2}} {
		if _, err := c.Append(nil, m); err == nil {
			t.Errorf("%T with a constant this version lacks was accepted", m)
		}
	}
}

func TestLongBounds(t *testing.T) {
	c := small(t)
	p := out.Parser{Type: key.MC("long"), Min: ptr(-math.MaxFloat64), Max: ptr(float64(math.MaxInt64))}
	b, err := encoded(c, func(e *Encoder) { e.argument(&p) })
	if err != nil || hex.EncodeToString(b) != "1d0380000000000000007fffffffffffffff" {
		t.Errorf("got %x, %v", b, err)
	}
}
