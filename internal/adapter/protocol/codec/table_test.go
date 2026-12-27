package codec

import (
	"encoding/hex"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestHistory(t *testing.T) {
	h := history[string, int]{}
	for _, since := range []int32{779, 774, 777} {
		h.add(since, "a", int(since))
	}
	h.add(777, "b", 1)
	for protocol, want := range map[int32]map[string]int{773: {}, 774: {"a": 774}, 776: {"a": 774}, 777: {"a": 777, "b": 1}, 778: {"a": 777, "b": 1}, 780: {"a": 779, "b": 1}} {
		got, missing := h.at(protocol)
		if !maps.Equal(got, want) || len(got)+len(missing) != 2 {
			t.Errorf("%d: got %v without %v, want %v", protocol, got, missing, want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a second layout for the same protocol was accepted")
		}
	}()
	h.add(777, "a", 0)
}

// TestOlderEditions gives a version the newest layouts that are not newer than itself.
func TestOlderEditions(t *testing.T) {
	table := NewTable()
	Out(table, 770, func(e *Encoder, m *out.EntityHead) { e.I32(m.ID) }, "rotate_head")
	Out(table, 771, func(e *Encoder, m *out.EntityHead) { e.I8(int8(m.ID)) }, "rotate_head")
	table.Component(771, "damage", Int)
	table.Particle(771, "flame", Record(Req("size", VarInt)))
	Metadata(table, 771, "byte", func(e *Encoder, v string) { e.String(v) })
	table.In(771, "punch", func(d *Decoder) in.Message { return in.Swing{Off: d.Bool()} })
	c := small(t)
	for _, v := range []struct {
		message    out.Message
		old, today string
	}{
		{&out.EntityHead{ID: 1, Yaw: 90}, "01", "560140"},
		{&out.CursorItem{Item: item.Stack{Item: 1, Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: 3, Data: int32(5)}}}}}, "", "630101010003" + "05"},
		{&out.EntityImpulse{ID: 1}, "", "020100"},
	} {
		if b, err := c.Append(nil, v.message); err != nil || hex.EncodeToString(b) != v.today {
			t.Errorf("%T gives %x, %v, want %s", v.message, b, err, v.today)
		}
		if v.old == "" {
			continue
		}
		layouts, _ := table.out.at(773)
		if b, err := encoded(c, func(e *Encoder) { layouts[reflect.TypeOf(v.message)].write(e, v.message) }); err != nil || hex.EncodeToString(b) != v.old {
			t.Errorf("%T of 773 gives %x, %v, want %s", v.message, b, err, v.old)
		}
	}
	data, packets := smallData()
	c, err := New(Config{Table: table, Data: data, Packets: packets})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := c.Decode([]byte{0x2e}); err != nil || m != (in.Message)(in.Swing{}) {
		t.Errorf("%+v, %v", m, err)
	}
}

func TestOmittedMessage(t *testing.T) {
	d, packets := smallData()
	table := NewTable()
	table.Omit(780, &out.HeldSlot{})
	table.In(780, "punch", nil)
	d.Version.Protocol = 780
	at := slices.Index(packets["play.serverbound"], "punch")
	packets["play.serverbound"] = slices.Delete(packets["play.serverbound"], at, at+1)
	c, err := New(Config{Table: table, Data: d, Packets: packets})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := c.Append([]byte{1}, &out.HeldSlot{Slot: 1}); err != nil || len(b) != 1 {
		t.Errorf("%x, %v", b, err)
	}
}

