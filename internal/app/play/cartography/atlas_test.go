package cartography

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/chart/charttest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

const overworld key.Key = "minecraft:overworld"

type quietLog struct{ warnings int }

func (*quietLog) Infof(string, ...any)    {}
func (l *quietLog) Warnf(string, ...any)  { l.warnings++ }
func (l *quietLog) Errorf(string, ...any) { l.warnings++ }

// client keeps the messages of the frames that it gets.
type client struct {
	d       *desk
	body    *entities.Player
	goods   *inventory.Inventory
	got     []*out.MapData
	pending int
	hidden  map[entity.UUID]bool
}

func (c *client) Send(m out.Message)        { c.got = append(c.got, m.(*out.MapData)) }
func (c *client) Queue(f *buf.Frame)        { c.got = append(c.got, c.d.frames[f]) }
func (c *client) Pending() int              { return c.pending }
func (c *client) HidesAnybody() bool        { return len(c.hidden) > 0 }
func (c *client) Hides(id entity.UUID) bool { return c.hidden[id] }

func (c *client) take() []*out.MapData {
	got := c.got
	c.got = nil
	return got
}

// desk runs an atlas by hand.
type desk struct {
	t        testing.TB
	atlas    *Atlas
	items    *item.Catalog
	world    *world.World
	level    *tick.Level
	log      quietLog
	files    map[key.Key]*nbt.Compound
	broken   error
	reads    int
	later    []func()
	frames   map[*buf.Frame]*out.MapData
	watchers map[*entity.Entity][]entity.ID
	encoded  int
	tick     uint64
	last     entity.ID
}

func (d *desk) Go(ctx context.Context, _ int, job func(context.Context, func())) {
	d.later = append(d.later, func() { job(ctx, func() {}) })
}

func newDesk(t testing.TB) *desk {
	data := charttest.New()
	items, err := item.NewCatalog(data)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := &desk{t: t, items: items, files: map[key.Key]*nbt.Compound{}, frames: map[*buf.Frame]*out.MapData{}, watchers: map[*entity.Entity][]entity.ID{}, tick: 1000}
	d.world = charttest.World(t, data, slots, overworld, 0, 6)
	charttest.Fill(d.world, -96, 0, -96, 95, 0, 95, charttest.Grass)
	d.level = &tick.Level{Dim: d.world.Dim, Blocks: d.world}
	d.atlas = New(Options{
		Data: data, Items: items, Log: &d.log, Background: d, Post: func(f func()) { d.later = append(d.later, f) },
		Level: func(k key.Key) *tick.Level {
			if k == overworld {
				return d.level
			}
			return nil
		},
		Encode: func(_ int, m out.Message) *buf.Frame {
			f := buf.Get(1 << 20)
			c := *m.(*out.MapData)
			pixels := *c.Pixels
			c.Pixels, c.Areas = &pixels, slices.Clone(c.Areas)
			d.frames[f] = &c
			d.encoded++
			return f
		},
		Watchers: func(e *entity.Entity, f func(entity.ID)) {
			for _, id := range d.watchers[e] {
				f(id)
			}
		},
		Read: func(name key.Key) (*nbt.Compound, error) {
			d.reads++
			return d.files[name], d.broken
		},
	})
	return d
}

func (d *desk) step() {
	d.tick++
	for len(d.later) > 0 {
		f := d.later[0]
		d.later = d.later[1:]
		f()
	}
	t := &tick.Tick{Number: d.tick}
	d.atlas.Turn(t)
	for _, s := range d.atlas.Steps() {
		for i := range s.Items(t) {
			s.Run(t, 0, i)
		}
	}
}

func (d *desk) steps(n int) {
	for range n {
		d.step()
	}
}

func (d *desk) join(at geom.Vec3) *client {
	d.last++
	e := &entity.Entity{ID: d.last, UUID: entity.UUID{byte(d.last), byte(d.last >> 8), 1}, Dim: overworld}
	e.Body.Pos = at
	c := &client{d: d, body: &entities.Player{Entity: e}, goods: inventory.New(d.items, inventory.PlayerSize)}
	d.atlas.Join(c.body, c, c.goods)
	return c
}

