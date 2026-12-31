package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// onTick measures on the tick goroutine, like everything the server thread of the plugin host asks for.
func onTick(b *testing.B, r *rig, f func()) {
	b.ReportAllocs()
	r.do(func() {
		for b.Loop() {
			f()
		}
	})
}

func BenchmarkOps(b *testing.B) {
	r := newRig(b)
	r.join("Steve")
	var (
		core  = r.api.Core()
		s     = r.sessions.ByName("Steve")
		id    = int32(s.Body().ID)
		stone = r.state("minecraft:stone")
		turn  int
	)
	chest := geom.BlockPos{X: 4, Y: 1, Z: 4}
	r.blocks.chests[chest] = []*inventory.Inventory{inventory.New(r.items, 27), inventory.New(r.items, 27)}
	for name, op := range map[string]func(){
		"block.inventory": func() { _, _ = core.BlockInventory(0, chest, true) },
		"world.rule":      func() { _, _ = core.WorldRule(0, "minecraft:respawn_radius") },
		"block.get":       func() { _, _ = core.BlockGet(0, geom.BlockPos{Y: -1}) },
		"block.set": func() {
			turn++
			_, _ = core.BlockSet(0, geom.BlockPos{Y: 3}, stone*registry.State(turn&1), false)
		},
		"entity.info": func() { _, _ = core.EntityInfo(id) },
		"entity.loc":  func() { _, _ = core.EntityLoc(id) },
	} {
		b.Run(name, func(b *testing.B) { onTick(b, r, op) })
	}
}

// BenchmarkTree is what everybody costs who joins, once or twice.
func BenchmarkTree(b *testing.B) {
	r := newRig(b)
	r.join("Steve")
	s := r.sessions.ByName("Steve")
	nodes := []Node{{Redirect: -1}}
	for name := range r.api.permissions() {
		nodes = append(nodes, literal(name), literal("minecraft:"+name))
	}
	args := int32(len(nodes))
	for i := range nodes[1:] {
		nodes[0].Children, nodes[i+1].Children = append(nodes[0].Children, int32(i+1)), []int32{args}
	}
	nodes = append(nodes, Node{Kind: 2, Name: "args", Flags: nodeRuns | nodeAsksServer, Redirect: -1, Parser: "minecraft:greedy_string"})
	r.host.tree = func(int32) []Node { return nodes }
	own := r.api.Commands(nil)
	onTick(b, r, func() { own.Tree(s) })
}

func BenchmarkEvents(b *testing.B) {
	r := newRig(b)
	r.join("Steve")
	s := r.sessions.ByName("Steve")
	place := session.Place{Level: r.levels[0], Pos: geom.Vec3{X: 9}}
	hit := entities.Hit{Source: r.entities.Damage("minecraft:cactus"), Amount: 1}
	report := func(b *testing.B) {
		crowd, beings := r.api.Sessions(), r.api.Beings()
		b.Run("move", func(b *testing.B) { onTick(b, r, func() { crowd.Moving(s, &place) }) })
		b.Run("damage", func(b *testing.B) { onTick(b, r, func() { beings.Hurting(s.Body(), &hit) }) })
	}
	b.Run("without listener", func(b *testing.B) {
		r.do(func() { r.api.bus = silentBus{} })
		report(b)
	})
	b.Run("empty handler", func(b *testing.B) {
		r.do(func() { r.api.bus = emptyHandlers{} })
		report(b)
	})
	r.do(func() { r.api.bus = r.host })
}

type silentBus struct{ emptyHandlers }

func (silentBus) Wants(event.Kind) bool { return false }
