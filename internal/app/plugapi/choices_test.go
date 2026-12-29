package plugapi

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestChoicesInWindows(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var heard []string
	note := func(format string, args ...any) { heard = append(heard, fmt.Sprintf(format, args...)) }
	hears := func(want ...string) {
		t.Helper()
		if !slices.Equal(heard, want) {
			t.Errorf("heard %q, want %q", heard, want)
		}
		heard = nil
	}
	r.host.On(event.KindWindowChoice, func(e event.Event) {
		x := e.(*event.WindowChoice)
		note("%s", x.Choice)
		x.Choice, x.Cancelled = "b:b", x.Choice == "a:a"
	})
	r.host.On(event.KindBeaconChoice, func(e event.Event) {
		x := e.(*event.BeaconChoice)
		note("%d and %d at %d", x.Primary, x.Secondary, x.Block.Y)
		x.Primary, x.Secondary, x.Uses = 3, 4, false
	})
	r.host.On(event.KindTradeDone, func(e event.Event) {
		x := e.(*event.TradeDone)
		note("%d for offer %d", x.ID, x.Index)
		x.Offer, x.Gives, x.Uses = r.offers(7), false, false
	})
	r.host.On(event.KindFurnaceExtract, func(e event.Event) {
		x := e.(*event.FurnaceExtract)
		note("%d stones for %d", x.It.Count, x.XP)
		x.XP = 9
	})
	r.host.On(event.KindAnvilWear, func(e event.Event) {
		x := e.(*event.AnvilWear)
		x.To, x.Cancelled = 5, x.S == 1
	})
	r.host.On(event.KindSlotChange, func(e event.Event) {
		x := e.(*event.SlotChange)
		note("slot %d has %d, not %d", x.Raw, x.Now.Count, x.Was.Count)
		x.Counts = false
	})
	r.do(func() {
		p, w := bodyOf(r.sessions.ByName("Steve")), r.screen(c).Window()
		windows, at := r.api.Windows(p), &container.Window{Station: container.Station{At: &geom.BlockPos{Y: 5}}}
		a, b := key.Key("a:a"), key.Key("c:c")
		if windows.Choosing(w, &a) || !windows.Choosing(w, &b) || b != "b:b" {
			t.Errorf("the wrong choices are allowed, the last is %s", b)
		}
		hears("a:a", "c:c")
		first, second, pays := registry.ID(1), registry.None, true
		if !windows.Tuning(at, &first, &second, &pays) || first != 3 || second != 4 || pays {
			t.Errorf("effects %d and %d", first, second)
		}
		hears("1 and -1 at 5")
		offers, _ := r.entities.ReadOffers(r.offers(2))
		deal := container.Deal{Trader: &container.Trader{ID: -12}, Index: 1, Offer: &offers[0], Gives: true, Uses: true}
		if !windows.Trading(w, &deal) || deal.Offer.First.Count != 7 || deal.Gives || deal.Uses {
			t.Errorf("deal %+v", deal)
		}
		hears("-12 for offer 1")
		points := int32(3)
		if windows.Emptying(at, r.stones(4), &points); points != 9 {
			t.Errorf("%d points", points)
		}
		hears("4 stones for 3")
		to := registry.State(2)
		if r.api.Worn(p, w, 1, &to) || !r.api.Worn(p, w, 3, &to) || to != 5 {
			t.Errorf("the anvil becomes %d", to)
		}
		if r.api.Feats().Carrying(p, 36, r.stones(1), r.stones(2)) {
			t.Error("it counts for advancements")
		}
		hears("slot 36 has 2, not 1")
	})
}

// A change that the open window does not show comes when it does.
func TestChangesOfWhatPlayersCarry(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.withProgress()
	var heard []string
	r.host.On(event.KindSlotChange, func(e event.Event) {
		x := e.(*event.SlotChange)
		heard = append(heard, fmt.Sprintf("%d: %d to %d", x.Raw, x.Was.Count, x.Now.Count))
	})
	r.do(func() {
		s, body, screen := r.api.game.Progress, r.sessions.ByName("Steve").Body().Logic.(*entities.Player), r.screen(c)
		s.Load(body, nil)
		s.Join(body, screen)
		tick := uint64(0)
		look := func(want ...string) {
			t.Helper()
			heard, tick = nil, tick+1
			if s.Turn(body, tick); !slices.Equal(heard, want) {
				t.Errorf("heard %q, want %q", heard, want)
			}
		}
		look()
		screen.Inv.Set(0, r.stones(3))
		look("36: 0 to 3")
		look()
		screen.Inv.Set(39, r.stones(1))
		look("5: 0 to 1")
		core := r.api.Core()
		chest, _ := core.InvCreate(9, int32(r.items.ID("minecraft:menu", "minecraft:generic_9x1")), text.Plain(""))
		if n, err := core.ViewOpen(c.id, chest, text.Plain("")); n < 0 || err != nil {
			t.Fatal(n, err)
		}
		screen.Inv.Set(39, r.stones(2))
		screen.Inv.Set(9, r.stones(4))
		look("9: 0 to 4")
		look()
		_ = core.ViewClose(c.id, "PLUGIN")
		look("5: 1 to 2")
		look()
	})
}
