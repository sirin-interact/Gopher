package codec

import (
	"encoding/hex"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	center    = "3ff000000000000040000000000000004008000000000000"
	noKnock   = "00"
	silent    = "00" + "1d6d696e6563726166743a696e74656e74696f6e616c6c795f656d707479" + "00"
	loginHead = "0000012c0001136d696e6563726166743a6f766572776f726c64140c0a000100" + spawnHead + "00000000000004d2"
	spawnHead = "00136d696e6563726166743a6f766572776f726c64"
	spawnTail = "0001146d696e6563726166743a7468655f6e65746865720000004000003002003f"
)

var (
	steady    = &out.EntitySync{ID: 300, Pos: far, Vel: geom.Vec3{X: 0.1, Y: -0.25, Z: 1.5}, Rot: geom.Rot{Yaw: 90, Pitch: 10}, HeadYaw: 45, OnGround: true}
	turning   = &out.EntityMove{ID: 300, DX: 0x1000, DY: -1, DZ: 0x800, Rot: geom.Rot{Yaw: 90, Pitch: -9.84375}, HasPos: true, HasRot: true, OnGround: true}
	joining   = &out.Login{Entity: 300, Worlds: []key.Key{overworld}, MaxPlayers: 20, View: 12, Simulation: 10, DeathScreen: true, Online: true, Spawn: out.Spawn{World: overworld, Seed: 1234, Previous: -1, Death: nether, SeaLevel: 63}}
	returning = &out.Respawn{Spawn: out.Spawn{World: overworld, Seed: 1234, Mode: 1, Death: nether, SeaLevel: 63}, Keep: 3}
	asking    = &out.Commands{Nodes: []out.CommandNode{
		{Children: []int32{1}, Redirect: -1},
		{Kind: 1, Name: "foo", Executable: true, Children: []int32{2}, Redirect: -1},
		{Kind: 2, Name: "n", Executable: true, Redirect: -1, Parser: out.Parser{Type: key.MC("integer"), Min: ptr(0.0)}, AskServer: true},
	}}
)

func cloud(kind registry.ID) *out.Particles {
	return &out.Particles{Type: kind, Force: true, At: origin, Spread: [3]float32{0.1, 0.2, 0.3}, Speed: 0.4, Count: 10}
}

func aRecipe(result registry.ID) *out.Recipes {
	return &out.Recipes{Data: out.RecipeData{Sets: map[key.Key][]registry.ID{"a:b": {1}}, Stonecutter: []out.StonecutterRecipe{{Input: []registry.ID{6}, Result: item.Stack{Item: result, Count: 2}}}}}
}

