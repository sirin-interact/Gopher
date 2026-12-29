package progress

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// latest is a scene with the newest version.
func latest(b *testing.B) *scene {
	b.Helper()
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		b.Skip("GOPHER_PACK_DIR is not set")
	}
	path := filepath.Join(dir, itemtest.Versions[len(itemtest.Versions)-1])
	d, err := loadPack(path+".gvp", path+".gvpd")
	if err != nil {
		b.Fatal(err)
	}
	s := sceneOf(b, d, nil)
	s.level.Blocks = land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
	return s
}

// master is what is saved of somebody who has every advancement and every recipe.
func (s *scene) master() *nbt.Compound {
	p := s.join("Master", nil)
	for _, a := range s.Advancements() {
		s.Grant(p.Entity, a, "", false)
	}
	s.Learn(p.Entity, s.Recipes())
	s.turns(20, p)
	return s.leave(p)
}

// again is a player who joins with the same data over and over.
func (s *scene) again(p *person, saved *nbt.Compound) {
	s.Service.Leave(p.Player)
	advancements, _ := saved.Compound(savedAdvancements)
	s.Load(p.Player, saved)
	saved.Put(savedAdvancements, advancements)
	s.Join(p.Player, p.screen)
	s.Begin(1)
	s.Turn(p.Player, 1)
}

func BenchmarkIdle(b *testing.B) {
	s := latest(b)
	list := make([]*person, 100)
	for i := range list {
		list[i] = s.join("Alice", nil)
	}
	s.turns(40, list...)
	b.ReportAllocs()
	for b.Loop() {
		s.turns(1, list...)
	}
}

// Somebody with everything has changed a little since the last time.
func BenchmarkWrite(b *testing.B) {
	s := latest(b)
	p := s.join("Alice", s.master())
	mine, sticks := key.Key("minecraft:story/mine_stone"), []key.Key{"minecraft:stick"}
	for b.Loop() {
		if s.Revoke(p.Entity, mine, "") {
			s.Forget(p.Entity, sticks)
		} else {
			s.Grant(p.Entity, mine, "", false)
			s.Learn(p.Entity, sticks)
		}
		s.Write(p.Player, nbt.NewCompound())
	}
}

func BenchmarkFirstTurn(b *testing.B) {
	s := latest(b)
	saved := s.master()
	p := s.join("Alice", nil)
	for b.Loop() {
		s.again(p, saved)
		p.got = nil
	}
}

// wireClient is a client behind the codec and the compression.
type wireClient struct {
	b      *testing.B
	codec  *codec.Codec
	framer *frame.Framer
	raw    []byte
	framed []byte
	bytes  int
}

func (c *wireClient) Send(m out.Message) {
	var err error
	if c.raw, err = c.codec.Append(c.raw[:0], m); err != nil {
		c.b.Fatal(err)
	}
	if c.framed, err = c.framer.Append(0, c.framed[:0], c.raw); err != nil {
		c.b.Fatal(err)
	}
	c.bytes += len(c.framed)
}

// As many as may join in one tick, each of them with everything.
func BenchmarkFiveJoin(b *testing.B) {
	s := latest(b)
	saved := s.master()
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: s.data, Packets: s.data.Packets})
	if err != nil {
		b.Fatal(err)
	}
	framer, err := frame.NewFramer(1, 6, 256, nil)
	if err != nil {
		b.Fatal(err)
	}
	client := &wireClient{b: b, codec: c, framer: framer}
	list := make([]*person, 5)
	for i := range list {
		list[i] = s.join("Alice", nil)
		list[i].Player.Client = client
	}
	client.bytes = 0
	for b.Loop() {
		for _, p := range list {
			s.again(p, saved)
		}
	}
	b.ReportMetric(float64(client.bytes)/float64(b.N*len(list)), "bytes/player")
}