func (d *desk) hang(id int32, at geom.BlockPos, seen ...*client) *entity.Entity {
	d.last++
	e := &entity.Entity{ID: d.last, Dim: overworld, Logic: &entities.Hanging{At: at, Side: geom.South}}
	for _, c := range seen {
		d.watchers[e] = append(d.watchers[e], c.body.ID)
	}
	d.atlas.Framed(e, d.stack(id))
	return e
}

func (d *desk) stack(id int32) item.Stack {
	return d.items.With(item.Stack{Item: d.items.Item("minecraft:filled_map"), Count: 1}, d.items.Types.MapID, id)
}

func whole(m *out.MapData) bool {
	return len(m.Areas) == 1 && m.Areas[0] == (chart.Area{W: chart.Side, H: chart.Side})
}

func TestWhoHoldsAMapDrawsIt(t *testing.T) {
	d := newDesk(t)
	alice, bob := d.join(geom.Vec3{X: 10.5, Z: 10.5}), d.join(geom.Vec3{X: -20.5, Z: 10.5})
	m := d.atlas.Create(overworld, 10, 10, 0, true, false)
	alice.goods.Set(0, d.atlas.Item(m))
	d.steps(40)
	got := alice.take()
	if len(got) == 0 || !whole(got[0]) {
		t.Fatalf("Alice got %d packets", len(got))
	}
	for _, p := range got[1:] {
		if whole(p) {
			t.Fatal("Alice got the whole map twice")
		}
	}
	if c := m.Pixels[64*chart.Side+64] / chart.Shades; c != charttest.GrassColor {
		t.Errorf("the middle of the map has the colour %d", c)
	}
	if marks := got[len(got)-1].Marks; len(marks) != 1 || marks[0].X != 21 {
		t.Errorf("the marks are %+v", marks)
	}
	d.steps(40)
	if got := alice.take(); len(got) > 0 {
		t.Errorf("Alice stands still and gets %d packets", len(got))
	}

	// Bob has a copy. Both get the same bytes.
	bob.goods.Set(5, d.stack(m.ID))
	d.steps(6)
	if got := bob.take(); len(got) != 1 && len(got) != 2 || !whole(got[0]) {
		t.Fatalf("Bob got %d packets", len(got))
	}
	if got := alice.take(); len(got) != 1 || len(got[0].Areas) != 0 || len(got[0].Marks) != 2 {
		t.Errorf("Alice got %d packets when Bob came", len(got))
	}
	before := d.encoded
	d.world.Set(geom.BlockPos{X: 12, Z: 12}, charttest.Stone)
	d.steps(60)
	a, b := alice.take(), bob.take()
	if len(a) != 1 || !slices.Equal(a, b) || d.encoded != before+1 {
		t.Errorf("a new block takes %d and %d packets, %d encoded", len(a), len(b), d.encoded-before)
	}
	if areas := a[0].Areas; len(areas) != 1 || areas[0].W != 1 {
		t.Errorf("a new block sends %+v", areas)
	}

	// Who hides Bob does not see him on the map.
	alice.hidden = map[entity.UUID]bool{bob.body.UUID: true}
	bob.body.Body.Pos.X = -30
	d.steps(6)
	if a, b := alice.take(), bob.take(); len(a) != 1 || len(b) != 1 || len(a[0].Marks) != 1 || len(b[0].Marks) != 2 {
		t.Errorf("Alice sees a hidden Bob")
	}
	alice.hidden = nil
	bob.goods.Set(inventory.Head, item.Stack{Item: d.items.Item("minecraft:carved_pumpkin"), Count: 1})
	d.steps(6)
	if a := alice.take(); len(a) != 1 || len(a[0].Marks) != 1 {
		t.Error("a pumpkin does not hide Bob")
	}
	bob.goods.Set(5, item.Stack{})
	d.steps(40)
	d.atlas.Leave(alice.body)
	d.atlas.Leave(bob.body)
	if d.steps(30); len(d.atlas.live) != 0 {
		t.Errorf("%d maps are watched by nobody", len(d.atlas.live))
	}
}

