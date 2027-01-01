package pluginhost

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// core answers the ops the peer uses. A block has the state of its x coordinate.
type core struct {
	plugapi.Unsupported
	host *Host

	gets, sets atomic.Int64
	deepest    int
	depth      int
	next       [1 << 10]int32 // expected sequence number per plugin thread
	disordered atomic.Int64
	received   atomic.Int64
	mu         sync.Mutex
	payload    []byte
	section    [8192]byte
	locTouch   func(id int32) float64
	onSet      func(p geom.BlockPos, s registry.State) uint32
	onSection  func(x, y, z int32) []byte
}

func (c *core) BlockGet(w int32, p geom.BlockPos) (registry.State, error) {
	c.gets.Add(1)
	return registry.State(p.X), nil
}

func (c *core) BlockSet(w int32, p geom.BlockPos, s registry.State, physics bool) (uint32, error) {
	c.sets.Add(1)
	if physics {
		c.depth++
		c.deepest = max(c.deepest, c.depth)
		c.host.Fire(&event.BlockBreak{Block: p, S: s})
		c.depth--
	}
	if c.onSet != nil {
		return c.onSet(p, s), nil
	}
	return 0, nil
}

func (c *core) BlockSection(w, x, y, z int32) ([]byte, error) {
	if c.onSection != nil {
		return c.onSection(x, y, z), nil
	}
	return c.section[:], nil
}

func (c *core) EntityLoc(id int32) (plugapi.Loc, error) {
	if c.locTouch == nil {
		return plugapi.Loc{}, plugapi.ErrGone
	}
	return plugapi.Loc{X: c.locTouch(id)}, nil
}

func (c *core) EntityRemove(int32) error { return plugapi.ErrGone }

func (c *core) PlayerListName(p int32, _ *text.Text, order int32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if order != c.next[p] {
		c.disordered.Add(1)
	}
	c.next[p] = order + 1
	c.received.Add(1)
	return nil
}

func (c *core) PlayerPayload(_ int32, _ string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payload = data
	return nil
}

func (c *core) takePayload() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.payload
	c.payload = nil
	return p
}

func (c *core) PlayerInvItem(int32, int16) (item.Stack, error) {
	return item.Stack{Item: 3, Count: 5}, nil
}

func TestSameRegistrationsAfterRestart(t *testing.T) {
	discover := func() plugapi.Discovery {
		return plugapi.Discovery{
			Blocks: []plugapi.AddedBlock{{
				Name: "example:lamp", First: 10, Usual: 11,
				Properties: []plugapi.AddedProperty{{Name: "lit", Values: []string{"true", "false"}}},
				States:     []plugapi.AddedState{{Display: 1, Light: 15}, {Display: 1}},
			}},
			Items: []plugapi.AddedItem{{Name: "example:lamp", Block: 4, Display: 1, Stack: 7}},
		}
	}
	initial := discover()
	h := Host{blocks: initial.Blocks, items: initial.Items}
	if !h.sameRegistrations(discover()) {
		t.Fatal("equal registries rejected")
	}
	for name, change := range map[string]func(*plugapi.Discovery){
		"missing block":     func(d *plugapi.Discovery) { d.Blocks = nil },
		"different default": func(d *plugapi.Discovery) { d.Blocks[0].Usual-- },
		"renumbered":        func(d *plugapi.Discovery) { d.Blocks[0].First++ },
		"changed state":     func(d *plugapi.Discovery) { d.Blocks[0].States[0].Light-- },
		"changed property":  func(d *plugapi.Discovery) { d.Blocks[0].Properties[0].Name = "powered" },
		"reversed values":   func(d *plugapi.Discovery) { d.Blocks[0].Properties[0].Values = []string{"false", "true"} },
		"item limit":        func(d *plugapi.Discovery) { d.Items[0].Stack++ },
		"removed item":      func(d *plugapi.Discovery) { d.Items = nil },
	} {
		d := discover()
		change(&d)
		if h.sameRegistrations(d) {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestLifeCycle(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	c.host = j.Host
	if h := j.Health(); !h.Running || h.Baton || h.Restarts != 0 {
		t.Fatalf("%+v", h)
	}
	if err := j.Load(t.Context(), j.boot); err == nil {
		t.Fatal("a second host was started")
	}
	for _, post := range []bool{false, true} {
		if err := j.Enable(t.Context(), post); err != nil {
			t.Fatal(err)
		}
	}
	j.Prewake()
	j.Heartbeat(7)
	if got := j.ask("notes"); got != "enable false;enable true;tick 7;" {
		t.Fatal(got)
	}
	if err := j.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !j.eventually("booted 26.4.1") || !j.eventually("disabled") {
		t.Fatal(j.out)
	}
	e := &event.BlockBreak{}
	j.Fire(e)
	if h := j.Health(); e.Cancelled || h.Running || !j.Alive() {
		t.Fatalf("the host must stay until it is closed: %+v %+v", e, h)
	}
	if err := j.Close(t.Context()); err != nil || j.Err() != nil || j.Alive() || j.Wants(event.KindBlockBreak) {
		t.Fatal(err, j.Err())
	}
	if err := j.Load(t.Context(), j.boot); err != nil {
		t.Fatal("restart:", err)
	}
	if got := j.ask("get 10"); got != "45" {
		t.Fatal(got)
	}
}

func TestEventWithOps(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	c.host = j.Host
	if j.Wants(event.KindBlockBreak) {
		t.Fatal("nobody listens yet")
	}
	j.want(uint16(event.KindBlockBreak))
	if !j.Wants(event.KindBlockBreak) {
		t.Fatal("the bitmap did not arrive")
	}
	j.ask("ops 5")
	e := &event.BlockBreak{P: 1, XP: 3}
	j.Fire(e)
	if e.Cancelled || e.XP != 3 || c.gets.Load() != 5 {
		t.Fatalf("%+v after %d reads", e, c.gets.Load())
	}
}
