package progress

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// drawing makes files from words like "a<r", which is a below r. "!" is finished, "?" hidden, "-" not drawn, "+" has the criteria x and y.
func drawing(words string) (files map[string]string, finished []key.Key) {
	files = map[string]string{}
	plain := strings.NewReplacer("?", "", "!", "", "-", "", "+", "")
	for w := range strings.FieldsSeq(words) {
		name, parent, _ := strings.Cut(plain.Replace(w), "<")
		criteria, more := `"x":{"trigger":"minecraft:impossible"}`, ""
		if strings.Contains(w, "+") {
			criteria += `,"y":{"trigger":"minecraft:impossible"}`
		}
		if parent != "" {
			more += `,"parent":"a:` + parent + `"`
		}
		if !strings.Contains(w, "-") {
			more += fmt.Sprintf(`,"display":{"title":"t","description":"d","icon":{"id":"stone"},"hidden":%t}`, strings.Contains(w, "?"))
		}
		files["data/a/advancement/"+name+".json"] = `{"criteria":{` + criteria + `}` + more + `}`
		if strings.Contains(w, "!") {
			finished = append(finished, key.Key("a:"+name))
		}
	}
	return files, finished
}

// put sets a criterion the way granting does, at 0 to take it back.
func (st *state) put(a *advancement, criterion int, at int64, quiet bool) {
	st.met[a.first+criterion] = at
	st.done[a.slot] = !slices.ContainsFunc(a.needs, func(group []int) bool {
		return !slices.ContainsFunc(group, func(i int) bool { return st.met[a.first+i] != 0 })
	})
	st.changed(a, quiet)
}

// short writes a message like "reset toasts +r -a r(x y?)", with a mark behind criteria that are not met.
func short(m *out.Advancements) string {
	var words []string
	add := func(format string, args ...any) {
		words = append(words, strings.ReplaceAll(fmt.Sprintf(format, args...), "a:", ""))
	}
	if m.Reset {
		add("reset")
	}
	if m.Toasts {
		add("toasts")
	}
	for _, a := range m.Added {
		add("+%s", a.Name)
	}
	for _, name := range m.Removed {
		add("-%s", name)
	}
	for _, p := range m.Progress {
		var list []string
		for _, c := range p.Criteria {
			if c.At == 0 {
				c.Name += "?"
			}
			list = append(list, c.Name)
		}
		add("%s(%s)", p.Name, strings.Join(list, " "))
	}
	return strings.Join(words, " ")
}

func TestVisible(t *testing.T) {
	for _, c := range []struct{ tree, want string }{
		{"r a<r b<a", ""},
		{"r! a<r b<a c<b d<r", "r a b d"},
		{"r a<r b!<a c<b d<c e<d f<r g<a", "r a b c d"}, // all above it, two below it, nothing beside it
		{"r! a?<r b<a c<r", "r c"},
		{"r! a<r b?<a c<b", "r a"},
		{"r! a?<r b!<a c<b", "r a b c"}, // the client does not draw a, but b hangs on it
		{"r! a?!<r b<a", "r a b"},
		{"r? a<r", ""},
		{"r?! a<r", "r a"},
		{"r? a!<r b<r", "r a"},
		{"r! a-<r b<a", "r"},
		{"r a-!<r", "r a"}, // clients also hear of finished ones that they do not draw
		{"r! a-!<r b<a c<b", "r a b c"},
		{"r a-<r b-<a c!<b", "r a b c"},
		{"r! a-<r b-!<a", "r a b"},
		{"r a<r b-!<a c<r", "r a b"},
		{"r-! a-!<r", "r a"},
		{"r- a<r b!<a", "r a b"}, // no tab, but it pops up
	} {
		files, finished := drawing(c.tree)
		s := newScene(t, files, nil)
		p := s.join("Alice", nil)
		st := s.players[p.ID]
		for _, name := range finished {
			st.put(s.tree.byName[name], 0, 1, false)
		}
		s.showAdvancements(st)
		var got []string
		for _, a := range taken[*out.Advancements](p)[0].Added {
			got = append(got, string(a.Name[2:]))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: sees %v, want %s", c.tree, got, c.want)
		}
	}
}