func TestTableMismatch(t *testing.T) {
	d, packets := smallData()
	for want, damage := range map[string]func(){
		"no layout of out.EntitySync":                              func() { d.Version.Protocol = 777 },
		"no layout of minecraft:consumable":                        func() { d.Version.Protocol = 777 },
		"no layout of the serverbound packet accept_teleportation": func() { d.Version.Protocol = 776 },
		"no layout of the entity data serializer dye_color":        func() { d.Version.Protocol = 776 },
		"no packet add_entity, needed for out.AddEntity":           func() { packets["play.clientbound"][1] = "gone" },
		"no packet level_chunk_with_light, needed for chunks":      func() { packets["play.clientbound"][47] = "gone" },
		"no serverbound packet accept_teleportation":               func() { packets["play.serverbound"][0] = "gone" },
		"no layout of the entity data serializer gone":             func() { d.Enums["EntityDataSerializer"][0] = "gone" },
		"has the unknown serializer 99":                            func() { d.Entities[103].Fields[0].Serializer = 99 },
		"no enum ClientboundAnimatePacket":                         func() { delete(d.Enums, animations) },
		"unknown constant SoundSource.RADIO":                       func() { d.Enums[soundSources] = append(slices.Clone(d.Enums[soundSources]), "RADIO") },
		"no registry minecraft:particle_type":                      func() { delete(d.Reg, particleTypes) },
	} {
		d, packets = smallData()
		damage()
		if _, err := New(Config{Table: NewTable(), Data: d, Packets: packets}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestEveryLayoutHasACodec(t *testing.T) {
	const nothing = "385cfdbc00ec3203"
	table, list := NewTable(), Layouts(779)
	components, _ := table.components.at(779)
	particles, _ := table.particles.at(779)
	kinds := map[string]int{}
	for name, hash := range list {
		kind, name, _ := strings.Cut(name, "/")
		kinds[kind]++
		if len(hash) != 16 {
			t.Errorf("%s/%s has the fingerprint %q", kind, name, hash)
		}
		if kind == "component" && components[key.MC(name)].Read == nil ||
			kind == "particle" && (hash != nothing) != (particles[key.MC(name)].Read != nil) ||
			kind == "serializer" && table.metadata[name] == nil {
			t.Errorf("no codec for %s %s", kind, name)
		}
	}
	if want := (map[string]int{"packet": 264, "component": 123, "particle": 128, "serializer": 44}); !maps.Equal(kinds, want) {
		t.Errorf("%v", kinds)
	}
	for k := range table.particles {
		if _, ok := list["particle/"+strings.TrimPrefix(string(k), "minecraft:")]; !ok {
			t.Errorf("%s is not a particle", k)
		}
	}
	for _, editions := range table.out {
		for _, p := range editions[0].layout.packets {
			if _, ok := list["packet/play/clientbound/"+p]; !ok {
				t.Errorf("%s is not a packet", p)
			}
		}
	}
	older := Layouts(777)
	if _, ok := older["packet/play/clientbound/login"]; ok || len(older) != len(list)-35 || older["component/damage"] != list["component/damage"] {
		t.Errorf("%d fingerprints for 777", len(older))
	}
}

// TestGoldenEditions compares the first protocol of every packet with the survey of all versions.
func TestGoldenEditions(t *testing.T) {
	since := map[string]string{}
	for _, row := range goldenRows(t, "layout-matrix.tsv") {
		since[row[0]] = row[10]
	}
	digits := map[int32]string{774: "774", 775: "775", 776: "776", 777: "777", 779: "779"}
	// Encoders that cover more than the packets of one layout, or a part of it that changed.
	differ := map[string]string{"move_entity_rot": "777", "animate": "774", "swing_animation": "777", "update_recipes": "774", "player_chat": "777", "light_update": "777"}
	table := NewTable()
	for m, editions := range table.out {
		e := editions[len(editions)-1]
		for _, p := range e.layout.packets {
			if want := since["play.cb "+p]; want != digits[e.since] && want != differ[p] {
				t.Errorf("%s, sent for %s, is registered for %d, its layout is from %s", p, m, e.since, want)
			}
		}
	}
	for p, editions := range table.in {
		if want := since["play.sb "+p]; want != digits[editions[len(editions)-1].since] {
			t.Errorf("%s is registered for %d, its layout is from %s", p, editions[0].since, want)
		}
	}
}
