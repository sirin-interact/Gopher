package progress

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func compound(t *testing.T, s string) *nbt.Compound {
	t.Helper()
	v, err := nbt.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*nbt.Compound)
}

// progress returns what is saved of the advancements now.
func (s *scene) progress(p *person) *nbt.Compound {
	c := nbt.NewCompound()
	s.Write(p.Player, c)
	saved, _ := c.Compound("advancements")
	return saved
}

func TestAdvancementsComeBack(t *testing.T) {
	files := map[string]string{
		"data/a/advancement/a.json": goal(drawn+`,"rewards":{"experience":5}`, "x y", "z"),
		"data/a/advancement/b.json": goal("", "x"),
		"data/a/advancement/c.json": goal("", "x"),
	}
	for _, c := range []struct{ name, saved, want, done string }{
		{"somebody new", ``, `{}`, ""},
		{"nothing", `{}`, `{}`, ""},
		{"done", `{"a:a":{criteria:{x:3L,z:4L},done:1b}}`, `{"a:a":{criteria:{x:3L,z:4L},done:1b}}`, "a:a"},
		{"done is worked out", `{"a:a":{criteria:{x:3L,z:4L},done:0b},"a:b":{criteria:{},done:1b}}`, `{"a:a":{criteria:{x:3L,z:4L},done:1b}}`, "a:a"},
		{"begun", `{"a:a":{criteria:{y:3L},done:0b}}`, `{"a:a":{criteria:{y:3L},done:0b}}`, ""},
		{"unknown advancements", `{"my:old":{criteria:{q:1L},done:1b,more:"m"},"a:b":{criteria:{x:9L},done:1b},DataVersion:2730}`,
			`{"my:old":{criteria:{q:1L},done:1b,more:"m"},"a:b":{criteria:{x:9L},done:1b},DataVersion:2730}`, "a:b"},
		{"unknown criteria", `{"a:a":{criteria:{q:1L,x:3L,z:4L},done:1b},"a:b":{criteria:{q:1L},done:1b}}`,
			`{"a:a":{criteria:{q:1L,x:3L,z:4L},done:1b},"a:b":{criteria:{q:1L},done:0b}}`, "a:a"},
		{"odd times", `{"a:b":{criteria:{x:0L},done:1b},"a:c":{criteria:{x:"now"}}}`, `{"a:b":{criteria:{x:1L},done:1b},"a:c":{criteria:{x:1L},done:1b}}`, "a:b a:c"},
		{"damaged", `{"a:a":3,"a:b":{criteria:[1]},"a:c":{}}`, `{}`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			u := &umpire{
				granting: func(*entities.Player, key.Key, string) bool { t.Error("asked"); return true },
				done:     func(*entities.Player, key.Key, **text.Text) { t.Error("told") },
			}
			s := newScene(t, files, u.sits)
			var saved *nbt.Compound
			if c.saved != "" {
				saved = compound(t, `{Health:1f,advancements:`+c.saved+`}`)
			}
			want := compound(t, c.want)
			for range 2 {
				p := s.join("Alice", saved)
				if saved.Has("advancements") {
					t.Error("the key is still in the data")
				}
				s.sound(p)
				s.turns(2, p)
				done := ""
				for _, name := range s.Advancements() {
					if s.Has(p.Entity, name, "") {
						done += " " + string(name)
					}
				}
				if done != "" && done[1:] != c.done || done == "" && c.done != "" {
					t.Errorf("done:%s, want %s", done, c.done)
				}
				saved = s.kick(p)
				if got, _ := saved.Compound("advancements"); !nbt.Equal(got, want) {
					t.Errorf("saved %s, want %s", nbt.Format(got), c.want)
				}
			}
			if len(s.said)+len(s.warned) != 0 {
				t.Error(s.said, s.warned)
			}
		})
	}
}

// What was handed out once stays as it is, because another goroutine may write it at any time.
func TestSavedStays(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x", "y")}, nil)
	p := s.join("Alice", compound(t, `{advancements:{"my:old":{criteria:{q:1L}},"a:a":{criteria:{q:2L}}}}`))
	type copied struct{ given, then *nbt.Compound }
	var all []copied
	for i, change := range []func(){
		func() {},
		func() { s.Grant(p.Entity, "a:a", "x", true) },
		func() { s.Grant(p.Entity, "a:a", "y", true) },
		func() { s.Revoke(p.Entity, "a:a", "x") },
		func() { s.Revoke(p.Entity, "a:a", "") },
	} {
		change()
		c := s.progress(p)
		if c != s.progress(p) {
			t.Errorf("step %d: built twice", i)
		}
		if i > 0 && c == all[i-1].given {
			t.Errorf("step %d: still the old one", i)
		}
		all = append(all, copied{c, c.Clone()})
	}
	for i, c := range all {
		if !nbt.Equal(c.given, c.then) {
			t.Errorf("step %d became %s", i, nbt.Format(c.given))
		}
	}
	if !nbt.Equal(all[0].given, all[4].given) {
		t.Error("nothing should be left:", nbt.Format(all[4].given))
	}
}

func TestUnsaved(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x")}, func(env *Env) { env.Unsaved = true })
	p := s.join("Alice", compound(t, `{advancements:{"a:a":{criteria:{x:1L}}}}`))
	if !s.Has(p.Entity, "a:a", "") {
		t.Error("what was saved before is lost")
	}
	if c := s.kick(p); c.Has("advancements") {
		t.Error("saved", nbt.Format(c))
	}
}

// A save in the middle of a payment is not kept for later.
func TestSavedWhilePaid(t *testing.T) {
	var s *scene
	var p *person
	var during []string
	write := func() string { return nbt.Format(s.progress(p)) }
	u := &umpire{
		granting: func(*entities.Player, key.Key, string) bool { during = append(during, write()); return true },
		done:     func(*entities.Player, key.Key, **text.Text) { during = append(during, write()) },
	}
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":5}`, "x")}, u.sits)
	p = s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	const nothing = `{}`
	if after := write(); len(during) != 2 || during[0] != nothing || during[1] != nothing || after == nothing {
		t.Error(during, after)
	}
}