func TestMapsComeFromFiles(t *testing.T) {
	d := newDesk(t)
	d.atlas.Open(nbt.NewCompound().Put("map", int32(6)))
	saved := chart.New(4, overworld, 0, 0, 0)
	saved.Pixels[5] = 77
	saved.Locked = true
	d.files["minecraft:maps/4"] = saved.Save()
	alice := d.join(geom.Vec3{})
	frame := d.hang(4, geom.BlockPos{X: 1})
	d.steps(30)
	if d.reads != 0 {
		t.Error("a map that nobody sees is read")
	}
	alice.goods.Set(0, d.stack(4))
	alice.goods.Set(1, d.stack(5)) // there is none
	d.steps(100)
	if d.reads != 2 {
		t.Errorf("%d reads", d.reads)
	}
	got := alice.take()
	if len(got) == 0 || got[0].ID != 4 || got[0].Pixels[5] != 77 || !got[0].Locked {
		t.Fatalf("%d packets", len(got))
	}
	for _, p := range got {
		if p.ID != 4 {
			t.Errorf("a map without a file was sent: %d", p.ID)
		}
	}
	d.watchers[frame] = []entity.ID{alice.body.ID}
	d.steps(20)
	if m := d.atlas.Map(4); len(m.Frames) != 1 || m.Pixels[5] != 77 {
		t.Error("the frame is not on the map, or a locked map was drawn")
	}
	frame.Removed = entity.Killed
	d.steps(20)
	if m := d.atlas.Map(4); len(m.Frames) != 0 {
		t.Error("the mark of a frame that is gone stays")
	}
	if m := d.atlas.Create(overworld, 0, 0, 0, true, false); m.ID != 7 {
		t.Errorf("the next map has the number %d", m.ID)
	}
	list := d.atlas.Unsaved()
	if len(list) != 3 || list[0].Name != LastNumber {
		t.Fatalf("%d files to write", len(list))
	}
	if n, _ := list[0].Body.Int32("map"); n != 7 {
		t.Errorf("the last number is saved as %d", n)
	}
	for _, u := range list {
		u.Written()
	}
	if list := d.atlas.Unsaved(); len(list) != 0 {
		t.Errorf("%d files are written again", len(list))
	}

	// A file that cannot be read stays as it is.
	d.broken = errors.New("no")
	alice.goods.Set(2, d.stack(9))
	d.steps(50)
	if d.log.warnings != 1 || d.atlas.Of(d.stack(9)) != nil || len(d.atlas.Unsaved()) != 0 {
		t.Errorf("%d warnings", d.log.warnings)
	}
	alice.goods.Set(0, item.Stack{})
	d.steps(3 * keptFor)
	if d.atlas.sheets[4] != nil || d.atlas.sheets[9] == nil {
		t.Error("the wrong maps stay in memory")
	}
}

// TestWall shows 200 framed maps to 100 players.
// TestForgottenMapsAreSavedAgain changes a map after the server has forgotten it once. What writes files leaves out old editions.
func TestForgottenMapsAreSavedAgain(t *testing.T) {
	d := newDesk(t)
	m := d.atlas.Create(overworld, 0, 0, 0, true, false)
	written := map[key.Key]uint64{}
	save := func() {
		for _, u := range d.atlas.Unsaved() {
			if u.Edition > written[u.Name] {
				written[u.Name], d.files[u.Name] = u.Edition, u.Body
			}
			u.Written()
		}
	}
	for i := range 50 {
		m.Paint(i, 0, 7)
	}
	save()
	d.steps(3 * keptFor)
	if len(d.atlas.sheets) != 0 {
		t.Fatal("the map is still there")
	}
	if len(d.atlas.Unsaved()) != 0 || d.atlas.Map(m.ID) == m || len(d.atlas.Unsaved()) != 0 {
		t.Fatal("a map that was only read has to be written")
	}
	d.atlas.Map(m.ID).Paint(5, 5, 9)
	save()
	if saved, err := chart.Read(m.ID, d.files[nameOf(m.ID)]); err != nil || saved.Pixels[5*chart.Side+5] != 9 || saved.Pixels[49] != 7 {
		t.Errorf("the change is lost: %v", err)
	}
}

