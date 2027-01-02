package plugapi

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (r *rig) typeOf(name string) int32 {
	return int32(r.data.ID("minecraft:entity_type", key.MC(name)))
}

func (r *rig) here(x, y, z float64) Loc { return Loc{X: x, Y: y, Z: z} }

func (r *rig) spawnCow(at Loc) int32 {
	r.Helper()
	id, err := r.api.Core().WorldSpawn(at, r.typeOf("cow"), nil, "CUSTOM")
	if err != nil || id == nobody {
		r.Errorf("no cow: %d, %v", id, err)
	}
	return id
}

func TestExperienceOrbNumbers(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		id, err := core.WorldSpawn(r.here(3, 1, 3), r.typeOf("experience_orb"), nil, "CUSTOM")
		if err != nil || id == nobody {
			t.Fatal("no orb", err)
		}
		e, err := r.api.entity(id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Body.Vel == (geom.Vec3{}) {
			t.Error("the orb does not hop")
		}
		orb := e.Logic.(*entities.Orb)
		for _, n := range []int32{70000, 0, -1, math.MaxInt32, math.MinInt32, 4} {
			if err := core.EntitySetMeta(id, "DATA_VALUE", n); err != nil {
				t.Errorf("value %d: %v", n, err)
			}
			if err := core.EntitySetMeta(id, "Count", n); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"DATA_VALUE", "Count"} {
				if v, err := core.EntityMeta(id, key); err != nil || v != n {
					t.Errorf("%s: got %v, %v, want %d", key, v, err, n)
				}
			}
			if v, err := core.EntityGetNumber(id, uint16(NumExperience)); err != nil || v != float64(n) {
				t.Errorf("points %v, %v, want %d", v, err, n)
			}
			if e.Logic != orb || orb.Count != n || orb.Value != n {
				t.Errorf("the live orb changed: count %d, value %d, want %d", orb.Count, orb.Value, n)
			}
		}
	})
}

func TestEntityFacts(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(Loc{X: 4.5, Y: 1, Z: 4.5, Yaw: 90, Pitch: 10})
		info, err := core.EntityInfo(cow)
		if err != nil || info.ID != cow || info.Type != r.typeOf("cow") || info.At != (Loc{X: 4.5, Y: 1, Z: 4.5, Yaw: 90, Pitch: 10}) {
			t.Errorf("info: %+v, %v", info, err)
		}
		if at, err := core.EntityLoc(cow); err != nil || at != info.At {
			t.Errorf("place: %+v, %v", at, err)
		}
		if id, err := core.EntityByUUID(info.UUID); id != cow || err != nil {
			t.Errorf("by UUID: %d, %v", id, err)
		}
		if id, _ := core.EntityByUUID(idFor("Steve")); id != c.id {
			t.Errorf("player by UUID: %d, want %d", id, c.id)
		}
		if id, _ := core.EntityByUUID([16]byte{9}); id != nobody {
			t.Errorf("unknown UUID: %d", id)
		}
		for n, want := range map[Num]float64{NumWidth: float64(float32(0.9)), NumHealth: 10, NumMaxHealth: 10, NumVehicle: -1, NumKiller: -1, NumMaxAir: 300,
			NumBodyYaw: 90, NumAge: 0, NumPose: 0} {
			if v, err := core.EntityGetNumber(cow, uint16(n)); v != want || err != nil {
				t.Errorf("%v of the cow: %v, %v, want %v", n, v, err, want)
			}
		}
		for n, want := range map[Num]float64{NumHealth: 20, NumFood: 20, NumHeldSlot: 0, NumMode: 0, NumPreviousMode: -1, NumViewDistance: 3,
			NumSimulationDistance: 3, NumFlySpeed: float64(float32(0.1)), NumLevel: 0} {
			if v, err := core.EntityGetNumber(c.id, uint16(n)); v != want || err != nil {
				t.Errorf("%v of the player: %v, %v, want %v", n, v, err, want)
			}
		}
		_, err = core.EntityGetNumber(cow, uint16(NumFood))
		r.wantErr("food of a cow", err, ErrArgument)
	})
}

// TestEyesOfLargeBeings has a cow and a player of twice the usual size.
func TestEyesOfLargeBeings(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var cow int32
	eyes := func(id int32) float64 {
		v, err := r.api.Core().EntityGetNumber(id, uint16(NumEyeHeight))
		if err != nil {
			t.Error(err)
		}
		return v
	}
	var usual [2]float64
	r.do(func() {
		cow = r.spawnCow(Loc{X: 4.5, Y: 1, Z: 4.5})
		usual = [2]float64{eyes(cow), eyes(c.id)}
		for _, id := range []int32{cow, c.id} {
			if err := r.api.Core().EntitySetAttribute(id, int32(r.data.ID("minecraft:attribute", "minecraft:scale")), 2); err != nil {
				t.Error(err)
			}
		}
	})
	r.ticks(3)
	r.do(func() {
		if got := [2]float64{eyes(cow), eyes(c.id)}; usual[0] == 0 || math.Abs(got[0]-2*usual[0]) > 1e-6 || math.Abs(got[1]-2*usual[1]) > 1e-6 {
			t.Errorf("eyes at %v, want twice %v", got, usual)
		}
		at, _ := r.api.Core().EntityLoc(cow)
		shot, err := r.api.Core().EntityLaunch(cow, r.typeOf("cow"), geom.Vec3{Y: 1})
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := r.api.Core().EntityInfo(shot); math.Abs(info.At.Y-at.Y-2*usual[0]+belowEyes) > 1e-6 {
			t.Errorf("the shot of a large cow starts at %v", info.At)
		}
	})
}

