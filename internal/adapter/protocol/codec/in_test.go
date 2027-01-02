package codec

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// The hex has the packet id in front, unlike in the golden files.
var inVectors = []struct {
	golden  string
	hex     string
	message in.Message
}{
	{"minecraft:accept_teleportation", "00 033ff80000000000004050000000000000c00400000000000042b40000c1200000", in.TeleportDone{ID: 3, Pos: far, Rot: geom.Rot{Yaw: 90, Pitch: -10}}},
	{"minecraft:attack", "01 ac02", in.Attack{Entity: 300}},
	{"minecraft:block_entity_tag_query", "02 014607632c15b4833f", in.AskBlock{ID: 1, Pos: far2}},
	{"minecraft:chat_command", "07 0468656c70", in.RunCommand{Line: "help"}},
	{"minecraft:chat_command_signed", "08 076d7367206120620000018bcfe56800000000000000002a01076d657373616765" + strings.Repeat("00", 256) + "0101000809", in.RunCommand{Line: "msg a b",
		Signed: &in.Signed{Time: 1700000000000, Salt: 42, Signatures: []*signed.Signature{{}}, Seen: signed.Seen{Passed: 1, Sum: 9, Shown: 1 | 8<<16}}}},
	{"minecraft:chat [unsigned]", "09 0568656c6c6f0000018bcfe568000000000000000000000101000809", in.Chat{Text: "hello", Time: 1700000000000, Seen: signed.Seen{Passed: 1, Sum: 9, Shown: 1 | 8<<16}}},
	{"chat [signed hand]", "09 0568656c6c6f0000018bcfe56800000000000000000501" + strings.Repeat("00", 256) + "0101000809", in.Chat{Text: "hello", Time: 1700000000000, Salt: 5, Signature: new(signed.Signature), Seen: signed.Seen{Passed: 1, Sum: 9, Shown: 1 | 8<<16}}},
	{"minecraft:chat_ack", "06 04", in.ChatSeen{Passed: 4}},
	{"", "0a 00112233445566778899aabbccddeeff" + "0000018bcfe56800" + "0102" + "020304", in.ChatSession{Session: signed.Session{ID: testID, Expires: 1700000000000, Key: []byte{2}, Voucher: []byte{3, 4}}}},
	{"minecraft:chunk_batch_received", "0b 41180000", in.BatchDone{ChunksPerTick: 9.5}},
	{"minecraft:client_command [PERFORM_RESPAWN]", "0c 00", in.Respawn{}},
	{"minecraft:client_command [REQUEST_STATS]", "0c 01", in.WantStats{}},
	{"minecraft:client_command [REQUEST_GAMERULE_VALUES]", "0c 02", in.WantRules{}},
	{"minecraft:client_tick_end", "0d", in.TickEnd{}},
	{"minecraft:client_information", "0e 05656e5f75730c00017f01000100", in.Settings{Locale: "en_us", ViewDistance: 12, ChatColors: true, SkinParts: 127, Listed: true}},
	{"minecraft:command_suggestion", "0f 07042f67616d", in.Suggest{ID: 7, Line: "/gam"}},
	{"minecraft:configuration_acknowledged", "10", in.Reconfigured{}},
	{"minecraft:container_button_click", "11 0102", in.ContainerButton{Container: 1, Button: 2}},
	{"minecraft:container_click [pickup slot 36, plain stack to cursor]", "12 000500240000010024000101400000",
		in.Click{State: 5, Slot: 36, Changed: map[int16]in.Claim{36: {}}, Carried: in.Claim{Item: 1, Count: 64}}},
	{"container_click [hand, two hashed components]", "12 8201ac02fc1901040100240001014001032672e6ef010c",
		in.Click{Container: 130, State: 300, Slot: -999, Button: 1, Mode: in.Throw, Changed: map[int16]in.Claim{36: {}},
			Carried: in.Claim{Item: 1, Count: 64, Added: map[registry.ID]int32{3: 0x2672e6ef}, Removed: []registry.ID{12}}}},
	{"minecraft:container_close", "13 02", in.CloseContainer{Container: 2}},
	{"minecraft:container_slot_state_changed", "14 040201", in.ToggleSlot{Slot: 4, Container: 2, On: true}},
	{"minecraft:cookie_response", "15 03613a620103010203", in.CookieReply{Key: "a:b", Data: []byte{1, 2, 3}}},
	{"minecraft:cookie_response [null]", "15 03613a6200", in.CookieReply{Key: "a:b"}},
	{"minecraft:custom_payload [brand]", "16 0f6d696e6563726166743a6272616e640776616e696c6c61", in.Payload{Channel: "minecraft:brand", Data: []byte("\x07vanilla")}},
	{"minecraft:edit_book [save]", "18 030205706167653102703200", in.BookText{Slot: 3, Pages: []string{"page1", "p2"}}},
	{"minecraft:edit_book [sign]", "18 2801017801055469746c65", in.BookText{Slot: 40, Pages: []string{"x"}, Title: "Title", Signed: true}},
	{"minecraft:interact", "1a ac02019219dffcdffe01", in.Interact{Entity: 300, Off: true, Sneaking: true,
		At: geom.Vec3{X: 0.09998168833546961, Y: -0.2500152597204419, Z: 1.4999694805591162}}},
	{"minecraft:keep_alive", "1c 00000000075bcd15", in.KeepAlive{ID: 123456789}},
	{"minecraft:move_player_pos", "1e 3ff00000000000004000000000000000400800000000000001", in.Move{Pos: origin, HasPos: true, OnGround: true}},
	{"minecraft:move_player_pos_rot", "1f 3ff00000000000004000000000000000400800000000000042340000c1f0000002",
		in.Move{Pos: origin, Rot: geom.Rot{Yaw: 45, Pitch: -30}, HasPos: true, HasRot: true, Bumped: true}},
	{"minecraft:move_player_rot", "20 42340000c1f0000003", in.Move{Rot: geom.Rot{Yaw: 45, Pitch: -30}, HasRot: true, OnGround: true, Bumped: true}},
	{"minecraft:move_player_status_only", "21 01", in.Move{OnGround: true}},
	{"minecraft:move_vehicle", "22 3ff00000000000004000000000000000400800000000000042340000c1f0000001", in.VehicleMove{Pos: origin, Rot: geom.Rot{Yaw: 45, Pitch: -30}, OnGround: true}},
	{"minecraft:pick_item_from_block", "24 4607632c15b4833f01", in.PickBlock{Pos: far2, Data: true}},
	{"minecraft:pick_item_from_entity", "25 ac0200", in.PickEntity{Entity: 300}},
	{"minecraft:ping_request", "26 0000000000000063", in.Ping{Time: 99}},
	{"minecraft:place_recipe", "27 01c80101", in.Recipe{Container: 1, Display: 200, All: true}},
	{"minecraft:player_abilities", "28 02", in.Abilities{Flying: true}},
	{"minecraft:player_action [START_DESTROY_BLOCK]", "29 004607632c15b4833f0111", in.Dig{Action: in.StartDig, Pos: far2, Face: geom.Up, Seq: 17}},
	{"minecraft:player_action [STOP_DESTROY_BLOCK]", "29 034607632c15b4833f0111", in.Dig{Action: in.FinishDig, Pos: far2, Face: geom.Up, Seq: 17}},
	{"minecraft:player_action [CANCEL_USE_ITEM]", "29 074607632c15b4833f0111", in.Dig{Action: in.CancelUse, Pos: far2, Face: geom.Up, Seq: 17}},
	{"minecraft:player_action [STAB]", "29 094607632c15b4833f0111", in.Dig{Action: in.Stab, Pos: far2, Face: geom.Up, Seq: 17}},
	{"minecraft:player_command [START_RIDING_JUMP]", "2a ac020332", in.Command{Action: in.StartRidingJump, Data: 50}},
	{"minecraft:player_input [forward+jump+sprint]", "2b 51", in.Input{Flags: 81}},
	{"minecraft:player_loaded", "2c", in.Loaded{}},
	{"minecraft:pong", "2d 0000004d", in.Pong{ID: 77}},
	{"minecraft:punch", "2e", in.Swing{}},
	{"minecraft:rename_item", "31 044e616d65", in.Rename{Name: "Name"}},
	{"minecraft:resource_pack", "32 00112233445566778899aabbccddeeff03", in.ResourcePack{ID: testID, Status: 3}},
	{"minecraft:select_trade", "34 02", in.Trade{Index: 2}},
	{"minecraft:set_beacon", "35 010000", in.Beacon{Secondary: registry.None}},
	{"minecraft:set_carried_item", "36 0008", in.HeldSlot{Slot: 8}},
	{"minecraft:set_game_rule", "3a 01000474727565", in.SetRules{Rules: []in.Rule{{Name: "minecraft:advance_time", Value: "true"}}}},
	{"minecraft:set_creative_mode_slot [plain]", "39 002440010000", in.CreativeSlot{Slot: 36, Item: item.Stack{Item: 1, Count: 64}}},
	{"minecraft:set_creative_mode_slot [components are length prefixed]", "39 002401b10802010301050608080005426c6164650c", in.CreativeSlot{Slot: 36, Item: blade}},
	{"minecraft:set_creative_mode_slot [clear]", "39 002400", in.CreativeSlot{Slot: 36}},
	{"minecraft:sign_update", "3e 4607632c15b4833f0161016200016401", in.SignText{Pos: far2, Front: true, Lines: [4]string{"a", "b", "", "d"}}},
	{"minecraft:use_item_on", "42 000000004000003040013f0000003f8000003e80000000000c", in.UseOn{Pos: geom.BlockPos{X: 1, Y: 64, Z: 3}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.25}, Seq: 12}},
	{"minecraft:use_item", "43 000d42340000c1f00000", in.Use{Seq: 13, Rot: geom.Rot{Yaw: 45, Pitch: -30}}},
	{"minecraft:custom_click_action [nbt payload]", "44 03613a62120a08000173000268690300016e0000000700", in.ClickAction{ID: "a:b", Data: nbt.NewCompound().Put("s", "hi").Put("n", int32(7))}},
	{"minecraft:custom_click_action [no payload]", "44 03613a620100", in.ClickAction{ID: "a:b"}},
}