// TestPut makes maps under numbers that plugins choose.
func TestPut(t *testing.T) {
	d := newDesk(t)
	alice := d.join(geom.Vec3{X: 1000})
	d.atlas.Put(&chart.Map{ID: 7, Dim: overworld, Scale: 1})
	if next := d.atlas.Create(overworld, 0, 0, 0, true, false); next.ID != 8 || d.atlas.Last() != 8 {
		t.Fatalf("the next map is %d, the last one %d", next.ID, d.atlas.Last())
	}
	alice.goods.Set(0, d.stack(7))
	d.steps(3)
	if got := alice.take(); len(got) == 0 || got[0].Scale != 1 {
		t.Fatalf("Alice got %+v", got)
	}
	before := d.atlas.Map(7).Edition
	other := &chart.Map{ID: 7, Dim: overworld}
	other.Pixels[5] = 9
	d.atlas.Put(other)
	d.steps(3)
	if got := alice.take(); len(got) == 0 || got[len(got)-1].Pixels[5] != 9 || got[len(got)-1].Scale != 0 || other.Edition <= before {
		t.Fatalf("Alice got %d messages of the other map", len(got))
	}
	crowds := map[int32][]entity.ID{}
	d.atlas.Crowds(func(id int32, crowd []entity.ID) { crowds[id] = slices.Clone(crowd) })
	if len(crowds) != 1 || !slices.Equal(crowds[7], []entity.ID{alice.body.ID}) {
		t.Errorf("the maps are seen by %v", crowds)
	}
}

func TestWall(t *testing.T) {
	d := newDesk(t)
	var crowd []*client
	for range 100 {
		crowd = append(crowd, d.join(geom.Vec3{X: 5, Z: 5}))
	}
	const maps = 200
	for i := range int32(maps) {
		m := d.atlas.Create(overworld, 0, 0, 3, false, false)
		m.Pixels[i] = 9
		d.hang(m.ID, geom.BlockPos{X: i}, crowd...)
	}
	for range 60 {
		d.step()
		for _, c := range crowd {
			if n := len(c.got) - c.pending; n > mostWhole {
				t.Fatalf("%d whole maps in one tick", n)
			}
			c.pending = len(c.got)
		}
	}
	if d.encoded != maps {
		t.Errorf("%d maps were encoded %d times", maps, d.encoded)
	}
	for _, c := range crowd {
		seen := map[int32]bool{}
		for _, p := range c.take() {
			if seen[p.ID] || !whole(p) || p.Pixels[p.ID] != 9 {
				t.Fatalf("map %d came twice or wrong", p.ID)
			}
			seen[p.ID] = true
		}
		if len(seen) != maps {
			t.Fatalf("somebody sees %d maps", len(seen))
		}
	}
	if d.steps(100); d.encoded != maps || len(crowd[0].got) > 0 {
		t.Error("a wall that nobody changes makes work")
	}

	// A new visitor gets what is encoded already, and one with a slow connection nothing.
	late, slow := d.join(geom.Vec3{}), d.join(geom.Vec3{})
	slow.pending = farBehind + 1
	for e := range d.watchers {
		d.watchers[e] = append(d.watchers[e], late.body.ID, slow.body.ID)
	}
	if d.steps(60); len(late.got) != maps || d.encoded != maps || len(slow.got) != 0 {
		t.Errorf("a visitor gets %d maps, %d encoded, a slow one %d", len(late.got), d.encoded, len(slow.got))
	}
}

