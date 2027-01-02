package session

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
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
		if packets != 3 || len(added) != len(want) || len(latencies) < len(want) { // in a later tick a group may have had its turn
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

// Every client ends up with the lines that somebody would get who asks about one player after the other, and hears their pings in time,
// whoever comes, leaves, changes or is hidden.
func TestListsOfClients(t *testing.T) {
	type line struct {
		out.InfoEntry
		heard, told uint64 // the ticks in which the ping came with something else or alone
	}
	type page struct {
		*client
		lines map[[16]byte]*line
	}
	random := rand.New(rand.NewPCG(5, 6))
	r := newRig(t, func(o *Options) { o.Settings.Max, o.Settings.View = 1000, 2 })
	somebody := func() *Player { return r.players[random.IntN(len(r.players))] }
	r.plugin.joined = func(p *Player, _ *text.Text) {
		if random.IntN(4) == 0 {
			p.Hide(somebody().Body())
		}
		if random.IntN(4) == 0 {
			somebody().Hide(p.Body())
		}
	}
	var pages []*page
	read := func(c *page) {
		c.Helper()
		for _, m := range c.read() {
			switch m := m.(type) {
			case *out.PlayerInfoRemove:
				for _, id := range m.IDs {
					delete(c.lines, id)
				}
			case *out.PlayerInfo:
				for _, e := range m.Entries {
					l := c.lines[e.ID]
					if l == nil {
						if m.Mask&tabAdd == 0 {
							c.Fatalf("%s hears of somebody who is not on the list", c.Login())
						}
						l = &line{InfoEntry: out.InfoEntry{ID: e.ID, Name: e.Name, Properties: e.Properties}}
						c.lines[e.ID] = l
					}
					for part, take := range map[uint8]func(){
						tabSession: func() { l.Session = e.Session }, tabMode: func() { l.Mode = e.Mode }, tabListed: func() { l.Listed = e.Listed },
						tabLatency: func() { l.Latency, l.heard = e.Latency, r.tick.Number }, tabName: func() { l.Shown = e.Shown },
						tabOrder: func() { l.Order = e.Order }, tabHat: func() { l.Hat = e.Hat },
					} {
						if m.Mask&part != 0 {
							take()
						}
					}
					if m.Mask == tabLatency {
						l.told = r.tick.Number
					}
				}
			}
		}
	}
	check := func(c *page) {
		c.Helper()
		n := 0
		for _, p := range r.players {
			if !p.listedFor(c.Player) {
				continue
			}
			n++
			got, want := c.lines[p.profile.ID], p.entry(0)
			if got == nil {
				c.Fatalf("%s misses %s", c.Login(), p.Login())
			}
			if got.told == r.tick.Number && got.Latency != want.Latency {
				c.Fatalf("%s hears %d for the ping %d of %s", c.Login(), got.Latency, want.Latency, p.Login())
			}
			if r.tick.Number-got.heard > 2*latencyEvery {
				c.Fatalf("%s has not heard the ping of %s for %d ticks", c.Login(), p.Login(), r.tick.Number-got.heard)
			}
			if want.Latency = got.Latency; !reflect.DeepEqual(got.InfoEntry, want) {
				c.Fatalf("%s has %+v, want %+v", c.Login(), got.InfoEntry, want)
			}
		}
		if n != len(c.lines) {
			c.Fatalf("%s has %d lines, want %d", c.Login(), len(c.lines), n)
		}
	}
	ticks, most, names := 3000, 3*tabGroupSize, 0
	if raceEnabled || testing.Short() {
		ticks = 1300
	}
	for i, want := 0, most; i < ticks; i++ {
		if i%300 == 0 {
			want = 2 + random.IntN(most)
		}
		r.time.Add(int64(time.Millisecond))
		if random.IntN(4) == 0 && len(r.players) != want {
			if len(r.players) < want {
				a := r.attempt(fmt.Sprint("P", names))
				names++
				r.admit(a)
				c, err := r.connect(context.Background(), a, in.Settings{ViewDistance: 2, SkinParts: uint8(random.Uint32())})
				if err != nil {
					t.Fatal(err)
				}
				pages = append(pages, &page{c, map[[16]byte]*line{}})
			} else {
				somebody().Kick(text.Plain("bye"))
			}
		}
		for _, c := range pages { // it may have taken a few ticks
			read(c)
		}
		for range len(r.players) / 8 {
			p := somebody()
			switch random.IntN(20) {
			case 0:
				p.Hide(somebody().Body())
			case 1, 2:
				for id := range p.viewer.Hidden() {
					if other := r.byID[id]; other != nil {
						p.Show(other.Body())
						break
					}
				}
			case 3:
				p.SetTabName(&text.Text{Value: fmt.Sprint(i)})
			case 4:
				p.SetTabOrder(random.Int32N(5))
			case 5:
				p.SetMode(uint8(random.IntN(4)))
			case 6:
				p.SetProfile(fmt.Sprint("N", i), []out.Property{{Name: "textures", Value: fmt.Sprint(i)}})
			case 7:
				p.Push(in.Settings{ViewDistance: 2, SkinParts: uint8(random.Uint32())})
			case 8:
				p.proof.session, p.proof.expired = &signed.Session{ID: [16]byte{byte(i)}, Expires: 1 << 62}, false
				p.tabChanged(tabSession)
			default:
				p.measure(random.Int64N(r.time.Load()/int64(time.Millisecond) + 1))
			}
		}
		r.step()
		pages = slices.DeleteFunc(pages, func(c *page) bool { return c.Gone() })
		for _, c := range pages {
			read(c)
			check(c)
		}
	}
}

// Whenever somebody joins, everybody knows the ping within a round, also when the newcomer is the first of a group.
func TestPingsOfNewcomers(t *testing.T) {
	for _, others := range []int{0, 5, tabGroupSize - 1, 2*tabGroupSize - 1} {
		for _, phase := range []uint64{0, 1, 150, 299, 300, 301, 450, latencyEvery - 1} {
			r := newRig(t, nil)
			c := r.ready("Reader")
			r.now = 0
			join := func(name string) *Player {
				p := &Player{s: r.Service, profile: profile(name)}
				p.tab.ready = true
				r.players = append(r.players, p)
				r.enlist(p)
				return p
			}
			for i := range others {
				join(fmt.Sprint("Guest", i))
			}
			for ; r.now < phase; r.now++ {
				r.sendPings()
			}
			p := join("Late")
			p.latency.Store(77)
			p.tab.group.Load().moved.Store(true)
			c.read()
			for heard := false; !heard; r.now++ {
				if r.now > phase+latencyEvery {
					t.Fatalf("nobody has heard the ping of somebody who came at %d as number %d", phase, others+2)
				}
				r.sendPings()
				c.viewer.CatchUp()
				for _, m := range pick[*out.PlayerInfo](c.read()) {
					heard = heard || slices.ContainsFunc(m.Entries, func(e out.InfoEntry) bool { return e.ID == p.profile.ID && e.Latency == 77 })
				}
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