func TestInVectors(t *testing.T) { checkIn(t, small(t)) }

func TestGoldenIn(t *testing.T) {
	newest := full(t, latest)
	checkIn(t, newest)
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		golden, n := map[string]string{}, 0
		for _, v := range vectors(t, r, "play/packets_serverbound.json") {
			golden[v.Name] = hex.EncodeToString(wireVarInt(*v.ID)) + v.Hex
		}
		check := func(name string, want in.Message) {
			n++
			if got, err := c.Decode(unhex(t, golden[name])); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: got %+v, %v, want %+v", name, got, err, want)
			}
		}
		for _, v := range inVectors {
			if got := strings.ReplaceAll(v.hex, " ", ""); r == latest && v.golden != "" && golden[v.golden] != got {
				t.Errorf("%s is %s in the golden file, not %s", v.golden, golden[v.golden], got)
			}
			if _, ok := golden[v.golden]; ok {
				check(v.golden, translated(newest, c, v.message))
			}
		}
		for _, v := range olderIn {
			if v.golden != "" && r.protocol >= v.first && r.protocol <= v.last {
				if !strings.HasSuffix(golden[v.golden], v.hex) {
					t.Errorf("%s is %s in the golden file, not %s", v.golden, golden[v.golden], v.hex)
				}
				check(v.golden, v.message)
			}
		}
		if n < 55 {
			t.Errorf("only %d packets", n)
		}
	})
}