func TestEntityFlags(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(4.5, 1, 4.5))
		for _, f := range []Flag{FlagSneaking, FlagSprinting, FlagSwimming, FlagInvisible, FlagGlowing, FlagGliding, FlagBurning, FlagSilent, FlagNoGravity,
			FlagInvulnerable, FlagNameShown, FlagPersistent, FlagNoAi, FlagLeftHanded, FlagAggressive, FlagPicksUp, FlagBaby} {
			for _, id := range []int32{cow, c.id} {
				if id == c.id && f >= FlagPersistent && f != FlagNameShown {
					continue
				}
				if err := core.EntitySetFlags(id, 1<<f, 1<<f); err != nil {
					t.Errorf("set %v: %v", f, err)
				}
				if info, _ := core.EntityInfo(id); info.Flags>>f&1 == 0 {
					t.Errorf("%v of %d is not set: %#x", f, id, info.Flags)
				}
				if v, _ := core.EntityGetNumber(id, uint16(NumFlags)); uint32(v)>>f&1 == 0 {
					t.Errorf("%v of %d is missing in the number", f, id)
				}
				if err := core.EntitySetFlags(id, 1<<f, 0); err != nil {
					t.Errorf("clear %v: %v", f, err)
				}
				if info, _ := core.EntityInfo(id); info.Flags>>f&1 != 0 {
					t.Errorf("%v of %d is still set", f, id)
				}
			}
		}
		r.wantErr("a flag that follows from something else", core.EntitySetFlags(cow, 1<<FlagOnGround, 0), ErrUnsupported)
		r.wantErr("a flying cow", core.EntitySetFlags(cow, 1<<FlagFlying, 1<<FlagFlying), ErrArgument)
		if err := core.EntitySetFlags(c.id, 1<<FlagMayFly|1<<FlagFlying, 1<<FlagMayFly|1<<FlagFlying); err != nil {
			t.Error(err)
		}
		if a := last[*out.Abilities](c); a.Flags != 2|4 {
			t.Errorf("abilities of somebody who flies: %+v", a)
		}
	})
}

func TestEntityNumbersCanBeSet(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		drop, err := core.WorldDropItem(r.here(4.5, 3, 4.5), item.Stack{Item: r.item("minecraft:stone"), Count: 3}, false)
		if err != nil {
			t.Fatal(err)
		}
		cow := r.spawnCow(r.here(4.5, 1, 4.5))
		for _, x := range []struct {
			id  int32
			n   Num
			v   float64
			err error
		}{
			{c.id, NumHealth, 7, nil}, {c.id, NumHealth, 21, ErrArgument}, {c.id, NumHealth, math.NaN(), ErrArgument}, {c.id, NumAbsorption, -1, ErrArgument},
			{c.id, NumMaxHealth, 40, nil}, {c.id, NumFood, 3, nil}, {c.id, NumFood, 21, ErrArgument}, {c.id, NumSaturation, 2, nil}, {c.id, NumExhaustion, 1, nil},
			{c.id, NumHeldSlot, 4, nil}, {c.id, NumHeldSlot, 9, ErrArgument}, {c.id, NumFire, 60, nil}, {c.id, NumFallen, 2.5, nil}, {c.id, NumAir, 100, nil},
			{c.id, NumImmuneFor, 11, nil}, {c.id, NumLastDamage, 3, nil}, {c.id, NumLevel, 5, nil}, {c.id, NumLevelBar, 0.5, nil}, {c.id, NumLevelBar, 2, ErrArgument},
			{c.id, NumTotalExperience, 90, nil}, {c.id, NumWalkSpeed, 0.25, nil}, {c.id, NumFlySpeed, 5, ErrArgument}, {c.id, NumFrozen, 20, nil},
			{c.id, NumJumping, 1, nil}, {c.id, NumJumping, 2, ErrArgument}, {cow, NumJumping, 1, nil}, {cow, NumJumping, 0, nil}, {drop, NumJumping, 1, ErrUnsupported},
			{c.id, NumFlightFall, 2, nil}, {c.id, NumFlightFall, 3, ErrArgument}, {cow, NumFlightFall, 1, ErrUnsupported},
			{c.id, NumPing, 3, ErrUnsupported}, {c.id, NumPortalCooldown, 9, nil}, {c.id, NumArrows, 2, nil}, {c.id, NumStingers, 1, nil},
			{c.id, NumArrowCooldown, 4, nil}, {c.id, NumStingerCooldown, 6, nil}, {cow, NumArrowCooldown, math.MaxInt32, nil}, {cow, NumStingerCooldown, 0, nil},
			{cow, NumArrowCooldown, -1, ErrArgument}, {c.id, NumStingerCooldown, 0.5, ErrArgument}, {drop, NumArrowCooldown, 0, ErrUnsupported},
			{drop, NumPickupDelay, 40, nil}, {drop, NumAge, 100, nil}, {drop, NumFire, 5, nil}, {drop, NumFallen, 1, nil}, {drop, NumHealth, 2, nil},
			{cow, NumBreedingAge, -24000, nil}, {cow, NumInLove, 600, nil}, {cow, NumFood, 1, ErrUnsupported},
		} {
			err := core.EntitySetNumber(x.id, uint16(x.n), x.v)
			if x.err != nil {
				r.wantErr("set "+x.n.String(), err, x.err)
				continue
			}
			if v, readErr := core.EntityGetNumber(x.id, uint16(x.n)); err != nil || readErr != nil || v != x.v {
				t.Errorf("%v: got %v, %v, %v, want %v", x.n, v, err, readErr, x.v)
			}
		}
		if m := last[*out.HeldSlot](c); m.Slot != 4 {
			t.Errorf("the client holds slot %d", m.Slot)
		}
		if info, _ := core.EntityInfo(cow); info.Flags>>FlagBaby&1 == 0 {
			t.Error("a cow with a negative age is grown up")
		}
	})
}

func TestZeroHealthKills(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.host.track("death", event.KindPlayerDeath)
	r.do(func() {
		if err := r.api.Core().EntitySetNumber(c.id, uint16(NumHealth), 0); err != nil {
			t.Error(err)
		}
		if !slices.Contains(r.host.log, "death") {
			t.Error("nobody heard of the death")
		}
		if err := r.api.Core().EntitySetNumber(c.id, uint16(NumHealth), 5); err != nil {
			t.Errorf("health of the dead: %v", err)
		}
		if v, _ := r.api.Core().EntityGetNumber(c.id, uint16(NumHealth)); v != 0 {
			t.Errorf("the dead have a health of %v", v)
		}
	})
}

