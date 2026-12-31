package progress

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// goal is a file whose criteria nothing meets by itself. In a group, one of the names is enough. more is the rest of the file.
func goal(more string, groups ...string) string {
	criteria, needs := map[string]bool{}, make([]string, len(groups))
	for i, g := range groups {
		names := strings.Fields(g)
		for _, name := range names {
			criteria[name] = true
		}
		if len(names) > 0 {
			needs[i] = `"` + strings.Join(names, `","`) + `"`
		}
	}
	var list []string
	for name := range criteria {
		list = append(list, fmt.Sprintf(`%q:{"trigger":"a:%s"}`, name, name))
	}
	return `{"criteria":{` + strings.Join(list, ",") + `},"requirements":[[` + strings.Join(needs, "],[") + `]]` + more + `}`
}

const drawn = `,"display":{"title":"Title","description":"Description","icon":{"id":"stone"}}`

// umpire is a listener made of functions.
type umpire struct {
	librarian
	granting func(p *entities.Player, advancement key.Key, criterion string) bool
	done     func(p *entities.Player, advancement key.Key, message **text.Text)
	revoking func(p *entities.Player, advancement key.Key, criterion string) bool
	undone   func(p *entities.Player, advancement key.Key)
}

func (u *umpire) Revoking(p *entities.Player, advancement key.Key, criterion string) bool {
	return u.revoking == nil || u.revoking(p, advancement, criterion)
}

func (u *umpire) Undone(p *entities.Player, advancement key.Key) {
	if u.undone != nil {
		u.undone(p, advancement)
	}
}

func (u *umpire) Granting(p *entities.Player, advancement key.Key, criterion string) bool {
	return u.granting == nil || u.granting(p, advancement, criterion)
}

func (u *umpire) Done(p *entities.Player, advancement key.Key, message **text.Text) {
	if u.done != nil {
		u.done(p, advancement, message)
	}
}

func (u *umpire) sits(env *Env) { env.Listener = u }

// kick makes a player leave and returns what was saved.
func (s *scene) kick(p *person) *nbt.Compound {
	c := nbt.NewCompound()
	s.Write(p.Player, c)
	s.Service.Leave(p.Player)
	return c
}

// sound compares what is kept about a player with a fresh count.
func (s *scene) sound(p *person) {
	s.t.Helper()
	st := s.players[p.ID]
	open := map[*trigger]int{}
	for _, a := range s.tree.all {
		done := true
		for _, group := range a.needs {
			done = done && slices.ContainsFunc(group, func(i int) bool { return st.met[a.first+i] != 0 })
		}
		if st.done[a.slot] != done {
			s.t.Fatalf("%s is done: %v", a.Name, st.done[a.slot])
		}
		for i := range a.criteria {
			if c := &a.criteria[i]; c.trigger != nil && !done && st.met[a.first+i] == 0 {
				open[c.trigger]++
			}
		}
	}
	for name, g := range s.tree.triggers {
		if st.open[g.index] != open[g] {
			s.t.Fatalf("%s has %d open criteria, want %d", name, st.open[g.index], open[g])
		}
	}
	saved := s.progress(p)
	for _, a := range s.tree.all {
		want, now := st.written(a, nil), nbt.NewCompound()
		if v, ok := saved.Compound(string(a.Name)); ok {
			now.Put("is", v)
		}
		if want == nil && now.Len() > 0 || want != nil && !nbt.Equal(now, nbt.NewCompound().Put("is", want)) {
			s.t.Fatalf("%s is saved as %s", a.Name, nbt.Format(now))
		}
	}
	if g := &st.gains; len(g.asked) > 0 || len(g.unpaid) > 0 || g.paying {
		s.t.Fatalf("something is left: %+v", g)
	}
}

func TestGroups(t *testing.T) {
	for _, c := range []struct {
		groups []string
		grant  string
		done   int // after so many of them, 0 for never
	}{
		{[]string{"x"}, "x", 1},
		{[]string{"x", "y"}, "y x", 2},
		{[]string{"x y"}, "y x", 1},
		{[]string{"x y", "z"}, "x y z", 3},
		{[]string{"x y", "y z"}, "y", 1},
		{[]string{"x y", "y z"}, "x z", 2},
		{[]string{"x", ""}, "x", 0},
	} {
		paid := 0
		u := &umpire{done: func(*entities.Player, key.Key, **text.Text) { paid++ }}
		s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", c.groups...)}, u.sits)
		p := s.join("Alice", nil)
		for i, name := range strings.Fields(c.grant) {
			if !s.Grant(p.Entity, "a:a", name, true) || s.Grant(p.Entity, "a:a", name, true) || !s.Has(p.Entity, "a:a", name) {
				t.Errorf("%v: %s is not met exactly once", c.groups, name)
			}
			done := c.done > 0 && i+1 >= c.done
			if s.Has(p.Entity, "a:a", "") != done || (paid == 1) != done {
				t.Errorf("%v: after %s: done %v, paid %d times", c.groups, name, !done, paid)
			}
			s.sound(p)
		}
		if at := s.players[p.ID].met[0]; at != s.clock.UnixMilli() && at != 0 {
			t.Errorf("met at %d", at)
		}
	}
}

func TestUnknownNames(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x")}, nil)
	p, away := s.join("Alice", nil), s.join("Bob", nil)
	s.kick(away)
	for _, c := range []struct {
		who                    *person
		advancement, criterion string
	}{{away, "a:a", ""}, {away, "a:a", "x"}, {p, "a:b", ""}, {p, "a:a", "y"}} {
		a := key.Key(c.advancement)
		if s.Grant(c.who.Entity, a, c.criterion, true) || s.Revoke(c.who.Entity, a, c.criterion) || s.Has(c.who.Entity, a, c.criterion) {
			t.Errorf("%+v did something", c)
		}
	}
	if s.Grant(nil, "a:a", "", true) || s.Has(nil, "a:a", "") {
		t.Error("nobody has something")
	}
	s.sound(p)
}

