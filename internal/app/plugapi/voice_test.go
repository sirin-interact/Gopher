package plugapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// eachVoice runs a test from the server thread and from another thread, where the ops run on a goroutine of the bridge.
func eachVoice(t *testing.T, f func(t *testing.T, r *rig, c *client, ask func(func(Core)))) {
	t.Run("server thread", func(t *testing.T) {
		r := newRig(t)
		f(t, r, r.join("Steve"), func(op func(Core)) { r.do(func() { op(r.api.Core()) }) })
	})
	t.Run("other thread", func(t *testing.T) {
		r := newRig(t)
		f(t, r, r.join("Steve"), func(op func(Core)) { op(r.api.Async()) })
	})
}

func TestMessages(t *testing.T) {
	eachVoice(t, func(t *testing.T, r *rig, c *client, ask func(func(Core))) {
		hi, bye := text.Plain("hi"), text.Plain("bye")
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Error(err)
			}
		}
		stone := r.state("minecraft:stone")
		ask(func(core Core) {
			must(core.PlayerMessage(c.id, hi, false))
			must(core.PlayerMessage(c.id, bye, true))
			must(core.PlayerTitle(c.id, &hi, nil, 1, 2, 3, false))
			must(core.PlayerTabHeader(c.id, hi, bye))
			must(core.PlayerStopSound(c.id, "a:b", 3))
			must(core.PlayerPayload(c.id, "a:b", []byte("data")))
			must(core.PlayerFakeBlocks(c.id, []BlockSet{{X: 1, Y: 2, Z: 3, S: stone}, {X: 17, Y: 2, Z: 3, S: stone}, {X: 18, Y: 2, Z: 3, S: stone}}))
			must(core.PlayerCompass(c.id, Loc{X: 1.5, Y: 2, Z: 3}))
			must(core.PlayerBorder(c.id, &Border{Size: 5, Target: 6}))
			must(core.PlayerListName(c.id, &bye, 4))
			must(core.WorldSound(Loc{X: 1}, "a:b", 1, 1, 1, 5, []int32{c.id}))
			must(core.WorldParticle(Loc{X: 1}, 0, nbt.EncodeNetwork(nil, nbt.NewCompound().Put("block_state", int32(stone))), 3, geom.Vec3{}, 0, true, []int32{c.id}))
			must(core.WorldEffect(0, geom.BlockPos{X: 1}, 2001, 5, []int32{c.id, 999}))
			r.wantErr("a message to nobody", core.PlayerMessage(999, hi, false), ErrGone)
			r.wantErr("a block that does not exist", core.PlayerFakeBlocks(c.id, []BlockSet{{S: 65000}}), ErrArgument)
			r.wantErr("particles with broken options", core.WorldParticle(Loc{X: 1}, 0, []byte{1, 2, 3}, 3, geom.Vec3{}, 0, true, nil), ErrArgument)
		})
		r.ticks(2)
		if m := last[*out.SystemChat](c); m.Text != bye || !m.ActionBar {
			t.Errorf("chat %+v", m)
		}
		if m := last[*out.Title](c); *m.Title != hi || m.Subtitle != nil || m.In != 1 || m.Stay != 2 || m.Out != 3 || !m.Times {
			t.Errorf("title %+v", m)
		}
		if m := last[*out.TabHeader](c); m.Header != hi || m.Footer != bye {
			t.Errorf("header %+v", m)
		}
		if m := last[*out.BlockChange](c); m.Pos != (geom.BlockPos{X: 1, Y: 2, Z: 3}) || m.State != stone {
			t.Errorf("block %+v", m)
		}
		if m := last[*out.SectionChange](c); m.X != 1 || len(m.Cells) != 2 {
			t.Errorf("section %+v", m)
		}
		if m := last[*out.PlayerInfo](c); *m.Entries[0].Shown != bye || m.Entries[0].Order != 4 {
			t.Errorf("list %+v", m)
		}
		if m := last[*out.Sound](c); m.Seed != 5 {
			t.Errorf("sound %+v", m)
		}
		if name, _ := last[*out.Particles](c).Options.(*nbt.Compound).Compound("block_state"); name.Len() != 2 {
			t.Errorf("options of the particles: %s", nbt.Format(last[*out.Particles](c).Options))
		}
		for _, n := range []int{count[*out.WorldEvent](c), count[*out.Payload](c), count[*out.StopSound](c), count[*out.SpawnPoint](c), count[*out.Border](c)} {
			if n != 1 {
				t.Errorf("a message came %d times", n)
			}
		}
		c.forget()
		ask(func(core Core) {
			must(core.WorldSound(Loc{X: 8, Z: 8}, "block.chest.open", 1, 1, 1, 6, nil))
			must(core.WorldSound(Loc{X: 500, Z: 8}, "a:b", 1, 1, 1, 7, nil))
			must(core.PlayerBorder(c.id, nil))
			must(core.PlayerTitle(c.id, nil, nil, 0, 0, 0, true))
		})
		r.ticks(2)
		if m := last[*out.Sound](c); m.Name != "minecraft:block.chest.open" {
			t.Errorf("the short name of a sound became %q", m.Name)
		}
		if n := count[*out.Sound](c); n != 1 || last[*out.Border](c).From != 100 || !last[*out.Title](c).Reset {
			t.Errorf("%d sounds, border %+v", n, last[*out.Border](c))
		}
	})
}

