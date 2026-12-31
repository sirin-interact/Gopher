package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestBossBarsSurviveARestart(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	r.join("Alice")
	r.must("bossbar add test:old Old")
	r.must("bossbar add test:gone Gone")
	r.must("bossbar set test:old max 50")
	r.must("bossbar set test:old value 20")
	r.must("bossbar set test:old color red")
	r.must("bossbar set test:old style notched_6")
	r.must("bossbar set test:old players Alice")
	r.must("bossbar remove test:gone")
	r.stop(server.ExitOK)

	saved := d.saved("minecraft:custom_boss_events")
	old, _ := saved.Compound("test:old")
	for _, part := range []string{`Max:50`, `Value:20`, `Color:"red"`, `Overlay:"notched_6"`, `Visible:1b`, `Players:[[I;`} {
		if text := nbt.Format(old); !strings.Contains(text, part) {
			t.Errorf("%s is missing in %s", part, text)
		}
	}
	if _, err := d.levels.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	d.put("minecraft:custom_boss_events", saved.Clone().Put("map:boss", nbt.NewCompound().Put("Name", "Boss").PutBool("DarkenScreen", true)))
	if err := d.levels.Close(); err != nil {
		t.Fatal(err)
	}
	r = start(t, d, nil)
	a := r.join("Alice")
	if !has(a, func(m *out.BossBar) bool { return m.Op == 0 && m.Value == 0.4 && m.Color == 2 && m.Style == 1 }) {
		t.Error("Alice does not see her bar again")
	}
	if said := r.run("bossbar list"); !strings.Contains(said, "bars.some") {
		t.Errorf("the bars are %s", said)
	}
	r.must("bossbar set map:boss players Alice")
	a.settle()
	if !has(a, func(m *out.BossBar) bool { return m.Op == 0 && m.Flags == 1 }) {
		t.Error("the bar of a map lost what it does")
	}
}

// What several see is made once for all of them.
func TestBarsForSeveral(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	seen := []*client{r.join("Alice"), r.join("Bob"), r.join("Carl")}
	r.must("bossbar add test:bar Bar")
	r.must("bossbar set test:bar players @a")
	r.must("bossbar set test:bar value 40")
	r.must("bossbar set test:bar players Alice")
	for i, want := range [][]uint8{{0, 2}, {0, 2, 1}, {0, 2, 1}} {
		seen[i].settle()
		var got []uint8
		for _, m := range seen[i].read() {
			if b, ok := m.(*out.BossBar); ok {
				got = append(got, b.Op)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s hears %d of the bar, want %d", seen[i].name, got, want)
		}
	}
}
