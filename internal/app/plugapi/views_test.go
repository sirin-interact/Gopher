package plugapi

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestPlayersSpin lets a player spin, and no cow.
func TestPlayersSpin(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		spin := nbt.NewCompound().Put("ticks", int32(5)).Put("strength", 3.0).Put("item", nbt.NewCompound())
		for id, want := range map[int32]int8{c.id: 1, cow: 0} {
			if v, err := core.EntityOrder(id, "spin", spin); v != want || err != nil {
				t.Errorf("%v, %v, want %d", v, err, want)
			}
		}
		to := nbt.NewCompound().Put("to", nbt.NewList(nbt.Double, 1.0, 2.0, 3.0)).Put("turn", 5.0)
		for _, v := range []any{to.Clone().Put("lift", 10.0), nbt.NewCompound()} {
			if _, err := core.EntityOrder(cow, "gaze", v); err != nil {
				t.Errorf("gaze %v: %v", v, err)
			}
		}
	})
}

// TestFuseOfCreepers sets for how long the fuse of a creeper has burnt, and no longer than it can.
func TestFuseOfCreepers(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		creeper, err := core.WorldSpawn(r.here(6, 1, 6), r.typeOf("creeper"), nil, "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		for set, want := range map[int32]int32{12: 12, -3: 0, 9999: 30} {
			if err := core.EntitySetMeta(creeper, "swell", set); err != nil {
				t.Error(err)
			}
			if v, err := core.EntityMeta(creeper, "swell"); v != want || err != nil {
				t.Errorf("a fuse set to %d has burnt for %v ticks, %v", set, v, err)
			}
		}
		_ = core.EntitySetMeta(creeper, "Fuse", int16(-5))
		_ = core.EntitySetMeta(creeper, "swell", int32(1))
		if v, _ := core.EntityMeta(creeper, "swell"); v != int32(0) {
			t.Errorf("a fuse without a length has burnt for %v ticks", v)
		}
	})
}

// TestFieldsOfTheGame reads and changes what belongs to the game and not to a file.
func TestFieldsOfTheGame(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		for name := range views {
			if slices.Contains([]string{"alight", "synced", "wishes", "friction", "inPeace", "leavesPeace", "airDrag", "weight", "gills", "alone", "passage", "stance", "unseen"}, name) { // everything can be, and has some
				continue
			}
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
			{"orbPause", int32(9), "9"}, {"score", int32(12), "12"}, {"luck", int32(7), "7"}, {"ignored", int8(1), "1b"}, {"alight", int8(1), "1b"},
			{"strikes", nbt.NewCompound().Put("since", int32(0)), "{since:0,pause:5.0d}"},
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
		if v, err := core.EntityGetNumber(c.id, uint16(NumAttackCooldown)); err != nil || math.Abs(v-0.1) > 1e-6 {
			t.Errorf("a hit right after another has the strength %v, %v", v, err)
		}
		r.wantErr("keys", core.EntitySetMeta(c.id, "keys", int32(1)), ErrUnsupported)
	})
}

// TestPluginsHurryPigs takes the ticks that a pig runs faster, and sends cows where only others go.
func TestPluginsHurryPigs(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		pig, err := core.WorldSpawn(r.here(6, 1, 6), r.typeOf("pig"), nil, "CUSTOM")
		if err != nil || pig == nobody {
			t.Fatalf("no pig: %d, %v", pig, err)
		}
		if err := core.EntitySetMeta(pig, "boost", nbt.NewCompound().Put("lasts", int32(200))); err != nil {
			t.Error(err)
		}
		if err := core.EntitySetMeta(pig, "boost", nbt.NewCompound().Put("over", int32(50))); err != nil {
			t.Error(err)
		}
		r.wantErr("too many ticks", core.EntitySetMeta(pig, "boost", nbt.NewCompound().Put("over", int32(201))), ErrArgument)
		if v, err := core.EntityMeta(pig, "boost"); err != nil || nbt.Format(v) != "{lasts:200,over:50}" {
			t.Errorf("a pig runs faster for %s, %v", nbt.Format(v), err)
		}
		for what, v := range map[string]int32{"joinCaravan": pig, "joinSchool": nobody, "roll": 1} {
			if did, err := core.EntityOrder(cow, what, v); err != nil || did != int8(0) {
				t.Errorf("a cow does %s: %v, %v", what, did, err)
			}
		}
		_, err = core.EntityOrder(cow, "joinSchool", int32(999999))
		r.wantErr("a fish that is gone", err, ErrGone)
	})
}

