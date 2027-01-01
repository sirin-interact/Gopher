package plugapi

import (
	"bytes"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestSettingsMatchIndividualReads(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		check := func() {
			t.Helper()
			s, err := core.ServerSettings()
			if err != nil {
				t.Fatal(err)
			}
			fields := map[string]any{
				"level": s.Level, "ip": s.Ip, "motd": s.Motd, "port": s.ListenPort,
				"maxPlayers": s.MaxPlayers, "idleTimeout": s.IdleTimeout, "pauseWhenEmpty": s.PauseWhenEmpty,
				"spawnProtection": s.SpawnProtection, "viewDistance": s.ViewDistance, "simulationDistance": s.SimulationDistance,
				"gameMode": int32(s.GameMode), "whitelist": truth(s.Whitelist), "enforceWhitelist": truth(s.EnforceWhitelist),
				"onlineMode": truth(s.OnlineMode), "secureChat": truth(s.SecureChat), "proxyOnlineMode": truth(s.ProxyOnlineMode),
				"velocity": truth(s.Velocity), "bungee": truth(s.Bungee), "paused": truth(s.Paused), "hardcore": truth(s.Hardcore),
				"allowFlight": truth(s.AllowFlight), "allowNether": truth(s.AllowNether), "allowEnd": truth(s.AllowEnd),
			}
			for name, got := range fields {
				if want, err := core.ServerGet(name); err != nil || got != want {
					t.Errorf("%s: %v, want %v (%v)", name, got, want, err)
				}
			}
		}
		check()
		for k, v := range map[string]any{"maxPlayers": int32(17), "idleTimeout": int32(3), "whitelist": int8(1), "motd": "new message", "gameMode": int32(2), "pauseWhenEmpty": int32(60), "enforceWhitelist": int8(1)} {
			if err := core.ServerSet(k, v); err != nil {
				t.Fatal(err)
			}
			check()
		}
	})
}

func TestEditorHeightMap(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		const x, z = int32(-1), int32(1)
		for i := range int32(256) {
			p := geom.BlockPos{X: x*16 + i%16, Y: 1 + (i*17)%39, Z: z*16 + i/16}
			if _, err := core.BlockSet(0, p, r.state("minecraft:stone"), false); err != nil {
				t.Fatal(err)
			}
		}
		for kind := range heightmaps {
			batch, err := core.WorldHeightMap(0, x, z, uint8(kind))
			if err != nil || len(batch) != 256 {
				t.Fatalf("map %d: %d entries, %v", kind, len(batch), err)
			}
			for i, v := range batch {
				y, err := core.WorldHighest(0, x*16+int32(i%16), z*16+int32(i/16), uint8(kind))
				if err != nil || v != y+1-(-16) {
					t.Fatalf("map %d cell %d: %d for y=%d (%v)", kind, i, v, y, err)
				}
			}
		}
		_, err := core.WorldHeightMap(0, x, z, 255)
		r.wantErr("unknown height map", err, ErrArgument)
	})
}

func TestScoresInObjectiveOrder(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		id, err := core.BoardCreate()
		if err != nil {
			t.Fatal(err)
		}
		for i, name := range []string{"z", "a", "b"} {
			if ok, err := core.BoardAddObjective(id, Objective{Name: name, Criterion: "dummy"}); err != nil || !ok {
				t.Fatal(name, err)
			}
			if i != 1 {
				if err := core.BoardSetScore(id, Score{Objective: name, Owner: "Alex", Value: int32(i)}, partValue); err != nil {
					t.Fatal(err)
				}
			}
		}
		objectives, err := core.BoardObjectives(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"Alex", "Steve"} {
			rows, err := core.BoardScores(id, owner)
			if err != nil || len(rows) != len(objectives) {
				t.Fatalf("%d rows: %v", len(rows), err)
			}
			for i, row := range rows {
				want, err := core.BoardScore(id, objectives[i].Name, owner)
				if err != nil || objectives[i].Name != row.Objective || !reflect.DeepEqual(row.Score, want) {
					t.Errorf("%s row %d: %+v, want %+v (%v)", owner, i, row, want, err)
				}
			}
		}
	})
}

func TestConsecutiveGear(t *testing.T) {
	r := newRig(t)
	p := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		for _, id := range []int32{p.id, r.spawnCow(r.here(4, 1, 4))} {
			gear := make([]item.Stack, gearSlots)
			for i := range gear {
				gear[i] = r.stones(int32(i + 1))
			}
			if err := core.EntitySetGear(id, 0, gear); err != nil {
				t.Fatal(err)
			}
			if err := core.EntitySetGear(id, 2, make([]item.Stack, 4)); err != nil {
				t.Fatal(err)
			}
			clear(gear[2:6])
			r.wantErr("too many slots", core.EntitySetGear(id, 7, gear[:2]), ErrArgument)
			r.wantErr("bad start", core.EntitySetGear(id, 255, gear[:1]), ErrArgument)
			if got, err := core.EntityEquip(id); err != nil || !slices.Equal(got, gear) {
				t.Errorf("gear of %d: %v, want %v (%v)", id, got, gear, err)
			}
		}
	})
}

func TestPlayerDataInRequestOrder(t *testing.T) {
	r := newRig(t)
	a, b, c := r.join("Alex"), r.join("Steve"), r.join("Eve")
	r.do(func() {
		core := r.api.Core()
		if err := core.EntitySetPDC(a.id, nbt.NewCompound().Put("plugin:key", "ABC")); err != nil {
			t.Fatal(err)
		}
		if err := core.EntitySetPDC(c.id, nbt.NewCompound().Put("plugin:large", make([]byte, 2048))); err != nil {
			t.Fatal(err)
		}
		ids := []int32{a.id, -123, c.id, b.id, a.id}
		rows, err := core.ServerPlayerData(ids)
		if err != nil || len(rows) != len(ids) {
			t.Fatalf("got %d rows (%v)", len(rows), err)
		}
		for i, id := range ids {
			if id < 0 || id == c.id {
				if len(rows[i]) != 0 {
					t.Errorf("row %d should fall back to one lookup", i)
				}
				continue
			}
			single, err := core.EntityPDC(id)
			if err != nil || !bytes.Equal(rows[i], nbt.EncodeNetwork(nil, single)) {
				t.Errorf("wrong data for row %d (%v)", i, err)
			}
		}
		// One type, a key, the array length and an end tag take ten bytes.
		for _, size := range []int{1014, 1015, 1 << 20} {
			value := nbt.NewCompound().Put("a", make([]byte, size))
			if err := core.EntitySetPDC(c.id, value); err != nil {
				t.Fatal(err)
			}
			batch, err := core.ServerPlayerData([]int32{a.id, c.id, b.id})
			if err != nil || len(batch) != 3 || len(batch[2]) != 2 {
				t.Fatalf("size %d: could not read the following compound (%v)", size, err)
			}
			want := 0
			if size == 1014 {
				want = 1024
			}
			if len(batch[1]) != want {
				t.Fatalf("size %d: got %d bytes, want %d", size, len(batch[1]), want)
			}
		}
		_, err = core.ServerPlayerData(make([]int32, playerReadLimit+1))
		r.wantErr("oversized player list", err, ErrArgument)
	})
}
