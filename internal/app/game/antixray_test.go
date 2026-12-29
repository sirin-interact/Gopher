package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestOresStayHidden(t *testing.T) {
	h := &host{}
	d := newDisk(testData())
	ore, stone := stateOf(d.data, "minecraft:hay_block"), stateOf(d.data, "minecraft:stone")
	d.data.States[ore].Flags |= registry.SolidRender
	d.data.States[stone].Flags |= registry.SolidRender
	r := start(t, d, func(o *Options) {
		o.Known = func(name string) (port.Profile, bool) { return port.Profile{ID: idOf(name), Name: name}, true }
		o.Plugins = &Plugins{Bus: h, Host: func() plugapi.Host { return h }, Touch: h.Touch, Properties: plugapi.Properties{Port: 25565}}
		o.World = func(key.Key, string) World {
			return World{Simulation: 2, Linger: 200, Reach: func(registry.ID) int32 { return 5 }, Beings: entities.Usual(), Blocks: blocks.Usual(),
				AntiXray: publish.AntiXray{Enabled: true, Mode: 1, Hidden: []string{"hay_block"}, MaxHeight: 16, UpdateRadius: 2, Permission: true}}
		}
	})
	h.core = r.API().Core()
	at, above := geom.BlockPos{X: 9, Y: 2, Z: 8}, geom.BlockPos{X: 9, Y: 3, Z: 8}
	r.do(func() { r.main().level.Blocks.Set(at, ore) })
	from := r.server.Engine().Stats().Ticks
	r.until("the change to be over", func() bool { return r.server.Engine().Stats().Ticks > from+3 })
	if r.block(at) != ore {
		t.Fatal("there is no ore")
	}
	gets := func(c *client, want registry.State) {
		t.Helper()
		if !has(c, func(m *publishtest.Chunk) bool { return m.Pos == at.Chunk() && m.Blocks[at] == want }) {
			t.Errorf("%s has no chunk with %d", c.name, want)
		}
	}
	learns := func(c *client) bool {
		return has(c, func(m *out.BlockChange) bool { return m.Pos == at })
	}
	a := r.join("Alice")
	gets(a, stone)
	r.run("op Boss")
	gets(r.join("Boss"), ore)

	a.push(in.UseOn{Pos: at, Face: geom.Up, Seq: 1}, in.Dig{Action: in.StartDig, Pos: at, Seq: 2}, in.Dig{Action: in.AbortDig, Pos: at, Seq: 3}, in.Dig{Action: in.FinishDig, Pos: at, Seq: 4})
	a.settle()
	if learns(a) {
		t.Error("the server answers with the ore")
	}
	refuse := true
	clicks := hear(h, func(e *event.PlayerInteract) { e.Cancelled = refuse })
	a.push(in.Dig{Action: in.StartDig, Pos: at, Seq: 5})
	a.settle()
	if len(*clicks) != 1 || learns(a) {
		t.Error("a refused click tells of the ore")
	}
	refuse = false
	a.push(in.Dig{Action: in.StartDig, Pos: above, Seq: 6})
	a.settle()
	if !learns(a) {
		t.Error("nothing comes to light when the digging starts")
	}
}