func TestRevoke(t *testing.T) {
	paid := 0
	u := &umpire{done: func(*entities.Player, key.Key, **text.Text) { paid++ }}
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":5}`, "x y", "z")}, u.sits)
	p := s.join("Alice", nil)
	for i, c := range []struct {
		grant     bool
		criterion string
		want      bool // something changed
		done      bool
		paid      int
	}{
		{false, "", false, false, 0},
		{true, "", true, true, 1},
		{false, "x", true, true, 1}, // y is enough
		{false, "x", false, true, 1},
		{false, "y", true, false, 1},
		{true, "x", true, true, 2},
		{true, "", false, true, 2}, // it is done already
		{true, "y", true, true, 2}, // it can still be met
		{true, "", false, true, 2},
		{false, "", true, false, 2},
		{true, "z", true, false, 2},
	} {
		do := s.Revoke
		if c.grant {
			do = func(e *entity.Entity, a key.Key, name string) bool { return s.Grant(e, a, name, true) }
		}
		if got := do(p.Entity, "a:a", c.criterion); got != c.want || s.Has(p.Entity, "a:a", "") != c.done || paid != c.paid {
			t.Errorf("step %d: changed %v, done %v, paid %d", i, got, s.Has(p.Entity, "a:a", ""), paid)
		}
		s.sound(p)
	}
	if p.XP.Total != 10 {
		t.Error("experience", p.XP.Total)
	}
}

func TestRevokeRefused(t *testing.T) {
	var s *scene
	keeps, heard := "x", []string{}
	u := &umpire{
		revoking: func(p *entities.Player, a key.Key, c string) bool {
			if !s.Has(p.Entity, a, c) {
				t.Error("the criterion has to count still")
			}
			heard = append(heard, c)
			return c != keeps
		},
		undone: func(p *entities.Player, a key.Key) {
			if s.Has(p.Entity, a, "") {
				t.Error("it is still done")
			}
			heard = append(heard, "undone")
		},
	}
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x y", "z")}, u.sits)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	if s.Revoke(p.Entity, "a:a", "x") || !s.Has(p.Entity, "a:a", "x") {
		t.Error("a refused revoke took it back")
	}
	if !s.Revoke(p.Entity, "a:a", "") || !s.Has(p.Entity, "a:a", "x") || s.Has(p.Entity, "a:a", "y") || s.Has(p.Entity, "a:a", "z") {
		t.Error("only x was refused")
	}
	keeps = ""
	if !s.Revoke(p.Entity, "a:a", "x") {
		t.Error("nothing was refused")
	}
	slices.Sort(heard[1:4])
	if want := []string{"x", "x", "y", "z", "undone", "x"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	s.sound(p)
}

// A revoke also takes back what was met in the same tick and not granted yet.
func TestRevokePending(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x")}, nil)
	p := s.join("Alice", nil)
	st := s.players[p.ID]
	st.meet(0)
	if s.Revoke(p.Entity, "a:a", "") {
		t.Error("nothing was met yet")
	}
	if s.turns(1, p); s.Has(p.Entity, "a:a", "") || len(st.pending) > 0 {
		t.Error("met before the revoke, and granted after it")
	}
	st.meet(0)
	s.Revoke(p.Entity, "a:a", "x")
	st.meet(0)
	if s.turns(1, p); !s.Has(p.Entity, "a:a", "") || len(st.pending)+len(st.queued) > 0 {
		t.Error("met after the revoke, and not granted")
	}
}

func TestRefused(t *testing.T) {
	allow, asked := false, []string{}
	var s *scene
	u := &umpire{granting: func(p *entities.Player, a key.Key, c string) bool {
		if !s.Has(p.Entity, a, c) || s.Has(p.Entity, a, "") {
			t.Error("the criterion has to count already, and the advancement not yet")
		}
		asked = append(asked, c)
		return allow
	}}
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn+`,"rewards":{"experience":5}`, "x")}, u.sits)
	p := s.join("Alice", nil)
	s.players[p.ID].meet(0)
	s.turns(2, p)
	if s.Grant(p.Entity, "a:a", "", true) || s.Has(p.Entity, "a:a", "x") || len(asked) != 2 || p.XP.Total != 0 || len(s.said) != 0 {
		t.Error("refused, and yet something happened:", asked, p.XP.Total, s.said)
	}
	s.sound(p)
	allow = true
	if !s.Grant(p.Entity, "a:a", "x", true) || !s.Has(p.Entity, "a:a", "") || p.XP.Total != 5 {
		t.Error("allowed, and yet nothing happened")
	}
	s.sound(p)
}

