package progress

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func files(pairs ...string) map[key.Key][]byte {
	list := map[key.Key][]byte{}
	for i := 0; i < len(pairs); i += 2 {
		list[key.Key(pairs[i])] = []byte(pairs[i+1])
	}
	return list
}

// A plugin shows a message by adding an advancement, granting it for a moment and removing it at once or later.
func TestAddedForAMessage(t *testing.T) {
	for _, removes := range []bool{true, false} {
		s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x")}, nil)
		p := s.join("Alice", nil)
		s.turns(1, p)
		p.got = nil
		if err := s.Add(files("p:toast", goal(drawn, "x"))); err != nil {
			t.Fatal(err)
		}
		if !s.Grant(p.Entity, "p:toast", "x", true) {
			t.Error("not granted")
		}
		if removes && !s.Remove("p:toast") {
			t.Error("not removed")
		}
		s.turns(1, p)
		if got := taken[*out.Advancements](p); len(got) != 1 || len(got[0].Added) != 1 || !got[0].Toasts || got[0].Progress[0].Name != "p:toast" {
			t.Errorf("the client got %+v", got)
		}
		if saved := s.progress(p); saved.Has("p:toast") == removes {
			t.Errorf("saved %s", nbt.Format(saved))
		}
		if !s.Revoke(p.Entity, "p:toast", "x") {
			t.Error("not revoked")
		}
		s.turns(1, p)
		if got := taken[*out.Advancements](p); len(got) != 1 || len(got[0].Removed) != 1 {
			t.Errorf("the client got %+v", got)
		}
		s.sound(p)
	}
}

func TestAddedOutliveNewData(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x")}, nil)
	p := s.join("Alice", nil)
	if err := s.Add(files("p:a", goal(`,"parent":"a:a"`+drawn, "x", "y"), "p:b", goal(`,"parent":"p:a"`+drawn, "x"), "p:gone", goal(drawn, "x"))); err != nil {
		t.Fatal(err)
	}
	s.Grant(p.Entity, "p:a", "y", true)
	s.Grant(p.Entity, "a:a", "x", true)
	s.Remove("p:gone")
	s.turns(1, p)
	take := s.Prepare(s.env.Items, s.env.Loot)
	if err := s.Add(files("p:late", goal("", "x"))); err != nil { // while the files are read
		t.Fatal(err)
	}
	s.Grant(p.Entity, "p:late", "x", true)
	p.got = nil
	take()
	s.sound(p)
	s.turns(1, p)
	for name, want := range map[key.Key]bool{"a:a": true, "p:a": true, "p:b": true, "p:late": true, "p:gone": false} {
		if s.Exists(name) != want {
			t.Errorf("%s exists: %v", name, !want)
		}
	}
	if at, done, _ := s.Met(p.Entity, "p:a"); done || len(at) != 2 || at[0] != 0 || at[1] == 0 {
		t.Errorf("met %v, done %v", at, done)
	}
	if _, done, _ := s.Met(p.Entity, "p:late"); !done {
		t.Error("the last one is forgotten")
	}
	if got := taken[*out.Advancements](p); len(got) != 1 || !got[0].Reset || len(got[0].Added) != 4 {
		t.Errorf("the client got %d, first %+v", len(got), got[0])
	}
	s.Grant(p.Entity, "p:a", "x", true)
	s.turns(1, p)
	if _, done, _ := s.Met(p.Entity, "p:a"); !done {
		t.Error("cannot be finished")
	}
	s.sound(p)
}

// What was met and taken back before a reload does not count after it, and what was met since counts as often as before.
func TestReloadKeepsWhatIsStillMet(t *testing.T) {
	var s *scene
	u := &umpire{done: func(p *entities.Player, name key.Key, _ **text.Text) { s.Revoke(p.Entity, name, "") }}
	s = newScene(t, map[string]string{"data/a/advancement/a.json": goal(`,"rewards":{"experience":1}`, "x")}, u.sits)
	p := s.join("Alice", nil)
	st := s.players[p.ID]
	st.meet(0)
	st.meet(0)
	s.Revoke(p.Entity, "a:a", "")
	st.meet(0)
	s.Prepare(s.env.Items, s.env.Loot)()
	if s.turns(1, p); p.XP.Total != 1 {
		t.Errorf("paid %d times", p.XP.Total)
	}
}

