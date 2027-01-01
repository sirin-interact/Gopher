package main

import (
	"cmp"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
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
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

// example is a message with the packets that the game has to read for it, and some fields of the last one.
type example struct {
	message out.Message
	packets string // separated by spaces, "" when the version has none
	want    string // as JSON
}

func shown(s string) *text.Text { t := text.Plain(s); return &t }

func pointer[T any](v T) *T { return &v }

func compound(pairs ...any) *nbt.Compound {
	c := nbt.NewCompound()
	for i := 0; i < len(pairs); i += 2 {
		c.Put(pairs[i].(string), pairs[i+1])
	}
	return c
}

var (
	somebody = [16]byte{0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	block    = geom.BlockPos{X: 1, Y: -2, Z: 3}
	spot     = geom.Vec3{X: 1.5, Y: 64, Z: -2.5}
	look     = geom.Rot{Yaw: 90, Pitch: -45}
)

// examples has every message that is not in kinds, with each of its forms.
func (h hot) examples() []example {
	id := func(reg, name string) registry.ID { return h.d.ID(key.MC(reg), key.MC(name)) }
	since := func(protocol int32, packet string) string {
		if h.since(protocol) {
			return packet
		}
		return ""
	}
	either := func(protocol int32, now, before string) string {
		if h.since(protocol) {
			return now
		}
		return before
	}
	stone, sword := id("item", "stone"), id("item", "diamond_sword")
	blade := item.Stack{Item: sword, Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: id("data_component_type", "damage"), Data: int32(5)}, {Type: id("data_component_type", "custom_name"), Data: "Blade"}},
		Removed: []registry.ID{id("data_component_type", "enchantments")}}}
	slices.SortFunc(blade.Patch.Set, func(a, b item.Value) int { return int(a.Type - b.Type) })
	stones := item.Stack{Item: stone, Count: 64}
	dark := make([]byte, 2048)
	const moved = `{"position":{"x":1.5,"y":64,"z":-2.5},"xRot":-45,"yRot":90}`
	list := []example{
		{&out.Event{Code: 7, Value: 0.5}, "game_event", `{"event":{"id":7},"param":0.5}`},
		{&out.Position{ID: 3, Pos: spot, Vel: geom.Vec3{X: 1, Y: 2, Z: 3}, Rot: look, Relative: 0x1ff}, "player_position",
			`{"change":{"deltaMovement":{"x":1,"y":2,"z":3},"position":{"x":1.5,"y":64,"z":-2.5},"xRot":-45,"yRot":90},"id":3,"relatives":["X","Y","Z","Y_ROT","X_ROT","DELTA_X","DELTA_Y","DELTA_Z","ROTATE_DELTA"]}`},
		{&out.Abilities{Flags: 13, Fly: 0.5, Walk: 0.25}, "player_abilities",
			`{"canFly":true,"flyingSpeed":0.5,"instabuild":true,"invulnerable":true,"isFlying":false,"walkingSpeed":0.25}`},
		{&out.Center{X: -3, Z: 5}, "set_chunk_cache_center", `{"x":-3,"z":5}`},
		{&out.ViewDistance{Chunks: 12}, "set_chunk_cache_radius", `{"radius":12}`},
		{&out.SimulationDistance{Chunks: 10}, "set_simulation_distance", `{"simulationDistance":10}`},
		{&out.BatchStart{}, "chunk_batch_start", ""},
		{&out.BatchEnd{Chunks: 9}, "chunk_batch_finished", `{"batchSize":9}`},
		{&out.ForgetChunk{Pos: geom.ChunkPos{X: -3, Z: 5}}, "forget_level_chunk", `{"pos":{"x":-3,"z":5}}`},
		{&out.BlockEntityData{Pos: block, Type: id("block_entity_type", "chest"), Data: compound("n", int32(7))}, "block_entity_data",
			`{"pos":{"x":1,"y":-2,"z":3},"tag":"{n:7}","type":"minecraft:chest"}`},
		{&out.BlockEvent{Pos: block, A: 1, B: 2, Block: id("block", "chest")}, "block_event", `{"b0":1,"b1":2,"block":"minecraft:chest","pos":{"x":1,"y":-2,"z":3}}`},
		{&out.BreakProgress{Entity: 300, Pos: block, Stage: 5}, "block_destruction", `{"id":300,"pos":{"x":1,"y":-2,"z":3},"progress":5}`},
		{&out.WorldEvent{Code: h.d.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"], Pos: block, Data: 9, Global: true}, "level_event",
			`{"data":9,"globalEvent":true,"pos":{"x":1,"y":-2,"z":3},"type":2001}`},
		{&out.Light{Pos: geom.ChunkPos{X: -3, Z: 5}, SkyMask: []uint64{1<<9 | 1<<1, 0}, SkyEmpty: []uint64{1}, GlowEmpty: []uint64{1, 2}, Sky: [][]byte{dark, dark}}, "light_update",
			`{"lightData":{"skyYMask":"{1, 9}","blockYMask":"{}","emptySkyYMask":"{0}","emptyBlockYMask":"{0, 65}","blockUpdates":[],"skyUpdates":[{"crc32":4058561182,"length":2048},{"crc32":4058561182,"length":2048}]},"x":-3,"z":5}`},
		{&out.AddEntity{ID: 300, UUID: somebody, Type: id("entity_type", "pig"), Pos: spot, Vel: geom.Vec3{X: 0.5, Y: -0.25, Z: 1.5}, Rot: look, HeadYaw: 45, Data: 7}, "add_entity",
			`{"data":7,"id":300,"movement":{"x":0.5,"y":-0.25,"z":1.5},"type":"minecraft:pig","uuid":"00112233-4455-6677-8899-aabbccddeeff","x":1.5,"xRot":-32,"y":64,"yHeadRot":32,"yRot":64,"z":-2.5}`},
		{&out.EntityImpulse{ID: 300, Vel: geom.Vec3{Y: 0.5}}, since(779, "add_entity_motion"), `{"id":300,"impulse":{"x":0,"y":0.5,"z":0}}`},
		{&out.EntityStatus{ID: 300, Code: h.d.EntityEvents["DEATH"]}, "entity_event", `{"entityId":300,"eventId":3}`},
		{&out.Equipment{ID: 300, Slots: []out.EquipmentSlot{{Slot: 0, Item: blade}, {Slot: 5}, {Slot: 7, Item: stones}}}, "set_equipment",
			`{"entity":300,"slots":[["MAINHAND",{"count":1,"item":"minecraft:diamond_sword"}],["HEAD",{"count":0}],["SADDLE",{"count":64,"item":"minecraft:stone"}]]}`},
		{&out.Attributes{ID: 300, Values: []out.Attribute{{ID: id("attribute", "movement_speed"), Base: 0.25, Modifiers: []out.Modifier{{Key: "a:b", Amount: 0.5, Op: 2}}}}}, "update_attributes",
			`{"attributes":[{"attribute":"minecraft:movement_speed","base":0.25,"modifiers":[{"amount":0.5,"id":"a:b","operation":"ADD_MULTIPLIED_TOTAL"}]}],"entityId":300}`},
		{&out.Passengers{ID: 300, Riders: []int32{7, 301}}, "set_passengers", `{"passengers":[7,301],"vehicle":300}`},
		{&out.Leash{ID: 300, Holder: 5}, "set_entity_link", `{"destId":5,"sourceId":300}`},
		{&out.Hurt{ID: 300, Type: id("damage_type", "fall"), Cause: -1, Direct: -1}, "damage_event",
			`{"entityId":300,"sourceCauseId":-1,"sourceDirectId":-1,"sourcePosition":null,"sourceType":"minecraft:fall"}`},
		{&out.Hurt{ID: 300, Type: id("damage_type", "fall"), Cause: 5, Direct: 6, At: &spot}, "damage_event",
			`{"entityId":300,"sourceCauseId":5,"sourceDirectId":6,"sourcePosition":{"x":1.5,"y":64,"z":-2.5},"sourceType":"minecraft:fall"}`},
		{&out.HurtTilt{ID: 300, Yaw: 90}, "hurt_animation", `{"id":300,"yaw":90}`},
		{&out.Dying{ID: 300, Message: text.Plain("gone")}, "player_combat_kill", `{"message":"gone","playerId":300}`},
		{&out.CombatBegins{}, "player_combat_enter", ""},
		{&out.CombatEnds{Ticks: 100}, "player_combat_end", `{"duration":100}`},
		{&out.Difficulty{Level: 3, Locked: true}, "change_difficulty", `{"difficulty":"HARD","locked":true}`},
		{&out.ServerInfo{MOTD: text.Plain("Hi"), Icon: []byte{1, 2}}, "server_data", `{"iconBytes":[1,2],"motd":"Hi"}`},
		{&out.ServerInfo{MOTD: text.Plain("Hi")}, "server_data", `{"iconBytes":null,"motd":"Hi"}`},
		{&out.Effect{ID: 300, Effect: id("mob_effect", "speed"), Amplifier: 255, Duration: -1, Flags: 15}, "update_mob_effect",
			`{"effect":"minecraft:speed","effectAmplifier":255,"effectDurationTicks":-1,"entityId":300,"flags":15}`},
		{&out.RemoveEffect{ID: 300, Effect: id("mob_effect", "speed")}, "remove_mob_effect", `{"effect":"minecraft:speed","entityId":300}`},
		{&out.Cooldown{Group: "a:b", Ticks: 100}, "cooldown", `{"cooldownGroup":"a:b","duration":100}`},
		{&out.VehicleMove{Pos: spot, Rot: look}, "move_vehicle", either(777, `{"movingTo":`+moved+`}`, moved)},
		{&out.Pickup{Item: 7, By: 300, Count: 64}, "take_item_entity", `{"amount":64,"itemId":7,"playerId":300}`},
		{&out.Health{Health: 17.5, Food: 18, Saturation: 4.5}, "set_health", `{"food":18,"health":17.5,"saturation":4.5}`},
		{&out.Experience{Bar: 0.5, Level: 7, Total: 100}, "set_experience", `{"experienceLevel":7,"experienceProgress":0.5,"totalExperience":100}`},
		{&out.HeldSlot{Slot: 3}, "set_held_slot", `{"slot":3}`},
		{&out.OpenScreen{Container: 1, Menu: id("menu", "generic_9x3"), Title: text.Plain("Loot")}, "open_screen",
			`{"containerId":1,"title":"Loot","type":"minecraft:generic_9x3"}`},
		{&out.MountScreen{Container: 1, Columns: 5, Mount: 300}, "mount_screen_open", `{"containerId":1,"entityId":300,"inventoryColumns":5}`},
		{&out.CloseScreen{Container: 1}, "container_close", `{"containerId":1}`},
		{&out.Contents{Container: 2, State: 5, Items: []item.Stack{stones, {}, blade}, Carried: stones}, "container_set_content",
			`{"containerId":2,"stateId":5,"carriedItem":{"count":64,"item":"minecraft:stone"},"items":[{"count":64},{"count":0},{"count":1,"item":"minecraft:diamond_sword"}]}`},
		{&out.Slot{Container: 1, State: 6, Slot: 36, Item: blade}, "container_set_slot", `{"containerId":1,"slot":36,"stateId":6,"itemStack":{"count":1,"item":"minecraft:diamond_sword"}}`},
		{&out.CursorItem{Item: blade}, "set_cursor_item", `{"contents":{"count":1,"item":"minecraft:diamond_sword"}}`},
		{&out.ContainerProperty{Container: 1, Prop: 2, Value: 200}, "container_set_data", `{"containerId":1,"id":2,"value":200}`},
		{&out.Offers{Container: 1, List: []item.Offer{{First: stones, Second: blade, Result: blade, MaxUses: 16, XP: 2, PriceFactor: 0.5, Discount: -2, Demand: 3},
			{First: blade, Result: stones, Uses: 7, MaxUses: 7}}, Level: 2, XP: 10, Progress: true, Restock: true}, "merchant_offers",
			`{"containerId":1,"villagerLevel":2,"villagerXp":10,"showProgress":true,"canRestock":true,"offers":[{"maxUses":16,"uses":0,"xp":2,"priceMultiplier":0.5,"specialPriceDiff":-2,"demand":3},{"maxUses":7}]}`},
		{&out.SystemChat{Text: text.Plain("hi"), ActionBar: true}, "system_chat", `{"content":"hi","overlay":true}`},
		{&out.ActionBar{Text: text.Plain("hi")}, "set_action_bar_text", ""},
		{&out.PlayerInfo{Mask: 0xff, Entries: []out.InfoEntry{{ID: somebody, Name: "Steve", Properties: []out.Property{{Name: "textures", Value: "dmFsdWU=", Signature: "c2ln"}, {Name: "a", Value: "b"}},
			Mode: 1, Listed: true, Latency: 42, Shown: shown("S"), Order: 5, Hat: true}}}, "player_info_update",
			`{"actions":["ADD_PLAYER","INITIALIZE_CHAT","UPDATE_GAME_MODE","UPDATE_LISTED","UPDATE_LATENCY","UPDATE_DISPLAY_NAME","UPDATE_LIST_ORDER","UPDATE_HAT"],"entries":[{"chatSession":null,"displayName":"S","gameMode":"CREATIVE","latency":42,"listOrder":5,"listed":true,"profileId":"00112233-4455-6677-8899-aabbccddeeff","showHat":true}]}`},
		{&out.PlayerChat{Sender: somebody, Content: "hi", Time: 1700000000000, Salt: 5, Shown: shown("HI"), Type: id("chat_type", "chat"), Name: text.Plain("Steve"), Target: shown("x")}, "player_chat",
			`{"body":{"content":"hi","lastSeen":{"entries":[]},"salt":5,"timeStamp":1700000000000},"chatType":{"chatType":"minecraft:chat","name":"Steve","targetName":"x"},"sender":"00112233-4455-6677-8899-aabbccddeeff","signature":null,"unsignedContent":"HI"}`},
		{&out.PlayerChat{Sender: somebody, Content: "hi", Type: registry.None, Name: text.Plain("Steve")}, "player_chat",
			`{"body":{"content":"hi","lastSeen":{"entries":[]}},"sender":"00112233-4455-6677-8899-aabbccddeeff","signature":null,"unsignedContent":null}`},
		{&out.DisguisedChat{Text: text.Plain("hi"), Type: id("chat_type", "chat"), Name: text.Plain("x"), Target: shown("y")}, "disguised_chat",
			`{"chatType":{"chatType":"minecraft:chat","name":"x","targetName":"y"},"message":"hi"}`},
		{&out.DeleteChat{Signature: new(signed.Signature)}, "delete_chat", `{"messageSignature":{"fullSignature":{"bytes":{"crc32":227968344,"length":256}},"id":-1}}`},
		{&out.Title{Title: shown("a"), Subtitle: shown("b"), In: 1, Stay: 2, Out: 3, Times: true, Reset: true}, "clear_titles set_titles_animation set_subtitle_text set_title_text",
			`{"text":"a"}`},
		{&out.TabHeader{Header: text.Plain("h"), Footer: text.Plain("f")}, "tab_list", `{"footer":"f","header":"h"}`},
		{&out.PlayerInfoRemove{IDs: [][16]byte{somebody}}, "player_info_remove", `{"profileIds":["00112233-4455-6677-8899-aabbccddeeff"]}`},
		{&out.BossBar{ID: somebody, Title: text.Plain("Boss"), Value: 0.5, Color: 5, Style: 2, Flags: 5}, "boss_event",
			`{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{"color":"PURPLE","createWorldFog":true,"darkenScreen":true,"name":"Boss","overlay":"NOTCHED_10","playMusic":false,"progress":0.5}}`},
		{&out.BossBar{ID: somebody, Op: 1}, "boss_event", `{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{}}`},
		{&out.BossBar{ID: somebody, Op: 2, Value: 0.5}, "boss_event", `{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{"progress":0.5}}`},
		{&out.BossBar{ID: somebody, Op: 3, Title: text.Plain("Boss")}, "boss_event", `{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{"name":"Boss"}}`},
		{&out.BossBar{ID: somebody, Op: 4, Color: 5, Style: 2}, "boss_event",
			`{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{"color":"PURPLE","overlay":"NOTCHED_10"}}`},
		{&out.BossBar{ID: somebody, Op: 5, Flags: 2}, "boss_event",
			`{"id":"00112233-4455-6677-8899-aabbccddeeff","operation":{"createWorldFog":false,"darkenScreen":false,"playMusic":true}}`},
		{&out.Commands{Nodes: []out.CommandNode{
			{Children: []int32{1, 4}, Redirect: -1},
			{Kind: 1, Name: "foo", Executable: true, Restricted: true, Children: []int32{2, 3}, Redirect: -1},
			{Kind: 2, Name: "n", Executable: true, Redirect: -1, Parser: out.Parser{Type: "minecraft:integer", Min: pointer(0.0), Max: pointer(9.0)}, AskServer: true},
			{Kind: 2, Name: "who", Redirect: 0, Parser: out.Parser{Type: "minecraft:entity", Flags: 3}},
			{Kind: 2, Name: "word", Redirect: -1, Parser: out.Parser{Type: "minecraft:word"}, Literals: []string{"a", "b"}},
		}}, "commands", `{"rootIndex":0}`},
		{&out.Suggestions{ID: 7, Start: 1, Length: 3, List: []out.Suggestion{{Text: "game", Tip: shown("tip")}, {Text: "x"}}}, "command_suggestions",
			`{"id":7,"length":3,"start":1,"suggestions":[{"text":"game","tooltip":"tip"},{"text":"x","tooltip":null}]}`},
		{&out.Sound{ID: id("sound_event", "block.stone.break"), Source: 4, At: spot, Entity: -1, Volume: 1, Pitch: 0.5, Seed: 7}, "sound",
			`{"pitch":0.5,"seed":7,"sound":"minecraft:block.stone.break","source":"BLOCKS","volume":1,"x":12,"y":512,"z":-20}`},
		{&out.Sound{ID: registry.None, Name: "a:b", Range: 16, Source: 7, At: spot, Entity: -1, Volume: 1, Pitch: 0.5, Seed: 7}, "sound",
			`{"pitch":0.5,"seed":7,"sound":{"fixedRange":16,"location":"a:b"},"source":"PLAYERS","volume":1,"x":12,"y":512,"z":-20}`},
		{&out.Sound{ID: registry.None, Name: "a:b", Range: -1, Source: 10, Entity: 300, Volume: 1, Pitch: 0.5, Seed: 7}, "sound_entity",
			`{"id":300,"pitch":0.5,"seed":7,"sound":{"fixedRange":null,"location":"a:b"},"source":"UI","volume":1}`},
		{&out.StopSound{Source: -1}, "stop_sound", `{"name":null,"source":null}`},
		{&out.StopSound{Source: 1, Name: "a:b"}, "stop_sound", `{"name":"a:b","source":"MUSIC"}`},
		{&out.Waypoint{ID: somebody, Kind: 1, Color: 0x123456, Place: block}, "waypoint",
			`{"operation":"TRACK","waypoint":{"icon":{"color":-15584170,"style":"minecraft:default"},"type":"VEC3I","vector":{"x":1,"y":-2,"z":3}}}`},
		{&out.Waypoint{ID: somebody, Op: 2, Kind: 2, Color: 0x123456, Style: "a:b", Place: block}, "waypoint",
			`{"operation":"UPDATE","waypoint":{"chunkPos":{"x":1,"z":3},"icon":{"color":-15584170,"style":"a:b"},"type":"CHUNK"}}`},
		{&out.Waypoint{ID: somebody, Kind: 3, Color: -1, Angle: 1.5}, "waypoint",
			`{"operation":"TRACK","waypoint":{"angle":1.5,"icon":{"color":null,"style":"minecraft:default"},"type":"AZIMUTH"}}`},
		{&out.Waypoint{ID: somebody, Op: 1, Color: -1}, "waypoint",
			`{"operation":"UNTRACK","waypoint":{"icon":{"color":null,"style":"minecraft:default"},"type":"EMPTY"}}`},
		{&out.SpawnPoint{World: "a:b", Pos: block, Rot: look}, "set_default_spawn_position",
			`{"respawnData":{"globalPos":{"dimension":"a:b","pos":{"x":1,"y":-2,"z":3}},"pitch":-45,"yaw":90}}`},
		{&out.Border{X: 1, Z: 2, From: 100, To: 200, Millis: 3000, MaxSize: 29999984, Warn: 5, WarnTime: 15}, "initialize_border",
			`{"lerpTime":3000,"newAbsoluteMaxSize":29999984,"newCenterX":1,"newCenterZ":2,"newSize":200,"oldSize":100,"warningBlocks":5,"warningTime":15}`},
		{&out.Objective{Name: "kills", Title: text.Plain("Kills"), Hearts: true, Format: compound("type", "blank")}, "set_objective",
			`{"displayName":"Kills","method":0,"numberFormat":{},"objectiveName":"kills","renderType":"HEARTS"}`},
		{&out.Objective{Name: "kills", Op: 1}, "set_objective", `{"displayName":"","method":1,"numberFormat":null,"objectiveName":"kills","renderType":"INTEGER"}`},
		{&out.Objective{Name: "kills", Op: 2, Title: text.Plain("Kills")}, "set_objective",
			`{"displayName":"Kills","method":2,"numberFormat":null,"objectiveName":"kills","renderType":"INTEGER"}`},
		{&out.Score{Owner: "Steve", Objective: "kills", Value: -5, Shown: shown("S"), Format: compound("type", "fixed", "value", "five")}, "set_score",
			`{"display":"S","numberFormat":{"value":"five"},"objectiveName":"kills","owner":"Steve","score":-5}`},
		{&out.Score{Owner: "Steve", Objective: "kills", Value: 5, Format: compound("type", "styled").PutBool("bold", true)}, "set_score",
			`{"display":null,"numberFormat":{"style":{"bold":true,"italic":null}},"objectiveName":"kills","owner":"Steve","score":5}`},
		{&out.Score{Owner: "Steve", Objective: "kills", Remove: true}, "reset_score", `{"objectiveName":"kills","owner":"Steve"}`},
		{&out.Score{Owner: "Steve", Remove: true}, "reset_score", `{"objectiveName":null,"owner":"Steve"}`},
		{&out.ShowObjective{Slot: 1, Name: "kills"}, "set_display_objective", `{"objectiveName":"kills","slot":"SIDEBAR"}`},
		{&out.Team{Name: "red", Op: 1}, "set_player_team", `{"method":1,"name":"red","parameters":null,"players":[]}`},
		{&out.Team{Name: "red", Op: 3, Members: []string{"Alex"}}, "set_player_team", `{"method":3,"name":"red","parameters":null,"players":["Alex"]}`},
		{&out.Recipes{Data: out.RecipeData{Sets: map[key.Key][]registry.ID{"minecraft:furnace_input": {stone}},
			Stonecutter: []out.StonecutterRecipe{{Input: []registry.ID{stone}, Result: stones}}}}, "update_recipes",
			`{"itemSets":{"minecraft:furnace_input":{"items":["minecraft:stone"]}}}`},
		{&out.Advancements{Reset: true, Toasts: true, Added: []*out.Advancement{
			{Name: "my:a", X: 1, Y: 2.5, Telemetry: true, Requirements: [][]string{{"a", "b"}, {"c"}}, Display: &out.AdvancementDisplay{Title: text.Plain("t"), Description: text.Plain("d"),
				Icon: blade, Frame: 2, Background: "my:b", Toast: true, Hidden: true}},
			{Name: "my:c", Parent: "my:a", X: 1, Y: 2.5, Requirements: [][]string{{"a"}}}}, Removed: []key.Key{"my:e"},
			Progress: []out.AdvancementProgress{{Name: "my:a", Criteria: []out.Criterion{{Name: "a", At: 1700000000000}, {Name: "b"}}}}}, "update_advancements", `{"removed":["my:e"],"showAdvancements":true}`},
		{&out.AdvancementTab{Tab: "my:a"}, "select_advancements_tab", `{"tab":"my:a"}`},
		{&out.AdvancementTab{}, "select_advancements_tab", `{"tab":null}`},
		{&out.RecipesLost{IDs: []int32{1, 300}}, "recipe_book_remove", `{"recipes":[{"index":1},{"index":300}]}`},
		{&out.RecipeSettings{Books: [4]out.BookState{{Open: true}, {Filtering: true}, {Open: true, Filtering: true}}}, "recipe_book_settings",
			`{"bookSettings":{"blastFurnace":{"filtering":true,"open":true},"crafting":{"filtering":false,"open":true},"furnace":{"filtering":true,"open":false},"smoker":{"filtering":false,"open":false}}}`},
		{&out.Pong{Time: 99}, "pong_response", `{"time":99}`},
		{&out.Payload{Channel: "minecraft:brand", Data: []byte("\x06gopher")}, "custom_payload", `{"payload":{"brand":"gopher"}}`},
		{&out.Payload{Channel: "a:b", Data: []byte{1, 2, 3}}, "custom_payload", `{"payload":{"id":"a:b"}}`},
		{&out.Pack{ID: somebody, URL: "https://a.example/p.zip", SHA1: strings.Repeat("0", 40), Required: true, Prompt: shown("p")}, "resource_pack_push",
			`{"hash":"0000000000000000000000000000000000000000","id":"00112233-4455-6677-8899-aabbccddeeff","prompt":"p","required":true,"url":"https://a.example/p.zip"}`},
		{&out.Pack{ID: somebody}, "resource_pack_pop", `{"id":"00112233-4455-6677-8899-aabbccddeeff"}`},
		{&out.Pack{}, "resource_pack_pop", `{"id":null}`},
		{&out.Disconnect{Reason: text.Plain("bye")}, "disconnect", `{"reason":"bye"}`},
		{&out.Reconfigure{}, "start_configuration", ""},
		{&out.QueriedData{ID: 300, Data: compound("n", int32(7))}, "tag_query", `{"tag":"{n:7}","transactionId":300}`},
		{&out.QueriedData{ID: 300}, "tag_query", `{"tag":null,"transactionId":300}`},
		{&out.TickRate{Rate: 20, Frozen: true}, "ticking_state", `{"isFrozen":true,"tickRate":20}`},
		{&out.TickSteps{Steps: 300}, "ticking_step", `{"tickSteps":300}`},
		{&out.LowDisk{}, since(775, "low_disk_space_warning"), ""},
		{&out.Tags{Tags: h.d.Tags}, "update_tags", ""},
		{&out.Camera{ID: 300}, "set_camera", `{"cameraId":300}`},
		{&out.LookAt{FromEyes: true, At: spot, Entity: 7, ToEyes: true}, "player_look_at",
			`{"atEntity":true,"entity":7,"fromAnchor":"EYES","toAnchor":"EYES","x":1.5,"y":64,"z":-2.5}`},
		{&out.OpenBook{Off: true}, "open_book", `{"hand":"OFF_HAND"}`},
		{&out.OpenSign{Pos: block, Front: true}, "open_sign_editor", `{"pos":{"x":1,"y":-2,"z":3}}`},
		{&out.Raw{Data: []byte{byte(slices.Index(h.d.Packets["play.clientbound"], "set_held_slot")), 4}}, "set_held_slot", `{"slot":4}`},
		{&out.Dialog{ID: id("dialog", "server_links")}, "show_dialog", `{"dialog":"minecraft:server_links"}`},
		{&out.Dialog{ID: registry.None, Body: compound("type", "minecraft:notice", "title", "Hi", "action", compound("label", "OK"))}, "show_dialog",
			`{"dialog":{"action":{"action":null,"button":{"label":"OK","tooltip":null,"width":150}},"common":{"afterAction":"CLOSE","body":[],"canCloseWithEscape":true,"externalTitle":null,"inputs":[],"pause":true,"title":"Hi"}}}`},
		{&out.Dialog{ID: registry.None}, "clear_dialog", ""},
		{&out.ClearChat{}, "", ""},
		{&out.Rules{Values: []out.Rule{{Name: "minecraft:advance_time", Value: "true"}}}, since(775, "game_rule_values"), `{"values":{"minecraft:advance_time":"true"}}`},
		{&out.Statistics{Values: []out.Statistic{{Kind: id("stat_type", "mined"), Entry: id("block", "stone"), Value: 12}}}, "award_stats", ""},
		{&out.MapData{ID: 3, Scale: 1, Locked: true, Marked: true, Marks: []chart.Mark{{Type: id("map_decoration_type", "player"), X: -5, Y: 7, Turn: 8, Name: "x"}, {}},
			Areas: []chart.Area{{X: 1, Y: 2, W: 2, H: 1}, {X: 9, Y: 9, W: 1, H: 1}}, Pixels: &chart.Pixels{2*chart.Side + 1: 4, 2*chart.Side + 2: 5}}, "map_item_data map_item_data",
			`{"colorPatch":{"height":1,"mapColors":[0],"startX":9,"startY":9,"width":1},"decorations":null,"locked":true,"mapId":{"id":3},"scale":1}`},
		{&out.MapData{ID: 3}, "map_item_data", `{"colorPatch":null,"decorations":null,"locked":false,"mapId":{"id":3},"scale":0}`},
		{&out.Bundle{Items: []out.Message{&out.HeldSlot{Slot: 1}, &out.RemoveEntities{IDs: []int32{300}}}}, "bundle_delimiter set_held_slot remove_entities bundle_delimiter", ""},
		{&out.CartPath{ID: 300, Steps: []out.CartStep{{Pos: spot, Vel: geom.Vec3{X: 1, Z: -2}, Rot: look, Weight: 0.5}}}, "move_minecart_along_track",
			`{"entityId":300,"lerpSteps":[{"movement":{"x":1,"y":0,"z":-2},"position":{"x":1.5,"y":64,"z":-2.5},"weight":0.5,"xRot":-45,"yRot":90}]}`},
		{&out.ArmSwing{ID: 300, Off: true, Kind: 2, Ticks: 300}, either(777, "swing_animation", "animate"), ""},
	}
	return append(list, h.beings()...)
}