// What a listener does while it is asked or told.
func TestListenerInTheMiddle(t *testing.T) {
	files := map[string]string{"data/a/advancement/a.json": goal("", "x", "y"), "data/a/advancement/b.json": goal("", "x"), "data/a/advancement/c.json": goal("", "x y")}
	type step = func(s *scene, e *entity.Entity)
	for _, c := range []struct {
		name           string
		advancement    key.Key
		granting, done step
		refuse         bool
		want           bool   // what Grant of x says
		met, told      string // at the end, and the advancements that were done, in order
	}{
		{name: "takes it back", advancement: "a:b", granting: func(s *scene, e *entity.Entity) { s.Revoke(e, "a:b", "x") }},
		{name: "grants the rest", advancement: "a:a", granting: func(s *scene, e *entity.Entity) { s.Grant(e, "a:a", "y", true) }, want: true, met: "ax ay", told: "a:a"},
		{name: "grants the rest and refuses", advancement: "a:a", granting: func(s *scene, e *entity.Entity) { s.Grant(e, "a:a", "y", true) }, refuse: true, met: "ay"},
		{name: "takes back the rest", advancement: "a:c", granting: func(s *scene, e *entity.Entity) { s.Grant(e, "a:c", "y", true); s.Revoke(e, "a:c", "y") }, want: true, met: "cx", told: "a:c a:c"},
		{name: "grants another", advancement: "a:a", granting: func(s *scene, e *entity.Entity) { s.Grant(e, "a:b", "", true) }, want: true, met: "ax bx", told: "a:b"},
		{name: "grants another when done", advancement: "a:b", done: func(s *scene, e *entity.Entity) { s.Grant(e, "a:c", "x", true) }, want: true, met: "bx cx", told: "a:b a:c"},
		{name: "takes it back when done", advancement: "a:b", done: func(s *scene, e *entity.Entity) { s.Revoke(e, "a:b", "") }, want: true, told: "a:b"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s *scene
			var told []string
			inside := false
			run := func(f step, p *entities.Player) {
				if f != nil && !inside {
					inside = true
					f(s, p.Entity)
					inside = false
				}
			}
			u := &umpire{
				granting: func(p *entities.Player, _ key.Key, _ string) bool {
					first := !inside
					run(c.granting, p)
					return !first || !c.refuse
				},
				done: func(p *entities.Player, a key.Key, _ **text.Text) {
					told = append(told, string(a))
					run(c.done, p)
				},
			}
			s = newScene(t, files, u.sits)
			p := s.join("Alice", nil)
			if got := s.Grant(p.Entity, c.advancement, "x", true); got != c.want {
				t.Error("granted:", got)
			}
			var met []string
			for _, a := range s.Advancements() {
				for _, name := range s.Criteria(a) {
					if s.Has(p.Entity, a, name) {
						met = append(met, strings.TrimPrefix(string(a), "a:")+name)
					}
				}
			}
			if got := strings.Join(met, " "); got != c.met || strings.Join(told, " ") != c.told {
				t.Errorf("met %s, done %v", got, told)
			}
			s.sound(p)
		})
	}
}

// Whoever has to leave in the middle gets the rewards later, or has got them. Never both, never neither.
func TestLeavingInTheMiddle(t *testing.T) {
	files := map[string]string{
		"data/a/advancement/a.json":        goal(drawn+`,"rewards":{"function":"a:pay","loot":["a:egg","a:egg"],"recipes":["stick"]}`, "x", "y z"),
		"data/a/loot_table/egg.json":       `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}]}]}`,
		"data/a/advancement/next.json":     goal(`,"rewards":{"function":"a:pay"}`, "x"),
		"data/minecraft/recipe/stick.json": bookFiles["data/minecraft/recipe/stick.json"],
	}
	for _, c := range []struct {
		when       string
		met        string // of x, y and z in the save
		done       bool   // in the save
		eggs, runs int    // until it leaves
	}{
		{"asked x", "", false, 0, 0},
		{"asked y", "x", false, 0, 0},
		{"taught", "x", false, 0, 0},
		{"taught after next", "x", false, 0, 0},
		{"done", "x", false, 0, 0},
		{"granted z and next, then done", "x", false, 0, 0},
		{"egg", "x y", true, 1, 0},
		{"run", "x y", true, 2, 1},
	} {
		t.Run(c.when, func(t *testing.T) {
			var s *scene
			var p *person
			var saved *nbt.Compound
			eggs, runs := 0, 0
			at := func(when string) {
				if when == c.when && saved == nil {
					saved = s.kick(p)
				}
			}
			u := &umpire{
				granting: func(_ *entities.Player, a key.Key, name string) bool { at("asked " + name); return true },
				done: func(_ *entities.Player, a key.Key, _ **text.Text) {
					if at("done"); strings.HasPrefix(c.when, "granted") && a == "a:a" && saved == nil {
						s.Grant(p.Entity, "a:a", "z", true)
						s.Grant(p.Entity, "a:next", "", true)
						at(c.when)
					}
				},
			}
			u.discovering = func(*entities.Player, key.Key, *bool) bool {
				if at("taught"); c.when == "taught after next" && saved == nil {
					s.Grant(p.Entity, "a:next", "", true)
					at(c.when)
				}
				return true
			}
			s = newScene(t, files, func(env *Env) {
				u.sits(env)
				env.Give = func(*entities.Player, item.Stack) { eggs++; at("egg") }
				env.Run = func(*entities.Player, key.Key) { runs++; at("run") }
			})
			p = s.join("Alice", nil)
			for _, name := range []string{"x", "y"} {
				here := saved == nil
				if got, want := s.Grant(p.Entity, "a:a", name, true), here && c.when != "asked "+name; got != want {
					t.Errorf("granted %s: %v", name, got)
				}
			}
			if saved == nil || eggs != c.eggs || runs != c.runs {
				t.Fatalf("left %v, %d eggs, %d functions", saved != nil, eggs, runs)
			}
			list, _ := saved.Compound("advancements")
			entry, _ := list.Compound("a:a")
			if done, _ := entry.Bool("done"); done != c.done {
				t.Error("saved as", nbt.Format(saved))
			}
			if told := len(s.said) > 0; told != c.done {
				t.Error("said:", s.said)
			}
			p = s.join("Alice", saved)
			var met []string
			for _, name := range s.Criteria("a:a") {
				if s.Has(p.Entity, "a:a", name) {
					met = append(met, name)
				}
			}
			if got := strings.Join(met, " "); got != c.met || s.Has(p.Entity, "a:a", "") != c.done || s.Has(p.Entity, "a:next", "") {
				t.Errorf("saved %q, done %v", got, s.Has(p.Entity, "a:a", ""))
			}
			s.sound(p)
			eggs, runs = 0, 0
			s.Grant(p.Entity, "a:a", "", true)
			want := 1
			if c.done {
				want = 0
			}
			if eggs != 2*want || runs != want {
				t.Errorf("then got %d eggs and %d functions", eggs, runs)
			}
		})
	}
}

