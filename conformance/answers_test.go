package main

import (
	"cmp"
	crand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

// answer is a packet of a client: some fields that the game reads from it, as JSON, and what it means to this server.
type answer struct {
	packet string
	body   func(w *wire.Writer)
	want   string
	means  in.Message
}

func clientKey(t *testing.T) []byte {
	t.Helper()
	k, err := rsa.GenerateKey(crand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// answers has every packet that clients of a version send while they play.
func answers(d *registry.Data, clientKey []byte) []answer {
	since := func(protocol int32) bool { return d.Version.Protocol >= protocol }
	id := func(reg, name string) registry.ID { return d.ID(key.MC(reg), key.MC(name)) }
	numbers := func(list ...int32) func(*wire.Writer) {
		return func(w *wire.Writer) {
			for _, n := range list {
				w.VarInt(n)
			}
		}
	}
	nothing := func(*wire.Writer) {}
	pos := func(w *wire.Writer) { w.BlockPos(block.X, block.Y, block.Z) }
	vec := func(w *wire.Writer) { w.F64(spot.X); w.F64(spot.Y); w.F64(spot.Z) }
	rot := func(w *wire.Writer) { w.F32(look.Yaw); w.F32(look.Pitch) }
	seen := func(w *wire.Writer) { w.VarInt(1); w.Raw([]byte{1, 0, 8}); w.U8(9) }
	signature := make([]byte, signed.Size)
	sawThem, sign := signed.Seen{Passed: 1, Shown: 1 | 8<<16, Sum: 9}, new(signed.Signature)
	stone, damage, enchantments := id("item", "stone"), id("data_component_type", "damage"), id("data_component_type", "enchantments")
	const where, rotated, at = `"pos":{"x":1,"y":-2,"z":3}`, `"yRot":90,"xRot":-45`, `"x":1.5,"y":64,"z":-2.5`
	hit := "blockHit"
	if since(777) {
		hit = "hitResult"
	}
	list := []answer{
		{"move_player_pos", func(w *wire.Writer) { vec(w); w.U8(1) }, `{` + at + `,"onGround":true,"horizontalCollision":false}`, in.Move{Pos: spot, HasPos: true, OnGround: true}},
		{"move_player_pos_rot", func(w *wire.Writer) { vec(w); rot(w); w.U8(2) }, `{` + at + `,` + rotated + `,"onGround":false,"horizontalCollision":true}`,
			in.Move{Pos: spot, Rot: look, HasPos: true, HasRot: true, Bumped: true}},
		{"move_player_rot", func(w *wire.Writer) { rot(w); w.U8(3) }, `{` + rotated + `,"onGround":true,"horizontalCollision":true}`, in.Move{Rot: look, HasRot: true, OnGround: true, Bumped: true}},
		{"move_player_status_only", func(w *wire.Writer) { w.U8(1) }, `{"onGround":true,"horizontalCollision":false}`, in.Move{OnGround: true}},
		{"client_tick_end", nothing, "", in.TickEnd{}},
		{"player_loaded", nothing, "", in.Loaded{}},
		{"player_input", func(w *wire.Writer) { w.U8(1 | 16 | 64) }, `{"input":{"forward":true,"backward":false,"left":false,"right":false,"jump":true,"shift":false,"sprint":true}}`, in.Input{Flags: 81}},
		{"player_input", func(w *wire.Writer) { w.U8(2 | 4 | 8 | 32) }, `{"input":{"forward":false,"backward":true,"left":true,"right":true,"jump":false,"shift":true,"sprint":false}}`, in.Input{Flags: 46}},
		{"move_vehicle", func(w *wire.Writer) { vec(w); rot(w); w.Bool(true) }, `{"onGround":true}`, in.VehicleMove{Pos: spot, Rot: look, OnGround: true}},
		{"paddle_boat", func(w *wire.Writer) { w.Bool(true); w.Bool(false) }, `{"left":true,"right":false}`, in.Ignored{Name: "paddle_boat"}},
		{"use_item_on", func(w *wire.Writer) {
			w.VarInt(1)
			pos(w)
			w.VarInt(4)
			w.F32(0.5)
			w.F32(1)
			w.F32(0.25)
			w.Bool(true)
			w.Bool(false)
			w.VarInt(12)
		}, `{"hand":"OFF_HAND","sequence":12,"` + hit + `":{"blockPos":{"x":1,"y":-2,"z":3},"direction":"WEST","inside":true,"location":{"x":1.5,"y":-1,"z":3.25}}}`,
			in.UseOn{Off: true, Pos: block, Face: geom.West, Cursor: [3]float32{0.5, 1, 0.25}, Inside: true, Seq: 12}},
		{"use_item", func(w *wire.Writer) { w.VarInt(0); w.VarInt(13); rot(w) }, `{"hand":"MAIN_HAND","sequence":13,` + rotated + `}`, in.Use{Seq: 13, Rot: look}},
		{"set_carried_item", func(w *wire.Writer) { w.I16(8) }, `{"slot":8}`, in.HeldSlot{Slot: 8}},
		{"container_click", func(w *wire.Writer) {
			w.VarInt(2)
			w.VarInt(5)
			w.I16(-999)
			w.I8(1)
			w.VarInt(int32(in.QuickCraft))
			w.VarInt(1)
			w.I16(36)
			w.Bool(false)
			w.Bool(true)
			w.VarInt(int32(stone))
			w.VarInt(64)
			w.VarInt(1)
			w.VarInt(int32(damage))
			w.I32(-7)
			w.VarInt(1)
			w.VarInt(int32(enchantments))
		}, `{"containerId":2,"stateId":5,"slotNum":-999,"buttonNum":1,"changedSlots":{"36":{}},
			"carriedItem":{"count":64,"item":"minecraft:stone","components":{"addedComponents":{"minecraft:damage":-7},"removedComponents":["minecraft:enchantments"]}}}`, in.Click{Container: 2, State: 5, Slot: -999, Button: 1, Mode: in.QuickCraft, Changed: map[int16]in.Claim{36: {}},
			Carried: in.Claim{Item: stone, Count: 64, Added: map[registry.ID]int32{damage: -7}, Removed: []registry.ID{enchantments}}}},
		{"container_close", numbers(2), `{"containerId":2}`, in.CloseContainer{Container: 2}},
		{"container_button_click", numbers(1, 2), `{"containerId":1,"buttonId":2}`, in.ContainerButton{Container: 1, Button: 2}},
		{"container_slot_state_changed", func(w *wire.Writer) { w.VarInt(4); w.VarInt(2); w.Bool(true) }, `{"slotId":4,"containerId":2,"newState":true}`, in.ToggleSlot{Slot: 4, Container: 2, On: true}},
		{"set_creative_mode_slot", func(w *wire.Writer) { w.I16(36); w.VarInt(3); w.VarInt(int32(stone)); w.VarInt(0); w.VarInt(0) }, `{"slotNum":36}`,
			in.CreativeSlot{Slot: 36, Item: item.Stack{Item: stone, Count: 3}}},
		{"rename_item", func(w *wire.Writer) { w.String("Name") }, `{"name":"Name"}`, in.Rename{Name: "Name"}},
		{"edit_book", func(w *wire.Writer) { w.VarInt(3); w.VarInt(2); w.String("a"); w.String("b"); w.Bool(false) }, `{"slot":3,"pages":["a","b"],"title":null}`, in.BookText{Slot: 3, Pages: []string{"a", "b"}}},
		{"edit_book", func(w *wire.Writer) { w.VarInt(40); w.VarInt(1); w.String("a"); w.Bool(true); w.String("T") }, `{"slot":40,"pages":["a"],"title":"T"}`, in.BookText{Slot: 40, Pages: []string{"a"}, Title: "T", Signed: true}},
		{"set_command_block", func(w *wire.Writer) { pos(w); w.String("say"); w.VarInt(2); w.U8(1 | 4) }, `{` + where + `,"command":"say","mode":"REDSTONE","trackOutput":true,"conditional":false,"automatic":true}`,
			in.CommandBlock{Pos: block, Command: "say", Mode: 2, Track: true, Always: true}},
		{"set_command_minecart", func(w *wire.Writer) { w.VarInt(300); w.String("say"); w.Bool(true) }, `{"entity":300,"command":"say","trackOutput":true}`, in.CommandCart{Entity: 300, Command: "say", Track: true}},
		{"chat", func(w *wire.Writer) { w.String("hi"); w.I64(1700000000000); w.I64(0); w.Bool(false); seen(w) }, `{"message":"hi","timeStamp":1700000000000,"salt":0,"signature":null}`,
			in.Chat{Text: "hi", Time: 1700000000000, Seen: sawThem}},
		{"chat", func(w *wire.Writer) {
			w.String("hi")
			w.I64(1700000000000)
			w.I64(5)
			w.Bool(true)
			w.Raw(signature)
			seen(w)
		}, `{"message":"hi","salt":5,"lastSeenMessages":{"offset":1,"acknowledged":"{0, 19}","checksum":9}}`,
			in.Chat{Text: "hi", Time: 1700000000000, Salt: 5, Signature: sign, Seen: sawThem}},
		{"chat_session_update", func(w *wire.Writer) {
			w.UUID(somebody)
			w.I64(1700000000000)
			w.Bytes(clientKey)
			w.Bytes([]byte{3, 4})
		}, `{"chatSession":{"sessionId":"00112233-4455-6677-8899-aabbccddeeff"}}`,
			in.ChatSession{Session: signed.Session{ID: somebody, Expires: 1700000000000, Key: clientKey, Voucher: []byte{3, 4}}}},
		{"chat_ack", numbers(4), `{"offset":4}`, in.ChatSeen{Passed: 4}},
		{"chat_command", func(w *wire.Writer) { w.String("help") }, `{"command":"help"}`, in.RunCommand{Line: "help"}},
		{"chat_command_signed", func(w *wire.Writer) {
			w.String("msg a b")
			w.I64(1700000000000)
			w.I64(42)
			w.VarInt(1)
			w.String("message")
			w.Raw(signature)
			seen(w)
		}, `{"command":"msg a b","salt":42,"argumentSignatures":{"entries":[{"name":"message"}]}}`,
			in.RunCommand{Line: "msg a b", Signed: &in.Signed{Time: 1700000000000, Salt: 42, Signatures: []*signed.Signature{sign}, Seen: sawThem}}},
		{"command_suggestion", func(w *wire.Writer) { w.VarInt(7); w.String("/gam") }, `{"id":7,"command":"/gam"}`, in.Suggest{ID: 7, Line: "/gam"}},
		{"client_information", func(w *wire.Writer) {
			w.String("en_us")
			w.I8(12)
			w.VarInt(1)
			w.Bool(true)
			w.U8(127)
			w.VarInt(0)
			w.Bool(true)
			w.Bool(false)
			w.VarInt(2)
		}, `{"information":{"language":"en_us","viewDistance":12,"chatVisibility":"SYSTEM","chatColors":true,"modelCustomisation":127,"mainHand":"LEFT","textFilteringEnabled":true,"allowsListing":false,"particleStatus":"MINIMAL"}}`,
			in.Settings{Locale: "en_us", ViewDistance: 12, ChatMode: 1, ChatColors: true, SkinParts: 127, LeftHanded: true, Filter: true, Particles: 2}},
		{"custom_payload", func(w *wire.Writer) { w.String("minecraft:brand"); w.String("vanilla") }, `{"payload":{"brand":"vanilla"}}`, in.Payload{Channel: "minecraft:brand", Data: []byte("\x07vanilla")}},
		{"custom_payload", func(w *wire.Writer) { w.String("a:b"); w.Raw([]byte{1, 2}) }, `{"payload":{"id":"a:b"}}`, in.Payload{Channel: "a:b", Data: []byte{1, 2}}},
		{"keep_alive", func(w *wire.Writer) { w.I64(123456789) }, `{"id":123456789}`, in.KeepAlive{ID: 123456789}},
		{"pong", func(w *wire.Writer) { w.I32(77) }, `{"id":77}`, in.Pong{ID: 77}},
		{"ping_request", func(w *wire.Writer) { w.I64(99) }, `{"time":99}`, in.Ping{Time: 99}},
		{"chunk_batch_received", func(w *wire.Writer) { w.F32(9.5) }, `{"desiredChunksPerTick":9.5}`, in.BatchDone{ChunksPerTick: 9.5}},
		{"player_abilities", func(w *wire.Writer) { w.U8(2) }, `{"isFlying":true}`, in.Abilities{Flying: true}},
		{"configuration_acknowledged", nothing, "", in.Reconfigured{}},
		{"place_recipe", func(w *wire.Writer) { w.VarInt(1); w.VarInt(200); w.Bool(true) }, `{"containerId":1,"recipe":{"index":200},"useMaxItems":true}`, in.Recipe{Container: 1, Display: 200, All: true}},
		{"recipe_book_change_settings", func(w *wire.Writer) { w.VarInt(2); w.Bool(true); w.Bool(false) }, `{"bookType":"BLAST_FURNACE","isOpen":true,"isFiltering":false}`, in.RecipeBook{Book: 2, Open: true}},
		{"recipe_book_seen_recipe", numbers(200), `{"recipe":{"index":200}}`, in.RecipeSeen{Display: 200}},
		{"seen_advancements", func(w *wire.Writer) { w.VarInt(0); w.String("a:b") }, `{"action":"OPENED_TAB","tab":"a:b"}`, in.AdvancementTab{Tab: "a:b"}},
		{"seen_advancements", numbers(1), `{"action":"CLOSED_SCREEN","tab":null}`, in.AdvancementTab{}},
		{"select_trade", numbers(2), `{"item":2}`, in.Trade{Index: 2}},
		{"set_beacon", func(w *wire.Writer) { w.Bool(true); w.VarInt(int32(id("mob_effect", "speed"))); w.Bool(false) }, `{"primary":"minecraft:speed","secondary":null}`,
			in.Beacon{Primary: id("mob_effect", "speed"), Secondary: registry.None}},
		{"pick_item_from_block", func(w *wire.Writer) { pos(w); w.Bool(true) }, `{` + where + `,"includeData":true}`, in.PickBlock{Pos: block, Data: true}},
		{"pick_item_from_entity", func(w *wire.Writer) { w.VarInt(300); w.Bool(true) }, `{"id":300,"includeData":true}`, in.PickEntity{Entity: 300, Data: true}},
		{"bundle_item_selected", numbers(4, 3), `{"slotId":4,"selectedItemIndex":3}`, in.BundleItem{Slot: 4, Item: 3}},
		{"lock_difficulty", func(w *wire.Writer) { w.Bool(true) }, `{"locked":true}`, in.LockDifficulty{On: true}},
		{"teleport_to_entity", func(w *wire.Writer) { w.UUID(somebody) }, `{"uuid":"00112233-4455-6677-8899-aabbccddeeff"}`, in.Visit{Who: somebody}},
		{"block_entity_tag_query", func(w *wire.Writer) { w.VarInt(1); pos(w) }, `{"transactionId":1,` + where + `}`, in.AskBlock{ID: 1, Pos: block}},
		{"entity_tag_query", numbers(1, 300), `{"transactionId":1,"entityId":300}`, in.AskEntity{ID: 1, Entity: 300}},
		{"set_structure_block", func(w *wire.Writer) {
			pos(w)
			w.VarInt(1)
			w.VarInt(3)
			w.String("a:b")
			w.Raw([]byte{0xff, 2, 3, 4, 5, 6})
			w.VarInt(2)
			w.VarInt(1)
			w.String("data")
			w.F32(0.5)
			w.VarLong(-9)
			w.U8(2 | 8)
		}, `{` + where + `,"updateType":"SAVE_AREA","mode":"DATA","name":"a:b","offset":{"x":-1,"y":2,"z":3},"size":{"x":4,"y":5,"z":6},"mirror":"FRONT_BACK","rotation":"CLOCKWISE_90","data":"data",
			"integrity":0.5,"seed":-9,"ignoreEntities":false,"showAir":true,"showBoundingBox":false,"strict":true}`,
			in.StructureBlock{Pos: block, Deed: 1, Mode: 3, Name: "a:b", Data: "data", Offset: [3]int8{-1, 2, 3}, Size: [3]int8{4, 5, 6}, Mirror: 2, Turn: 1, Integrity: 0.5, Seed: -9, Beings: true, Air: true, Strict: true}},
		{"set_jigsaw_block", func(w *wire.Writer) {
			pos(w)
			for _, s := range []string{"a:name", "a:target", "a:pool", "minecraft:air", "aligned"} {
				w.String(s)
			}
			w.VarInt(4)
			w.VarInt(5)
		}, `{` + where + `,"name":"a:name","target":"a:target","pool":"a:pool","finalState":"minecraft:air","joint":"ALIGNED","selectionPriority":4,"placementPriority":5}`,
			in.Jigsaw{Pos: block, Name: "a:name", Target: "a:target", Pool: "a:pool", Final: "minecraft:air", Joint: "aligned", Selected: 4, Placed: 5}},
		{"jigsaw_generate", func(w *wire.Writer) { pos(w); w.VarInt(7); w.Bool(true) }, `{` + where + `,"levels":7,"keepJigsaws":true}`, in.JigsawGenerate{Pos: block, Levels: 7, Keeps: true}},
		{"set_test_block", func(w *wire.Writer) { pos(w); w.VarInt(1); w.String("x") }, `{"position":{"x":1,"y":-2,"z":3},"mode":"LOG","message":"x"}`, in.TestBlock{Pos: block, Mode: 1, Text: "x"}},
		{"cookie_response", func(w *wire.Writer) { w.String("a:b"); w.Bool(true); w.Bytes([]byte{1, 2}) }, `{"key":"a:b","payload":[1,2]}`, in.CookieReply{Key: "a:b", Data: []byte{1, 2}}},
		{"cookie_response", func(w *wire.Writer) { w.String("a:b"); w.Bool(false) }, `{"key":"a:b","payload":null}`, in.CookieReply{Key: "a:b"}},
		{"custom_click_action", func(w *wire.Writer) {
			var data wire.Writer
			data.NBT(compound("n", int32(7)))
			w.String("a:b")
			w.Bytes(data.B)
		}, `{"id":"a:b","payload":"{n:7}"}`, in.ClickAction{ID: "a:b", Data: compound("n", int32(7))}},
		{"custom_click_action", func(w *wire.Writer) { w.String("a:b"); w.Bytes([]byte{0}) }, `{"id":"a:b","payload":null}`, in.ClickAction{ID: "a:b"}},
		{"debug_subscription_request", numbers(0), `{"subscriptions":[]}`, in.Ignored{Name: "debug_subscription_request"}},
		{"test_instance_block_action", func(w *wire.Writer) {
			pos(w)
			w.VarInt(1)
			w.Bool(false)
			w.VarInt(1)
			w.VarInt(2)
			w.VarInt(3)
			w.VarInt(0)
			w.Bool(false)
			w.VarInt(0)
			w.Bool(false)
		}, `{` + where + `,"action":"QUERY"}`, in.Ignored{Name: "test_instance_block_action"}},
	}
	sides := []string{"DOWN", "UP", "NORTH", "SOUTH", "WEST", "EAST"}
	for i, name := range d.Enums["ServerboundPlayerActionPacket$Action"] {
		face := i % len(sides)
		list = append(list, answer{"player_action", func(w *wire.Writer) { w.VarInt(int32(i)); pos(w); w.U8(uint8(face)); w.VarInt(17) },
			`{"action":"` + name + `",` + where + `,"direction":"` + sides[face] + `","sequence":17}`,
			in.Dig{Action: map[string]in.DigAction{"START_DESTROY_BLOCK": in.StartDig, "CHANGE_DESTROY_DIRECTION": in.ChangeDigDirection, "ABORT_DESTROY_BLOCK": in.AbortDig, "STOP_DESTROY_BLOCK": in.FinishDig,
				"DROP_ALL_ITEMS": in.DropStack, "DROP_ITEM": in.DropOne, "RELEASE_USE_ITEM": in.ReleaseUse, "CANCEL_USE_ITEM": in.CancelUse, "SWAP_ITEM_WITH_OFFHAND": in.SwapHands, "STAB": in.Stab}[name],
				Pos: block, Face: geom.Face(face), Seq: 17}})
	}
	for i, name := range d.Enums["ServerboundPlayerCommandPacket$Action"] {
		list = append(list, answer{"player_command", numbers(300, int32(i), 50), `{"id":300,"action":"` + name + `","data":50}`,
			in.Command{Action: map[string]in.PlayerAction{"STOP_SLEEPING": in.StopSleeping, "START_SPRINTING": in.StartSprint, "STOP_SPRINTING": in.StopSprint, "START_RIDING_JUMP": in.StartRidingJump,
				"STOP_RIDING_JUMP": in.StopRidingJump, "OPEN_INVENTORY": in.OpenVehicleInventory, "START_FALL_FLYING": in.StartGliding}[name], Data: 50}})
	}
	for i, name := range d.Enums["ServerboundClientCommandPacket$Action"] {
		list = append(list, answer{"client_command", numbers(int32(i)), `{"action":"` + name + `"}`,
			map[string]in.Message{"PERFORM_RESPAWN": in.Respawn{}, "REQUEST_STATS": in.WantStats{}, "REQUEST_GAMERULE_VALUES": in.WantRules{}}[name]})
	}
	for i, name := range d.Enums["ServerboundResourcePackPacket$Action"] {
		list = append(list, answer{"resource_pack", func(w *wire.Writer) { w.UUID(somebody); w.VarInt(int32(i)) }, `{"action":"` + name + `"}`,
			in.ResourcePack{ID: somebody, Status: uint8(slices.Index(strings.Fields("SUCCESSFULLY_LOADED DECLINED FAILED_DOWNLOAD ACCEPTED DOWNLOADED INVALID_URL FAILED_RELOAD DISCARDED"), name))}})
	}
	for i, name := range []string{"SURVIVAL", "CREATIVE", "ADVENTURE", "SPECTATOR"} {
		list = append(list, answer{"change_game_mode", numbers(int32(i)), `{"mode":"` + name + `"}`, in.ChooseMode{Mode: uint8(i)}})
	}
	for i, name := range []string{"PEACEFUL", "EASY", "NORMAL", "HARD"} {
		list = append(list, answer{"change_difficulty", numbers(int32(i)), `{"difficulty":"` + name + `"}`, in.ChooseDifficulty{Difficulty: uint8(i)}})
	}
	return append(list, changedAnswers(d, since)...)
}

// changedAnswers are those that some versions write in another way.
func changedAnswers(d *registry.Data, since func(int32) bool) (list []answer) {
	add := func(packet string, body func(w *wire.Writer), want string, means in.Message) {
		list = append(list, answer{packet, body, want, means})
	}
	vec := func(w *wire.Writer) { w.F64(spot.X); w.F64(spot.Y); w.F64(spot.Z); w.F32(look.Yaw); w.F32(look.Pitch) }
	if since(777) {
		add("accept_teleportation", func(w *wire.Writer) { w.VarInt(3); vec(w) }, `{"id":3}`, in.TeleportDone{ID: 3, Pos: spot, Rot: look})
		add("punch", func(*wire.Writer) {}, "", in.Swing{})
	} else {
		add("accept_teleportation", func(w *wire.Writer) { w.VarInt(3) }, `{"id":3}`, in.TeleportDone{ID: 3})
		add("swing", func(w *wire.Writer) { w.VarInt(1) }, `{"hand":"OFF_HAND"}`, in.Swing{Off: true})
	}
	click := geom.Vec3{X: 0.5, Y: -0.25, Z: 1.5}
	if since(775) {
		var w wire.Writer
		w.Velocity(click.X, click.Y, click.Z)
		near := click
		near.X, near.Y, near.Z = wire.NewReader(w.B).Velocity() // it travels with 15 bits for each axis
		add("attack", func(w *wire.Writer) { w.VarInt(300) }, `{"entityId":300}`, in.Attack{Entity: 300})
		add("interact", func(w *wire.Writer) { w.VarInt(300); w.VarInt(1); w.Velocity(click.X, click.Y, click.Z); w.Bool(true) },
			`{"entityId":300,"hand":"OFF_HAND","location":{"x":0.5,"y":-0.25,"z":1.5},"usingSecondaryAction":true}`, in.Interact{Entity: 300, Off: true, At: near, Sneaking: true})
		name, rule := func(w *wire.Writer) { w.String("minecraft:advance_time") }, d.ID("minecraft:game_rule", "minecraft:advance_time")
		if since(779) {
			name = func(w *wire.Writer) { w.VarInt(int32(rule)) }
		}
		add("set_game_rule", func(w *wire.Writer) { w.VarInt(1); name(w); w.String("false") }, `{"entries":[{"value":"false"}]}`, in.SetRules{Rules: []in.Rule{{Name: "minecraft:advance_time", Value: "false"}}})
	} else {
		add("interact", func(w *wire.Writer) { w.VarInt(300); w.VarInt(1); w.Bool(true) }, `{"entityId":300,"usingSecondaryAction":true}`, in.Attack{Entity: 300})
		add("interact", func(w *wire.Writer) { w.VarInt(300); w.VarInt(0); w.VarInt(1); w.Bool(true) }, `{"entityId":300,"action":{"hand":"OFF_HAND"},"usingSecondaryAction":true}`, in.Ignored{Name: "interact"})
		add("interact", func(w *wire.Writer) {
			w.VarInt(300)
			w.VarInt(2)
			w.F32(float32(click.X))
			w.F32(float32(click.Y))
			w.F32(float32(click.Z))
			w.VarInt(1)
			w.Bool(true)
		}, `{"entityId":300,"action":{"hand":"OFF_HAND","location":{"x":0.5,"y":-0.25,"z":1.5}},"usingSecondaryAction":true}`, in.Interact{Entity: 300, Off: true, At: click, Sneaking: true})
	}
	switch {
	case since(776):
		add("spectator_action", func(w *wire.Writer) { w.VarInt(301) }, `{"spectateEntityId":300}`, in.Spectate{Entity: 300, Named: true})
		add("spectator_action", func(w *wire.Writer) { w.VarInt(0) }, `{"spectateEntityId":null}`, in.Spectate{})
	case since(775):
		add("spectate_entity", func(w *wire.Writer) { w.VarInt(300) }, `{"entityId":300}`, in.Spectate{Entity: 300, Named: true})
	}
	lines := func(w *wire.Writer) {
		w.BlockPos(block.X, block.Y, block.Z)
		if !since(777) {
			w.Bool(true)
		}
		for _, s := range []string{"a", "b", "", "d"} {
			w.String(s)
		}
		if since(777) {
			w.VarInt(1)
		}
	}
	add("sign_update", lines, `{"pos":{"x":1,"y":-2,"z":3},"lines":["a","b","","d"]}`, in.SignText{Pos: block, Front: true, Lines: [4]string{"a", "b", "", "d"}})
	return list
}

// TestEveryAnswer writes each packet of a client like the game, which has to read it and to write the same, and reads it like this server.
func TestEveryAnswer(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		c, err := mini.NewCodec(d)
		if err != nil {
			t.Fatal(err)
		}
		list, names := answers(d, clientKey(t)), d.Packets["play.serverbound"]
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			for _, a := range list {
				id := slices.Index(names, a.packet)
				if id < 0 {
					t.Fatalf("there is no packet %s", a.packet)
				}
				p := wire.Writer{}
				p.VarInt(int32(id))
				a.body(&p)
				w.Record("play", false, p.B)
				if got, err := c.Decode(p.B); err != nil || !reflect.DeepEqual(got, a.means) {
					t.Errorf("%s: read as %+v, %v, want %+v", a.packet, got, err, a.means)
				}
			}
		})
		if err := summarize(t.Output(), "answers", results); err != nil {
			t.Error(err)
		}
		results = results[len(results)-len(list):]
		for i, a := range list {
			var want any
			if err := json.Unmarshal([]byte(cmp.Or(a.want, "{}")), &want); err != nil {
				t.Fatal(err)
			}
			if got := results[i].Value; !includes(got, want) {
				t.Errorf("%s: the game reads %v, want %s", a.packet, got, a.want)
			}
		}
		for _, name := range names {
			if !slices.ContainsFunc(list, func(a answer) bool { return a.packet == name }) {
				t.Errorf("nothing shows %s to the game", name)
			}
		}
	})
}

// TestEveryAnswerHasAnExample needs no files of the game.
func TestEveryAnswerHasAnExample(t *testing.T) {
	has := map[string]bool{}
	for _, protocol := range []int32{774, mini.Newest} {
		for _, a := range answers(mini.Data(protocol), nil) {
			has[reflect.TypeOf(a.means).Name()] = true
		}
	}
	for name := range messages(t, "in") {
		if !has[name] {
			t.Errorf("nothing shows in.%s to the game", name)
		}
	}
}