func TestPlayerAttributesInRequestOrder(t *testing.T) {
	r := newRig(t)
	a, b := r.join("Steve"), r.join("Alex")
	speed := int32(r.data.ID("minecraft:attribute", "minecraft:movement_speed"))
	r.do(func() {
		core := r.api.Core()
		if err := core.EntitySetAttribute(a.id, speed, 0.5); err != nil {
			t.Fatal(err)
		}
		mods := []AttrMod{{Key: "a:first", Amount: 1, Passing: true}, {Key: "a:second", Amount: 1, Op: 2}}
		if err := core.EntitySetModifiers(a.id, speed, mods); err != nil {
			t.Fatal(err)
		}
		ids := []int32{b.id, -1, a.id, b.id}
		rows, err := core.ServerPlayerAttributes(ids, speed)
		if err != nil || len(rows) != len(ids) {
			t.Fatalf("read %d players: %v", len(rows), err)
		}
		for i, row := range rows {
			if row.ID != ids[i] {
				t.Fatalf("id %d: got %d, want %d", i, row.ID, ids[i])
			}
			if row.ID < 0 {
				continue
			}
			v, err := core.EntityAttribute(row.ID, speed)
			if err != nil || v == nil || v.Base != row.State.Base || v.Value != row.State.Value || !slices.Equal(v.Mods, row.State.Mods) {
				t.Errorf("row %d: got %+v, want %+v, %v", i, row.State, v, err)
			}
		}
		if rows[2].State.Value != 3 || !slices.Equal(rows[2].State.Mods, mods) {
			t.Errorf("modifiers: %+v", rows[2])
		}
		mods[1].Key = "a:" + strings.Repeat("x", 100)
		if err := core.EntitySetModifiers(a.id, speed, mods); err != nil {
			t.Fatal(err)
		}
		if got, err := core.ServerPlayerAttributes(ids, speed); err != nil || len(got) != 4 || got[2].ID != -1 || got[3].ID != b.id {
			t.Errorf("large answer: %v, %v", got, err)
		}
		if one, err := core.EntityAttribute(a.id, speed); err != nil || one == nil || !slices.Equal(one.Mods, mods) {
			t.Errorf("individual read: %+v, %v", one, err)
		}
		_, err = core.ServerPlayerAttributes(make([]int32, 129), speed)
		r.wantErr("too many players", err, ErrArgument)
		_, err = core.ServerPlayerAttributes(ids, -1)
		r.wantErr("unknown attribute", err, ErrArgument)
	})
}

func TestTeleport(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var asked []event.PlayerTeleport
	r.host.On(event.KindPlayerTeleport, func(e event.Event) { asked = append(asked, *e.(*event.PlayerTeleport)) })
	r.host.track("changed", event.KindPlayerChangedWorld)
	r.do(func() {
		core := r.api.Core()
		to := Loc{X: 100.5, Y: 2, Z: -40, Yaw: 10, Pitch: 5}
		if moved, err := core.EntityTeleport(c.id, to, "ENDER_PEARL", 1<<KeepYaw|1<<KeepPassengers); !moved || err != nil {
			t.Fatalf("teleport: %v, %v", moved, err)
		}
		if at, _ := core.EntityLoc(c.id); at != to {
			t.Errorf("the player is at %+v", at)
		}
		if len(asked) != 1 || asked[0].Cause != "ENDER_PEARL" || asked[0].To != to || asked[0].Flags != 1<<KeepYaw {
			t.Errorf("events: %+v", asked)
		}
		if r.levels[0].Blocks.Column(geom.ChunkPos{X: 6, Z: -3}) == nil {
			t.Error("the chunk is not loaded")
		}
		if _, err := core.EntityTeleport(c.id, Loc{X: math.NaN()}, "PLUGIN", 0); err == nil {
			t.Error("a teleport to nowhere works")
		}
		_, err := core.EntityTeleport(c.id, Loc{W: 9}, "PLUGIN", 0)
		r.wantErr("a teleport to no world", err, ErrGone)
		_, err = core.EntityTeleport(c.id, Loc{X: 1e12}, "PLUGIN", 0)
		r.wantErr("a teleport out of the world", err, ErrArgument)

		if moved, err := core.EntityTeleport(c.id, Loc{W: 1, X: 1, Y: 5, Z: 1}, "COMMAND", 0); !moved || err != nil {
			t.Fatalf("teleport to another world: %v, %v", moved, err)
		}
		if at, _ := core.EntityLoc(c.id); at.W != 1 {
			t.Errorf("the player is in world %d", at.W)
		}
		if !slices.Contains(r.host.log, "changed") {
			t.Error("nobody heard of the other world")
		}
		cow := r.spawnCow(r.here(3, 1, 3))
		if moved, err := core.EntityTeleport(cow, Loc{W: 1, X: 1, Y: 5, Z: 1}, "PLUGIN", 0); !moved || err != nil {
			t.Fatalf("teleport of a cow: %v, %v", moved, err)
		}
		if n := len(r.host.gone); n != 1 || r.host.gone[0].id != cow || r.host.gone[0].why != WhyWorld {
			t.Fatalf("the plugins heard %+v", r.host.gone)
		}
		if there, err := core.EntityInfo(r.host.gone[0].last.ID); err != nil || there.ID == cow || there.At.W != 1 {
			t.Errorf("the cow goes on as %+v, %v", there, err)
		}
		_, err = core.EntityInfo(cow)
		r.wantErr("the cow in its old form", err, ErrGone)
		if list, _ := core.WorldEntities(1, nil); len(list.All) != 2 {
			t.Errorf("%d entities in the other world", len(list.All))
		}
	})
	r.do(func() {
		if err := r.api.Core().EntityTeleportAsync(c.id, Loc{X: 300, Y: 4, Z: 300}, "PLUGIN", 0, 77); err != nil {
			t.Error(err)
		}
		if err := r.api.Core().EntityTeleportAsync(12345, Loc{X: 300, Y: 4, Z: 300}, "PLUGIN", 0, 78); err != nil {
			t.Error(err)
		}
	})
	r.heard("the end of the teleports", func() bool { return len(r.host.done) == 2 })
	r.do(func() {
		if at, _ := r.api.Core().EntityLoc(c.id); !r.host.done[77] || r.host.done[78] || at.X != 300 {
			t.Errorf("outcome %v, the player is at %+v", r.host.done, at)
		}
	})
}