// Without other rewards than recipes nothing is owed any more when the listener is told.
func TestLeavingWithoutRewards(t *testing.T) {
	var s *scene
	var p *person
	var saved *nbt.Compound
	u := &umpire{done: func(*entities.Player, key.Key, **text.Text) {
		s.Grant(p.Entity, "a:b", "", true)
		saved = s.kick(p)
	}}
	s = newScene(t, map[string]string{
		"data/a/advancement/a.json": goal(drawn+`,"rewards":{"recipes":["stick"]}`, "x"), "data/a/advancement/b.json": goal(drawn, "x"),
		"data/minecraft/recipe/stick.json": bookFiles["data/minecraft/recipe/stick.json"],
	}, u.sits)
	p = s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	p = s.join("Alice", saved)
	if !s.Has(p.Entity, "a:a", "") || !s.Knows(p.Entity, stick) || s.Has(p.Entity, "a:b", "") {
		t.Error("want the first one, of which the listener knows, and not the other:", nbt.Format(saved))
	}
}

// The rest of what was met is lost with a player who has to leave.
func TestLeavingWhileSettling(t *testing.T) {
	for _, atDone := range []bool{false, true} {
		var s *scene
		var p *person
		asked, told := 0, 0
		u := &umpire{
			granting: func(*entities.Player, key.Key, string) bool {
				if asked++; !atDone {
					s.kick(p)
				}
				return true
			},
			done: func(*entities.Player, key.Key, **text.Text) { told++; s.kick(p) },
		}
		u.discovering = func(*entities.Player, key.Key, *bool) bool { t.Error("asked about a recipe"); return true }
		files := maps.Clone(bookFiles)
		files["data/a/advancement/a.json"], files["data/a/advancement/b.json"] = goal("", "x"), goal("", "x")
		s = newScene(t, files, u.sits)
		p = s.join("Alice", nil)
		s.players[p.ID].meet(0)
		s.players[p.ID].meet(1)
		s.players[p.ID].made([]key.Key{plank})
		s.turns(2, p)
		if asked != 1 || told == 1 != atDone || len(s.players) != 0 {
			t.Errorf("asked %d times, told %d times", asked, told)
		}
	}
}

// Nobody is asked or told anything more about a player who has left.
func TestNothingAfterLeaving(t *testing.T) {
	files := map[string]string{
		"data/a/advancement/a.json":        goal(`,"rewards":{"loot":["a:egg"],"recipes":["stick"]}`, "x", "y"),
		"data/a/advancement/b.json":        goal("", "x"),
		"data/a/loot_table/egg.json":       `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}]}]}`,
		"data/minecraft/recipe/stick.json": bookFiles["data/minecraft/recipe/stick.json"],
	}
	for _, c := range []struct {
		when                string
		asked, told, taught int
	}{{"asked", 1, 0, 0}, {"egg", 3, 1, 1}, {"never", 3, 2, 1}} {
		var s *scene
		var p *person
		asked, told, taught := 0, 0, 0
		at := func(when string) {
			if when == c.when {
				s.Service.Leave(p.Player)
			}
		}
		u := &umpire{
			granting: func(*entities.Player, key.Key, string) bool { asked++; at("asked"); return true },
			done:     func(*entities.Player, key.Key, **text.Text) { told++; s.Grant(p.Entity, "a:b", "", true) },
		}
		u.discovering = func(*entities.Player, key.Key, *bool) bool { taught++; return true }
		s = newScene(t, files, func(env *Env) {
			u.sits(env)
			env.Give = func(*entities.Player, item.Stack) { at("egg") }
		})
		p = s.join("Alice", nil)
		if s.Grant(p.Entity, "a:a", "", true); asked != c.asked || told != c.told || taught != c.taught {
			t.Errorf("left when %s: asked %d, told %d, taught %d", c.when, asked, told, taught)
		}
	}
}

// Nothing is paid before a player is in the world.
func TestGrantBeforeJoining(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":5}`, "x")}, nil)
	p := s.join("Alice", nil)
	st := s.players[p.ID]
	st.joined = false
	if !s.Grant(p.Entity, "a:a", "", true) || p.XP.Total != 0 {
		t.Error("paid too early")
	}
	if saved := s.progress(p); saved.Len() > 0 {
		t.Error("saved without the rewards:", nbt.Format(saved))
	}
	st.joined = true
	if s.turns(2, p); p.XP.Total != 5 {
		t.Error("experience", p.XP.Total)
	}
	s.sound(p)
}

func TestRewards(t *testing.T) {
	var s *scene
	var p *person
	var log []string
	note := func(format string, args ...any) {
		log = append(log, fmt.Sprintf(format, args...)+fmt.Sprint(" ", p.XP.Total))
	}
	u := &umpire{done: func(_ *entities.Player, a key.Key, _ **text.Text) { note("done %s", a) }}
	u.discovering = func(_ *entities.Player, recipe key.Key, _ *bool) bool { note("learns %s", recipe); return true }
	s = newScene(t, map[string]string{
		"data/a/advancement/a.json":        goal(drawn+`,"rewards":{"experience":7,"loot":["a:egg","a:none","a:cold","a:coal"],"recipes":["stick"],"function":"a:f"}`, "x"),
		"data/a/advancement/b.json":        goal("", "x"),
		"data/minecraft/recipe/stick.json": `{"type":"crafting_shapeless","ingredients":["oak_planks"],"result":"stick"}`,
		"data/a/loot_table/egg.json":       `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg","functions":[{"function":"set_count","count":17}]}]}]}`,
		"data/a/loot_table/cold.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"torch"}],
			"conditions":[{"condition":"location_check","predicate":{"block":{"blocks":"ice"}}}]}]}`,
		"data/a/loot_table/coal.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"coal"}],"conditions":[
			{"condition":"entity_properties","entity":"this","predicate":{"type":"player"}},
			{"condition":"location_check","offsetY":-1,"predicate":{"dimension":"overworld","position":{"y":63},"block":{"blocks":"ice"}}}]}]}`,
	}, func(env *Env) {
		u.sits(env)
		env.Give = func(who *entities.Player, x item.Stack) {
			note("%s gets %d %s", who.Name, x.Count, env.Items.Data.Items[x.Item].Key)
		}
		env.Run = func(_ *entities.Player, f key.Key) { note("runs %s", f) }
		env.Say = func(text.Text) { note("said") }
	})
	s.blocks.Put(0, 63, 0, "ice")
	p = s.join("Alice", nil)
	s.Grant(p.Entity, "a:b", "", true)
	s.Grant(p.Entity, "a:a", "", true)
	s.turns(2, p)
	want := []string{"done a:b 0", "learns minecraft:stick 0", "done a:a 0", "Alice gets 16 minecraft:egg 7", "Alice gets 1 minecraft:egg 7", "Alice gets 1 minecraft:coal 7", "runs a:f 7", "said 7"}
	if !slices.Equal(log, want) {
		t.Errorf("got %q", log)
	}
	if len(s.warned) != 1 || !strings.Contains(s.warned[0].Error(), "a:a: ") || !strings.Contains(s.warned[0].Error(), "a:none") {
		t.Error("warnings:", s.warned)
	}
}