// olderOut has what outVectors has for the newest version, for the first and the last protocol with a layout.
var olderOut = []struct {
	first, last    int32
	golden, packet string
	message        out.Message
	hex            string
}{
	{774, 776, "entity_position_sync", "entity_position_sync", steady, "ac023ff80000000000004050000000000000c0040000000000003fb999999999999abfd00000000000003ff800000000000042b400004120000001"},
	{777, 777, "entity_position_sync [linear hand]", "entity_position_sync", steady, "ac02003ff80000000000004050000000000000c00400000000000042b400004120000001"},
	{774, 776, "move_entity_pos", "move_entity_pos", &out.EntityMove{ID: 300, DX: 0x1000, DY: -1, DZ: 0x800, HasPos: true, OnGround: true}, "ac021000ffff080001"},
	{774, 776, "move_entity_pos_rot", "move_entity_pos_rot", turning, "ac021000ffff080040f901"},
	{777, 779, "move_entity_pos_rot [linear hand]", "move_entity_pos_rot", turning, "ac02011000ffff080040f9"},
	{774, 776, "move_entity_rot [hand]", "move_entity_rot", &out.EntityMove{ID: 300, Rot: geom.Rot{Yaw: 90, Pitch: -9.84375}, HasRot: true}, "ac0240f900"},
	{774, 776, "animate [swing main hand]", "animate", &out.Animation{ID: 300, Code: out.SwingMain}, "ac0200"},
	{774, 776, "animate [swing off hand]", "animate", &out.Animation{ID: 300, Code: out.SwingOff}, "ac0203"},
	{774, 776, "", "animate", &out.ArmSwing{ID: 300, Kind: 2, Ticks: 9}, "ac0200"},
	{774, 776, "", "animate", &out.ArmSwing{ID: 300, Off: true, Kind: 2, Ticks: 9}, "ac0203"},
	{774, 776, "animate [wake up]", "animate", &out.Animation{ID: 300, Code: out.WakeUp}, "ac0202"},
	{774, 776, "animate [critical hit]", "animate", &out.Animation{ID: 300, Code: out.CriticalHit}, "ac0204"},
	{774, 776, "animate [magic critical hit]", "animate", &out.Animation{ID: 300, Code: out.MagicCriticalHit}, "ac0205"},
	{777, 779, "animate [critical hit]", "animate", &out.Animation{ID: 300, Code: out.CriticalHit}, "ac0201"},
	{774, 775, "login", "login", joining, loginHead + "00ff00" + spawnTail + "00"},
	{776, 776, "login", "login", joining, loginHead + "00ff00" + spawnTail + "0100"},
	{777, 777, "login", "login", joining, loginHead + "000000" + spawnTail + "0100"},
	{774, 776, "respawn", "respawn", returning, spawnHead + "00000000000004d2" + "010000" + spawnTail + "03"},
	{777, 777, "respawn", "respawn", returning, spawnHead + "00000000000004d2" + "010100" + spawnTail + "03"},
	{774, 775, "level_particles", "level_particles", cloud(32), "0100" + center + "3dcccccd3e4ccccd3e99999a3ecccccd0000000a20"},
	{776, 776, "level_particles", "level_particles", cloud(39), "0100" + center + "3dcccccd3e4ccccd3e99999a3ecccccd0000000a27"},
	{774, 776, "", "explode", &out.Explosion{At: origin, Radius: 4, Blocks: 12, Knock: &origin, Particle: 0, Sound: 7}, center + "408000000000000c" + "01" + center + "00" + "08" + "00"},
	{774, 776, "", "explode", &out.Explosion{At: origin, Radius: 4, Particle: registry.None, Sound: registry.None}, center + "4080000000000000" + noKnock + "0100" + silent + "00"},
	{777, 777, "", "explode", &out.Explosion{At: origin, Radius: 4, Blocks: 12, Knock: &origin, Particle: 0, Sound: 7}, center + "408000000000000c" + "01" + center + "00" + "08" + "00" + "01"},
	{777, 777, "", "explode", &out.Explosion{At: origin, Radius: 4, Particle: registry.None, Sound: registry.None}, center + "4080000000000000" + noKnock + "0100" + silent + "00" + "00"},
	{774, 774, "set_time", "set_time", &out.Time{Game: 1000, Clocks: []out.Clock{{ID: registry.None, Ticks: 6000, Rate: 1}}}, "00000000000003e8000000000000177001"},
	{774, 774, "", "set_time", &out.Time{Game: 1000, Clocks: []out.Clock{{ID: registry.None, Ticks: 6000}}}, "00000000000003e8000000000000177000"},
	{774, 775, "set_player_team [create]", "set_player_team", &out.Team{Name: "red", Title: text.Plain("red"), Prefix: text.Plain("[R]"), Color: 12, Flags: 3, Members: []string{"Steve"}}, "03726564000800037265640300000c0800035b525d08000001055374657665"},
	{774, 775, "set_player_team [modify, no colour]", "set_player_team", &out.Team{Name: "red", Op: 2, Title: text.Plain("red"), Tags: 2, Collision: 3, Color: -1, Flags: 1}, "037265640208000372656401020315080000080000"},
	{774, 777, "commands [hand, integer min 0 with ask_server suggestions]", "commands", asking, "0300010105010203666f6f1600016e030100000000146d696e6563726166743a61736b5f73657276657200"},
	{774, 774, "", "update_recipes", aRecipe(28), "0103613a620101" + "01" + "0206" + "03021c0000"},
	{775, 775, "", "update_recipes", aRecipe(28), "0103613a620101" + "01" + "0206" + "051c020000"},
}