func TestRiding(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		a, b := r.spawnCow(r.here(3, 1, 3)), r.spawnCow(r.here(5, 1, 3))
		for _, x := range []struct {
			on, rider int32
			want      bool
		}{{a, b, true}, {b, a, false}, {a, b, false}, {b, c.id, true}, {a, a, false}} {
			if ok, err := core.EntityRide(x.on, x.rider, true); ok != x.want || err != nil {
				t.Errorf("%d on %d: %v, %v", x.rider, x.on, ok, err)
			}
		}
		if list, _ := core.EntityRiders(a); !slices.Equal(list, []int32{b}) {
			t.Errorf("riders %v", list)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumVehicle)); int32(v) != b {
			t.Errorf("the player rides %v", v)
		}
		if ok, _ := core.EntityRide(a, b, false); !ok {
			t.Error("nobody got off")
		}
		if ok, _ := core.EntityEject(b); !ok {
			t.Error("nobody was thrown off")
		}
		if ok, _ := core.EntityEject(b); ok {
			t.Error("somebody was thrown off twice")
		}
	})
}

// TestRidersFollow checks that riders whom a plugin put on something go where it goes.
func TestRidersFollow(t *testing.T) {
	r := newRig(t)
	var rides []event.VehicleEnter
	r.host.On(event.KindVehicleEnter, func(e event.Event) {
		x := e.(*event.VehicleEnter)
		rides = append(rides, *x)
		x.Cancelled = x.ID == x.By+1
	})
	r.do(func() {
		core := r.api.Core()
		a, b, c := r.spawnCow(r.here(3, 1, 3)), r.spawnCow(r.here(5, 1, 3)), r.spawnCow(r.here(5, 1, 3))
		if ok, _ := core.EntityRide(b, a, true); ok {
			t.Error("a ride that a plugin refused")
		}
		for _, rider := range []int32{b, c} {
			if ok, _ := core.EntityRide(a, rider, true); !ok {
				t.Error("a cow has to carry whom a plugin puts on it")
			}
		}
		if ok, _ := core.EntityTeleport(a, r.here(9, 1, 9), "PLUGIN", 1<<KeepPassengers); !ok {
			t.Error("no teleport")
		}
		for _, rider := range []int32{b, c} {
			if at, _ := core.EntityLoc(rider); at.X != 9 || at.Z != 9 {
				t.Errorf("a rider is at %+v", at)
			}
		}
		if ok, _ := core.EntityRide(a, b, false); !ok || len(rides) != 4 || !rides[3].Exit || rides[3].By != b {
			t.Errorf("events %+v", rides)
		}
	})
}

func TestEntityState(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	speed := r.data.ID("minecraft:attribute", "minecraft:movement_speed")
	bonus := r.data.ID("minecraft:attribute", "minecraft:tempt_range")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		name := text.Plain("Berta")
		if err := core.EntitySetName(cow, &name, true); err != nil {
			t.Error(err)
		}
		if info, _ := core.EntityInfo(cow); info.Name == nil || *info.Name != name || info.Flags>>FlagNameShown&1 == 0 {
			t.Errorf("named cow: %+v", info)
		}
		if err := core.EntitySetName(cow, nil, false); err != nil {
			t.Error(err)
		}
		if info, _ := core.EntityInfo(cow); info.Name != nil {
			t.Errorf("a cow without a name: %+v", info)
		}
		if err := core.EntityVelocity(cow, geom.Vec3{X: 1}); err != nil {
			t.Error(err)
		}
		if info, _ := core.EntityInfo(cow); info.Vel.X != 1 {
			t.Errorf("speed %v", info.Vel)
		}
		r.wantErr("no speed", core.EntityVelocity(cow, geom.Vec3{X: math.Inf(1)}), ErrArgument)

		for _, id := range []int32{cow, c.id} {
			values := nbt.NewCompound().Put("plugin:key", int32(5))
			if err := core.EntitySetPDC(id, values); err != nil {
				t.Error(err)
			}
			if v, err := core.EntityPDC(id); err != nil || v.(*nbt.Compound).Len() != 1 {
				t.Errorf("values %v, %v", v, err)
			}
			form, _ := core.EntityMeta(id, "")
			if saved, _ := form.(*nbt.Compound).Compound("BukkitValues"); saved.Len() != 1 {
				t.Error("the values are not saved")
			}
			if err := core.EntitySetPDC(id, nbt.NewCompound()); err != nil {
				t.Error(err)
			}
		}

		if err := core.EntitySetAttribute(c.id, int32(speed), 0.5); err != nil {
			t.Error(err)
		}
		mods := []AttrMod{{Key: "a:fast", Amount: 1, Op: 0}, {Key: "a:double", Amount: 1, Op: 2}}
		if err := core.EntitySetModifiers(c.id, int32(speed), mods); err != nil {
			t.Error(err)
		}
		if s, err := core.EntityAttribute(c.id, int32(speed)); err != nil || s.Base != 0.5 || s.Value != 3 || !slices.Equal(s.Mods, mods) {
			t.Errorf("attribute %+v, %v", s, err)
		}
		if err := core.EntitySetModifiers(c.id, int32(speed), mods[:1]); err != nil {
			t.Error(err)
		}
		if s, _ := core.EntityAttribute(c.id, int32(speed)); s.Value != 1.5 {
			t.Errorf("attribute with one modifier: %+v", s)
		}
		if s, err := core.EntityAttribute(c.id, int32(bonus)); s != nil || err != nil {
			t.Errorf("an attribute that players do not have: %+v, %v", s, err)
		}
		if err := core.EntitySetAttribute(c.id, int32(bonus), math.NaN()); err != nil {
			t.Error(err)
		}
		if s, err := core.EntityAttribute(c.id, int32(bonus)); err != nil || s == nil || s.Base != r.data.Attributes[bonus].Default {
			t.Errorf("an attribute that only Steve has: %+v, %v", s, err)
		}
		_, err := core.EntityAttribute(c.id, 99)
		r.wantErr("an unknown attribute", err, ErrArgument)

		if ok, err := core.EntityEffectAdd(c.id, 1, 200, 2, 1<<EffectFlagIcon); !ok || err != nil {
			t.Errorf("effect: %v, %v", ok, err)
		}
		b, _ := core.EntityEffects(c.id)
		if want := []byte{1, 0, 0, 0, 1, 0, 0, 0, 200, 0, 0, 0, 2, 0, 0, 0, 4}; !slices.Equal(b, want) {
			t.Errorf("effects %v, want %v", b, want)
		}
		if err := core.EntityEffectRemove(c.id, 1); err != nil {
			t.Error(err)
		}
		if b, _ := core.EntityEffects(c.id); binary.LittleEndian.Uint32(b) != 0 {
			t.Errorf("effects after the end: %v", b)
		}
	})
}