// Every form in which the loot of a reward can be written since 26.3.
func TestLootOfRewards(t *testing.T) {
	gives := func(item string) string {
		return `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"` + item + `"}]}]}`
	}
	forms := map[string]string{
		`"a:egg"`: "egg", `["a:egg","a:coal"]`: "egg coal", gives("torch"): "torch", `[` + gives("torch") + `,"a:egg",` + gives("stick") + `]`: "torch egg stick", `"#a:both"`: "coal egg",
	}
	for form, want := range forms {
		var got []string
		s := newScene(t, map[string]string{
			"data/a/advancement/a.json": goal(`,"rewards":{"loot":`+form+`}`, "x"), "data/a/loot_table/egg.json": gives("egg"), "data/a/loot_table/coal.json": gives("coal"),
			"data/a/tags/loot_table/both.json": `{"values":["a:coal","#a:one"]}`, "data/a/tags/loot_table/one.json": `{"values":["a:egg"]}`,
		}, func(env *Env) {
			env.Give = func(_ *entities.Player, x item.Stack) {
				got = append(got, strings.TrimPrefix(string(env.Items.Data.Items[x.Item].Key), "minecraft:"))
			}
		})
		p := s.join("Alice", nil)
		s.Grant(p.Entity, "a:a", "", true)
		if s.turns(1, p); strings.Join(got, " ") != want || len(s.warned) > 0 {
			t.Errorf("%s gives %q, want %q, %v", form, got, want, s.warned)
		}
	}
}

// Only what is granted in silence does not pop up. Whatever changes about a finished advancement shows it again.
func TestToasts(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x y")}, nil)
	p := s.join("Alice", nil)
	s.turns(1, p)
	taken[*out.Advancements](p)
	for _, c := range []struct {
		criterion string
		toast     bool
		want      string
	}{{"y", true, "toasts +a a(x? y)"}, {"x", true, "toasts a(x y)"}, {"x", true, ""}, {"", false, "+a a(x y)"}} {
		if c.criterion == "" {
			s.Revoke(p.Entity, "a:a", "")
			s.turns(1, p)
			p.got = nil
		}
		s.Grant(p.Entity, "a:a", c.criterion, c.toast)
		s.turns(1, p)
		var got []string
		for _, m := range taken[*out.Advancements](p) {
			got = append(got, short(m))
		}
		if text := strings.Join(got, ", "); text != c.want {
			t.Errorf("%s: got %q, want %q", c.criterion, text, c.want)
		}
	}
}

// Whatever a listener grants while a player learns recipes, nothing is paid before the player knows all of them.
func TestGrantWhileLearning(t *testing.T) {
	files := maps.Clone(bookFiles)
	files["data/a/advancement/a.json"] = goal(`,"rewards":{"recipes":["stick","torch"]}`, "x")
	files["data/a/advancement/b.json"] = goal("", "x")
	var s *scene
	var got []string
	u := &umpire{done: func(p *entities.Player, a key.Key, _ **text.Text) {
		got = append(got, fmt.Sprint(a, s.Knows(p.Entity, stick), s.Knows(p.Entity, torch)))
	}}
	u.discovering = func(p *entities.Player, _ key.Key, _ *bool) bool { s.Grant(p.Entity, "a:b", "", true); return true }
	s = newScene(t, files, u.sits)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	if want := []string{fmt.Sprint(key.Key("a:a"), true, true), fmt.Sprint(key.Key("a:b"), true, true)}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	s.sound(p)
}

// Without a function to run functions the rest is paid.
func TestRewardWithoutRun(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":7,"function":"a:f"}`, "x")}, nil)
	p := s.join("Alice", nil)
	if s.Grant(p.Entity, "a:a", "", true); p.XP.Total != 7 {
		t.Error("experience", p.XP.Total)
	}
}

// Many datapacks reward with nothing but a function.
func TestRewardThatOnlyRuns(t *testing.T) {
	runs := 0
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"function":"a:f"}`, "x")}, func(env *Env) {
		env.Run = func(*entities.Player, key.Key) { runs++ }
	})
	p := s.join("Alice", nil)
	if s.Grant(p.Entity, "a:a", "", true); runs != 1 {
		t.Errorf("ran %d times", runs)
	}
}

// Clients hear in the usual way that a criterion was taken back.
func TestRevokeIsTold(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x y")}, nil)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "x", true)
	s.Grant(p.Entity, "a:a", "y", true)
	s.turns(1, p)
	p.got = nil
	s.Revoke(p.Entity, "a:a", "x")
	s.turns(1, p)
	if got := taken[*out.Advancements](p); len(got) != 1 || short(got[0]) != "toasts a(x? y)" {
		t.Errorf("%d messages: %v", len(got), got)
	}
}

// Datapacks revoke an advancement in its own function, so that it can be earned again.
func TestRewardThatRevokes(t *testing.T) {
	var s *scene
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":2,"function":"a:f"}`, "x")}, func(env *Env) {
		env.Run = func(p *entities.Player, _ key.Key) { s.Revoke(p.Entity, "a:a", "") }
	})
	p := s.join("Alice", nil)
	for i := range int32(3) {
		s.players[p.ID].meet(0)
		if s.turns(1, p); p.XP.Total != 2*(i+1) || s.Has(p.Entity, "a:a", "x") {
			t.Errorf("round %d: %d points", i, p.XP.Total)
		}
		s.sound(p)
	}
	for range 3 { // what happens several times in a tick is paid as often
		s.players[p.ID].meet(0)
	}
	if s.turns(1, p); p.XP.Total != 12 {
		t.Errorf("%d points after three times in a tick", p.XP.Total)
	}
}