func TestMovementStorage(t *testing.T) {
	c := small(t)
	var dst in.Move
	moves := 0
	for _, v := range inVectors {
		want, movement := v.message.(in.Move)
		packet := unhex(t, v.hex)
		before := dst
		got, err := c.DecodeInto(packet, &dst)
		if !movement {
			if err != nil || !reflect.DeepEqual(got, v.message) || dst != before {
				t.Fatalf("unrelated %s: %+v, %v", v.golden, got, err)
			}
			continue
		}
		moves++
		if err != nil || got != &dst || dst != want {
			t.Fatalf("%s: %+v, %v", v.golden, got, err)
		}
		for _, bad := range [][]byte{packet[:len(packet)-1], append(slices.Clone(packet), 0)} {
			dst = in.Move{Pos: geom.Vec3{X: 42}}
			before = dst
			if _, err := c.DecodeInto(bad, &dst); err == nil || dst != before {
				t.Errorf("%s: bad length %d, dst %+v, %v", v.golden, len(bad), dst, err)
			}
		}
		if !raceEnabled {
			n := testing.AllocsPerRun(100, func() { _, _ = c.DecodeInto(packet, &dst) })
			if n != 0 {
				t.Errorf("%s: %v allocations", v.golden, n)
			}
		}
	}
	if moves != 4 {
		t.Fatalf("decoded %d movement packets", moves)
	}
}

func checkIn(t *testing.T, c *Codec) {
	t.Helper()
	for _, v := range inVectors {
		packet := unhex(t, v.hex)
		got, err := c.Decode(packet)
		clear(packet)
		if err != nil || !reflect.DeepEqual(got, v.message) {
			t.Errorf("%s %.8s: got %+v, %v, want %+v", v.golden, v.hex, got, err, v.message)
		}
	}
}