func TestEntityDamage(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var hits []event.EntityDamage
	r.host.On(event.KindEntityDamage, func(e event.Event) {
		x := e.(*event.EntityDamage)
		hits = append(hits, *x)
		x.Damage = 3
	})
	r.do(func() {
		core := r.api.Core()
		r.ether.difficulty = 2
		cow := r.spawnCow(r.here(3, 1, 3))
		attack := r.data.ID("minecraft:damage_type", "minecraft:mob_attack")
		if err := core.EntityDamage(c.id, 5, int32(attack), cow); err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].Cause != "ENTITY_ATTACK" || hits[0].By != cow || hits[0].Direct != cow || hits[0].ID != c.id {
			t.Errorf("events %+v", hits)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumHealth)); v != 17 {
			t.Errorf("health %v after a hit that a plugin made 3", v)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumLastDamage)); v == 0 {
			t.Error("no last damage")
		}
		r.wantErr("an unknown type of damage", core.EntityDamage(c.id, 5, 999, nobody), ErrArgument)
		r.wantErr("damage by somebody who is gone", core.EntityDamage(c.id, 5, int32(attack), 9999), ErrGone)
	})
}

// TestCausesOfDamage: plugins know more causes than the game has types of damage, and hear which block somebody has touched.
func TestCausesOfDamage(t *testing.T) {
	r := newRig(t)
	var cause string
	var block geom.BlockPos
	r.host.On(event.KindEntityDamage, func(e event.Event) {
		x := e.(*event.EntityDamage)
		cause, block, x.Cancelled = x.Cause, x.Block, true
	})
	r.do(func() {
		cow, err := r.api.entity(r.spawnCow(r.here(3, 1, 3)))
		if err != nil {
			t.Fatal(err)
		}
		here, floor := geom.BlockPos{X: 3, Y: 1, Z: 4}, "HOT_FLOOR"
		if r.data.Version.Protocol >= callsContact {
			floor = "CONTACT"
		}
		for _, c := range []struct {
			damage key.Key
			manner entities.Manner
			cause  string
			block  geom.BlockPos
		}{
			{"player_attack", entities.Plain, "ENTITY_ATTACK", noBlock}, {"player_attack", entities.Swept, "ENTITY_SWEEP_ATTACK", noBlock},
			{"magic", entities.Plain, "MAGIC", noBlock}, {"magic", entities.Poisoned, "POISON", noBlock},
			{"on_fire", entities.Plain, "FIRE_TICK", noBlock}, {"on_fire", entities.Melted, "MELTING", noBlock},
			{"cactus", entities.Plain, "CONTACT", noBlock}, {"cactus", entities.Touched, "CONTACT", here}, {"hot_floor", entities.Touched, floor, here},
		} {
			cause, block = "", geom.BlockPos{}
			r.entities.Hurt(cow, entities.Source{Type: r.data.ID("minecraft:damage_type", "minecraft:"+c.damage), Manner: c.manner, Block: here}, 1)
			if cause != c.cause || block != c.block {
				t.Errorf("%s in the manner %d is told as %s at %v", c.damage, c.manner, cause, block)
			}
		}
	})
}

func TestEquipment(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		boots := item.Stack{Item: r.item("minecraft:leather_boots"), Count: 1}
		if err := core.EntitySetEquip(c.id, 2, boots, 0); err != nil {
			t.Error(err)
		}
		if worn, err := core.EntityEquip(c.id); err != nil || len(worn) != 8 || worn[2] != boots {
			t.Errorf("worn %v, %v", worn, err)
		}
		if it, _ := core.PlayerInvItem(c.id, 36); it != boots {
			t.Errorf("slot of the boots: %v", it)
		}
		for i, place := range []int16{41, 42} {
			slot := uint8(6 + i)
			if err := core.EntitySetEquip(c.id, slot, r.stones(int32(slot)), -1); err != nil {
				t.Fatal(err)
			}
			if got, err := core.PlayerInvItem(c.id, place); err != nil || got != r.stones(int32(slot)) {
				t.Errorf("slot %d holds %v, %v", place, got, err)
			}
			if err := core.PlayerSetInvItem(c.id, place, boots); err != nil {
				t.Fatal(err)
			}
			if worn, err := core.EntityEquip(c.id); err != nil || worn[slot] != boots {
				t.Errorf("equipment %d after replacement: %v, %v", slot, worn, err)
			}
		}
		r.wantErr("a ninth place", core.EntitySetEquip(c.id, 8, boots, 0), ErrArgument)
	})
}

// TestSyncedView asks for all that clients are told at once.
func TestSyncedView(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		synced := func() *nbt.Compound {
			v, err := core.EntityMeta(cow, "synced")
			if err != nil {
				t.Fatal(err)
			}
			return v.(*nbt.Compound)
		}
		for _, name := range []any{"Berta", nbt.NewCompound()} {
			if err := core.EntitySetMeta(cow, "DATA_CUSTOM_NAME", name); err != nil {
				t.Fatal(err)
			}
			want := any("Berta")
			if name != want {
				want = nil
			}
			if got, _ := synced().Get("Entity.DATA_CUSTOM_NAME"); got != want {
				t.Errorf("clients are told the name %v, want %v", got, want)
			}
		}
		for name, v := range synced().All() {
			if one, err := core.EntityMeta(cow, name); err != nil || nbt.Format(one) != nbt.Format(v) {
				t.Errorf("%s is %s in one answer and %s, %v in the other", name, nbt.Format(v), nbt.Format(one), err)
			}
		}
	})
}

func TestComponentsOfBeings(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		for name, want := range map[string]string{"cow/variant": `{value:"minecraft:temperate"}`, "pig/variant": "{}", "custom_name": "{}", "custom_data": "{value:{}}"} {
			if v, err := core.EntityMeta(cow, "component:minecraft:"+name); err != nil || nbt.Format(v) != want {
				t.Errorf("%s of a cow: %v, %v, want %s", name, v, err, want)
			}
		}
		if err := core.EntitySetMeta(cow, "DATA_CUSTOM_NAME", "Berta"); err != nil {
			t.Error(err)
		}
		if v, err := core.EntityMeta(cow, "component:minecraft:custom_name"); err != nil || nbt.Format(v) != `{value:"Berta"}` {
			t.Errorf("the name of Berta: %v, %v", v, err)
		}
	})
}