// TestPluginsGuideMobs keeps a slime where it is, and tells a cow what only others do.
func TestPluginsGuideMobs(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		slime, err := core.WorldSpawn(r.here(6, 1, 6), r.typeOf("slime"), nil, "CUSTOM")
		if err != nil || slime == nobody {
			t.Fatalf("no slime: %d, %v", slime, err)
		}
		for _, want := range []int8{1, 0, 1} {
			if v, err := core.EntityMeta(slime, "roams"); err != nil || v != want {
				t.Errorf("a slime hops around: %v, %v, want %d", v, err, want)
			}
			if err := core.EntitySetMeta(slime, "roams", 1-want); err != nil {
				t.Error(err)
			}
		}
		place := nbt.NewCompound().Put("dimension", "minecraft:overworld").Put("pos", []int32{1, 2, 3}).PutBool("on", true)
		stone := nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1))
		for what, v := range map[string]any{
			"provoke": c.id, "disturb": nbt.NewCompound().Put("to", nbt.NewList(nbt.Double, 1.0, 2.0, 3.0)), "explore": place, "canDig": int32(0), "drink": stone, "swallow": stone,
		} {
			if did, err := core.EntityOrder(cow, what, v); err != nil || did != int8(0) {
				t.Errorf("a cow does %s: %v, %v", what, did, err)
			}
		}
		if at, err := core.EntityOrder(cow, "findDig", int32(0)); err != nil || at.(*nbt.Compound).Len() != 0 {
			t.Errorf("a cow digs at %v, %v", at, err)
		}
		for what, v := range map[string]any{"provoke": cow, "explore": int32(0), "drink": nbt.NewCompound().Put("id", "minecraft:nonsense").Put("count", int32(1))} {
			_, err := core.EntityOrder(cow, what, v)
			r.wantErr(what, err, ErrArgument)
		}
	})
}

// TestPluginsOverruleTheGame asks for what plugins have said about friction and peaceful worlds.
func TestPluginsOverruleTheGame(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		drop, err := core.WorldDropItem(r.here(4, 3, 4), item.Stack{Item: r.item("minecraft:stone"), Count: 1}, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []struct {
			id    int32
			field string
			known bool
		}{{cow, "friction", true}, {drop, "friction", true}, {c.id, "friction", true}, {cow, "inPeace", true}, {drop, "inPeace", false}, {c.id, "inPeace", false}} {
			for _, said := range []int32{2, 1, 0} {
				if err := core.EntitySetMeta(x.id, x.field, said); (err == nil) != x.known {
					t.Errorf("%s of %d: %v", x.field, x.id, err)
				}
				if got, err := core.EntityMeta(x.id, x.field); err != nil || x.known && got != said {
					t.Errorf("%s of %d is %v, %v, want %d", x.field, x.id, got, err, said)
				}
				if goes, err := core.EntityMeta(cow, "leavesPeace"); err != nil || x.field == "inPeace" && x.known && goes != truth(said == 2) {
					t.Errorf("a cow with %d goes: %v, %v", said, goes, err)
				}
			}
			r.wantErr(x.field, core.EntitySetMeta(x.id, x.field, int32(3)), ErrArgument)
		}
		r.wantErr("leavesPeace", core.EntitySetMeta(cow, "leavesPeace", int8(1)), ErrUnsupported)
	})
}

// TestWhatBeingsTell asks a cow and a player for what the game keeps to itself.
func TestWhatBeingsTell(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		if err := core.EntitySetMeta(cow, "alone", int32(30)); err != nil {
			t.Error(err)
		}
		r.wantErr("a player alone", core.EntitySetMeta(c.id, "alone", int32(30)), ErrArgument)
		r.wantErr("a light cow", core.EntitySetMeta(cow, "weight", 0.5), ErrUnsupported)
		for _, x := range []struct {
			id    int32
			field string
			want  any
		}{{cow, "alone", int32(30)}, {cow, "weight", 0.08}, {cow, "gills", int8(0)}, {c.id, "weight", 0.08}, {c.id, "gills", int8(0)}} {
			if v, err := core.EntityMeta(x.id, x.field); err != nil || v != x.want {
				t.Errorf("%s of %d is %v, %v, want %v", x.field, x.id, v, err, x.want)
			}
		}
	})
}