// Whoever is paid hears of it in the same tick: the sound of what it gets, the recipes and at last the experience.
func TestRewardsAreTold(t *testing.T) {
	var p *person
	s := newScene(t, map[string]string{
		"data/a/advancement/a.json":        goal(`,"rewards":{"experience":7,"loot":["a:egg","a:egg"],"recipes":["stick"]}`, "x"),
		"data/minecraft/recipe/stick.json": `{"type":"crafting_shapeless","ingredients":["oak_planks"],"result":"stick"}`,
		"data/a/loot_table/egg.json":       `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}]}]}`,
	}, func(env *Env) {
		env.Give = func(_ *entities.Player, x item.Stack) { // the second one finds no place
			if p.inv.Get(0).Empty() {
				p.inv.Set(0, x)
			}
		}
	})
	p = s.join("Alice", nil)
	s.turns(1, p)
	p.got = nil
	s.Grant(p.Entity, "a:a", "", true)
	s.turns(1, p)
	var got []string
	for _, m := range p.got {
		switch m := m.(type) {
		case *out.RecipeBook:
			got = append(got, "recipes")
		case *out.Experience:
			got = append(got, fmt.Sprint(m.Total, " points"))
		}
	}
	if want := []string{"recipes", "7 points"}; !slices.Equal(got, want) {
		t.Errorf("told %q, want %q", got, want)
	}
	if want := []key.Key{"minecraft:entity.item.pickup"}; !slices.Equal(s.sounds, want) {
		t.Errorf("heard %q, want %q", s.sounds, want)
	}
}

// A listener that grants the next one from Done must not go deeper with every one.
func TestChain(t *testing.T) {
	const length = 5000
	files := map[string]string{}
	name := func(i int) string { return fmt.Sprintf("a%04d", i) }
	for i := range length {
		files["data/a/advancement/"+name(i)+".json"] = goal(`,"rewards":{"experience":1}`, "x")
	}
	var s *scene
	told, deepest := 0, 0
	u := &umpire{done: func(p *entities.Player, _ key.Key, _ **text.Text) {
		deepest = max(deepest, runtime.Callers(0, make([]uintptr, 1000)))
		told++
		s.Grant(p.Entity, key.Key("a:"+name(told)), "", true)
	}}
	s = newScene(t, files, u.sits)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a0000", "", true)
	if told != length || p.XP.Total != length || deepest > 50 {
		t.Errorf("%d done, %d points, %d calls deep", told, p.XP.Total, deepest)
	}
	s.sound(p)
}

// A listener that never stops granting gets no further than the limit in each tick.
func TestGrantWithoutEnd(t *testing.T) {
	var s *scene
	told := 0
	u := &umpire{done: func(p *entities.Player, a key.Key, _ **text.Text) {
		told++
		s.Revoke(p.Entity, a, "")
		s.Grant(p.Entity, a, "", true)
	}}
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x")}, u.sits)
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	for i := 1; i <= 3; i++ {
		if told != i*mostPaid {
			t.Errorf("round %d: told %d times", i, told)
		}
		s.turns(1, p)
	}
}

func TestBudget(t *testing.T) {
	const criteria = 2*mostGrants + 50
	groups := make([]string, criteria)
	for i := range groups {
		groups[i] = fmt.Sprintf("c%04d", i)
	}
	var order []string
	u := &umpire{granting: func(_ *entities.Player, _ key.Key, c string) bool { order = append(order, c); return true }}
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":1}`, groups...)}, u.sits)
	p := s.join("Alice", nil)
	st := s.players[p.ID]
	s.Grant(p.Entity, "a:a", "c0000", true) // what is met already does not count
	for range 2 {
		for i := range groups {
			st.meet(int32(i))
		}
	}
	for turn, want := range []int{mostGrants + 1, 2*mostGrants + 1, criteria, criteria} {
		s.turns(1, p)
		if met := len(slices.DeleteFunc(slices.Clone(st.met), func(at int64) bool { return at == 0 })); met != want {
			t.Errorf("turn %d: %d are met, want %d", turn, met, want)
		}
	}
	if p.XP.Total != 1 || !slices.Equal(order, groups) || len(st.pending)+len(st.queued) != 0 {
		t.Error(p.XP.Total, order, st.pending)
	}
}