func TestAddAndRemove(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x"), "data/a/advancement/b.json": goal(`,"parent":"a:a"`+drawn, "x")}, nil)
	p := s.join("Alice", compound(t, `{advancements:{"p:old":{criteria:{x:5L},done:1b}}}`))
	s.Grant(p.Entity, "a:a", "x", true)
	s.turns(1, p)
	p.got = nil
	for what, c := range map[string]struct {
		files map[key.Key][]byte
		want  error
	}{
		"a name that is taken": {files("a:a", goal("", "x")), ErrTaken},
		"no parent":            {files("p:a", goal("", "x"), "p:b", goal(`,"parent":"p:c"`, "x")), errAlone},
		"a circle":             {files("p:a", goal(`,"parent":"p:b"`, "x"), "p:b", goal(`,"parent":"p:a"`, "x")), errAlone},
	} {
		if err := s.Add(c.files); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, doc := range []string{``, `{`, `[]`, `{"criteria":{}}`, `{"criteria":{"x":{"trigger":"No Name"}}}`} {
		if err := s.Add(files("p:a", doc)); err == nil {
			t.Errorf("%q was added", doc)
		}
	}
	if err := s.Add(files("P:a", goal("", "x"))); err == nil {
		t.Error("a bad name was added")
	}
	if len(s.Advancements()) != 2 {
		t.Error("left behind:", s.Advancements())
	}
	if err := s.Add(files("p:z", goal(`,"parent":"p:old"`+drawn, "x"), "p:old", goal(`,"parent":"a:a"`+drawn, "x"))); err != nil {
		t.Fatal(err)
	}
	if !s.Has(p.Entity, "p:old", "") {
		t.Error("what was saved of it is lost")
	}
	s.turns(1, p)
	got := taken[*out.Advancements](p)
	if len(got) != 1 || len(got[0].Removed) != 2 || len(got[0].Added) != 4 || len(got[0].Progress) != 4 {
		t.Errorf("the client got %+v", got)
	}
	at := func(s *scene) (places []string) {
		for _, a := range s.tree.all {
			places = append(places, fmt.Sprint(a.Name, a.X, a.Y))
		}
		return places
	}
	if now, want := at(s), at(newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x"), "data/a/advancement/b.json": goal(`,"parent":"a:a"`+drawn, "x"),
		"data/p/advancement/z.json": goal(`,"parent":"p:old"`+drawn, "x"), "data/p/advancement/old.json": goal(`,"parent":"a:a"`+drawn, "x")}, nil)); !slices.Equal(now, want) {
		t.Errorf("drawn at %v, want %v", now, want)
	}
	if s.Remove("a:b") || s.Remove("p:no") || !s.Remove("p:old") || s.Remove("p:old") {
		t.Error("the wrong ones can be removed")
	}
	if err := s.Add(files("p:old", goal("", "x"))); !errors.Is(err, ErrTaken) {
		t.Error("one with others below was replaced:", err)
	}
	s.sound(p)
}

// One with the same name for every message, and one with another name.
func TestManyMessages(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal(drawn, "x")}, nil)
	p := s.join("Alice", nil)
	for i := range 3 * mostRemoved {
		for _, name := range []key.Key{"p:same", key.Key(fmt.Sprintf("p:%d", i))} {
			if err := s.Add(files(string(name), goal(drawn, "x", "y"))); err != nil {
				t.Fatal(err)
			}
			s.Grant(p.Entity, name, "", true)
			s.turns(1, p)
			if i%2 == 0 {
				s.Revoke(p.Entity, name, "")
			}
			s.Remove(name)
		}
	}
	s.sound(p)
	if n := len(s.Advancements()); n > mostRemoved+2 || len(s.tree.criteria) > 3*mostRemoved || s.tree.slots > 3*mostRemoved/2 {
		t.Errorf("%d advancements, %d criteria and %d slots", n, len(s.tree.criteria), s.tree.slots)
	}
	if !s.Has(p.Entity, key.Key(fmt.Sprintf("p:%d", 3*mostRemoved-1)), "") {
		t.Error("the last one is forgotten")
	}
	if saved := s.progress(p); saved.Len() != 0 {
		t.Error("saved", nbt.Format(saved))
	}
}