func TestMeta(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		stone := item.Stack{Item: r.item("minecraft:stone"), Count: 3}
		drop, _ := core.WorldDropItem(r.here(4, 3, 4), stone, false)
		for _, x := range []struct {
			id     int32
			field  string
			value  any
			failed error
		}{
			{cow, "DATA_VARIANT_ID", "minecraft:warm", nil}, {cow, "DATA_VARIANT_ID", "minecraft:unknown", ErrArgument}, {cow, "DATA_BABY_ID", int8(1), nil},
			{cow, "DATA_HEAD", nbt.NewList(nbt.Float, float32(1), float32(2), float32(3)), nil}, {cow, "DATA_HEAD", int32(1), ErrArgument},
			{cow, "DATA_POSE", int32(5), nil}, {cow, "DATA_HEALTH_ID", float32(4), nil}, {cow, "ExplosionRadius", int8(3), nil},
			{cow, "SLEEPING_POS_ID", []int32{1, 2, 3}, nil}, {cow, "DATA_CUSTOM_NAME", "Berta", nil}, {drop, "PickupDelay", int16(33), nil},
			{cow, "Tags", nbt.NewList(nbt.String, "a", "b"), nil}, {drop, "Item", nbt.NewCompound(), ErrArgument},
		} {
			err := core.EntitySetMeta(x.id, x.field, x.value)
			if x.failed != nil {
				r.wantErr(x.field, err, x.failed)
				continue
			}
			got, readErr := core.EntityMeta(x.id, x.field)
			if err != nil || readErr != nil || nbt.Format(got) != nbt.Format(x.value) {
				t.Errorf("%s: %v, %v, %v, want %v", x.field, got, err, readErr, x.value)
			}
		}
		if v, err := core.EntityMeta(cow, "Nonsense"); err != nil || v.(*nbt.Compound).Len() != 0 {
			t.Errorf("a missing field: %v, %v", v, err)
		}
		if v, _ := core.EntityMeta(cow, "DATA_MOB_FLAGS_ID"); v != int8(0) {
			t.Errorf("a default: %v", v)
		}
		if err := core.EntitySetMeta(cow, "DATA_CUSTOM_NAME", nbt.NewCompound()); err != nil {
			t.Error(err)
		}
		if info, _ := core.EntityInfo(cow); info.Name != nil {
			t.Error("the name is still there")
		}
		if v, _ := core.EntityGetNumber(drop, uint16(NumPickupDelay)); v != 33 {
			t.Errorf("delay %v", v)
		}
		if it, _ := core.EntityItem(drop); it != stone {
			t.Errorf("item %v", it)
		}
		if err := core.EntitySetMeta(drop, "DATA_ITEM", r.items.Encode(stone.WithCount(9))); err != nil {
			t.Error(err)
		}
		if it, _ := core.EntityItem(drop); it != stone.WithCount(9) {
			t.Errorf("the client shows 9 stones, but the item is %v", it)
		}
	})
}

// TestSettersReachTheFile changes what clients see and looks at what is saved.
func TestSettersReachTheFile(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		e, _ := r.api.entity(cow)
		health := int32(r.data.ID("minecraft:attribute", "minecraft:max_health"))
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		check(core.EntitySetMeta(cow, "DATA_VARIANT_ID", "minecraft:warm"))
		check(core.EntitySetFlags(cow, 1<<FlagInvisible|1<<FlagCollides, 1<<FlagInvisible))
		check(core.EntitySetNumber(cow, uint16(NumFrozen), 30))
		check(core.EntitySetNumber(cow, uint16(NumMaxImmuneFor), 7))
		check(core.EntitySetModifiers(cow, health, []AttrMod{{Key: "a:stays", Amount: 1}, {Key: "a:passes", Amount: 2, Passing: true}}))
		// A setter that goes through the saved form must not bring the old state back.
		check(core.EntitySetMeta(cow, "LoveCause", []int32{1, 2, 3, 4}))
		saved := r.entities.Save(e)
		if v, _ := saved.String("variant"); v != "minecraft:warm" {
			t.Errorf("the file says %q", v)
		}
		for name, want := range map[string]int32{"TicksFrozen": 30, "Bukkit.invisible": 1} {
			if v, _ := saved.Int32(name); v != want {
				t.Errorf("%s is %d in the file", name, v)
			}
		}
		if flags, _ := core.EntityGetNumber(cow, uint16(NumFlags)); uint32(flags)&(1<<FlagInvisible|1<<FlagCollides) != 1<<FlagInvisible {
			t.Errorf("flags %b", uint32(flags))
		}
		if n, _ := core.EntityGetNumber(cow, uint16(NumMaxImmuneFor)); n != 7 {
			t.Errorf("it is safe for %v ticks after a hit", n)
		}
		state, _ := core.EntityAttribute(cow, health)
		if state.Value != 13 || len(state.Mods) != 2 || state.Mods[0].Passing == state.Mods[1].Passing {
			t.Errorf("health %+v", state)
		}
		text := nbt.Format(saved)
		if !strings.Contains(text, "a:stays") || strings.Contains(text, "a:passes") {
			t.Errorf("the file has %s", text)
		}
	})
}

// TestNewcomersHaveAWorld covers what appears by itself: handlers ask where it is before it is there.
func TestNewcomersHaveAWorld(t *testing.T) {
	r := newRig(t)
	look := func(id int32) {
		t.Helper()
		if at, err := r.api.Core().EntityLoc(id); err != nil || at.W != 0 {
			t.Errorf("it is in world %d, %v", at.W, err)
		}
	}
	births, shots := 0, 0
	r.host.On(event.KindCreatureSpawn, func(e event.Event) {
		x := e.(*event.CreatureSpawn)
		births++
		if x.Info.At.W != 0 {
			t.Errorf("a newborn is in world %d", x.Info.At.W)
		}
		look(x.Info.ID)
	})
	r.host.On(event.KindProjectileLaunch, func(e event.Event) {
		shots++
		look(e.(*event.ProjectileLaunch).ID)
	})
	r.do(func() {
		at := geom.Vec3{X: 3.5, Y: 1, Z: 3.5}
		if r.entities.Spawn(r.levels[0], registry.ID(r.typeOf("cow")), at, entities.Naturally) == nil {
			t.Error("no cow")
		}
		if r.entities.Shoot(r.levels[0], entities.Shot{Kind: registry.ID(r.typeOf("arrow")), At: at, Way: geom.Vec3{X: 1}, Force: 1}) == nil {
			t.Error("no arrow")
		}
	})
	if births != 1 || shots != 1 {
		t.Errorf("%d births and %d shots", births, shots)
	}
}