func TestAnnounced(t *testing.T) {
	change := func(from, to string) string { return strings.Replace(drawn, from, to, 1) }
	files := map[string]string{
		"data/a/advancement/task.json":      goal(drawn, "x"),
		"data/a/advancement/goal.json":      goal(change(`"title"`, `"frame":"goal","title"`), "x"),
		"data/a/advancement/challenge.json": goal(change(`"title"`, `"frame":"challenge","title"`), "x"),
		"data/a/advancement/silent.json":    goal(change(`"title"`, `"announce_to_chat":false,"title"`), "x"),
		"data/a/advancement/undrawn.json":   goal("", "x"),
	}
	said := func(frame string) string {
		return "chat.type.advancement." + frame + "(Alice, chat.square_brackets(Title))"
	}
	other := text.Plain("Hooray")
	for _, c := range []struct {
		name    string
		rule    int32
		changes bool // the listener puts instead there
		instead *text.Text
		want    string
	}{
		{"task", 1, false, nil, said("task")}, {"goal", 1, false, nil, said("goal")}, {"challenge", 1, false, nil, said("challenge")},
		{"silent", 1, false, nil, ""}, {"undrawn", 1, false, nil, ""}, {"task", 0, false, nil, ""},
		{"task", 1, true, nil, ""}, {"undrawn", 0, true, &other, "Hooray"},
	} {
		u := &umpire{done: func(_ *entities.Player, _ key.Key, message **text.Text) {
			if c.changes {
				*message = c.instead
			}
		}}
		s := newScene(t, files, u.sits)
		s.rules["minecraft:show_advancement_messages"] = c.rule
		p := s.join("Alice", nil)
		s.Grant(p.Entity, key.Key("a:"+c.name), "", false)
		var got []string
		for _, x := range s.said {
			got = append(got, readable(x.Value))
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s with the rule at %d: %q", c.name, c.rule, got)
		}
	}
}

// readable writes a text without styles.
func readable(v any) string {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return fmt.Sprint(v)
	}
	s, translated := c.String("translate")
	if !translated {
		s, _ = c.String("text")
	}
	if with, ok := c.List("with"); ok {
		var parts []string
		for _, x := range with.Items {
			parts = append(parts, readable(x))
		}
		s += "(" + strings.Join(parts, ", ") + ")"
	}
	return s
}

func TestTitle(t *testing.T) {
	s := newScene(t, map[string]string{
		"data/a/advancement/plain.json": goal(drawn, "x"),
		"data/a/advancement/hard.json": goal(`,"display":{"title":{"translate":"t"},"description":{"translate":"d","color":"red"},
			"icon":{"id":"stone"},"frame":"challenge"}`, "x"),
		"data/a/advancement/parts.json": goal(`,"display":{"title":[{"translate":"t","color":"red","extra":[{"text":"u","extra":[{"text":"v"}]}]},"w"],
			"description":"Description","icon":{"id":"stone"},"frame":"challenge"}`, "x"),
		"data/a/advancement/undrawn.json": goal("", "x"),
		"data/a/advancement/nested.json":  goal(strings.Replace(drawn, `"Title"`, `[["a","b"],"c"]`, 1), "x"),
		"data/a/advancement/mixed.json":   goal(strings.Replace(drawn, `"Title"`, `[["a",{"text":"b"}],{"text":"c"}]`, 1), "x"),
		"data/a/advancement/deep.json":    goal(strings.Replace(drawn, `"Title"`, `[[["a"]],{"text":"b"}]`, 1), "x"),
	}, nil)
	first := func(rest string) string { // a title whose first word is a, with what follows it
		return `{translate:"chat.square_brackets",with:[{text:"a",extra:[` + rest + `],hover_event:{action:"show_text",value:` +
			`{text:"a",extra:[` + rest + `,{text:"\n"},{text:"Description",color:"green"}]}}}],color:"green"}`
	}
	for name, want := range map[key.Key]string{
		"a:nested": first(`{text:"b"},{"":"c"}`), "a:mixed": first(`{text:"b"},{text:"c"}`), "a:deep": first(`{text:"b"}`),
		"a:plain": `{translate:"chat.square_brackets",with:[{text:"Title",hover_event:{action:"show_text",value:` +
			`{text:"Title",extra:[{text:"\n"},{text:"Description",color:"green"}]}}}],color:"green"}`,
		"a:hard": `{translate:"chat.square_brackets",with:[{translate:"t",hover_event:{action:"show_text",value:` +
			`{translate:"t",extra:[{text:"\n"},{translate:"d",color:"red"}]}}}],color:"dark_purple"}`,
		"a:parts": `{translate:"chat.square_brackets",with:[{translate:"t",color:"red",extra:[{text:"u",extra:[{text:"v"}]},{"":"w"}],hover_event:` +
			`{action:"show_text",value:{translate:"t",color:"red",extra:[{text:"u",extra:[{text:"v"}]},{"":"w"},{text:"\n"},{text:"Description",color:"dark_purple"}]}}}],color:"dark_purple"}`,
		"a:undrawn": `"a:undrawn"`,
	} {
		w, err := nbt.Parse(want)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 { // the first call must not change the tree
			if got, ok := s.Title(name); !ok || !nbt.Equal(got.Value, w) {
				t.Errorf("%s: %s", name, nbt.Format(got.Value))
			}
		}
	}
	if _, ok := s.Title("a:none"); ok {
		t.Error("an unknown one has a title")
	}
}