// beings describes one of every kind with the values that a new one has, and then with other values of every sort.
func (h hot) beings() (list []example) {
	other := map[string]any{
		"byte": int8(-2), "int": int32(300), "long": int64(300), "float": float32(1.5), "string": "hi", "component": text.Plain("hi"), "optional_component": shown("hi"),
		"item_stack": item.Stack{Item: 1, Count: 3}, "boolean": true, "rotations": [3]float32{1, 2, 3}, "block_pos": block, "optional_block_pos": &block, "direction": geom.West,
		"optional_living_entity_reference": (*entity.UUID)(&somebody), "block_state": registry.State(1), "optional_block_state": registry.State(1),
		"particle": compound("type", "flame"), "particles": []*nbt.Compound{compound("type", "entity_effect", "color", int32(-2))}, "villager_data": [3]int32{0, 5, 3},
		"optional_unsigned_int": int32(5), "pose": uint8(10), "optional_global_pos": compound("dimension", "overworld", "pos", []int32{1, 2, 3}),
		"sniffer_state": uint8(5), "armadillo_state": uint8(2), "copper_golem_state": uint8(1), "weathering_copper_state": uint8(3), "vector3": [3]float32{1, 2, 3},
		"quaternion": [4]float32{0, 0, 0, 1}, "resolvable_profile": compound("name", "Steve"), "humanoid_arm": uint8(0), "dye_color": uint8(14),
	}
	serializers, seen := h.d.Enums["EntityDataSerializer"], map[registry.ID]bool{}
	for i := range h.d.Entities {
		fresh, changed := &out.EntityData{ID: 300, Type: registry.ID(i)}, &out.EntityData{ID: 300, Type: registry.ID(i)}
		for _, f := range h.d.Entities[i].Fields {
			fresh.Fields = append(fresh.Fields, out.Field{Index: f.Index})
			if name := serializers[f.Serializer]; !seen[f.Serializer] {
				seen[f.Serializer] = true
				value, ok := other[name]
				if !ok { // the variants of animals
					value = registry.ID(0)
				}
				changed.Fields = append(changed.Fields, out.Field{Index: f.Index, Value: value})
			}
		}
		for _, m := range []*out.EntityData{fresh, changed} {
			if len(m.Fields) > 0 {
				list = append(list, example{m, "set_entity_data", `{"id":300}`})
			}
		}
	}
	return list
}

