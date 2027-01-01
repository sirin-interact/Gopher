package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// FuzzAttach loads a block from a file with any data, uses it for a while and does the same with what was saved.
func FuzzAttach(f *testing.F) {
	d := usualVersion(f)
	var kinds []*registry.Block
	for i := range d.Blocks {
		if d.Blocks[i].Entity != registry.None {
			kinds = append(kinds, &d.Blocks[i])
		}
	}
	for i := range kinds {
		f.Add(uint16(i), uint8(i), []byte(`{Items:[{Slot:-1b,id:"minecraft:stone",count:99},{Slot:0b,id:"minecraft:stone"}],LootTable:"a:b",lock:{},CustomName:{text:"a"},TransferCooldown:-5,cooking_time_spent:-1s,lit_time_remaining:32767s}`))
	}
	f.Add(uint16(3), uint8(0), []byte(`{SpawnData:{entity:{id:"minecraft:pig"}},SpawnPotentials:[{weight:-1,data:{}}],Delay:-1s,MinSpawnDelay:0s,MaxSpawnDelay:-5s,SpawnCount:32767s,SpawnRange:-1s}`))
	f.Add(uint16(5), uint8(0), []byte(`{front_text:{messages:["a",{text:"b"}],color:3},Command:"say hi",auto:1b,OutputSignal:99,Levels:7,primary_effect:"a:b",patterns:[{pattern:"a:b",color:"red"}],Book:{id:"minecraft:stone"},Page:-3}`))
	f.Fuzz(func(t *testing.T, kind uint16, state uint8, data []byte) {
		_, c, err := nbt.Decode(data)
		if err != nil {
			v, _ := nbt.Parse(string(data))
			if c, _ = v.(*nbt.Compound); c == nil {
				return
			}
		}
		block, at := kinds[int(kind)%len(kinds)], p3(1, 1, 1)
		s := newScene(t).floor()
		first, count := block.First, registry.State(1)
		for int(first+count) < len(d.States) && d.States[first+count].Block == d.States[first].Block {
			count++
		}
		s.l.world.Set(at, first+registry.State(state)%count)
		column := s.l.world.Column(at.Chunk())
		column.PutEntity(&world.BlockEntity{Type: block.Entity, Pos: at, Extra: c})
		s.b.Attach(s.l.Level, column)
		s.run(5)
		p := s.player()
		p.stand(2.5, 1, 1.5, 0, 0)
		p.click(at, geom.Up)
		s.run(30)
		s.check()
		saved := s.b.EntityData(s.l.Level, at)
		if saved == nil {
			return
		}
		loaded := func(c *nbt.Compound) *nbt.Compound {
			_, back, err := nbt.Decode(nbt.Encode(nil, "", c))
			if err != nil {
				t.Fatalf("%s is no file: %v", nbt.Format(c), err)
			}
			s.b.SetEntityData(s.l.Level, at, back)
			return s.b.EntityData(s.l.Level, at)
		}
		once := loaded(saved) // some of it belongs to the moment and is not read again
		if twice := loaded(once); nbt.Sorted(twice) != nbt.Sorted(once) {
			t.Errorf("%s: %s became %s", block.Key, nbt.Sorted(once), nbt.Sorted(twice))
		}
	})
}