func TestFinish(t *testing.T) {
	d := newDesk(t)
	m := d.atlas.Create(overworld, 0, 0, 3, true, false)
	m.Pixels[1] = 5
	st := d.atlas.Item(m)
	if !d.atlas.Grows(st) || d.atlas.Grows(d.stack(99)) || d.atlas.Grows(item.Stack{}) {
		t.Error("the wrong maps grow")
	}
	if d.atlas.Finish(st) != st {
		t.Error("a plain map changes")
	}
	how := d.items.Types.MapPostProcessing
	larger := d.atlas.Finish(d.items.With(st, how, "scale"))
	x := d.atlas.Of(larger)
	if x == nil || x.ID == m.ID || x.Scale != 4 || x.Pixels[1] != 0 || d.items.Has(larger, how) || d.atlas.Grows(larger) {
		t.Fatalf("the larger map is %+v", larger)
	}
	if again := d.atlas.Finish(d.items.With(larger, how, "scale")); d.atlas.Of(again) != x {
		t.Error("the largest map grows")
	}
	locked := d.atlas.Of(d.atlas.Finish(d.items.With(st, how, "lock")))
	if locked == nil || !locked.Locked || locked.Pixels[1] != 5 || m.Locked || locked.ID == m.ID {
		t.Error("the copy is not locked")
	}
	treasure := d.items.With(st, d.items.Types.MapDecorations, nbt.NewCompound().Put("+", nbt.NewCompound().Put("type", "red_x").Put("x", 10.0).Put("z", 10.0).Put("rotation", float32(180))))
	leads := func(kind string, x float64) item.Stack {
		m := d.atlas.Item(d.atlas.Create(overworld, 0, 0, 0, false, false))
		return d.items.With(m, d.items.Types.MapDecorations, nbt.NewCompound().Put("+", nbt.NewCompound().Put("type", kind).Put("x", x).Put("z", 10.0)))
	}
	near, far, buried := leads("mansion", 10), leads("mansion", 1000), leads("red_x", 10)
	if !d.atlas.Grows(near) {
		t.Error("the mark of an item counts before the map shows it")
	}
	bob := d.join(geom.Vec3{})
	bob.goods.Set(0, near)
	bob.goods.Set(1, far)
	bob.goods.Set(2, buried)
	d.steps(10)
	if d.atlas.Grows(near) || d.atlas.Grows(d.items.Without(near, d.items.Types.MapDecorations)) || !d.atlas.Grows(far) || !d.atlas.Grows(buried) {
		t.Error("the wrong maps grow after somebody carried them")
	}
	// The first mark with a name stays, whatever other items with the same map say.
	first := leads("red_x", 10)
	id, _ := d.items.Get(first, d.items.Types.MapID)
	second := d.items.With(near, d.items.Types.MapID, id)
	bob.goods.Set(0, first)
	d.steps(10)
	bob.goods.Set(1, second)
	bob.take()
	if d.steps(10); !d.atlas.Grows(first) || !d.atlas.Grows(second) || slices.ContainsFunc(bob.take(), func(m *out.MapData) bool { return len(m.Marks) > 2 }) {
		t.Error("a second mark with the same name counts")
	}
	itemtest.Tag(d.items.Data, "item", "extendable_maps", "filled_map") // as since 26.3
	if !d.atlas.Grows(near) {
		t.Error("a mark keeps a map from growing")
	}
	alice := d.join(geom.Vec3{X: 100000})
	alice.goods.Set(3, treasure)
	d.steps(10)
	if got := alice.take(); len(got) == 0 || len(got[0].Marks) != 1 || got[0].Marks[0].Type != 4 || got[0].Marks[0].Turn != 8 {
		t.Errorf("the treasure is not marked: %d packets", len(got))
	}
}

func TestBanners(t *testing.T) {
	d := newDesk(t)
	alice := d.join(geom.Vec3{})
	m := d.atlas.Create(overworld, 0, 0, 0, false, false)
	alice.goods.Set(0, d.atlas.Item(m))
	at := geom.BlockPos{X: 4, Y: 1, Z: 4}
	d.world.Set(at, charttest.RedBanner)
	d.steps(6)
	alice.take()
	if on, _ := d.atlas.MarkBanner(d.atlas.Item(m), d.level, geom.BlockPos{X: 5}); on {
		t.Error("grass is a banner")
	}
	if on, done := d.atlas.MarkBanner(d.atlas.Item(m), d.level, at); !on || !done {
		t.Fatal("the banner is not on the map")
	}
	d.step()
	if got := alice.take(); len(got) == 0 || len(got[len(got)-1].Marks) != 1 {
		t.Fatal("Alice does not see the banner")
	}
	d.steps(200)
	if len(m.Banners) != 1 {
		t.Fatal("a banner that is still there loses its mark")
	}
	d.world.Set(at, charttest.Air)
	if d.steps(200); len(m.Banners) != 0 {
		t.Error("the mark of a banner that is gone stays")
	}
}

