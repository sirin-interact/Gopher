package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestPluginsPartBeings lets two stand in the same place, of which one collides with nobody or with everybody but the other.
func TestPluginsPartBeings(t *testing.T) {
	b := newMeadow(t, nil)
	kinds := []string{"player", "oak_boat", "minecart", "cow"}
	for _, kind := range kinds {
		for _, c := range []struct {
			what          string
			aloof, except bool // the cow, and the other one for it
			other         bool // the other one collides with nobody
			want          bool
		}{
			{what: "as usual", want: true}, {what: "not with this one", except: true}, {what: "with nobody", aloof: true}, {what: "only with this one", aloof: true, except: true, want: true},
			{what: "with one who collides with nobody", other: true}, {what: "with one who does not, as an exception", except: true, other: true},
		} {
			cow, m := b.put("cow", 0.5, 64, 0.5)
			m.Dull = true
			var o *entity.Entity
			switch kind {
			case "player":
				p, _ := b.join("Anna", 0.8, 64, 0.5)
				o = p.Entity
			case "cow":
				var n *Mob
				o, n = b.put(kind, 0.8, 64, 0.5)
				n.Dull = true
			default:
				o = b.launch(kind, 0.8, 64, 0.5)
			}
			if c.other && LivingOf(o) == nil {
				b.exit(o, entity.Discarded)
				b.exit(cow, entity.Discarded)
				continue
			}
			if m.Aloof = c.aloof; c.other {
				LivingOf(o).Aloof = true
			}
			equal(t, "changes", Exempt(cow, o.UUID, c.except), c.except)
			b.pass(10)
			if moved := cow.Body.Pos.X < 0.49 || o.Body.Pos.X > 0.81 || cow.Vehicle != 0; moved != c.want {
				t.Errorf("a cow that collides %s, and a %s are at %.2f and %.2f", c.what, kind, cow.Body.Pos.X, o.Body.Pos.X)
			}
			if p, ok := o.Logic.(*Player); ok {
				b.Leave(p)
			} else {
				b.exit(o, entity.Discarded)
			}
			b.exit(cow, entity.Discarded)
		}
	}
}

func TestPluginsKeepExceptions(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	pig, _ := b.put("pig", 5.5, 64, 0.5)
	stone := b.launch("minecart", 0.5, 64, 5.5)
	equal(t, "a minecart", Exempt(stone, pig.UUID, true) || Exempts(stone) != nil, false)
	equal(t, "nobody at first", len(Exempts(cow)), 0)
	equal(t, "takes nobody away", Exempt(cow, pig.UUID, false), false)
	equal(t, "one more", Exempt(cow, pig.UUID, true), true)
	equal(t, "the same again", Exempt(cow, pig.UUID, true), false)
	if err := b.Rewrite(cow, b.Save(cow)); err != nil {
		t.Fatal(err)
	}
	if all := Exempts(cow); len(all) != 1 || all[0] != pig.UUID {
		t.Errorf("with something else changed it has %v", all)
	}
	equal(t, "one less", Exempt(cow, pig.UUID, false), true)
	equal(t, "nobody in the end", len(Exempts(cow)), 0)
}