// recipes shows every recipe of the version.
func (h hot) recipes(t *testing.T) (list []example) {
	items, err := item.NewCatalog(h.d)
	if err != nil {
		t.Fatal(err)
	}
	table, err := enchant.Load(items)
	if err != nil {
		t.Fatal(err)
	}
	book, err := recipe.Load(items, table)
	if err != nil {
		t.Fatal(err)
	}
	all, views, forms := &out.RecipeBook{Reset: true}, book.Views(recipe.Labels(h.d)), map[recipe.Form]bool{}
	for i := range views {
		if views[i].Category == "" {
			continue
		}
		all.Added = append(all.Added, out.BookRecipe{ID: int32(i), Group: int32(i % 3), Recipe: &views[i], Toast: true, New: true})
		if form := views[i].Form; !forms[form] {
			forms[form] = true
			list = append(list, example{&out.GhostRecipe{Container: 1, Recipe: &views[i]}, "place_ghost_recipe", `{"containerId":1}`})
		}
	}
	return append(list, example{all, "recipe_book_add", `{"replace":true}`})
}

// unsent are the packets that this server never sends. Plugins may send them through the server as they are.
var unsent = strings.Fields(`add_transient_block chunks_biomes debug/block_value debug/chunk_value debug/entity_value debug/event debug_sample game_test_highlight_pos
	ping player_rotation projectile_power set_border_center set_border_lerp_size set_border_size set_border_warning_delay
	set_border_warning_distance set_player_inventory teleport_entity test_instance_block_status`)