func TestBars(t *testing.T) {
	eachVoice(t, func(t *testing.T, r *rig, c *client, ask func(func(Core))) {
		const seen = 1 << BarFlagVisible
		id := [16]byte{7}
		var ops []uint8
		ask(func(core Core) {
			for _, err := range []error{
				core.BarCreate(id, text.Plain("boss"), 1, 2, seen|1<<BarFlagFog),
				core.BarViewers(id, []int32{c.id, 999}, nil),
				core.BarUpdate(id, 1<<BarPartValue|1<<BarPartTitle, text.Plain("weaker"), 0.5, 0, 0, 0),
				core.BarUpdate(id, 1<<BarPartFlags, text.Text{}, 0, 0, 0, 0),
				core.BarUpdate(id, 1<<BarPartValue, text.Text{}, 0.25, 0, 0, 0),
				core.BarUpdate(id, 1<<BarPartFlags, text.Text{}, 0, 0, 0, seen),
				core.BarViewers(id, nil, []int32{c.id}),
				core.BarViewers(id, []int32{c.id}, nil),
				core.BarFree(id), core.BarFree(id),
			} {
				if err != nil {
					t.Error(err)
				}
			}
			r.wantErr("a bar that is gone", core.BarUpdate(id, 0, text.Text{}, 0, 0, 0, 0), ErrGone)
		})
		r.ticks(1)
		for _, m := range c.read() {
			if b, ok := m.(*out.BossBar); ok {
				ops = append(ops, b.Op)
				if b.Flags&seen != 0 {
					t.Errorf("a flag of ours reaches the client: %+v", b)
				}
			}
		}
		if want := []uint8{barAdd, barTitle, barProgress, barRemove, barAdd, barRemove, barAdd, barRemove}; !slices.Equal(ops, want) {
			t.Errorf("operations %v, want %v", ops, want)
		}
	})
}

// TestBarsKeepTheirOrder changes a bar from a plugin thread that the server thread has shown in the same tick. Whatever plugin
// threads send goes out before the messages that wait for the end of the tick.
func TestBarsKeepTheirOrder(t *testing.T) {
	r := newRig(t)
	id := [16]byte{7}
	bars := func(c *client) (ops []uint8) {
		for _, m := range c.read() {
			if b, ok := m.(*out.BossBar); ok {
				ops = append(ops, b.Op)
			}
		}
		return ops
	}
	r.host.On(event.KindPlayerJoin, func(e event.Event) {
		p, core := e.(*event.PlayerJoin).P, r.api.Core()
		_ = core.BarCreate(id, text.Plain("boss"), 0, 0, 1<<BarFlagVisible)
		_ = core.BarViewers(id, []int32{p}, nil)
		_ = r.api.Async().BarUpdate(id, 1<<BarPartValue, text.Text{}, 0.5, 0, 0, 0)
		if n := r.sessions.Of(entity.ID(p)).Link().(*fake.Link).Injected.Load(); n != 0 {
			t.Error("a bar overtakes the login")
		}
	})
	c := r.join("Steve")
	r.until("the bar", func() bool { return slices.Equal(bars(c), []uint8{barAdd}) })
	if last[*out.BossBar](c).Value != 0.5 {
		t.Error("the bar comes with an old value")
	}
	r.do(func() {
		before := c.link.Injected.Load()
		_ = r.api.Core().BarViewers(id, nil, []int32{c.id})
		_ = r.api.Core().BarViewers(id, []int32{c.id}, nil)
		_ = r.api.Async().BarUpdate(id, 1<<BarPartValue, text.Text{}, 0.7, 0, 0, 0)
		if n := c.link.Injected.Load() - before; n != 3 {
			t.Errorf("only %d of 3 messages take the same way", n)
		}
	})
}