// TestHarm tells what hurts somebody while plugins are asked about it.
func TestHarm(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		harm := func(id int32) string {
			v, err := core.EntityMeta(id, "harm")
			if err != nil {
				t.Error(err)
			}
			return nbt.Format(v)
		}
		heard := ""
		r.host.On(event.KindEntityDamage, func(e event.Event) { heard = harm(e.(*event.EntityDamage).ID) })
		kind := r.entities.Damage("minecraft:cactus")
		for _, x := range []struct {
			src  entities.Source
			want string
		}{
			{entities.Source{Type: kind.Type, By: r.people[entity.ID(c.id)].body.Entity}, fmt.Sprintf("{type:%d,by:%d,direct:-1}", kind.Type, c.id)},
			{entities.Source{Type: kind.Type, At: &geom.Vec3{X: 1, Y: 2, Z: 3}}, fmt.Sprintf("{type:%d,by:-1,direct:-1,at:[1.0d,2.0d,3.0d]}", kind.Type)},
		} {
			cow := r.spawnCow(r.here(3, 1, 3))
			r.entities.Hurt(r.levels[0].Ents.ByID(entity.ID(cow)), x.src, 1)
			if heard != x.want || harm(cow) != "{}" {
				t.Errorf("harmed by %s, want %s, and %s after it", heard, x.want, harm(cow))
			}
		}
	})
}

// TestShouldersAndBeds puts an animal on a shoulder of a player, and the player to bed.
func TestShouldersAndBeds(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		carries := func(what string, want int) {
			t.Helper()
			v, err := core.EntityMeta(c.id, "leftShoulder")
			if c, _ := v.(*nbt.Compound); err != nil || c.Len() != want {
				t.Errorf("%s: %v, %v", what, v, err)
			}
		}
		carries("nothing", 0)
		cow := nbt.NewCompound().Put("id", "minecraft:cow").Put("Health", float32(4))
		if err := core.EntitySetMeta(c.id, "leftShoulder", cow); err != nil {
			t.Error(err)
		}
		carries("a cow", 2)
		if v, err := core.EntityOrder(c.id, "freeShoulder", int32(1)); err != nil || !nbt.Equal(v, none()) {
			t.Errorf("the other shoulder is empty: %v, %v", v, err)
		}
		v, err := core.EntityOrder(c.id, "freeShoulder", int32(0))
		id, ok := v.(int32)
		if err != nil || !ok {
			t.Fatalf("the cow is %v, %v", v, err)
		}
		if info, err := core.EntityInfo(id); err != nil || info.Type != r.typeOf("cow") {
			t.Errorf("%+v, %v came off the shoulder", info, err)
		}
		if health, _ := core.EntityGetNumber(id, uint16(NumHealth)); health != 4 {
			t.Errorf("its health is %v", health)
		}
		carries("nothing any more", 0)
		r.wantErr("the shoulder of a cow", core.EntitySetMeta(id, "leftShoulder", cow), ErrArgument)
		if v, err := core.EntityOrder(c.id, "mend", int32(7)); err != nil || v != int32(7) {
			t.Errorf("nothing to mend: %v, %v", v, err)
		}

		pos := nbt.NewCompound().Put("pos", []int32{1, 2, 3})
		_, err = core.EntityOrder(c.id, "lie", pos)
		r.wantErr("a server without beds", err, ErrUnsupported)
		for _, want := range []bool{false, true} {
			r.api.game.Sleep = func(p *entities.Player, bed geom.BlockPos, forced bool) bool {
				if p.Name != "Steve" || bed != (geom.BlockPos{X: 1, Y: 2, Z: 3}) || forced != want {
					t.Errorf("%s is sent to %v, forced %v", p.Name, bed, forced)
				}
				return forced
			}
			if v, err := core.EntityOrder(c.id, "lie", pos.Clone().PutBool("forced", want)); err != nil || v != truth(want) {
				t.Errorf("sleeps %v, %v, want %v", v, err, want)
			}
		}

		far := geom.BlockPos{X: 111, Y: 2, Z: -40} // at the edge of a chunk
		r.api.game.Sleep = func(*entities.Player, geom.BlockPos, bool) bool {
			world := r.levels[0].Blocks
			return world.Column(far.Chunk()) != nil && world.Column(geom.BlockPos{X: far.X + 1, Z: far.Z}.Chunk()) != nil
		}
		if v, err := core.EntityOrder(c.id, "lie", nbt.NewCompound().Put("pos", []int32{far.X, far.Y, far.Z})); err != nil || v != truth(true) {
			t.Errorf("a bed in land that is not loaded yet: %v, %v", v, err)
		}
	})
}