// One scene from the first message to the last. Every step is what happens within one tick.
func TestMessages(t *testing.T) {
	type change struct {
		name  string
		met   string // of the criteria x and y
		quiet bool
	}
	files, _ := drawing("r a+<r b<a c<b d<c other z-")
	s := newScene(t, files, nil)
	p := s.join("Alice", nil)
	st := s.players[p.ID]
	for i, c := range []struct {
		changes []change
		want    string
	}{
		{[]change{{"r", "x", false}}, "reset toasts +r +a +b r(x) a(x? y?) b(x?)"},
		{nil, ""},
		{[]change{{"a", "x", false}}, "toasts a(x y?)"},
		{[]change{{"a", "xy", false}, {"b", "x", true}}, "+c +d a(x y) b(x) c(x?) d(x?)"}, // a quiet one also silences those before it
		{[]change{{"a", "xy", true}, {"b", "x", false}}, "a(x y), toasts b(x)"},
		{[]change{{"c", "x", true}, {"c", "", true}, {"c", "x", false}}, "toasts c(x)"}, // the last one counts
		{[]change{{"c", "", true}}, "c(x?)"},
		{[]change{{"b", "", true}}, "-d b(x?)"}, // c is two below a
		{[]change{{"a", "x", true}}, "-c a(x y?)"},
		{[]change{{"d", "x", false}}, "toasts +c +d c(x?) d(x)"},
		{[]change{{"d", "", true}, {"z", "x", false}}, "+z -c -d, toasts z(x)"},
		{[]change{{"d", "x", false}, {"d", "", true}}, ""}, // both within a tick, and never seen
		{[]change{{"other", "x", true}, {"r", "", true}}, "+other -r -a -b other(x)"},
		{[]change{{"a", "", true}}, ""},
		{[]change{{"r", "x", false}}, "toasts +r +a +b r(x) a(x? y?) b(x?)"},
	} {
		for _, x := range c.changes {
			a := s.tree.byName[key.Key("a:"+x.name)]
			for at := range a.criteria {
				var when int64
				if strings.Contains(x.met, a.criteria[at].name) {
					when = 5
				}
				st.put(a, at, when, x.quiet)
			}
		}
		s.turns(1, p)
		var got []string
		for _, m := range taken[*out.Advancements](p) {
			got = append(got, short(m))
		}
		if text := strings.Join(got, ", "); text != c.want {
			t.Errorf("step %d: got %q, want %q", i, text, c.want)
		}
	}
	if n := testing.AllocsPerRun(100, func() { s.showAdvancements(st) }); n != 0 {
		t.Errorf("%v allocations without a change", n)
	}
}

func TestNothingDone(t *testing.T) {
	files, _ := drawing("r a<r")
	for _, disabled := range [][]string{nil, {"*"}} {
		s := newScene(t, files, func(e *Env) { e.Disabled = disabled })
		p := s.join("Alice", nil)
		s.turns(2, p)
		if got := taken[*out.Advancements](p); len(got) != 1 || short(got[0]) != "reset toasts" {
			t.Errorf("without %v: %v", disabled, got)
		}
		if n := len(s.Advancements()); (n == 0) != (disabled != nil) {
			t.Errorf("without %v: %d advancements", disabled, n)
		}
	}
}

// Clients show tabs in the order in which they come. An advancement is as old as its last group.
func TestOrderOfTabs(t *testing.T) {
	files, _ := drawing("a+ b c d<c e-<b")
	s := newScene(t, files, nil)
	p := s.join("Alice", nil)
	st, of := s.players[p.ID], s.tree.byName
	st.put(of["a:e"], 0, 1, true)
	st.put(of["a:a"], 0, 9, true)
	st.put(of["a:a"], 1, 2, true)
	st.put(of["a:b"], 0, 7, true)
	st.put(of["a:c"], 0, 8, true)
	st.put(of["a:d"], 0, 5, true)
	st.view.changes = nil // as if all of it was saved before
	s.turns(1, p)
	if got, want := short(taken[*out.Advancements](p)[0]), "reset toasts +c +d +b +e +a c(x) d(x) b(x) e(x) a(x y)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTabWithNewData(t *testing.T) {
	files, _ := drawing("r")
	s := newScene(t, files, nil)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:r", "", false)
	for i := range 2 { // new data make the client forget which one is open
		s.turns(1, p)
		for click, want := range []int{1, 0} {
			s.Tab(p.Player, in.AdvancementTab{Tab: "a:r"})
			if got := taken[*out.AdvancementTab](p); len(got) != want {
				t.Errorf("round %d, click %d: %d answers, want %d", i, click, len(got), want)
			}
		}
		s.Prepare(s.env.Items, s.env.Loot)()
	}
}