// TestGoldenPacketsDecode reads every serverbound packet the official server wrote for the test vectors.
func TestGoldenPacketsDecode(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		n := 0
		for _, file := range []string{"play/packets_serverbound.json", "fuzz/play.sb.json", "core/play.json", "core/chat.json"} {
			for _, v := range vectors(t, r, file) {
				packet := unhex(t, v.Hex)
				if file == "play/packets_serverbound.json" {
					packet = append(wireVarInt(*v.ID), packet...)
				} else if file != "fuzz/play.sb.json" && !strings.HasPrefix(v.Name, "sb_") {
					continue
				}
				m, err := c.Decode(packet)
				if err != nil {
					t.Errorf("%s: %v, %s", v.Name, err, v.Hex)
				}
				if _, ignored := m.(in.Ignored); !ignored {
					n++
				}
			}
		}
		if n < 140 {
			t.Errorf("only %d packets had a meaning", n)
		}
	})
}

func TestIgnoredPackets(t *testing.T) {
	later := map[string]int32{}
	newest := []string{"debug_subscription_request", "paddle_boat",
		"test_instance_block_action"}
	for _, r := range releases {
		var got []string
		for _, p := range smallOf(t, r).in {
			if p.read == nil {
				got = append(got, p.name)
			}
		}
		want := slices.DeleteFunc(slices.Clone(newest), func(name string) bool { return later[name] > r.protocol })
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q", r.name, got)
		}
	}
}

func TestInvalidPackets(t *testing.T) {
	c := small(t)
	for name, v := range map[string]struct {
		hex  string
		want error
	}{
		"empty":               {"", wire.ErrTruncated},
		"unknown id":          {"45", nil},
		"negative id":         {"ffffffff0f", nil},
		"truncated":           {"1c 00", wire.ErrTruncated},
		"trailing":            {"0d 00", wire.ErrTrailing},
		"nan position":        {"22 7ff8000000000000 4000000000000000 4008000000000000 42340000 c1f00000 01", ErrNotFinite},
		"infinite rotation":   {"22 3ff0000000000000 4000000000000000 4008000000000000 7f800000 00000000 01", ErrNotFinite},
		"dig action":          {"29 0a 0000000000000000 00 00", ErrOrdinal},
		"player command":      {"2a 01 07 00", ErrOrdinal},
		"unknown item":        {"39 0024 01 9e0d 00 00", ErrID},
		"negative item":       {"39 0024 01 ffffffff0f 00 00", ErrID},
		"unknown component":   {"39 0024 01 01 01 00 7b 00", ErrID},
		"too many items":      {"39 0024 64 01 00 00", nil},
		"impossible damage":   {"39 0024 01 01 01 00 03 05 ffffffff0f", nil},
		"too many hashes":     {"12 00 00 0000 00 00 00 01 01 01 8102" + strings.Repeat("0000000000", 257) + "00", wire.ErrTooLong},
		"long chat":           {"09 8102" + strings.Repeat("61", 257) + strings.Repeat("00", 22), wire.ErrTooLong},
		"bad channel":         {"16 03 41 3a 62", ErrKey},
		"large payload":       {"16 03613a62" + strings.Repeat("00", 32768), nil},
		"large brand":         {"16 0f6d696e6563726166743a6272616e64" + strings.Repeat("00", 3*32767+4), nil},
		"click action length": {"44 03613a62 02 00 00", nil},
		"nbt bomb":            {"44 03613a62 808002" + "0a" + strings.Repeat("0a0000", 600), nbt.ErrDepth},
	} {
		m, err := c.Decode(unhex(t, v.hex))
		if err == nil || v.want != nil && !errors.Is(err, v.want) {
			t.Errorf("%s: got %+v, %v, want %v", name, m, err, v.want)
		}
	}
}

// TestMovesToNoNumber: the session refuses them, so that plugins hear why the player has to leave.
func TestMovesToNoNumber(t *testing.T) {
	c := small(t)
	for packet, want := range map[string]in.Move{
		"1e 7ff8000000000000 4000000000000000 4008000000000000 01":                   {Pos: geom.Vec3{X: math.NaN(), Y: 2, Z: 3}, HasPos: true, OnGround: true},
		"1f 3ff0000000000000 7ff0000000000000 fff0000000000000 42340000 ff800000 00": {Pos: geom.Vec3{X: 1, Y: math.Inf(1), Z: math.Inf(-1)}, Rot: geom.Rot{Yaw: 45, Pitch: float32(math.Inf(-1))}, HasPos: true, HasRot: true},
		"20 7f800000 7fc00000 00": {Rot: geom.Rot{Yaw: float32(math.Inf(1)), Pitch: float32(math.NaN())}, HasRot: true},
	} {
		if m, err := c.Decode(unhex(t, packet)); err != nil || fmt.Sprint(m) != fmt.Sprint(want) { // no number equals itself
			t.Errorf("%s: got %+v, %v, want %+v", packet, m, err, want)
		}
	}
}