func TestOlderOut(t *testing.T) {
	for _, r := range releases {
		c := smallOf(t, r)
		_, packets := smallDataOf(r)
		n := 0
		for _, v := range olderOut {
			if r.protocol < v.first || r.protocol > v.last {
				continue
			}
			n++
			want := hex.EncodeToString(wireVarInt(int32(slices.Index(packets["play.clientbound"], v.packet)))) + v.hex
			if b, err := c.Append(nil, v.message); err != nil || hex.EncodeToString(b) != want {
				t.Errorf("%s %s: got %x, %v, want %s", r.name, v.packet, b, err, want)
			}
		}
		if n < 2 {
			t.Errorf("%s: only %d vectors", r.name, n)
		}
	}
}

func TestMessagesWithoutAPacket(t *testing.T) {
	for _, v := range []struct {
		last    int32
		message out.Message
	}{
		{774, &out.Time{Game: 1000}},
		{774, &out.Rules{Values: []out.Rule{{Name: "a:b", Value: "1"}}}},
		{777, &out.EntityImpulse{ID: 300}},
		{779, &out.EntityMove{ID: 300}},
	} {
		for _, r := range releases {
			if b, err := smallOf(t, r).Append(nil, v.message); err != nil || (len(b) == 0) != (r.protocol <= v.last) {
				t.Errorf("%s: %T gives %x, %v", r.name, v.message, b, err)
			}
		}
	}
	b, err := smallOf(t, releases[0]).Append(nil, &out.Time{Clocks: []out.Clock{{Ticks: 6000}}})
	if err == nil || !strings.HasSuffix(err.Error(), "want the time of day, got registry.ID 0") {
		t.Errorf("a clock that 1.21.11 lacks gives %x, %v", b, err)
	}
}

// TestOlderArguments covers the argument types that 26.4 renamed or gave other properties.
func TestOlderArguments(t *testing.T) {
	for _, v := range []struct {
		parser out.Parser
		hex    [len(releases)]string
	}{
		{out.Parser{Type: "minecraft:bool"}, [...]string{"00", "00", "00", "00", "04"}},
		{out.Parser{Type: "minecraft:word"}, [...]string{"0500", "0500", "0500", "0500", "3e"}},
		{out.Parser{Type: "minecraft:quoted_string"}, [...]string{"0501", "0501", "0501", "0501", ""}},
		{out.Parser{Type: "minecraft:greedy_string"}, [...]string{"0502", "0502", "0502", "0502", ""}},
		{out.Parser{Type: "minecraft:long", Max: ptr(5.0)}, [...]string{"04020000000000000005", "04020000000000000005", "04020000000000000005", "04020000000000000005", "1d020000000000000005"}},
		{out.Parser{Type: "minecraft:float", Min: ptr(0.0), Max: ptr(1.0)}, [...]string{"0103000000003f800000", "0103000000003f800000", "0103000000003f800000", "0103000000003f800000", "0f03000000003f800000"}},
		{out.Parser{Type: "minecraft:double"}, [...]string{"0200", "0200", "0200", "0200", "0b00"}},
		{out.Parser{Type: "minecraft:team_color"}, [...]string{"10", "10", "10", "10", "37"}},
		{out.Parser{Type: "minecraft:time", Min: ptr(1.0)}, [...]string{"2b00000001", "2b00000001", "2b00000001", "2b00000001", "3a0100000001"}},
		{out.Parser{Type: "minecraft:time"}, [...]string{"2b80000000", "2b80000000", "2b80000000", "2b80000000", "3a00"}},
		{out.Parser{Type: "minecraft:entity", Flags: 3}, [...]string{"0603", "0603", "0603", "0603", "0c03"}},
		{out.Parser{Type: "minecraft:score_holder", Flags: 1}, [...]string{"1f01", "1f01", "1f01", "1f01", "3001"}},
		{out.Parser{Type: "minecraft:vec2", Flags: 1}, [...]string{"0b", "0b", "0b", "0b", "3c01"}},
		{out.Parser{Type: "minecraft:resource", Registry: "a:b"}, [...]string{"2e03613a62", "2e03613a62", "2e03613a62", "2e03613a62", "2b03613a62"}},
		{out.Parser{Type: "minecraft:loot_modifier", Registry: "empty"}, [...]string{"36", "36", "36", "36", "1e00"}},
		{out.Parser{Type: "minecraft:resource_key", Registry: "a:b"}, [...]string{"2f03613a62", "2f03613a62", "2f03613a62", "2f03613a62", ""}},
		{out.Parser{Type: "minecraft:pattern"}, [...]string{"", "", "", "", ""}},
	} {
		for i, r := range releases {
			nodes := []out.CommandNode{{Children: []int32{1}, Redirect: -1}, {Kind: 2, Name: "x", Redirect: -1, Parser: v.parser, Literals: []string{"a"}}}
			suggestion := "146d696e6563726166743a61736b5f736572766572"
			if r.protocol >= 779 {
				suggestion = "04" + "01" + "0161"
			}
			b, err := smallOf(t, r).Append(nil, &out.Commands{Nodes: nodes})
			if v.hex[i] == "" {
				if err == nil {
					t.Errorf("%s: %s was accepted", r.name, v.parser.Type)
				}
				continue
			}
			if want := "0200010112000178" + v.hex[i] + suggestion + "00"; err != nil || hex.EncodeToString(b[1:]) != want {
				t.Errorf("%s: %s gives %x, %v, want %s", r.name, v.parser.Type, b, err, want)
			}
		}
	}
}