// TestMarksOfThoseInAnotherWorld has somebody with a map of a world that he leaves.
func TestMarksOfThoseInAnotherWorld(t *testing.T) {
	d := newDesk(t)
	alice, bob := d.join(geom.Vec3{X: 10}), d.join(geom.Vec3{X: -10})
	m := d.atlas.Create(overworld, 0, 0, 0, true, false)
	alice.goods.Set(0, d.atlas.Item(m))
	bob.goods.Set(0, d.atlas.Item(m))
	marks := func() []chart.Mark {
		d.steps(6)
		return d.atlas.sheets[m.ID].marks
	}
	here := marks()
	if len(here) != 2 || here[0].X != 20 {
		t.Fatalf("the marks are %+v", here)
	}
	alice.body.Dim, alice.body.Body.Pos.X, alice.body.Body.Rot.Yaw = "minecraft:the_nether", 50, 90
	if got := marks(); !slices.Equal(got, here) {
		t.Errorf("somebody in another world is shown as %+v, before %+v", got, here)
	}
	alice.goods.Set(0, item.Stack{})
	if got := marks(); len(got) != 1 {
		t.Errorf("the mark stays without the map: %+v", got)
	}
	alice.goods.Set(0, d.atlas.Item(m))
	if got := marks(); len(got) != 1 {
		t.Errorf("somebody gets a mark in a world where he is not: %+v", got)
	}
	alice.body.Dim = overworld
	if got := marks(); len(got) != 2 {
		t.Errorf("nobody sees who comes back: %+v", got)
	}
}

// TestQuests gives somebody a map before anybody knows where it leads.
// TestMapsToNamedPlaces has a map to a place that nobody has to look for.
func TestMapsToNamedPlaces(t *testing.T) {
	d := newDesk(t)
	d.atlas.opt.Seek = func(key.Key, uint8, chart.Quest, func(*port.Found)) { t.Error("somebody looks for it") }
	alice := d.join(geom.Vec3{})
	want := chart.Quest{From: geom.BlockPos{X: 5}, Destination: "minecraft:on_treasure_maps", Decoration: "minecraft:red_x", Radius: 50}
	alice.goods.Set(0, d.atlas.Point(item.Stack{Item: d.items.Item("minecraft:map"), Count: 1}, overworld, 1, want, geom.BlockPos{X: 700, Z: 10}))
	d.steps(5)
	marks, _ := d.items.Get(alice.goods.Get(0), d.items.Types.MapDecorations)
	c, _ := marks.(*nbt.Compound)
	goal, _ := c.Compound("+")
	x, _ := goal.Float64("x")
	z, _ := goal.Float64("z")
	kind, _ := goal.String("type")
	if x != 700 || z != 10 || kind != "minecraft:red_x" {
		t.Errorf("the mark is %v", goal)
	}
	if m := d.atlas.Of(alice.goods.Get(0)); m == nil || !m.Quest.Done || m.X-700 > 128 || 700-m.X > 128 {
		t.Errorf("the map is %+v", m)
	}
}