func creative(tb testing.TB, c *Codec, component string, value []byte) in.CreativeSlot {
	tb.Helper()
	m, err := take(tb, c, component, value)
	if err != nil {
		tb.Fatalf("%s: %v", component, err)
	}
	return m
}

// take reads one stone with a component as a client in creative mode sends it.
func take(tb testing.TB, c *Codec, component string, value []byte) (in.CreativeSlot, error) {
	tb.Helper()
	id, ok := c.lookup(componentTypes, component)
	if !ok {
		tb.Fatal(component)
	}
	slot := slices.IndexFunc(c.in, func(b boundIn) bool { return b.name == "set_creative_mode_slot" })
	b := []byte{byte(slot), 0, 36, 1, 1, 1, 0}
	b = wire.AppendVarInt(b, int32(id))
	b = append(wire.AppendVarInt(b, int32(len(value))), value...)
	m, err := c.Decode(b)
	s, _ := m.(in.CreativeSlot)
	return s, err
}

// What becomes of an item from the creative inventory. Others see it, and their clients disconnect when a value is malformed.
const (
	kept    = iota
	dropped // the item comes without the component, because nobody here can tell whether all clients can read it
	refused // the connection ends, as in the game
)

func TestCreativeItemsAreChecked(t *testing.T) {
	c := small(t)
	for _, v := range []struct {
		component, value string
		want             int
	}{
		{"custom_name", `"plain"`, kept},
		{"custom_name", `{text:"a",color:"#12ab9F",bold:1b,extra:["b",{translate:"c",with:[1,"d",{text:"e"}]}]}`, kept},
		{"custom_name", `["a",{keybind:"key.jump",font:"minecraft:alt",shadow_color:[1f,1f,1f,1f]}]`, kept},
		{"custom_name", `{sprite:"block/stone",object:"atlas"}`, kept},
		{"custom_name", `{text:"a",click_event:{action:"open_url",url:"https://example.com/a?b=1"}}`, kept},
		{"custom_name", `{text:"a",click_event:{action:"run_command",command:"/help"},hover_event:{action:"show_text",value:{text:"b"}}}`, kept},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"stone",count:3}}`, kept},
		{"custom_name", `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:[I;1,2,3,4],name:"x"}}`, kept},
		{"custom_name", `{score:{name:"@s",objective:"x"}}`, kept},
		{"custom_name", "5", refused},
		{"custom_name", "[]", refused},
		{"custom_name", "{}", refused},
		{"custom_name", "{text:5}", refused},
		{"custom_name", `{text:"a",color:"#1234567"}`, refused},
		{"custom_name", `{text:"a",color:"mauve"}`, refused},
		{"custom_name", `{text:"a",bold:"yes"}`, refused},
		{"custom_name", `{text:"a",extra:[]}`, refused},
		{"custom_name", `{text:"a",extra:[{}]}`, refused},
		{"custom_name", `{text:"a",font:"Not A Font"}`, refused},
		{"custom_name", `{text:"a",click_event:{action:"open_url",url:"javascript:x"}}`, dropped},
		{"custom_name", `{text:"a",click_event:{action:"open_file",path:"x"}}`, refused},
		{"custom_name", `{text:"a",click_event:{action:"run_command",command:"\n"}}`, refused},
		{"custom_name", `{text:"a",click_event:{action:"change_page",page:0}}`, refused},
		{"custom_name", `{text:"a",click_event:{action:"show_dialog",dialog:{type:"notice",title:"b"}}}`, dropped},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"nonsense"}}`, refused},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"stone",components:{damage:1}}}`, dropped},
		{"custom_name", `{selector:"@"}`, dropped},
		{"custom_name", `{translate:"c",fallback:"f"}`, kept},
		{"custom_name", `{sprite:"block/stone",atlas:"blocks",fallback:{text:"a"}}`, kept},
		{"custom_name", `{player:"Steve",hat:1b}`, kept},
		{"custom_name", `{text:"a",type:"translatable"}`, dropped},
		{"custom_name", `{text:"a",nbt:"["}`, dropped},
		{"custom_name", `{text:"a",shadow_color:[1f,1f,1f]}`, refused},
		{"custom_name", `{sprite:"block/stone",object:"player"}`, refused},
		{"custom_name", `{sprite:"block/stone",atlas:"Not A Key"}`, refused},
		{"custom_name", `{player:"Steve",hat:"x"}`, refused},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"air"}}`, dropped},
		{"custom_name", `{text:"a",hover_event:{action:"show_item",id:"stone",count:"x"}}`, refused},
		{"custom_name", `{text:"a",hover_event:{action:"show_entity",id:"pig",uuid:["a","b","c","d"]}}`, refused},
		{"recipes", `["a:b"]`, kept},
		{"recipes", "[1]", refused},
		{"map_decorations", "{a:{x:1d}}", refused},
		{"lock", `{items:"stone"}`, kept},
		{"lock", `{items:"stone",predicates:{damage:{}}}`, dropped},
		{"lock", `{items:"#logs"}`, kept},
		{"lock", `{items:"#nonsense"}`, refused},
		{"debug_stick_state", `{lamp:"lit"}`, kept},
		{"debug_stick_state", `{lamp:"facing"}`, refused},
		{"container_loot", `{loot_table:"a:b",seed:5L}`, kept},
		{"container_loot", "{seed:5L}", refused},
		{"custom_data", `{anything:[1,2]}`, kept},
	} {
		x, err := nbt.Parse(v.value)
		if err != nil {
			t.Fatal(v.value, err)
		}
		slot, got := outcome(t, c, v.component, nbt.EncodeNetwork(nil, x))
		if got != v.want {
			t.Errorf("%s %s: outcome %d, want %d", v.component, v.value, got, v.want)
		} else if got == kept && !nbt.Equal(slot.Item.Patch.Set[0].Data, x) {
			t.Errorf("%s: %v became %v", v.component, v.value, slot.Item.Patch.Set[0].Data)
		}
	}
	for _, v := range []struct {
		component, value string
		want             int
	}{
		{"enchantments", "01218002", refused},
		{"written_book_content", "00000000040000", refused},
		{"use_remainder", "00010000", refused},
		{"can_break", "01000000" + "00" + "01" + "0100" + "0a00", dropped},
		{"damage", "", refused},
		{"food", "05" + "7fc00000" + "00", dropped},
		{"use_cooldown", "7f800000" + "00", refused},
		{"attribute_modifiers", "01" + "00" + "03613a62" + "7ff8000000000000" + "000000", dropped},
		{"rarity", "0000", kept},
		{"item_model", "0141", refused},
		{"profile", "00010120000000000000", refused},
		{"lore", "0100", refused},
		{"enchantable", "00", refused},
		{"damage_resistant", "00" + "03613a62", refused},
		{"bundle_contents", "01" + "01010101" + "0305" + "03", kept},
		{"tool", "0100" + "03613a62" + "0000" + "3f800000" + "01" + "01", refused},
	} {
		if _, got := outcome(t, c, v.component, unhex(t, v.value)); got != v.want {
			t.Errorf("%s %s: outcome %d, want %d", v.component, v.value, got, v.want)
		}
	}
	deep := []byte{}
	for range maxDepth + 1 {
		deep = append(deep, 1, 1, 1, 1, 0, 53)
	}
	if slot := creative(t, c, "bundle_contents", append(deep, 0)); slot.Item.Patch != nil {
		t.Error("a bundle nested too deep was kept")
	}
	m, err := c.Decode([]byte{57, 0, 36, 1, 0, 0, 0})
	if err != nil || m != (in.Message)(in.CreativeSlot{Slot: 36}) {
		t.Errorf("air became %+v, %v", m, err)
	}
}