func TestBarsForgetPlayers(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		_ = core.BarCreate([16]byte{1}, text.Plain("a"), 0, 0, 0)
		_ = core.BarViewers([16]byte{1}, []int32{c.id}, nil)
		_ = core.PlayerKick(c.id, text.Plain("bye"))
	})
	r.leaves(c)
	r.do(func() {
		if n := len(r.api.bars.list[[16]byte{1}].viewers); n != 0 {
			t.Errorf("%d viewers after everybody left", n)
		}
	})
}

func TestWhatOnlyClientsSee(t *testing.T) {
	eachVoice(t, func(t *testing.T, r *rig, c *client, ask func(func(Core))) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Error(err)
			}
		}
		pack, prompt, at := [16]byte{1}, text.Plain("please"), geom.BlockPos{X: 1, Y: 2, Z: 3}
		ask(func(core Core) {
			must(core.PlayerPack(c.id, pack, "https://a.b/p.zip", strings.Repeat("a", 40), true, &prompt))
			must(core.PlayerCrack(c.id, 5, at, 7))
			must(core.PlayerFakeGear(c.id, 9, []uint8{0, 5}, []item.Stack{r.stones(1), {}}))
			must(core.PlayerFakeHealth(c.id, 3, 4, 5))
			must(core.PlayerFakeLevel(c.id, 0.5, 6))
			must(core.PlayerStatus(c.id, 9, 35))
			must(core.PlayerGameEvent(c.id, 10, 1))
			r.wantErr("a hash that is too long", core.PlayerPack(c.id, pack, "x", strings.Repeat("a", 41), false, nil), ErrArgument)
			r.wantErr("a slot without an item", core.PlayerFakeGear(c.id, 9, []uint8{0}, nil), ErrArgument)
			r.wantErr("a slot that does not exist", core.PlayerFakeGear(c.id, 9, []uint8{8}, make([]item.Stack, 1)), ErrArgument)
			r.wantErr("a block entity that does not exist", core.PlayerFakeTile(c.id, at, "a:b", nil), ErrArgument)
			r.wantErr("an effect that does not exist", core.PlayerFakeEffect(c.id, 9, 9999, 1, 1, 0), ErrArgument)
		})
		r.ticks(2)
		if m := last[*out.Pack](c); m.ID != pack || m.URL != "https://a.b/p.zip" || !m.Required || *m.Prompt != prompt {
			t.Errorf("resource pack %+v", m)
		}
		if m := last[*out.BreakProgress](c); m.Pos != at || m.Entity != 5 || m.Stage != 7 {
			t.Errorf("cracks %+v", m)
		}
		if m := last[*out.Equipment](c); m.ID != 9 || len(m.Slots) != 2 || m.Slots[1].Slot != 5 {
			t.Errorf("gear %+v", m)
		}
		if m := last[*out.Health](c); m.Health != 3 || m.Food != 4 || m.Saturation != 5 {
			t.Errorf("health %+v", m)
		}
		if m := last[*out.Experience](c); m.Bar != 0.5 || m.Level != 6 {
			t.Errorf("experience %+v", m)
		}
		if m := last[*out.EntityStatus](c); m.ID != 9 || m.Code.Number != 35 {
			t.Errorf("entity event %+v", m)
		}
	})
}

func TestTitleOfAnOpenWindow(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		r.wantErr("no window", core.ViewSetTitle(c.id, text.Plain("x")), ErrState)
		r.wantErr("no window", core.ViewSetNumber(c.id, 0, 1), ErrState)
		shop, _ := core.InvCreate(27, noMenu, text.Plain("Shop"))
		number, _ := core.ViewOpen(c.id, shop, text.Plain("Shop"))
		if err := core.ViewSetTitle(c.id, text.Plain("Page 2")); err != nil {
			t.Fatal(err)
		}
		if m := last[*out.OpenScreen](c); m.Container != number || m.Title != text.Plain("Page 2") {
			t.Errorf("the client opens %+v", m)
		}
		if m := last[*out.Contents](c); m.Container != number || len(m.Items) != 63 {
			t.Errorf("and sees %d items", len(m.Items))
		}
		if v, _ := core.ViewInfo(c.id); v.View != number || v.Top != shop || v.Title != text.Plain("Page 2") {
			t.Errorf("view %+v", v)
		}
		if err := core.ViewSetNumber(c.id, 2, 30); err != nil || last[*out.ContainerProperty](c).Value != 30 {
			t.Errorf("number: %v", err)
		}
	})
}
