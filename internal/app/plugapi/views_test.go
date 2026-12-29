package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestFieldsOfTheGame reads and changes what belongs to the game and not to a file.
func TestFieldsOfTheGame(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		for name := range views {
			if v, err := core.EntityMeta(cow, name); err != nil || v.(*nbt.Compound).Len() != 0 {
				t.Errorf("a cow has %s: %v, %v", name, v, err)
			}
			if err := core.EntitySetMeta(cow, name, int32(3)); err == nil {
				t.Errorf("a cow takes %s", name)
			}
		}
		for _, x := range []struct {
			field string
			value any
			want  string
		}{
			{"orbPause", int32(9), "9"}, {"score", int32(12), "12"},
			{"dread", nbt.NewCompound().Put("level", int32(9)).Put("since", int32(0)).Put("pause", int32(5)), "{level:4,since:0,pause:5}"},
			{"hunger", nbt.NewCompound().Put("quick", int32(30)), "{quick:30,slow:0,starve:0}"},
			{"died", nbt.NewCompound().Put("dimension", "minecraft:overworld").Put("pos", []int32{1, 2, 3}), `{dimension:"minecraft:overworld",pos:[I;1,2,3]}`},
			{"died", nbt.NewCompound(), "{}"},
		} {
			if err := core.EntitySetMeta(c.id, x.field, x.value); err != nil {
				t.Errorf("%s: %v", x.field, err)
			}
			if v, err := core.EntityMeta(c.id, x.field); err != nil || nbt.Format(v) != x.want {
				t.Errorf("%s is %s, %v, want %s", x.field, nbt.Format(v), err, x.want)
			}
		}
		r.wantErr("a death in no world", core.EntitySetMeta(c.id, "died", nbt.NewCompound().Put("dimension", "a:b").Put("pos", []int32{1, 2, 3})), ErrArgument)
		r.wantErr("keys", core.EntitySetMeta(c.id, "keys", int32(1)), ErrUnsupported)
		if v, _ := core.EntityMeta(c.id, "pack"); v != int32(-1) {
			t.Errorf("a resource pack that nobody has sent is %v", v)
		}
	})
}

// TestDeeds lets beings and players do things at once.
func TestDeeds(t *testing.T) {
	r := newRig(t)
	c, other := r.join("Steve"), r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		order := func(id int32, what string, v any) any {
			t.Helper()
			answer, err := core.EntityOrder(id, what, v)
			if err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			return answer
		}
		cow := r.spawnCow(r.here(3, 1, 3))
		_, err := core.EntityOrder(cow, "nonsense", nil)
		r.wantErr("nonsense", err, ErrUnsupported)
		_, err = core.EntityOrder(999999, "pick", nil)
		r.wantErr("nobody", err, ErrGone)
		hit := nbt.NewCompound().Put("type", "minecraft:player_attack").Put("by", c.id)
		if v := order(cow, "spares", hit); v != int8(0) {
			t.Errorf("a cow is spared: %v", v)
		}
		if err := core.EntitySetFlags(cow, 1<<FlagInvulnerable, 1<<FlagInvulnerable); err != nil {
			t.Fatal(err)
		}
		if v := order(cow, "spares", hit); v != int8(1) {
			t.Errorf("an invulnerable cow is hurt: %v", v)
		}
		lists := func(want int8) {
			t.Helper()
			if v := order(c.id, "list", nbt.NewCompound().Put("id", other.id)); v != want {
				t.Errorf("listed: %v, want %d", v, want)
			}
		}
		lists(1)
		if v := order(c.id, "list", nbt.NewCompound().Put("id", other.id).PutBool("on", false)); v != int8(1) {
			t.Errorf("taken off the list: %v", v)
		}
		lists(0)
		order(c.id, "list", nbt.NewCompound().Put("id", other.id).PutBool("on", true))
		lists(1)
		if v, _ := order(c.id, "sent", nil).([]int64); len(v) == 0 {
			t.Error("the client has no chunks")
		}
	})
	for _, x := range []struct {
		what string
		v    *nbt.Compound
		sent func() bool
	}{
		{"words", nbt.NewCompound().Put("how", int32(1)).Put("names", nbt.NewList(nbt.String, "a", "b")), func() bool { m := last[*out.ChatWords](c); return m != nil && m.How == 1 && len(m.Words) == 2 }},
		{"transfer", nbt.NewCompound().Put("host", "example.org").Put("port", int32(7)), func() bool { m := last[*out.Transfer](c); return m != nil && m.Host == "example.org" && m.Port == 7 }},
		{"tilt", nbt.NewCompound().Put("yaw", float32(90)).Put("to", c.id), func() bool { m := last[*out.HurtTilt](c); return m != nil && m.ID == c.id && m.Yaw == 90 }},
		{"links", nbt.NewCompound().Put("links", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("kind", int32(6)).Put("url", "https://example.org"))), func() bool {
			m := last[*out.Links](c)
			return m != nil && len(m.List) == 1 && m.List[0].Kind == 6
		}},
	} {
		r.do(func() {
			if _, err := r.api.Core().EntityOrder(c.id, x.what, x.v); err != nil {
				t.Error(err)
			}
		})
		if !x.sent() {
			t.Errorf("the client hears nothing of %s", x.what)
		}
	}
}

// TestSearches looks for blocks around a place.
func TestSearches(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		_, err := core.WorldFind(r.here(0, 5, 0), "nonsense", nil)
		r.wantErr("nonsense", err, ErrUnsupported)
		for _, what := range []string{"structure", "biome"} { // nobody makes land here
			if v, err := core.WorldFind(r.here(0, 5, 0), what, nbt.NewCompound().Put("names", nbt.NewList(nbt.String, "minecraft:plains"))); err != nil || v.(*nbt.Compound).Len() != 0 {
				t.Errorf("a %s: %v, %v", what, v, err)
			}
		}
		if v, err := core.WorldFind(r.here(0, 5, 0), "ruins", nbt.NewCompound().PutBool("chunk", true)); err != nil || v.(*nbt.List).Len() != 0 {
			t.Errorf("structures: %v, %v", v, err)
		}
		_, err = core.WorldFind(r.here(0, 5, 0), "interests", nbt.NewCompound().Put("names", nbt.NewList(nbt.String, "minecraft:nonsense")))
		r.wantErr("an unknown point of interest", err, ErrArgument)
	})
}