func TestQuests(t *testing.T) {
	d := newDesk(t)
	var asked []chart.Quest
	var answers []func(*port.Found)
	d.atlas.opt.Seek = func(_ key.Key, zoom uint8, q chart.Quest, done func(*port.Found)) {
		if zoom != 1 {
			t.Errorf("a map of the scale %d", zoom)
		}
		asked, answers = append(asked, q), append(answers, done)
	}
	alice := d.join(geom.Vec3{})
	want := chart.Quest{From: geom.BlockPos{X: 5}, Destination: "minecraft:on_treasure_maps", Decoration: "minecraft:red_x", Radius: 50}
	blank := item.Stack{Item: d.items.Item("minecraft:map"), Count: 1}
	st := d.atlas.Lead(blank, overworld, 1, want)
	if d.items.Name("minecraft:item", st.Item) != "minecraft:filled_map" || d.atlas.Grows(st) {
		t.Fatalf("the map is %+v", st)
	}
	alice.goods.Set(0, st)
	alice.goods.Set(1, d.atlas.Lead(blank, overworld, 1, want))
	d.steps(5)

	// The server stops before the first answer comes. The next one asks again.
	saved := d.atlas.Of(st).Save()
	again, err := chart.Read(0, saved)
	if err != nil || again.Quest == nil || again.Quest.Done || again.Quest.From != want.From || again.Quest.Destination != want.Destination || len(asked) != 2 {
		t.Fatalf("saved as %+v, %v", again.Quest, err)
	}
	pixels := make([]byte, chart.Side*chart.Side)
	pixels[7] = 3
	found := &port.Found{X: 640, Z: 0, Pixels: pixels}
	found.At.X, found.At.Z = 700, 10
	answers[0](found)
	answers[0](nil)
	answers[1](nil)
	alice.take()
	d.steps(3)
	marks, _ := d.items.Get(alice.goods.Get(0), d.items.Types.MapDecorations)
	c, _ := marks.(*nbt.Compound)
	if goal, _ := c.Compound("+"); goal == nil || alice.goods.Get(1) != blank {
		t.Fatalf("Alice has %+v and %+v", alice.goods.Get(0), alice.goods.Get(1))
	}
	d.steps(5)
	got := alice.take()
	last := got[len(got)-1]
	red := 0
	for _, m := range last.Marks {
		if m.Type == 4 && m.X == 60 && m.Y == 10 && m.Turn == 8 {
			red++
		}
	}
	if red != 1 || last.Pixels[7] != 3 {
		t.Errorf("Alice sees %+v", last.Marks)
	}
	if again, _ = chart.Read(0, d.atlas.Of(st).Save()); again.X != 640 || !again.Quest.Done || again.Quest.Goal == nil {
		t.Errorf("saved as %+v", again.Quest)
	}
	if !d.atlas.Grows(st) {
		t.Error("the map to a treasure that was found does not grow")
	}
	if d.atlas.Of(st).Quest.Decoration = "minecraft:mansion"; d.atlas.Grows(st) {
		t.Error("the map to a mansion grows before it shows the mark")
	}
}

type painter struct {
	d     *desk
	began []int32
	looks []Look
	draw  func(Look)
}

func (p *painter) Began(m *chart.Map) { p.began = append(p.began, m.ID) }
func (p *painter) Render(looks []Look) {
	for _, l := range looks {
		p.looks = append(p.looks, l)
		p.draw(l)
	}
}

