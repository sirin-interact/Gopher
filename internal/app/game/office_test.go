package game

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestOffice(t *testing.T) {
	r, _ := startWithAtlas(t)
	arena := r.create(arena(stoneFloor))
	a, b := r.join("Alice"), r.join("Bob")
	var saved atomic.Bool
	r.do(func() {
		o := r.Office()
		if len(o.Online()) != 2 || o.Online()[0].Name != "Alice" || !o.AddrOf(o.Online()[0].ID).IsValid() || o.AddrOf([16]byte{9}).IsValid() {
			t.Errorf("online are %+v", o.Online())
		}
		list, before := o.Rules()
		i := slices.IndexFunc(list, func(x cmds.Rule) bool { return x.Switch })
		o.SetRule(list[i].Name, 1-before[i])
		if _, values := o.Rules(); values[i] == before[i] || (rules{r.Game}).Rule(arena, list[i].Name) != values[i] {
			t.Error("the rule does not count everywhere")
		}
		o.SetDifficulty(3)
		o.SetAutosave(false)
		if o.Difficulty() != 3 || o.Autosave() {
			t.Errorf("difficulty %d, autosave %v", o.Difficulty(), o.Autosave())
		}
		o.SetAutosave(true)
		o.Say(text.Plain("to Bob"), true, [][16]byte{o.Online()[1].ID, {9}})
		o.Say(text.Plain("to all"), false, nil)
		o.Save(false, func(err error) { saved.Store(err == nil) })
	})
	r.until("the end of saving", saved.Load)
	r.do(func() {
		if begun, done := r.Office().Saves(); begun != 1 || done != 1 {
			t.Errorf("saved %d and %d times", begun, done)
		}
	})
	ended := func(c *client) string {
		why, gone := c.link.Closed()
		if !gone {
			return ""
		}
		return plain(why)
	}
	said := func(c *client, what string) bool {
		return has(c, func(m *out.SystemChat) bool { return plain(m.Text) == plain(text.Plain(what)) })
	}
	r.until("the messages", func() bool { return said(a, "to all") && said(b, "to all") })
	if said(a, "to Bob") || !said(b, "to Bob") {
		t.Error("the wrong player hears it")
	}
	r.do(func() {
		o := r.Office()
		if err := o.Allowed().Put(port.Access{ID: entity.UUID(idOf("Bob")).String(), Name: "Bob"}); err != nil {
			t.Fatal(err)
		}
		o.SetAllowlist(true, true)
	})
	r.until("that Alice has to go", func() bool { return ended(a) != "" })
	if ended(b) != "" {
		t.Error("Bob has to go although he is on the list")
	}
	r.do(func() { r.Office().Kick(r.Office().Online()[0].ID, text.Plain("bye")) })
	r.until("the end of Bob", func() bool { return ended(b) == plain(text.Plain("bye")) })
}

func TestOperatorsHearOfAFullDisk(t *testing.T) {
	r, _ := startWithAtlas(t)
	players := map[int]*client{}
	for level := range 5 {
		name := fmt.Sprint("Level", level)
		if level > 0 {
			if err := r.Office().Ops().Put(port.Access{ID: entity.UUID(idOf(name)).String(), Name: name, Level: level}); err != nil {
				t.Fatal(err)
			}
		}
		players[level] = r.join(name)
	}
	r.do(func() {
		r.Office().NearlyFull()
		r.Office().Say(text.Plain("over"), false, nil)
	})
	for level, c := range players {
		r.until("the message", func() bool {
			return has(c, func(m *out.SystemChat) bool { return plain(m.Text) == plain(text.Plain("over")) })
		})
		if got := has(c, func(*out.LowDisk) bool { return true }); got != (level >= 3) {
			t.Errorf("level %d hears of the disk: %v", level, got)
		}
	}
}

// A rule by its name is the one of the list, and one that is hidden there is not found either.
func TestRulesByName(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	all := rules{r.Game}
	r.do(func() {
		listed := map[key.Key]cmds.Rule{}
		for _, one := range all.Rules() {
			listed[one.Name] = one
		}
		names := append(slices.Clone(r.data.Reg[ruleRegistry].Keys), "minecraft:none", "pvp", "")
		for _, name := range names {
			want, known := listed[name]
			if got, ok := all.Find(name); ok != known || got != want {
				t.Errorf("%q is %+v, %t, want %+v, %t", name, got, ok, want, known)
			}
		}
		if len(listed) == 0 || len(listed) == len(r.data.GameRules) {
			t.Errorf("%d of %d rules are listed", len(listed), len(r.data.GameRules))
		}
	})
}