// olderIn leaves out the packet id.
var olderIn = []struct {
	first, last    int32
	golden, packet string
	hex            string
	message        in.Message
}{
	{775, 777, "set_game_rule [hand]", "set_game_rule", "01186d696e6563726166743a6b6565705f696e76656e746f72790474727565",
		in.SetRules{Rules: []in.Rule{{Name: "minecraft:keep_inventory", Value: "true"}}}},
	{774, 776, "accept_teleportation", "accept_teleportation", "03", in.TeleportDone{ID: 3}},
	{774, 776, "swing [off hand]", "swing", "01", in.Swing{Off: true}},
	{774, 776, "", "swing", "00", in.Swing{}},
	{774, 776, "sign_update [front]", "sign_update", "00000040000030020101610162000164", in.SignText{Pos: near, Front: true, Lines: [4]string{"a", "b", "", "d"}}},
	{774, 774, "interact [attack]", "interact", "ac020100", in.Attack{Entity: 300}},
	{774, 774, "interact [interact at]", "interact", "ac02023dcccccd3e8000003f0000000000", in.Interact{Entity: 300, At: geom.Vec3{X: float64(float32(0.1)), Y: 0.25, Z: 0.5}}},
	{774, 774, "", "interact", "ac0202" + "000000003e8000003f000000" + "01" + "01", in.Interact{Entity: 300, Off: true, Sneaking: true, At: geom.Vec3{Y: 0.25, Z: 0.5}}},
	{774, 774, "interact [interact]", "interact", "ac02000101", in.Ignored{Name: "interact"}},
	{775, 779, "minecraft:interact", "interact", "ac02019219dffcdffe01", in.Interact{Entity: 300, Off: true, Sneaking: true,
		At: geom.Vec3{X: 0.09998168833546961, Y: -0.2500152597204419, Z: 1.4999694805591162}}},
	{775, 775, "spectate_entity", "spectate_entity", "ac02", in.Spectate{Entity: 300, Named: true}},
	{774, 776, "player_action [hand, start destroy]", "player_action", "0000000040000030020111", in.Dig{Action: in.StartDig, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, abort destroy]", "player_action", "0100000040000030020111", in.Dig{Action: in.AbortDig, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, stop destroy]", "player_action", "0200000040000030020111", in.Dig{Action: in.FinishDig, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, drop all]", "player_action", "0300000040000030020111", in.Dig{Action: in.DropStack, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, drop one]", "player_action", "0400000040000030020111", in.Dig{Action: in.DropOne, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, release use]", "player_action", "0500000040000030020111", in.Dig{Action: in.ReleaseUse, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, swap offhand]", "player_action", "0600000040000030020111", in.Dig{Action: in.SwapHands, Pos: near, Face: geom.Up, Seq: 17}},
	{774, 776, "player_action [hand, stab]", "player_action", "0700000040000030020111", in.Dig{Action: in.Stab, Pos: near, Face: geom.Up, Seq: 17}},
	{777, 777, "player_action [hand, change direction]", "player_action", "0100000040000030020111", in.Dig{Action: in.ChangeDigDirection, Pos: near, Face: geom.Up, Seq: 17}},
	{777, 777, "player_action [hand, stop destroy]", "player_action", "0300000040000030020111", in.Dig{Action: in.FinishDig, Pos: near, Face: geom.Up, Seq: 17}},
	{777, 777, "player_action [hand, swap offhand]", "player_action", "0700000040000030020111", in.Dig{Action: in.SwapHands, Pos: near, Face: geom.Up, Seq: 17}},
	{777, 777, "player_action [hand, stab]", "player_action", "0800000040000030020111", in.Dig{Action: in.Stab, Pos: near, Face: geom.Up, Seq: 17}},
}