func TestPluginsDraw(t *testing.T) {
	d := newDesk(t)
	p := &painter{d: d, draw: func(Look) {}}
	d.atlas.opt.Listener = p
	alice, bob := d.join(geom.Vec3{}), d.join(geom.Vec3{})
	m := d.atlas.Create(overworld, 0, 0, 0, true, false)
	if !slices.Equal(p.began, []int32{m.ID}) {
		t.Fatalf("the plugins heard of %v", p.began)
	}
	d.hang(m.ID, geom.BlockPos{}, alice, bob)
	d.atlas.Cover(m.ID, false, false)
	d.steps(20)
	if len(alice.got) > 0 || len(p.looks) == 0 || len(p.looks[0].All) != 1 {
		t.Fatalf("%d packets before a plugin has drawn, %d looks", len(alice.got), len(p.looks))
	}
	part := make([]byte, 6)
	part[5] = 9
	d.atlas.Paint(m.ID, chart.Area{X: 1, Y: 2, W: 3, H: 2}, part, true, []chart.Mark{{Type: 4}})
	d.steps(2)
	if got := alice.take(); len(got) != 1 || !whole(got[0]) || got[0].Pixels[3*chart.Side+3] != 9 || len(got[0].Marks) != 1 {
		t.Fatalf("Alice got %d packets", len(got))
	}
	bob.take()
	d.atlas.Paint(m.ID, chart.Area{X: 1, Y: 2, W: 1, H: 1}, []byte{3}, false, nil)
	d.steps(2)
	if a, b := alice.take(), bob.take(); len(a) != 1 || whole(a[0]) || !slices.Equal(a, b) {
		t.Errorf("a new pixel takes %d packets", len(a))
	}
	if m.Pixels != (chart.Pixels{}) {
		t.Error("the picture gets into the file")
	}

	// Another picture for everybody.
	p.looks = nil
	d.atlas.Cover(m.ID, true, true)
	p.draw = func(l Look) {
		for _, id := range l.All {
			d.atlas.PaintFor(d.atlas.byBody[id].body, l.ID, chart.Area{X: 127, Y: 127, W: 1, H: 1}, []byte{byte(id)}, false, nil)
		}
	}
	d.steps(11)
	if len(p.looks) == 0 || len(p.looks[0].All) != 2 || len(p.looks[0].Fresh) != 2 || len(p.looks[len(p.looks)-1].Fresh) > 0 && len(p.looks) > 1 {
		t.Fatalf("looks %+v", p.looks)
	}
	if a, b := alice.take(), bob.take(); len(a) == 0 || a[0].Pixels[chart.Side*chart.Side-1] != byte(alice.body.ID) || b[0].Pixels[chart.Side*chart.Side-1] != byte(bob.body.ID) {
		t.Error("they see the same")
	}
	d.atlas.Renew(alice.body)
	p.looks = nil
	d.step()
	if len(p.looks) != 1 || len(p.looks[0].Fresh) != 1 {
		t.Errorf("a client that has forgotten everything: %+v", p.looks)
	}
	alice.take()
	d.atlas.Reset()
	d.steps(5)
	if got := alice.take(); len(got) != 1 || !whole(got[0]) {
		t.Errorf("without plugins Alice gets %d packets", len(got))
	}
}

// TestManyPens has more people draw than a tick has time for.
func TestManyPens(t *testing.T) {
	d := newDesk(t)
	var maps []*chart.Map
	for range 3 * mostPens {
		c := d.join(geom.Vec3{})
		m := d.atlas.Create(overworld, 0, 0, 0, true, false)
		c.goods.Set(0, d.atlas.Item(m))
		maps = append(maps, m)
	}
	d.steps(rounds * 5)
	for i, m := range maps {
		for x := range chart.Side {
			if m.Pixels[64*chart.Side+x] == 0 && x > 1 && x < chart.Side-2 {
				t.Fatalf("map %d has no column %d", i, x)
			}
		}
	}
}

const rounds = 16

func BenchmarkCrowd(b *testing.B) {
	d := newDesk(b)
	d.atlas.opt.Encode = func(int, out.Message) *buf.Frame { return buf.Get(64) }
	var crowd []*client
	for i := range 100 {
		c := d.join(geom.Vec3{X: float64(i % 60), Z: 5})
		c.goods.Set(0, d.atlas.Item(d.atlas.Create(overworld, 0, 0, 0, true, false)))
		crowd = append(crowd, c)
	}
	for i := range int32(200) {
		d.hang(d.atlas.Create(overworld, 0, 0, 3, false, false).ID, geom.BlockPos{X: i}, crowd...)
	}
	d.steps(200)
	b.ReportAllocs()
	for b.Loop() {
		d.step()
		for _, c := range crowd {
			c.got = c.got[:0]
		}
	}
}

func TestSettingsOfFrames(t *testing.T) {
	d := newDesk(t)
	d.atlas.opt.Frames = func(key.Key) Frames { return Frames{Marks: 2, Every: 50} }
	alice := d.join(geom.Vec3{})
	id := d.atlas.Create(overworld, 0, 0, 0, true, false).ID
	for x := range int32(4) {
		d.watchers[d.hang(id, geom.BlockPos{X: x})] = []entity.ID{alice.body.ID}
	}
	d.steps(9)
	early := len(d.atlas.Map(id).Frames)
	d.steps(101)
	if n := len(d.atlas.Map(id).Frames); n != 2 || early > 1 {
		t.Errorf("%d frames at once and %d later are on the map", early, n)
	}
}