// TestPosesAreFixed gives a player and a cow poses that they keep.
func TestPosesAreFixed(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow, lies := r.spawnCow(r.here(3, 1, 3)), int32(r.api.game.Entities.Types.Pose("sleeping"))
		for _, id := range []int32{c.id, cow} {
			is := func(what string, pose int32, fixed bool) {
				t.Helper()
				want := nbt.NewCompound().Put("pose", pose).PutBool("fixed", fixed)
				if v, err := core.EntityMeta(id, "stance"); err != nil || !nbt.Equal(v, want) {
					t.Errorf("%s: %v, %v", what, v, err)
				}
			}
			set := func(v *nbt.Compound) {
				if err := core.EntitySetMeta(id, "stance", v); err != nil {
					t.Error(err)
				}
			}
			is("at first", 0, false)
			set(nbt.NewCompound().Put("pose", lies).PutBool("fixed", true))
			is("fixed", lies, true)
			if e, err := r.api.entity(id); err != nil || r.api.flagsOf(e)&(1<<FlagSleeping) != 0 {
				t.Errorf("%d sleeps in its pose: %v", id, err)
			}
			set(nbt.NewCompound())
		}
		if v, _ := core.EntityMeta(c.id, "stance"); !nbt.Equal(v, nbt.NewCompound().Put("pose", int32(0)).PutBool("fixed", false)) {
			t.Errorf("a player does not stand up: %v", v)
		}
		r.wantErr("no such pose", core.EntitySetMeta(cow, "stance", nbt.NewCompound().Put("pose", int32(-1))), ErrArgument)
	})
}

// TestDeeds lets beings and players do things at once.
func TestDeeds(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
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
		if v, w := order(c.id, "save", nil), order(cow, "save", nil); v != int8(1) || w != int8(0) {
			t.Errorf("a player is saved: %v, a cow: %v", v, w)
		}
		if v, _ := order(c.id, "sent", nil).([]int64); len(v) == 0 {
			t.Error("the client has no chunks")
		}
	})
	r.do(func() {
		if _, err := r.api.Core().EntityOrder(c.id, "tilt", nbt.NewCompound().Put("yaw", float32(90)).Put("to", c.id)); err != nil {
			t.Error(err)
		}
	})
	if m := last[*out.HurtTilt](c); m == nil || m.ID != c.id || m.Yaw != 90 {
		t.Errorf("the client hears nothing of the tilt: %v", m)
	}
}

// TestMobsUseWhatTheyHold lets a cow use its empty hands, which it cannot.
func TestMobsUseWhatTheyHold(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		if v, err := core.EntityOrder(cow, "use", int32(0)); v != int8(0) || err != nil {
			t.Errorf("a cow with empty hands uses something: %v, %v", v, err)
		}
		for _, what := range []string{"finishUsing", "stopUsing"} {
			if _, err := core.EntityOrder(cow, what, nil); err != nil {
				t.Errorf("%s: %v", what, err)
			}
		}
		for _, n := range []Num{NumUsedFor, NumUseLeft} {
			if v, err := core.EntityGetNumber(cow, uint16(n)); v != 0 || err != nil {
				t.Errorf("a cow has used it for %v, %v", v, err)
			}
		}
	})
}

// TestPluginsExemptFromCollisions notes somebody with whom a cow does not collide.
func TestPluginsExemptFromCollisions(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		who := []int32{1, -2, 3, -4}
		for _, on := range []bool{true, false} {
			for _, want := range []int8{1, 0} {
				if did, err := core.EntityOrder(cow, "exempt", nbt.NewCompound().Put("who", who).PutBool("on", on)); err != nil || did != want {
					t.Errorf("exempt %v: %v, %v, want %d", on, did, err, want)
				}
			}
			v, err := core.EntityMeta(cow, "exempt")
			if all, _ := v.([]int32); err != nil || on != slices.Equal(all, who) {
				t.Errorf("with %v a cow has %v, %v", on, v, err)
			}
		}
		_, err := core.EntityOrder(cow, "exempt", int32(1))
		r.wantErr("nobody", err, ErrArgument)
	})
}