func TestOlderIn(t *testing.T) {
	for _, r := range releases {
		c := smallOf(t, r)
		for _, v := range olderIn {
			if r.protocol < v.first || r.protocol > v.last {
				continue
			}
			id := slices.IndexFunc(c.in, func(b boundIn) bool { return b.name == v.packet })
			got, err := c.Decode(append(wireVarInt(int32(id)), unhex(t, v.hex)...))
			if err != nil || !reflect.DeepEqual(got, v.message) {
				t.Errorf("%s %s %s: got %+v, %v, want %+v", r.name, v.packet, v.golden, got, err, v.message)
			}
		}
	}
}

func TestInvalidOlderPackets(t *testing.T) {
	c := smallOf(t, releases[0])
	for name, packet := range map[string]string{
		"interact action":  "19 ac02 03 00 00",
		"nan in a click":   "19 ac02 02 7fc00000 00000000 00000000 00 00",
		"truncated hit":    "19 ac02 01",
		"sign without end": "3b 0000000000000000 01 00 00 00",
		"cancelled use":    "28 08 0000000000000000 00 00",
		"game rules":       "0b 02",
	} {
		if m, err := c.Decode(unhex(t, packet)); err == nil {
			t.Errorf("%s: got %+v", name, m)
		}
	}
}

