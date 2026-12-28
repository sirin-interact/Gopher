package layout

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// eachVersion runs a test with the name of every version.
func eachVersion(t *testing.T, test func(t *testing.T, version string)) {
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) { test(t, version) })
	}
}

// realData loads the pack of a version from GOPHER_PACK_DIR.
func realData(t testing.TB, version string) *registry.Data {
	t.Helper()
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	base := filepath.Join(dir, version)
	d, err := versionpack.Load(versionpack.Options{Pack: base + ".gvp", Bundle: base + ".gvpd"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// realReader knows all registries, as after a login on a vanilla server.
func realReader(t testing.TB, version string) *Reader {
	t.Helper()
	d := realData(t, version)
	v, err := Bind(d)
	if err != nil {
		t.Fatal(err)
	}
	r := v.NewReader()
	for name, reg := range d.Reg {
		if reg.Synced {
			r.Learn(name, len(reg.Keys))
		}
	}
	return r
}

type golden struct {
	Name, Packet, State, Flow, Hex string
	ID                             *int32
}

func goldens(t testing.TB, version, file string) []golden {
	t.Helper()
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, version, filepath.FromSlash(file)))
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Cases, Vectors []golden }
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return append(f.Cases, f.Vectors...)
}

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func check(r *Reader, s State, packet []byte) error {
	id, err := r.Check(s, packet)
	if err != nil || s != Play {
		return err
	}
	switch r.version.Name(Play, id) {
	case "level_chunk_with_light":
		r.Take(8)
		_, err = r.ReadChunk(Dimension{MinY: -64, Sections: 24})
	}
	return err
}

// lenient lists packets in which the game puts up with random values that no server should send.
var lenient = map[string]bool{
	"animate": true, "commands": true, "debug/block_value": true, "debug/chunk_value": true, "debug/entity_value": true, "debug/event": true,
	"debug_sample": true, "level_event": true, "tag_query": true, "level_chunk_with_light": true, "light_update": true, "map_item_data": true, "set_objective": true,
	"set_player_team": true, "login_finished": true, "apply_options": true, "respawn": true,
}

// openEnded packets hold data of any length at their end.
var openEnded = map[string]bool{"custom_payload": true, "custom_query": true}

func TestGoldenPackets(t *testing.T) { eachVersion(t, testGoldenPackets) }

func testGoldenPackets(t *testing.T, version string) {
	r := realReader(t, version)
	seen := map[string]bool{}
	for file, state := range map[string]State{
		"play/packets_clientbound.json": Play, "fuzz/play.cb.json": Play, "core/play.json": Play, "core/chat.json": Play, "core/chunks.json": Play,
		"core/commands.json": Play, "core/commands_vanilla.json": Play, "core/argument_types.json": Play,
		"core/configuration.json": Configuration, "fuzz/configuration.cb.json": Configuration, "core/tags_full.json": Configuration,
		"core/registries_full.json": Configuration, "core/registries_known_packs.json": Configuration,
		"core/login.json": Login, "fuzz/login.cb.json": Login,
	} {
		for _, v := range goldens(t, version, file) {
			if v.Flow == "serverbound" || v.ID == nil || v.State != "" && v.State != state.String() {
				continue
			}
			name := strings.TrimPrefix(v.Packet, "minecraft:")
			packet := unhex(t, v.Hex)
			if strings.HasPrefix(file, "play/") {
				packet = append(wire.AppendVarInt(nil, *v.ID), packet...)
			}
			seen[state.String()+" "+name] = true
			err := check(r, state, packet)
			random := strings.HasPrefix(file, "fuzz/") && lenient[name] || errors.Is(err, errUnasked)
			if err != nil && !random && !errors.Is(err, errHeights) && !strings.Contains(v.Name, "4 byte section buffer") {
				t.Errorf("%s %s: %v", file, v.Name, err)
			}
			if err != nil || openEnded[name] {
				continue
			}
			for _, altered := range [][]byte{packet[:len(packet)-1], append(packet, 0)} {
				if check(r, state, altered) == nil {
					t.Errorf("%s %s: %d instead of %d bytes are accepted", file, v.Name, len(altered), len(packet))
				}
			}
		}
	}
	for s := range states {
		for _, name := range r.version.Names(s) {
			if !seen[s.String()+" "+name] && (s != Configuration || name != "show_dialog") {
				t.Errorf("no vector of %s %s", s, name)
			}
		}
	}
}

func TestGoldenValues(t *testing.T) { eachVersion(t, testGoldenValues) }

func testGoldenValues(t *testing.T, version string) {
	r := realReader(t, version)
	v := r.version
	for file, fields := range map[string][]field{
		"play/components.json": v.components, "fuzz/data_component_type.json": v.components, "fuzz/particle_type.json": v.particles,
		"play/entity_data_serializers.json": v.serializers, "fuzz/recipe_display.json": v.recipes, "fuzz/slot_display.json": v.slotDisplays,
		"fuzz/consume_effect_type.json": v.consumeEffects,
		"play/particles.json":           {particle}, "play/slot_displays.json": {slotDisplay},
	} {
		tested := map[int32]bool{}
		for _, g := range goldens(t, version, file) {
			id := int32(0)
			if g.ID != nil {
				id = *g.ID
			} else if len(fields) > 1 {
				continue
			}
			tested[id] = true
			r.Reset(unhex(t, g.Hex))
			fields[id](r)
			if err := r.Close(); err != nil {
				t.Errorf("%s %s: %v", file, g.Name, err)
			}
		}
		if strings.HasPrefix(file, "play/") && len(tested) != len(fields) {
			t.Errorf("%s has %d of %d values", file, len(tested), len(fields))
		}
	}
}

func TestLayoutsHaveEntries(t *testing.T) {
	known := map[string]bool{}
	eachVersion(t, func(t *testing.T, version string) {
		for name, r := range realData(t, version).Reg {
			for _, entry := range r.Keys {
				known[string(name)+" "+string(entry)] = true
			}
		}
	})
	if len(known) == 0 {
		t.Skip("no packs")
	}
	for _, table := range []*bySlot{tables.components, tables.consumeEffects, tables.particles, tables.slotDisplays, tables.recipes, tables.arguments,
		tables.suggestions, tables.stats} {
		for name := range table.cases {
			if !strings.Contains(name, "brigadier:") {
				name = "minecraft:" + name
			}
			if !known["minecraft:"+table.registry+" "+name] {
				t.Errorf("%s has no entry %s", table.registry, name)
			}
		}
	}
}