// TestEveryMessage shows the game each message that the server can send, so that no packet is left that only our own tests have read.
func TestEveryMessage(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		h := hot{rand.New(rand.NewPCG(1, 2)), d}
		list := append(h.examples(), h.recipes(t)...)
		var names []string
		chats := int32(0)
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			play(t, c, w, &out.Login{Worlds: []key.Key{"a:b"}, Spawn: out.Spawn{Dimension: d.ID("minecraft:dimension_type", "minecraft:overworld"), World: "a:b", Previous: -1}})
			check := botCheck(t, d)
			for _, e := range list {
				b, err := c.Append(nil, e.message)
				if err != nil {
					t.Fatalf("%T: %v", e.message, err)
				}
				var got []string
				for p := range wire.Packets(b) {
					name := d.Packets["play.clientbound"][wire.NewReader(p).VarInt()]
					switch name {
					case "player_chat":
						p = counted(p, chats)
						chats++
						check(p)
					case "tag_query": // which the bots never ask for
					default:
						check(p)
					}
					w.Record("play", true, p)
					got = append(got, name)
				}
				if !slices.Equal(got, strings.Fields(e.packets)) {
					t.Errorf("%T became %s, want %s", e.message, got, e.packets)
				}
				names = append(names, got...)
			}
		})
		if err := summarize(t.Output(), "everything", results); err != nil {
			t.Error(err)
		}
		results = results[len(results)-len(names):]
		for _, e := range list {
			n := len(strings.Fields(e.packets))
			if n == 0 {
				continue
			}
			var want any
			if err := json.Unmarshal([]byte(cmp.Or(e.want, "{}")), &want); err != nil {
				t.Fatal(err)
			}
			if got := results[n-1].Value; !includes(got, want) {
				t.Errorf("%T: the client reads %.2000v, want %v", e.message, got, e.want)
			}
			results = results[n:]
		}
		for _, k := range h.kinds() {
			names = append(names, k.packet)
		}
		names = append(names, "level_chunk_with_light") // see TestChunkSections
		for _, name := range d.Packets["play.clientbound"] {
			if slices.Contains(names, name) == slices.Contains(unsent, name) {
				t.Errorf("%s has to be shown to the game, or it is one of those that are never sent", name)
			}
		}
	})
}