var olderComponents = []struct {
	first, last           int32
	name, hex, persistent string
}{
	{774, 774, "use_remainder", "03010000", `{id:"minecraft:stone",count:3}`},
	{774, 774, "use_remainder", "01010000", `{id:"minecraft:stone",count:1}`},
	{775, 779, "use_remainder", "01010000", `{id:"minecraft:stone"}`},
	{774, 774, "bundle_contents", "0103010000", `[{id:"minecraft:stone",count:3}]`},
	{774, 774, "bundle_contents", "0103010101031404", `[{id:"minecraft:stone",count:3,components:{"minecraft:damage":20,"!minecraft:unbreakable":{}}}]`},
	{774, 774, "charged_projectiles", "0101ff060000", `[{id:"minecraft:arrow",count:1}]`},
	{774, 774, "container", "030101000000401c0000", `[{slot:0,item:{id:"minecraft:stone",count:1}},{slot:2,item:{id:"minecraft:dirt",count:64}}]`},
	{775, 775, "container", "03010101000000011c400000", `[{slot:0,item:{id:"minecraft:stone"}},{slot:2,item:{id:"minecraft:dirt",count:64}}]`},
	{774, 777, "tooltip_display", "000103", `{hidden_components:["minecraft:damage"]}`},
	{774, 774, "consumable", "3fcccccd019c050100", "{}"},
	{774, 774, "consumable", "3fcccccd019c05010302034180000004e606",
		`{on_consume_effects:[{type:"minecraft:clear_all_effects"},{type:"minecraft:teleport_randomly"},{sound:"minecraft:entity.item.break",type:"minecraft:play_sound"}]}`},
	{777, 777, "consumable", "3fcccccd01bf05010302034180000001049307",
		`{on_consume_effects:[{type:"minecraft:clear_all_effects"},{type:"minecraft:teleport_randomly"},{sound:"minecraft:entity.item.break",type:"minecraft:play_sound"}]}`},
	{774, 776, "death_protection", "01033f800000", `{death_effects:[{type:"minecraft:teleport_randomly",diameter:1f}]}`},
	{774, 774, "equippable", "04e60601116d696e6563726166743a6469616d6f6e640103613a620102640101010000e606",
		`{slot:"head",equip_sound:"minecraft:entity.item.break",asset_id:"minecraft:diamond",camera_overlay:"a:b",allowed_entities:"minecraft:pig",shearing_sound:"minecraft:entity.item.break"}`},
	{777, 777, "equippable", "0447000000" + "0101010000" + "a80b", `{slot:"head"}`},
	{774, 774, "damage_resistant", "116d696e6563726166743a69735f66697265", `{types:"#minecraft:is_fire"}`},
	{774, 774, "provides_banner_patterns", "1e6d696e6563726166743a7061747465726e5f6974656d2f63726565706572", `"#minecraft:pattern_item/creeper"`},
	{774, 774, "blocks_attacks", "3e8000003f8000000142b4000000000000003f800000404000003f8000003f80000001196d696e6563726166743a62797061737365735f736869656c6401e60600",
		`{block_delay_seconds:0.25f,item_damage:{threshold:3f,base:1f,factor:1f},bypassed_by:"#minecraft:bypasses_shield",block_sound:"minecraft:entity.item.break"}`},
	{774, 774, "damage_type", "0100", `"minecraft:arrow"`},
	{774, 774, "damage_type", "0003613a62", `"a:b"`},
	{774, 774, "jukebox_playable", "0105", `"minecraft:cat"`},
	{774, 774, "chicken/variant", "0101", `"minecraft:temperate"`},
	{774, 774, "zombie_nautilus/variant", "0101", `"minecraft:warm"`},
	{774, 774, "instrument", "0105", `"minecraft:ponder_goat_horn"`},
	{774, 774, "instrument", "0100e60640e000004380000008000164", `{sound_event:"minecraft:entity.item.break",use_duration:7f,range:256f,description:"d"}`},
	{775, 775, "instrument", "008d0740e000004380000008000164", `{sound_event:"minecraft:entity.item.break",use_duration:7f,range:256f,description:"d"}`},
	{774, 774, "provides_trim_material", "0105", `"minecraft:gold"`},
	{774, 774, "provides_trim_material", "010008615f73756666697801116d696e6563726166743a6469616d6f6e64066461726b657208000164",
		`{asset_name:"a_suffix",override_armor_assets:{"minecraft:diamond":"darker"},description:"d"}`},
	{775, 776, "provides_trim_material", "0008615f7375666669780008000164", `{asset_name:"a_suffix",description:"d"}`},
	{774, 776, "trim", "0502", `{material:"minecraft:gold",pattern:"minecraft:coast"}`},
	{774, 776, "trim", "0008615f737566666978000800016402", `{material:{asset_name:"a_suffix",description:"d"},pattern:"minecraft:coast"}`},
	{774, 774, "pot_decorations", "048108a50b81088108", `["minecraft:brick","minecraft:angler_pottery_sherd","minecraft:brick","minecraft:brick"]`},
	{774, 776, "swing_animation", "0208", `{type:"stab",duration:8}`},
	{774, 776, "map_color", "00123456", "1193046"},
}

func TestOlderComponents(t *testing.T) {
	for _, r := range releases {
		c := smallOf(t, r)
		for _, v := range olderComponents {
			if r.protocol >= v.first && r.protocol <= v.last {
				checkComponent(t, c, v.name, v.hex, v.persistent)
			}
		}
	}
}

func TestBrokenOlderComponents(t *testing.T) {
	c := smallOf(t, releases[0])
	for component, values := range map[string][]string{
		"use_remainder":            {`{id:"air",count:1}`, `{id:"stone",count:0}`, "7"},
		"container":                {`[{slot:0,item:{id:"stone",count:0}}]`, `[{slot:0,item:{id:"air"}}]`},
		"damage_type":              {`"Not A Key"`, "5"},
		"damage_resistant":         {`{types:"minecraft:is_fire"}`, `{types:"#Not A Tag"}`, "{types:5}"},
		"provides_banner_patterns": {`["creeper"]`},
		"trim":                     {`{material:{asset_name:"Not A Path",description:"d"},pattern:"coast"}`, `{material:{description:"d"},pattern:"coast"}`},
		"pot_decorations":          {`["brick","brick","brick","brick","brick"]`, `["nonsense"]`},
	} {
		for _, text := range values {
			v, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := encoded(c, func(e *Encoder) { shapeOf(t, c, component).Write(e, v) }); err == nil {
				t.Errorf("%s accepted %s as %x", component, text, b)
			}
		}
	}
	for component, value := range map[string]string{
		"use_remainder":          "01000000",
		"bundle_contents":        "0100010000",
		"container":              "0101000000",
		"damage_type":            "000141",
		"damage_resistant":       "0141",
		"provides_trim_material": "0100" + "0141" + "00" + "08000164",
		"pot_decorations":        "050101010101",
	} {
		if v, err := decoder(c, nil).detached(must(c.lookup(componentTypes, component)), unhex(t, value)); err == nil {
			t.Errorf("%s: %s was read as %v", component, value, v)
		}
	}
}

