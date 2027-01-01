package session

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestPlayerListBatches(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 3 * tabBatchSize })
	first := r.ready("First")
	for i := 1; i < 2*tabBatchSize; i++ {
		r.join(fmt.Sprint("Guest", i))
	}
	left, right := first.tab.batch, r.players[tabBatchSize].tab.batch
	if left == nil || right == nil || left == right {
		t.Fatal("two full batches were not cached independently")
	}
	// A cached add can have the old latency. The following update must be fresh.
	first.latency.Store(123)
	check := func(name string, hidden *Player) []out.InfoEntry {
		t.Helper()
		r.plugin.joined = func(p *Player, _ *text.Text) {
			if hidden != nil {
				p.Hide(hidden.Body())
			}
		}
		c := r.join(name)
		var want, added, latencies []out.InfoEntry
		for _, p := range r.players {
			if p != hidden {
				want = append(want, out.InfoEntry{ID: p.profile.ID, Latency: p.latency.Load()})
			}
		}
		var packets int
		for _, m := range pick[*out.PlayerInfo](c.read()) {
			switch m.Mask {
			case tabAll:
				if len(m.Entries) == 0 || len(m.Entries) > tabBatchSize || len(latencies) > 0 {
					t.Fatalf("misplaced batch of %d for %s", len(m.Entries), name)
				}
				packets++
				added = append(added, m.Entries...)
			case tabLatency:
				latencies = append(latencies, m.Entries...)
			}
		}
		if packets != 3 || len(added) != len(want) || len(latencies) != len(want) {
			t.Fatalf("%s got %d batches, %d entries and %d latencies for %d players", name, packets, len(added), len(latencies), len(want))
		}
		for i, w := range want {
			if added[i].ID != w.ID || !added[i].Listed || latencies[i].ID != w.ID || latencies[i].Latency != w.Latency {
				t.Fatalf("%s has the wrong player or latency at %d", name, i)
			}
		}
		return added
	}
	check("Private", first.Player)
	check("Public", nil)
	if first.tab.batch != left || left.frame == nil || r.players[tabBatchSize].tab.batch != right {
		t.Fatal("a filtered list replaced a public batch")
	}
	frame := left.frame
	frame.Retain(1)
	defer frame.Release()
	first.SetTabOrder(7)
	if left.frame != nil || frame.Refs.Load() != 1 || right.frame == nil {
		t.Fatal("changing one player must release just its own batch")
	}
	shown := text.Plain("Alias")
	skin := []out.Property{{Name: "textures", Value: "skin"}}
	first.SetTabName(&shown)
	first.SetProfile("Changed", skin)
	first.SetMode(creative)
	if e := check("Later", nil)[0]; e.Name != "Changed" || e.Order != 7 || e.Mode != creative || e.Shown != &shown || !slices.Equal(e.Properties, skin) {
		t.Fatalf("stale entry %+v", e)
	}
	first.Kick(text.Plain("bye"))
	check("Shifted", nil)
	if right.frame != nil {
		t.Fatal("a shifted batch was retained")
	}
}

func TestPlayerListSessionExpiry(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Reader")
	for i := 1; i < tabBatchSize; i++ {
		p := &Player{s: r.Service, profile: profile(fmt.Sprint(i))}
		p.tab.ready = true
		r.players = append(r.players, p)
	}
	r.players[1].proof.session = &signed.Session{Expires: 100}
	r.players[2].proof.session = &signed.Session{Expires: 200}
	for _, now := range []int64{99, 100, 101, 201} {
		c.sendList(now)
		list := pick[*out.PlayerInfo](c.read())
		if len(list) != 1 || len(list[0].Entries) != tabBatchSize {
			t.Fatal("incomplete list")
		}
		for i := 1; i <= 2; i++ {
			if (list[0].Entries[i].Session != nil) != (now <= int64(i*100)) {
				t.Fatalf("wrong session for %d at %d", i, now)
			}
		}
	}
	c.dropBatch()
}

func TestPlayerListRejectsOneProfile(t *testing.T) {
	r := newRig(t, nil)
	r.join("A")
	r.join("Bad")
	r.tape.Refuse = func(m out.Message) error {
		if info, ok := m.(*out.PlayerInfo); ok && info.Mask == tabAll {
			for _, e := range info.Entries {
				if e.Name == "Bad" {
					return errors.New("bad profile")
				}
			}
		}
		return nil
	}
	var got []string
	for _, m := range pick[*out.PlayerInfo](r.join("C").read()) {
		if m.Mask == tabAll {
			for _, e := range m.Entries {
				got = append(got, e.Name)
			}
		}
	}
	if !slices.Equal(got, []string{"A", "C"}) {
		t.Fatalf("got %v", got)
	}
}