// includes is same for those fields of an object that are asked for.
func includes(got, want any) bool {
	switch want := want.(type) {
	case fields:
		object, ok := got.(fields)
		for name, v := range want {
			ok = ok && includes(object[name], v)
		}
		return ok
	case []any:
		list, ok := got.([]any)
		ok = ok && len(list) == len(want)
		for i := 0; ok && i < len(want); i++ {
			ok = includes(list[i], want[i])
		}
		return ok
	}
	return same(got, want)
}

// TestEveryMessageHasAnExample needs no files of the game.
func TestEveryMessageHasAnExample(t *testing.T) {
	h, has := hot{rand.New(rand.NewPCG(1, 2)), mini.Data(mini.Newest)}, map[string]bool{"GhostRecipe": true, "RecipeBook": true}
	for _, k := range h.kinds() {
		m, _ := k.sample()
		has[reflect.TypeOf(m).Elem().Name()] = true
	}
	for _, e := range h.examples() {
		has[reflect.TypeOf(e.message).Elem().Name()] = true
	}
	for name := range messages(t, "out") {
		if !has[name] {
			t.Errorf("nothing shows out.%s to the game", name)
		}
	}
}

// messages lists the messages in a package below internal/app.
func messages(t *testing.T, name string) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "internal", "app", name, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, path := range files {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				if s, ok := spec.Type.(*ast.StructType); ok && len(s.Fields.List) > 0 && len(s.Fields.List[0].Names) == 0 {
					if embedded, ok := s.Fields.List[0].Type.(*ast.Ident); ok && embedded.Name == "base" {
						found[spec.Name.Name] = true
					}
				}
			}
			return true
		})
	}
	if len(found) < 50 {
		t.Fatalf("only %d messages in %s", len(found), name)
	}
	return found
}