// TestDeedsOfProjectiles lets plugins hit somebody and set something off.
func TestDeedsOfProjectiles(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		shoot := func(name string) int32 {
			t.Helper()
			id, err := core.WorldSpawn(r.here(3, 9, 3), r.typeOf(name), nil, "CUSTOM")
			if err != nil || id == nobody {
				t.Fatalf("no %s: %d, %v", name, id, err)
			}
			return id
		}
		cow, trident := r.spawnCow(r.here(9, 1, 9)), shoot("trident")
		if v, err := core.EntityMeta(trident, "tridentDamage"); err != nil || v != 8.0 {
			t.Errorf("a trident does %v, %v", v, err)
		}
		if err := core.EntitySetMeta(trident, "tridentDamage", 3.0); err != nil {
			t.Error(err)
		}
		for id, want := range map[int32]int8{cow: 1, trident: 0} {
			if v, err := core.EntityOrder(trident, "canHit", id); err != nil || v != want {
				t.Errorf("a trident can hit %d: %v, %v, want %d", id, v, err, want)
			}
		}
		if v, err := core.EntityOrder(cow, "canHit", trident); err != nil || v != int8(0) {
			t.Errorf("a cow can hit: %v, %v", v, err)
		}
		if v, err := core.EntityOrder(trident, "hit", cow); err != nil || v != int8(1) {
			t.Errorf("a trident hits: %v, %v", v, err)
		}
		if v, err := core.EntityOrder(trident, "canHit", cow); err != nil || v != int8(0) {
			t.Errorf("a trident that has hit can hit: %v, %v", v, err)
		}
		if v, err := core.EntityGetNumber(cow, uint16(NumHealth)); err != nil || v != 7 {
			t.Errorf("a cow has %v left, %v", v, err)
		}
		if v, err := core.EntityOrder(shoot("splash_potion"), "goOff", nil); err != nil || v != int8(1) {
			t.Errorf("a potion goes off: %v, %v", v, err)
		}
		if v, err := core.EntityOrder(trident, "goOff", nil); err != nil || v != int8(0) {
			t.Errorf("a trident goes off: %v, %v", v, err)
		}
		_, err := core.EntityOrder(c.id, "hit", cow)
		r.wantErr("a player is thrown at a cow", err, ErrUnsupported)
		_, err = core.EntityOrder(trident, "hit", int32(999999))
		r.wantErr("nobody is hit", err, ErrGone)
	})
}

// TestWorkplacesThatAreTaken: plugins also look for those that a villager has, or for those that still have room.
func TestWorkplacesThatAreTaken(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core, l := r.api.Core(), r.levels[0]
		r.entities.LandArrives(l, l.Blocks.Column(geom.ChunkPos{}))
		composter := r.data.Blocks[r.data.ID("minecraft:block", "minecraft:composter")].Default
		near, distant := geom.BlockPos{X: 2, Y: 7, Z: 2}, geom.BlockPos{X: 6, Y: 7, Z: 2}
		for _, at := range []geom.BlockPos{near, distant} {
			if _, ok := l.Blocks.Set(at, composter); !ok {
				t.Fatal("there is no land")
			}
		}
		for _, taken := range []bool{false, true} {
			free, busy := []geom.BlockPos{near, distant}, []geom.BlockPos(nil)
			if taken {
				if !r.entities.Places(l).Take(near, ^places.Kinds(0)) {
					t.Error("nobody can take the composter")
				}
				free, busy = free[1:], free[:1]
			}
			for occupancy, want := range map[string][]geom.BlockPos{"": {near, distant}, "free": free, "taken": busy} {
				v, err := core.WorldFind(r.here(0, 5, 0), "interests", nbt.NewCompound().Put("names", nbt.NewList(nbt.String, "minecraft:farmer")).Put("occupancy", occupancy))
				if err != nil {
					t.Fatal(err)
				}
				var found []geom.BlockPos
				for _, x := range v.(*nbt.List).Items {
					at, _ := x.(*nbt.Compound).Get("pos")
					p := at.([]int32)
					found = append(found, geom.BlockPos{X: p[0], Y: p[1], Z: p[2]})
				}
				if !slices.Equal(found, want) {
					t.Errorf("with one taken %t, %q: found %v, not %v", taken, occupancy, found, want)
				}
			}
		}
	})
}

// rack has datapacks that nobody reads.
type rack struct {
	DataFiles
	packs []cmds.Pack
}

func (r rack) Packs(bool) []cmds.Pack { return r.packs }

func TestDatapacksNameTheirExperiments(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		r.api.game.Data = rack{packs: []cmds.Pack{{Name: "vanilla"}, {Name: "file/carts", Features: []key.Key{"minecraft:minecart_improvements", "my:own"}}}}
		list, err := r.api.Core().DataPacks(false)
		if err != nil || len(list) != 2 || len(list[0].Features) != 0 || !slices.Equal(list[1].Features, []string{"minecraft:minecart_improvements", "my:own"}) {
			t.Errorf("the plugins see %+v, %v", list, err)
		}
	})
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