func outcome(tb testing.TB, c *Codec, component string, value []byte) (in.CreativeSlot, int) {
	tb.Helper()
	slot, err := take(tb, c, component, value)
	switch {
	case err != nil:
		return slot, refused
	case slot.Item.Count != 1:
		tb.Errorf("%s %x: the item is gone", component, value)
	case slot.Item.Patch == nil:
		return slot, dropped
	}
	return slot, kept
}

// TestGoldenComponentsFromClients makes sure that the checks refuse nothing a real client sends, apart from predicates.
func TestGoldenComponentsFromClients(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		for _, file := range []string{"play/components.json", "fuzz/data_component_type.json"} {
			for _, v := range vectors(t, r, file) {
				if v.ID == nil {
					continue
				}
				if _, err := decoder(c, nil).detached(registry.ID(*v.ID), unhex(t, v.Hex)); err != nil && !errors.Is(err, errUnchecked) {
					t.Errorf("%s: %v, %s", v.Name, err, v.Hex)
				}
			}
		}
	})
}

func TestChunkRateIsANumber(t *testing.T) {
	if m, err := small(t).Decode(unhex(t, "0b 7fc00000")); err != nil || m != (in.Message)(in.BatchDone{}) {
		t.Errorf("%+v, %v", m, err)
	}
}