func TestRelated(t *testing.T) {
	files := map[string]string{}
	for name, parent := range map[string]string{"a": "", "b": "a:a", "c": "a:b", "d": "a:b", "e": "a:d", "f": "a:a", "z": ""} {
		files["data/a/advancement/"+name+".json"] = file(parent, true)
	}
	s := newScene(t, files, nil)
	for _, c := range []struct {
		name          key.Key
		before, after bool
		want          string
	}{
		{"a:b", false, false, "b"}, {"a:b", true, false, "a b"}, {"a:b", false, true, "b c d e"}, {"a:b", true, true, "a b c d e"},
		{"a:e", true, true, "d b a e"}, {"a:e", true, false, "d b a e"}, {"a:a", true, true, "a b c d e f"}, {"a:z", true, true, "z"}, {"a:none", true, true, ""},
	} {
		var got []string
		for _, name := range s.Related(c.name, c.before, c.after) {
			got = append(got, strings.TrimPrefix(string(name), "a:"))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
	if got := fmt.Sprint(s.Advancements()); got != "[a:a a:b a:c a:d a:e a:f a:z]" {
		t.Error(got)
	}
	if got := s.Criteria("a:a"); !slices.Equal(got, []string{"x"}) || s.Criteria("a:none") != nil {
		t.Error(got)
	}
}

// After anything that commands, plugins and the world do in any order, the counts are right and everything is paid once.
func TestRandomGrants(t *testing.T) {
	const names = "abcdef"
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 1))
		files := map[string]string{}
		for i, name := range names {
			groups := make([]string, 1+r.IntN(3))
			for g := range groups {
				for range 1 + r.IntN(3) {
					groups[g] += " " + string(names[r.IntN(4)])
				}
			}
			more := `,"rewards":{"experience":1}`
			if parent := r.IntN(i + 1); parent < i {
				more += `,"parent":"a:` + string(names[parent]) + `"`
			}
			files["data/a/advancement/"+string(name)+".json"] = goal(more, groups...)
		}
		meddles := seed%2 == 1
		var s *scene
		var p *person
		told, points := map[key.Key]int{}, int32(0)
		act := func(p *entities.Player) {
			a := s.tree.all[r.IntN(len(s.tree.all))]
			at := r.IntN(len(a.criteria))
			switch r.IntN(6) {
			case 0:
				s.Grant(p.Entity, a.Name, "", true)
			case 1:
				s.Revoke(p.Entity, a.Name, "")
			case 2, 3:
				s.Grant(p.Entity, a.Name, a.criteria[at].name, r.IntN(2) == 0)
			case 4:
				s.Revoke(p.Entity, a.Name, a.criteria[at].name)
			case 5:
				s.players[p.ID].meet(int32(a.first + at))
			}
		}
		deep := 0
		meddle := func(p *entities.Player) {
			if deep++; meddles && deep < 5 && r.IntN(3) == 0 {
				act(p)
			}
			deep--
		}
		u := &umpire{
			granting: func(p *entities.Player, _ key.Key, _ string) bool { meddle(p); return r.IntN(5) > 0 },
			done:     func(p *entities.Player, a key.Key, _ **text.Text) { told[a]++; points++; meddle(p) },
		}
		s = newScene(t, files, u.sits)
		p = s.join("Alice", nil)
		for range 300 {
			before := slices.Clone(s.players[p.ID].done)
			clear(told)
			if r.IntN(4) == 0 {
				s.turns(1, p)
			} else {
				act(p.Player)
			}
			s.sound(p)
			for _, a := range s.tree.all {
				want := 0
				if !before[a.slot] && s.players[p.ID].done[a.index] {
					want = 1
				}
				if n := told[a.Name]; n < want || n > want && !meddles {
					t.Fatalf("seed %d: %s was paid %d times, want %d", seed, a.Name, n, want)
				}
			}
			if p.XP.Total != points {
				t.Fatalf("seed %d: %d points, want %d", seed, p.XP.Total, points)
			}
			if r.IntN(20) == 0 {
				old := s.players[p.ID]
				p, points = s.join("Alice", s.kick(p)), 0
				if st := s.players[p.ID]; !slices.Equal(st.done, old.done) || fmt.Sprint(st.met) != fmt.Sprint(old.met) {
					t.Fatalf("seed %d: %v came back as %v", seed, old.met, st.met)
				}
				s.sound(p)
			}
		}
	}
}

// Datapacks have advancements with a criterion for every item. Going over all of them for each one would take seconds.
func TestGrantManyCriteria(t *testing.T) {
	groups := make([]string, 30000)
	for i := range groups {
		groups[i] = fmt.Sprintf("%05d", i)
	}
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", groups...)}, nil)
	p := s.join("Alice", nil)
	start := time.Now()
	if !s.Grant(p.Entity, "a:a", "", true) {
		t.Error("not granted")
	}
	p = s.join("Alice", s.kick(p))
	if !s.Has(p.Entity, "a:a", "") || !s.Revoke(p.Entity, "a:a", "") {
		t.Error("not saved and revoked")
	}
	if took := time.Since(start); took > time.Second {
		t.Error("took", took)
	}
	s.sound(p)
}

// Whoever learns every recipe at once has made all of their advancements in the same tick, and the client hears of them in one message.
func TestPackEveryRecipe(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, nil)
		p := s.join("Alice", nil)
		s.turns(1, p)
		p.got = nil
		s.Learn(p.Entity, s.Recipes())
		s.turns(1, p)
		for _, a := range s.tree.all {
			if len(a.reward.recipes) > 0 && !s.players[p.ID].done[a.slot] {
				t.Fatalf("%s is not made, with %d more to come", a.Name, len(s.players[p.ID].pending))
			}
		}
		if got := taken[*out.Advancements](p); len(got) != 1 {
			t.Errorf("%d messages", len(got))
		}
	})
}

// Everything of the game can be granted, is paid and announced once, comes back from a save and can be revoked.
func TestPackGrants(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, nil)
		p := s.join("Alice", nil)
		names := s.Advancements()
		points, announced := int32(0), 0
		for i, name := range names {
			points += s.tree.all[i].reward.experience
			if s.tree.all[i].announced {
				announced++
			}
			if !s.Grant(p.Entity, name, "", false) || s.Grant(p.Entity, name, "", false) || !s.Has(p.Entity, name, "") {
				t.Fatalf("%s is not granted once", name)
			}
		}
		s.sound(p)
		if points == 0 || p.XP.Total != points || announced == 0 || len(s.said) != announced || len(s.warned)+len(s.given) != 0 {
			t.Errorf("%d of %d points, %d of %d messages, %v", p.XP.Total, points, len(s.said), announced, s.warned)
		}
		inspect := inspector(t, d)
		for _, x := range s.said {
			inspect(&out.SystemChat{Text: x})
		}
		p = s.join("Alice", s.kick(p))
		s.sound(p)
		s.turns(1, p)
		if p.XP.Total != 0 || len(s.said) != announced {
			t.Error("paid or told again after coming back")
		}
		for _, name := range names {
			if !s.Has(p.Entity, name, "") || !s.Revoke(p.Entity, name, "") || s.Revoke(p.Entity, name, "") || s.Has(p.Entity, name, "") {
				t.Fatalf("%s is not revoked once", name)
			}
		}
		s.sound(p)
	})
}