func TestTab(t *testing.T) {
	files, finished := drawing("r! a<r other! unseen undrawn- below!<undrawn")
	s := newScene(t, files, nil)
	p := s.join("Alice", nil)
	open := func(tab key.Key) (got []key.Key) {
		s.Tab(p.Player, in.AdvancementTab{Tab: tab})
		for _, m := range taken[*out.AdvancementTab](p) {
			got = append(got, m.Tab)
		}
		return got
	}
	if got := open("a:r"); got != nil {
		t.Errorf("before the first message: %v", got)
	}
	for _, name := range finished {
		s.players[p.ID].put(s.tree.byName[name], 0, 1, true)
	}
	s.turns(1, p)
	for _, c := range []struct {
		tab      key.Key
		answered bool
	}{
		{"a:r", true}, {"a:r", false}, {"", false}, {"a:r", false}, {"a:a", false}, {"a:unseen", false}, {"a:undrawn", false},
		{"a:nowhere", false}, {"a:other", true}, {"a:r", true},
	} {
		if got := open(c.tab); len(got) > 1 || slices.Contains(got, c.tab) != c.answered {
			t.Errorf("%q: got %v, want an answer: %v", c.tab, got, c.answered)
		}
	}
	s.Service.Leave(p.Player)
	if got := open("a:other"); got != nil {
		t.Errorf("after leaving: %v", got)
	}
}

// viewer is a client that takes nothing for granted.
type viewer struct {
	t        testing.TB
	known    map[key.Key]*out.Advancement
	progress map[key.Key][]out.Criterion
	popped   []key.Key
	heard    func(out.Message)
}

func (v *viewer) Send(message out.Message) {
	m := message.(*out.Advancements)
	if v.heard != nil {
		v.heard(m)
	}
	if m.Reset {
		v.known, v.progress = map[key.Key]*out.Advancement{}, map[key.Key][]out.Criterion{}
	} else if len(m.Added)+len(m.Removed)+len(m.Progress) == 0 {
		v.t.Error("an empty message")
	}
	for _, name := range m.Removed {
		if v.known[name] == nil {
			v.t.Errorf("%s was not known", name)
		}
		delete(v.known, name)
		delete(v.progress, name)
	}
	for _, a := range m.Added {
		if v.known[a.Name] != nil || a.Parent != "" && v.known[a.Parent] == nil {
			v.t.Errorf("%s twice or before %s", a.Name, a.Parent)
		}
		v.known[a.Name] = a
	}
	for _, p := range m.Progress {
		a := v.known[p.Name]
		if a == nil {
			v.t.Errorf("progress of %s, which is not known", p.Name)
			continue
		}
		v.progress[p.Name] = p.Criteria
		done := !slices.ContainsFunc(a.Requirements, func(group []string) bool {
			return !slices.ContainsFunc(p.Criteria, func(c out.Criterion) bool { return c.At != 0 && slices.Contains(group, c.Name) })
		})
		if m.Toasts && !m.Reset && done && a.Display != nil && a.Display.Toast {
			v.popped = append(v.popped, p.Name)
		}
	}
}