// What official servers send for explosions of data packs, put together by hand.
func TestExplosionsOfDataPacks(t *testing.T) {
	for _, r := range releases {
		c := smallOf(t, r)
		_, packets := smallDataOf(r)
		kind := func(name string) (registry.ID, string) {
			id := must(c.lookup(particleTypes, name))
			return id, hex.EncodeToString(wireVarInt(int32(id)))
		}
		dust, dustHex := kind("dust")
		flame, flameHex := kind("flame")
		red := nbt.NewCompound().Put("color", int32(-65536)).Put("scale", float32(1.5))
		const redHex, half, one = "ffff0000" + "3fc00000", "3f000000", "3f800000"
		const start, tone, heard = center + "40800000" + "00000000", "00" + "03613a62" + "01" + half, "04"
		pieces := "02" + flameHex + half + one + "03" + dustHex + redHex + one + half + "01"
		wants := []string{noKnock + dustHex + redHex + tone + pieces, noKnock + "0100" + silent + "00", noKnock + flameHex + heard + "00"}
		switch r.protocol {
		case 777:
			wants = []string{wants[0] + "01", wants[1] + "00", wants[2] + "01"}
		case 779:
			wants = []string{"01" + dustHex + redHex + "01" + tone + pieces, "00" + "00" + "00", "01" + flameHex + "01" + heard + "00"}
		}
		for i, m := range []*out.Burst{
			{Explosion: out.Explosion{Particle: dust, Sound: registry.None}, Options: red, Tone: &out.Tone{Name: "a:b", Range: 0.5},
				Pieces: []out.Piece{{Type: flame, Scaling: 0.5, Speed: 1, Weight: 3}, {Type: dust, Options: red, Scaling: 1, Speed: 0.5, Weight: 1}}},
			{Explosion: out.Explosion{Particle: registry.None, Sound: 3}, Tone: &out.Tone{}},
			{Explosion: out.Explosion{Particle: flame, Sound: registry.None}, Tone: &out.Tone{Name: c.data.Reg[sounds].Keys[3]}},
		} {
			m.At, m.Radius = origin, 4
			want := hex.EncodeToString(wireVarInt(int32(slices.Index(packets["play.clientbound"], "explode")))) + start + wants[i]
			if b, err := c.Append(nil, m); err != nil || hex.EncodeToString(b) != want {
				t.Errorf("%s: explosion %d is %x, %v, want %s", r.name, i, b, err, want)
			}
		}
	}
}

func TestOlderParticles(t *testing.T) {
	want := map[string]map[int32]string{
		"item":             {774: "02010000", 775: "01020000", 779: "01020000"},
		"current_down":     {774: "", 777: "", 779: "3f000000"},
		"bubble_column_up": {774: "", 777: "", 779: "3f000000"},
	}
	options := map[string]any{"item": item.Stack{Item: 1, Count: 2}, "current_down": nbt.NewCompound().Put("radius", float32(0.5)),
		"bubble_column_up": nbt.NewCompound().Put("pop_chance", float32(0.5))}
	for name, forms := range want {
		for protocol, form := range forms {
			c := smallOf(t, releases[releaseOf(protocol)])
			id, ok := c.lookup(particleTypes, name)
			b, err := encoded(c, func(e *Encoder) { e.Particle(id, options[name]) })
			if !ok || err != nil || strings.TrimPrefix(hex.EncodeToString(b), hex.EncodeToString(wireVarInt(int32(id)))) != form {
				t.Errorf("%s of %d: %x, %v, want %s", name, protocol, b, err, form)
			}
		}
	}
	old := smallOf(t, releases[0])
	if b, err := old.Append(nil, &out.Particles{Type: must(old.lookup(particleTypes, "item")), Options: item.Stack{Count: 1}}); err == nil {
		t.Errorf("a particle of air gives %x", b)
	}
}

func must(id registry.ID, ok bool) registry.ID {
	if !ok {
		panic("unknown name")
	}
	return id
}
