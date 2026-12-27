package fake

import (
	"context"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

type ping struct{ event.Cancel }

func (*ping) Kind() event.Kind { return 7 }

func TestPlugins(t *testing.T) {
	p := &Plugins{}
	if p.Wants(7) {
		t.Error("wants without handler")
	}
	p.On(7, func(e event.Event) { e.(*ping).Cancelled = true })
	e := &ping{}
	if p.Fire(e); !p.Wants(7) || !e.Cancelled {
		t.Error("handler did not run")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p.FireAsync(ctx, e) == nil {
		t.Error("cancelled context accepted")
	}
}

func TestLink(t *testing.T) {
	l := &Link{Num: 3}
	b := []byte{1, 2}
	l.QueueOwn(b)
	b[0] = 9
	l.Queue(&buf.Frame{B: []byte{3}})
	if f := l.Take(); len(f) != 2 || f[0][0] != 1 {
		t.Errorf("frames %v", f)
	}
	l.Close(text.Plain("bye"))
	l.Close(text.Plain("again"))
	l.QueueOwn(b)
	if r, ok := l.Closed(); !ok || r != text.Plain("bye") || len(l.Take()) != 0 {
		t.Error("close")
	}
}

func TestStores(t *testing.T) {
	ctx := context.Background()
	dim := &world.Dimension{Key: key.MC("overworld")}
	c := &Chunks{}
	if col, _, err := c.Load(ctx, dim, geom.ChunkPos{}); col != nil || err != nil {
		t.Error("unknown chunk")
	}
	c.Put(dim, &world.Column{Pos: geom.ChunkPos{X: 1}, Dim: dim})
	if col, _, _ := c.Load(ctx, dim, geom.ChunkPos{X: 1}); col == nil {
		t.Error("stored chunk missing")
	}

	p := &Players{}
	data := nbt.NewCompound().Put("a", int32(1))
	p.Save(ctx, [16]byte{1}, data)
	data.Put("a", int32(2))
	if got, _ := p.Load(ctx, [16]byte{1}); got == nil || !nbt.Equal(got, nbt.NewCompound().Put("a", int32(1))) {
		t.Error("player data not copied")
	}
	if got, _ := p.Load(ctx, [16]byte{2}); got != nil {
		t.Error("unknown player")
	}

	l := &Levels{Info: port.LevelInfo{Name: "world"}}
	info, err := l.Open(ctx)
	if err != nil || info.Name != "world" {
		t.Fatal(err)
	}
	if _, err := l.Open(ctx); err == nil {
		t.Error("opened twice")
	}
	l.PutSaved(dim, key.MC("weather"), data)
	if got, _ := l.Saved(dim, key.MC("weather")); !nbt.Equal(got, data) {
		t.Error("saved data")
	}
	if l.Close(); l.Save(info) == nil {
		t.Error("saved after close")
	}

	a := &Access{}
	a.Put(port.Access{ID: "b"})
	a.Put(port.Access{ID: "a", Level: 4})
	a.Remove("b")
	if v, ok := a.Get("a"); !ok || v.Level != 4 || len(a.All()) != 1 {
		t.Error("access list")
	}
}