func TestModListMayBeLong(t *testing.T) {
	packet := append([]byte("\x16\x12minecraft:mod_list"), make([]byte, maxData+1)...)
	m, err := small(t).Decode(packet)
	if payload, ok := m.(in.Payload); err != nil || !ok || len(payload.Data) != maxData+1 {
		t.Errorf("%T, %v", m, err)
	}
}

func TestUnknownComponentKeepsItsBytes(t *testing.T) {
	data, packets := smallData()
	r := data.Reg[componentTypes]
	r.ByKey["test:future"] = registry.ID(len(r.Keys))
	r.Keys = append(r.Keys, "test:future")
	c := newCodec(t, data, packets, Views{})
	future := hex.EncodeToString(wireVarInt(int32(len(r.Keys) - 1)))
	packet := unhex(t, "39 0024 01 b108 02 01"+"0301 05"+future+"04 deadbeef"+"0c")
	m, err := c.Decode(packet)
	if err != nil {
		t.Fatal(err)
	}
	stack := m.(in.CreativeSlot).Item
	b, err := encoded(c, func(e *Encoder) { e.Item(stack) })
	if want := "01b1080201" + "0305" + future + "deadbeef" + "0c"; err != nil || hex.EncodeToString(b) != want {
		t.Errorf("came back as %x, %v, want %s", b, err, want)
	}
}

