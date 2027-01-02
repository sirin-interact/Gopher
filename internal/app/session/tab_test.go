package session

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestPlayerListBatches(t *testing.T) {
	r := newRig(t, func(o *Options) { o.Settings.Max = 3 * tabGroupSize })
	first := r.ready("First")
	for i := 1; i < 2*tabGroupSize; i++ {
		r.join(fmt.Sprint("Guest", i))
	}
	left, right := first.tab.group.Load(), r.players[tabGroupSize].tab.group.Load()
	if left == right || left.lines == nil || right.lines == nil {
		t.Fatal("two full groups were not cached independently")
	}
	public, others := left.lines, right.lines
	// A cached line can have the old latency. The following update must be fresh.
	r.time.Store(int64(time.Second))
	first.measure(877)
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
				if len(m.Entries) == 0 || len(m.Entries) > tabGroupSize || len(latencies) > 0 {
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
	if left.lines != public || right.lines != others {
		t.Fatal("a filtered list replaced a public one")
	}
	public.Retain(1)
	defer public.Release()
	first.SetTabOrder(7)
	if left.lines != nil || public.Refs.Load() != 1 || right.lines != others {
		t.Fatal("changing one player must release just the lines of its own group")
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
	check("Last", nil)
	if right.lines != others {
		t.Fatal("somebody who leaves must not concern the other groups")
	}
}

// Whoever comes, leaves and changes, newcomers get the whole list in its order, and everybody hears of every ping once in a round.
func TestPlayerListInPieces(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Reader")
	random := rand.New(rand.NewPCG(1, 2))
	guests := 0
	join := func() {
		p := &Player{s: r.Service, profile: profile(fmt.Sprint("Guest", guests))}
		p.tab.ready = true
		guests++
		r.players = append(r.players, p)
		r.enlist(p)
	}
	leave := func(i int) {
		p := r.players[i]
		r.players = slices.Delete(r.players, i, i+1)
		r.delist(p)
	}
	read := func() []*out.PlayerInfo {
		c.viewer.CatchUp()
		return pick[*out.PlayerInfo](c.read())
	}
	for round, busy := range []bool{false, true, false, true, true, false} {
		for len(r.players) < 5*tabGroupSize+7 {
			join()
		}
		before := slices.Clone(r.players)
		heard := map[[16]byte]int{}
		for tick := range uint64(latencyEvery) {
			r.now = uint64(round*latencyEvery) + tick
			r.sendPings()
			told := 0
			for _, m := range read() {
				for _, e := range m.Entries {
					heard[e.ID]++
					told++
				}
			}
			if told > tabGroupSize {
				t.Fatalf("%d pings in one tick", told)
			}
			if !busy {
				continue
			}
			switch random.IntN(6) {
			case 0, 1:
				if len(r.players) > 3 {
					leave(1 + random.IntN(len(r.players)-1))
				}
			case 2:
				join()
			case 3:
				r.time.Add(int64(time.Minute))
				r.players[random.IntN(len(r.players))].measure(random.Int64N(int64(r.time.Load()) / int64(time.Millisecond)))
			}
			n := 0
			for i, g := range r.groups {
				if len(g.members) > tabGroupSize || i > 0 && len(g.members)+len(r.groups[i-1].members) <= tabGroupSize {
					t.Fatalf("a group of %d", len(g.members))
				}
				n += len(g.members)
			}
			c.sendList(0)
			var lines, pings []string
			for _, m := range read() {
				for _, e := range m.Entries {
					if m.Mask == tabAll {
						lines = append(lines, e.Name)
					} else {
						pings = append(pings, fmt.Sprint(e.ID, e.Latency))
					}
				}
			}
			if n != len(r.players) || len(lines) != n || len(pings) != n {
				t.Fatalf("%d in groups, %d lines and %d pings for %d players", n, len(lines), len(pings), len(r.players))
			}
			for i, p := range r.players {
				if lines[i] != p.Login() || pings[i] != fmt.Sprint(p.profile.ID, p.latency.Load()) {
					t.Fatalf("wrong line or ping at %d", i)
				}
			}
		}
		for _, p := range before {
			if n := heard[p.profile.ID]; n != 1 && (!busy || n == 0 && slices.Contains(r.players, p)) {
				t.Errorf("round %d told the ping of %s %d times", round, p.Login(), n)
			}
		}
	}
}

func TestPlayerListSessionExpiry(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Reader")
	for i := 1; i < tabGroupSize; i++ {
		p := &Player{s: r.Service, profile: profile(fmt.Sprint(i))}
		p.tab.ready = true
		r.players = append(r.players, p)
		r.enlist(p)
	}
	r.players[1].proof.session = &signed.Session{Expires: 100}
	r.players[2].proof.session = &signed.Session{Expires: 200}
	for _, now := range []int64{99, 100, 101, 201} {
		c.sendList(now)
		list := pick[*out.PlayerInfo](c.read())
		if len(list) != 2 || len(list[0].Entries) != tabGroupSize {
			t.Fatal("incomplete list")
		}
		for i := 1; i <= 2; i++ {
			if (list[0].Entries[i].Session != nil) != (now <= int64(i*100)) {
				t.Fatalf("wrong session for %d at %d", i, now)
			}
		}
	}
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