// TestWhatBeginsToFall: plugins hear of the block first, with an entity that they can look at although it is nowhere yet, and of the entity once the block is gone.
// Anti-lag plugins remove the entity at either moment.
func TestWhatBeginsToFall(t *testing.T) {
	for name, want := range map[string][]string{
		"nobody minds":      {"change", "leaves", "spawn", "there"},
		"change refused":    {"change"},
		"spawn refused":     {"change", "leaves", "spawn"},
		"removed at change": {"change", "leaves"},
		"removed at spawn":  {"change", "leaves", "spawn"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			var told []string
			from := geom.BlockPos{X: 3, Y: 1, Z: 3}
			hears := func(what string, id int32, cancelled *bool) {
				if told = append(told, what); name == "removed at "+what {
					if err := r.api.Core().EntityRemove(id); err != nil {
						t.Error(err)
					}
				}
				if at, err := r.api.Core().EntityLoc(id); name != "removed at "+what && (err != nil || at.W != 0 || at.X != 3.5 || at.Y != 1) {
					t.Errorf("%s: it is at %+v, %v", what, at, err)
				}
				*cancelled = name == what+" refused"
			}
			r.host.On(event.KindEntityChangeBlock, func(e event.Event) {
				x := e.(*event.EntityChangeBlock)
				if x.Block != from || x.To != 0 || x.W != 0 {
					t.Errorf("it changes %v in world %d to %d", x.Block, x.W, x.To)
				}
				hears("change", x.ID, &x.Cancelled)
			})
			r.host.On(event.KindCreatureSpawn, func(e event.Event) {
				x := e.(*event.CreatureSpawn)
				hears("spawn", x.Info.ID, &x.Cancelled)
			})
			r.do(func() {
				e := r.entities.Types.New(r.entities.NewID(), entity.UUID{1}, registry.ID(r.typeOf("cow"))) // the rig has no falling blocks, and any kind will do
				e.Body.Pos = from.Foot()
				e.Next = e.Body
				if r.entities.Loosen(e, r.levels[0], from, 0, func() { told = append(told, "leaves") }) {
					told = append(told, "there")
				}
				if there := r.levels[0].Ents.ByID(e.ID) == e; there != (want[len(want)-1] == "there") {
					t.Errorf("it is there: %t", there)
				}
			})
			if !slices.Equal(told, want) {
				t.Errorf("%v, want %v", told, want)
			}
		})
	}
}

func TestSpawning(t *testing.T) {
	r := newRig(t)
	var refuse bool
	var reasons []string
	r.host.On(event.KindCreatureSpawn, func(e event.Event) {
		x := e.(*event.CreatureSpawn)
		reasons = append(reasons, x.Reason)
		if _, err := r.api.Core().EntityInfo(x.Info.ID); err != nil {
			t.Errorf("a handler cannot look at what appears: %v", err)
		}
		x.Cancelled = refuse
	})
	r.do(func() {
		core := r.api.Core()
		id, err := core.WorldMake(r.here(3, 1, 3), r.typeOf("cow"), nbt.NewCompound().Put("Age", int32(-5)))
		if err != nil {
			t.Fatal(err)
		}
		if list, _ := core.WorldEntities(0, nil); len(list.All) != 0 {
			t.Errorf("the world has %+v", list)
		}
		if v, _ := core.EntityGetNumber(id, uint16(NumBreedingAge)); v != -5 {
			t.Errorf("age %v", v)
		}
		if ok, err := core.WorldAdd(id, "BREEDING"); !ok || err != nil {
			t.Errorf("add: %v, %v", ok, err)
		}
		_, err = core.WorldAdd(id, "BREEDING")
		r.wantErr("a cow that is there already", err, ErrState)
		refuse = true
		if id, err := core.WorldSpawn(r.here(3, 1, 3), r.typeOf("cow"), nil, "CUSTOM"); id != nobody || err != nil {
			t.Errorf("a refused cow: %d, %v", id, err)
		}
		if !slices.Equal(reasons, []string{"BREEDING", "CUSTOM"}) || len(r.host.gone) != 1 || r.host.gone[0].why != WhyDiscarded {
			t.Errorf("reasons %v, gone %+v", reasons, r.host.gone)
		}
		box := &Box{Min: geom.Vec3{X: 2, Y: 0, Z: 2}, Max: geom.Vec3{X: 4, Y: 4, Z: 4}}
		refuse = false
		stranger := r.entities.Spawn(r.levels[0], registry.ID(r.typeOf("pig")), geom.Vec3{X: 3, Y: 1, Z: 3}, entities.Naturally)
		stranger.Seen = false // as when no plugin listens to spawns
		if list, _ := core.WorldEntities(0, box); len(list.All) != 2 || len(list.Fresh) != 1 || list.Fresh[0].ID != int32(stranger.ID) {
			t.Errorf("in the box are %+v, where the plugins know the cow", list)
		}
		if list, _ := core.WorldEntities(0, box); len(list.All) != 2 || len(list.Fresh) != 0 {
			t.Errorf("a second look finds %+v", list)
		}
		if err := core.EntityRemove(id); err != nil {
			t.Error(err)
		}
		_, err = core.EntityInfo(id)
		r.wantErr("a removed cow", err, ErrGone)
		_, err = core.WorldSpawn(r.here(3, 1, 3), 99, nil, "CUSTOM")
		r.wantErr("an unknown type", err, ErrArgument)
		_, err = core.WorldSpawn(r.here(3, 1, 3), int32(r.data.ID("minecraft:entity_type", "minecraft:player")), nil, "CUSTOM")
		r.wantErr("a player", err, ErrArgument)
	})
}