// follow changes random criteria for some ticks and compares what the client knows with what it should.
func follow(t testing.TB, tr *tree, rnd *rand.Rand, ticks int, heard func(out.Message)) {
	v := &viewer{t: t, heard: heard}
	s := &Service{tree: tr, players: map[entity.ID]*state{}}
	st := &state{p: &entities.Player{Client: v}, met: make([]int64, len(tr.criteria)), done: make([]bool, tr.slots)}
	some := slices.DeleteFunc(slices.Clone(tr.all), func(a *advancement) bool { // few of the many recipes
		return a.index > 0 && a.root().Display == nil && rnd.IntN(20) > 0
	})
	for tick := range ticks {
		var want []key.Key
		for range rnd.IntN(4) {
			a, quiet, at := some[rnd.IntN(len(some))], rnd.IntN(2) == 0, int64(rnd.IntN(3)*(tick+1))
			for i := range a.criteria {
				if rnd.IntN(4) > 0 {
					st.put(a, i, at, quiet)
				}
			}
		}
		for a, when := range st.view.changes {
			if when > st.view.quiet && tick > 0 && st.done[a.slot] && a.Display != nil && a.Display.Toast {
				want = append(want, a.Name)
			}
		}
		s.showAdvancements(st)
		slices.Sort(want)
		if slices.Sort(v.popped); !slices.Equal(v.popped, want) {
			t.Fatalf("%v popped up, want %v", v.popped, want)
		}
		v.popped = nil
		var seen func(a *advancement) bool
		below := func(a *advancement) bool { // it or something below is done
			return slices.Contains(st.done[a.index:a.end], true)
		}
		seen = func(a *advancement) bool {
			if a.Display == nil {
				return st.done[a.slot] || slices.ContainsFunc(a.children, seen)
			}
			p := a.parent
			return below(a) || !a.Display.Hidden && p != nil && (st.done[p.slot] ||
				p.Display != nil && !p.Display.Hidden && p.parent != nil && st.done[p.parent.slot])
		}
		for _, a := range tr.all {
			if known := v.known[a.Name] != nil; known != seen(a) {
				t.Fatalf("%s: the client knows it: %v", a.Name, known)
			} else if !known {
				continue
			}
			if len(v.progress[a.Name]) != len(a.criteria) {
				t.Fatalf("%s: progress %v", a.Name, v.progress[a.Name])
			}
			for i, c := range v.progress[a.Name] {
				if c.Name != a.criteria[i].name || c.At != st.met[a.first+i] {
					t.Fatalf("%s: progress %v", a.Name, v.progress[a.Name])
				}
			}
		}
	}
}

func TestClient(t *testing.T) {
	rnd := rand.New(rand.NewPCG(5, 6))
	for range 50 {
		var words []string
		for i := range 1 + rnd.IntN(30) {
			w := fmt.Sprintf("n%02d", i)
			if i > 0 && rnd.IntN(10) > 0 {
				w += fmt.Sprintf("<n%02d", rnd.IntN(i))
			}
			for _, mark := range []string{"?", "-", "+"} {
				if rnd.IntN(5) == 0 {
					w += mark
				}
			}
			words = append(words, w)
		}
		files, _ := drawing(strings.Join(words, " "))
		r := newReader(t, testData(files))
		tr, err := r.tree(nil)
		if err != nil {
			t.Fatal(err)
		}
		if follow(t, tr, rnd, 40, nil); t.Failed() {
			t.Fatal(words)
		}
	}
}

// The same with the vanilla files, and every message fits the layout of its version.
func TestPackClient(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		check, r := inspector(t, d), newReader(t, d)
		tr, err := r.tree(nil)
		if err != nil {
			t.Fatal(err)
		}
		follow(t, tr, rand.New(rand.NewPCG(7, 8)), 200, check)

		all := &viewer{t: t, heard: check}
		s, st := &Service{tree: tr}, &state{p: &entities.Player{Client: all}, met: make([]int64, len(tr.criteria)), done: make([]bool, tr.slots)}
		for _, a := range tr.all {
			for i := range a.criteria {
				st.put(a, i, int64(a.index+1), true)
			}
		}
		if s.showAdvancements(st); len(all.known) != len(tr.all) || len(all.progress) != len(tr.all) {
			t.Errorf("%d advancements and %d with progress, want %d", len(all.known), len(all.progress), len(tr.all))
		}
	})
}