func TestTransientComponents(t *testing.T) {
	c := small(t)
	for component, value := range map[string]string{"creative_slot_lock": "", "additional_trade_cost": "03", "map_post_processing": "01"} {
		slot := creative(t, c, component, unhex(t, value))
		b, err := c.Append(nil, &out.CursorItem{Item: slot.Item})
		id, _ := c.lookup(componentTypes, component)
		if want := "6301010100" + hex.EncodeToString(wireVarInt(int32(id))) + value; err != nil || hex.EncodeToString(b) != want {
			t.Errorf("%s: %x, %v, want %s", component, b, err, want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	var codecs [len(releases)]*Codec
	for i, r := range releases {
		c := smallOf(f, r)
		codecs[i] = c
		id := func(packet string) []byte {
			return wireVarInt(int32(slices.IndexFunc(c.in, func(b boundIn) bool { return b.name == packet })))
		}
		give := func(component, value string) {
			b := append(id("set_creative_mode_slot"), 0, 36, 1, 1, 1, 0)
			b = wire.AppendVarInt(b, int32(must(c.lookup(componentTypes, component))))
			f.Add(uint8(i), append(wire.AppendVarInt(b, int32(len(unhex(f, value)))), unhex(f, value)...))
		}
		for _, v := range olderIn {
			if r.protocol >= v.first && r.protocol <= v.last {
				f.Add(uint8(i), append(id(v.packet), unhex(f, v.hex)...))
			}
		}
		for _, v := range olderComponents {
			if r.protocol >= v.first && r.protocol <= v.last {
				give(v.name, v.hex)
			}
		}
		if r == latest {
			for _, v := range inVectors {
				f.Add(uint8(i), unhex(f, v.hex))
			}
			for _, v := range componentVectors {
				give(v.name, v.hex)
			}
		}
	}
	var again, once []byte
	f.Fuzz(func(t *testing.T, version uint8, packet []byte) {
		c := codecs[int(version)%len(codecs)]
		var m in.Message
		var err error
		if taken := memtest.Taken(func() { m, err = c.Decode(packet) }); taken > 1<<18+1000*uint64(len(packet)) {
			t.Errorf("a packet of %d bytes took %d bytes of memory", len(packet), taken)
		}
		if err != nil {
			return
		}
		slot, ok := m.(in.CreativeSlot)
		if !ok {
			return
		}
		if once, err = c.Append(once[:0], &out.CursorItem{Item: slot.Item}); err != nil {
			t.Fatalf("%+v cannot be sent: %v", slot, err)
		}
		if again, err = c.Append(again[:0], &out.CursorItem{Item: slot.Item}); err != nil || hex.EncodeToString(again) != hex.EncodeToString(once) {
			t.Fatalf("two encodings differ: %x, %x, %v", once, again, err)
		}
	})
}

// TestHostilePacketsAreCheap sends what a few compressed bytes can expand to. Every player can do that, in any game mode.
func TestHostilePacketsAreCheap(t *testing.T) {
	for _, r := range releases {
		t.Run(r.name, func(t *testing.T) { sendHostilePackets(t, smallOf(t, r)) })
	}
}

func sendHostilePackets(t *testing.T, c *Codec) {
	packet := func(name string) byte {
		return byte(slices.IndexFunc(c.in, func(b boundIn) bool { return b.name == name }))
	}
	component := func(name string) byte { return byte(must(c.lookup(componentTypes, name))) }
	slot, click := packet("set_creative_mode_slot"), packet("custom_click_action")
	item := func(component string, values ...[]byte) []byte {
		id, _ := c.lookup(componentTypes, component)
		b := append([]byte{slot, 0, 36, 1, 1}, byte(len(values)), 0)
		for i, v := range values {
			b = wire.AppendVarInt(b, int32(id)+int32(i))
			b = append(wire.AppendVarInt(b, int32(len(v))), v...)
		}
		return b
	}
	repeat := func(head []byte, n int, element string) []byte { return append(head, strings.Repeat(element, n)...) }
	compounds := append(repeat([]byte{10, 9, 0, 0, 10, 0, 15, 0, 0}, 0xF0000, "\x00"), 0)
	bundle := repeat(wire.AppendVarInt([]byte{1, 1, 1, 0, component("bundle_contents")}, 4095), 4095, "\x01\x01\x00\x00")
	hover, extra := any(strings.Repeat("x", 60000)), any(nbt.NewCompound().Put("text", "x"))
	for range 150 {
		hover = nbt.NewCompound().Put("text", strings.Repeat("x", 6000)).Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", hover))
		extra = nbt.NewCompound().Put("text", strings.Repeat("y", 6000)).Put("extra", nbt.NewList(nbt.CompoundKind, extra))
	}
	names := func(v any) []byte {
		x := nbt.EncodeNetwork(nil, v)
		b := []byte{slot, 0, 36, 1, 1, 2, 0}
		for _, component := range []string{"custom_name", "item_name"} {
			id, _ := c.lookup(componentTypes, component)
			b = append(wire.AppendVarInt(wire.AppendVarInt(b, int32(id)), int32(len(x))), x...)
		}
		return b
	}
	numbers := nbt.NewList(nbt.Byte, slices.Repeat([]any{int8(1)}, 160_000)...)
	letters := nbt.NewList(nbt.String, slices.Repeat([]any{"a"}, 48_000)...)
	predicate := append([]byte{1, 0, 0, 1}, nbt.EncodeNetwork(nil, nbt.NewCompound().Put("a", make([]byte, 1_000_000)))...)
	predicate = append(predicate, 0, 0)
	for name, packet := range map[string][]byte{
		"lists of numbers":   names(nbt.NewCompound().Put("a", numbers)),
		"wrong texts":        names(nbt.NewCompound().Put("text", "a").Put("extra", numbers)),
		"old profiles":       names(nbt.NewCompound().Put("player", nbt.NewCompound().Put("properties", nbt.NewCompound().Put("a", letters)))),
		"predicates":         item("can_place_on", predicate, predicate),
		"compounds":          item("custom_data", compounds),
		"several components": item("entity_data", append([]byte{103}, compounds...), compounds, append([]byte{1}, compounds...)),
		"strings":            item("custom_data", append(repeat([]byte{10, 9, 0, 0, 8, 0, 7, 0, 0}, 7<<16, "\x00\x00"), 0)),
		"bundles":            item("bundle_contents", repeat([]byte{60}, 60, string(bundle))),
		"stews":              item("suspicious_stew_effects", repeat(wire.AppendVarInt(nil, 4096), 4096, "\x00\x00")),
		"empty lines":        item("lore", repeat([]byte{0x80, 2}, 256, "\x08\x00\x00")),
		"nested hover texts": item("custom_name", nbt.EncodeNetwork(nil, hover)),
		"nested texts":       item("custom_name", nbt.EncodeNetwork(nil, extra)),
		"click action":       repeat(append(wire.AppendVarInt([]byte{click, 3, 'a', ':', 'b'}, 60006), 9, 10, 0, 0, 0xEA, 0x60), 60000, "\x00"),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		c.Decode(packet)
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; n > 4*maxMemory {
			t.Errorf("%s: a packet of %d bytes took %d bytes of memory", name, len(packet), n)
		}
	}
}