// TestEntitiesOfAChunk compares with a look into the box of the chunk that leaves out what stands beside it, in the same order.
func TestEntitiesOfAChunk(t *testing.T) {
	r := newRig(t)
	random := rand.New(rand.NewPCG(1, 2))
	near := func() float64 {
		edge := float64(random.IntN(4)-1) * 16
		return [...]float64{edge, math.Nextafter(edge, -100), edge - 0.1, edge + 0.1, edge + random.Float64()*16}[random.IntN(5)]
	}
	r.do(func() {
		core := r.api.Core()
		for range 300 {
			e := r.entities.Spawn(r.levels[0], registry.ID(r.typeOf([]string{"cow", "pig"}[random.IntN(2)])), geom.Vec3{X: near(), Y: 1, Z: near()}, entities.Naturally)
			e.Seen = random.IntN(2) == 0
		}
		for x := int32(-3); x < 4; x++ {
			for z := int32(-3); z < 4; z++ {
				low := geom.Vec3{X: float64(x) * 16, Y: -1e8, Z: float64(z) * 16}
				var want []int32
				fresh := 0
				r.levels[0].Ents.InBox(geom.AABB{Min: low, Max: geom.Vec3{X: low.X + 16, Y: 1e8, Z: low.Z + 16}}, func(e *entity.Entity) bool {
					if p := e.Body.Pos; int32(math.Floor(p.X))>>4 == x && int32(math.Floor(p.Z))>>4 == z {
						want = append(want, int32(e.ID))
						if !e.Seen {
							fresh++
						}
					}
					return true
				})
				got, err := core.WorldChunkEntities(0, x, z)
				if err != nil || !slices.Equal(got.All, want) || len(got.Fresh) != fresh {
					t.Errorf("chunk %d %d has %v and %d new ones, want %v and %d: %v", x, z, got.All, len(got.Fresh), want, fresh, err)
				}
				if again, _ := core.WorldChunkEntities(0, x, z); !slices.Equal(again.All, want) || len(again.Fresh) != 0 {
					t.Errorf("chunk %d %d: a second look finds %+v", x, z, again)
				}
			}
		}
		_, err := core.WorldChunkEntities(707, 0, 0)
		r.wantErr("an unknown world", err, ErrGone)
	})
}

// Plugins see what armor, absorption and the like leave of a hit. When they only make it harder all of that counts again.
func TestLayersOfHits(t *testing.T) {
	r := newRig(t)
	r.join("Steve")
	var saw event.EntityDamage
	change := func(*event.EntityDamage) {}
	r.host.On(event.KindEntityDamage, func(e event.Event) {
		x := e.(*event.EntityDamage)
		saw = *x
		saw.Parts = slices.Clone(x.Parts)
		change(x)
	})
	r.do(func() {
		body := r.sessions.ByName("Steve").Body()
		for _, x := range []struct {
			what   string
			change func(*event.EntityDamage)
			costs  float64
		}{
			{"left alone", func(*event.EntityDamage) {}, 3},
			{"twice as hard", func(x *event.EntityDamage) { x.Damage *= 2 }, 8},
			{"without absorption", func(x *event.EntityDamage) {
				x.Parts = slices.Clone(x.Parts)
				x.Parts[entities.LayerAbsorption] = 0
			}, 5},
			{"without damage", func(x *event.EntityDamage) { x.Damage = 0 }, 0},
			{"with nonsense", func(x *event.EntityDamage) { x.Parts = []float64{1, 2} }, 3},
		} {
			l := entities.LivingOf(body)
			r.entities.SetHealth(body, 20)
			l.SetPause(0)
			l.Absorption = 2
			change = x.change
			r.entities.Hurt(body, r.entities.Damage("minecraft:cactus"), 5)
			if got := float64(20 - l.Health); math.Abs(got-x.costs) > 1e-4 {
				t.Errorf("%s: it costs %v, want %v", x.what, got, x.costs)
			}
			want := entities.Layers{entities.LayerBase: 5, entities.LayerAbsorption: -2}
			if saw.Damage != 5 || !slices.Equal(saw.Parts, want[:]) {
				t.Errorf("%s: plugins see %v and %v", x.what, saw.Damage, saw.Parts)
			}
		}
		for _, x := range []struct{ times, first, second, cost float64 }{{2, 3, 8, 16}, {2, 3, 5, 6}, {0.5, 10, 14, 7}} {
			l := entities.LivingOf(body)
			r.entities.SetHealth(body, 20)
			l.SetPause(0)
			l.Absorption = 0
			change = func(e *event.EntityDamage) { e.Damage *= x.times }
			r.entities.Hurt(body, r.entities.Damage("minecraft:cactus"), float32(x.first))
			r.entities.Hurt(body, r.entities.Damage("minecraft:cactus"), float32(x.second))
			if got := float64(20 - l.Health); math.Abs(got-x.cost) > 1e-4 {
				t.Errorf("a hit of %v and one of %v, each times %v, cost %v, want %v", x.first, x.second, x.times, got, x.cost)
			}
		}
		stone := r.entities.DropItem(r.homeOf().Level, body.Body.Pos, geom.Vec3{}, item.Stack{Item: r.data.ID("minecraft:item", "minecraft:stone"), Count: 1}, 0)
		if r.entities.Hurt(stone, r.entities.Damage("minecraft:cactus"), 1); saw.ID != int32(stone.ID) || saw.Parts != nil {
			t.Errorf("parts of a hit on an item: %+v", saw)
		}
	})
}

func TestTicksAsleep(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	slept := func() (v float64) {
		r.do(func() { v, _ = r.api.Core().EntityGetNumber(c.id, uint16(NumSleptFor)) })
		return v
	}
	if v := slept(); v != 0 {
		t.Errorf("awake for %v ticks", v)
	}
	r.do(func() {
		p := r.sessions.ByName("Steve").Body().Logic.(*entities.Player)
		at := blockAt(p.Body.Pos)
		if how := r.entities.GoToBed(p, entities.Bed{Head: at, Foot: at}, entities.Sleeps); how != entities.Sleeps {
			t.Fatal(how)
		}
	})
	r.until("some sleep", func() bool { return slept() > 2 })
}

// TestPlacesTellWhereMobsLook has a cow whose body stands another way than its head.
func TestPlacesTellWhereMobsLook(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		for _, n := range []Num{NumHeadYaw, NumBodyYaw} {
			if err := core.EntitySetNumber(cow, uint16(n), map[Num]float64{NumHeadYaw: 20, NumBodyYaw: 50}[n]); err != nil {
				t.Fatal(err)
			}
		}
		at, err := core.EntityLoc(cow)
		body, _ := core.EntityGetNumber(cow, uint16(NumBodyYaw))
		if at.Yaw != 20 || body != 50 || err != nil {
			t.Errorf("it looks to %v and stands to %v, %v", at.Yaw, body, err)
		}
	})
}
