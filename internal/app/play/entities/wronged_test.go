package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (b *lab) tells(name string, c *nbt.Compound, want string) {
	b.t.Helper()
	x, err := nbt.Parse(want)
	if err != nil {
		b.t.Fatal(err)
	}
	for field, v := range x.(*nbt.Compound).All() {
		if got, ok := c.Get(field); v == int8(-1) && ok || v != int8(-1) && !nbt.Equal(got, v) { // -1b is for what must not be there
			b.t.Errorf("%s: %s is %v, want %v", name, field, got, v)
		}
	}
}

// TestDataNameAttackers reads the data of beings that somebody has hurt, which the official server fills for 101 ticks.
func TestDataNameAttackers(t *testing.T) {
	const nobody = `{last_hurt_by_mob:-1b,ticks_since_last_hurt_by_mob:-1b,last_hurt_by_player:-1b,last_hurt_by_player_memory_time:-1b}`
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 40.5, 64, 40.5)
	pig, _ := b.put("pig", 20.5, 64, 9.5)
	ints := func(id entity.UUID) string {
		return "[I;" + strings.ReplaceAll(strings.Trim(fmt.Sprint(uuidInts(id)), "[]"), " ", ",") + "]"
	}
	who := strings.NewReplacer("PIG", ints(pig.UUID), "ANNA", ints(p.UUID)).Replace
	z, m := b.put("zombie", 0.5, 64, 0.5)
	m.Stays, m.Still = true, true
	by := func(who *entity.Entity) {
		LivingOf(z).pause = 0
		b.Hurt(z, Source{Type: b.Damage(playerAttack).Type, By: who}, 0.5)
	}
	b.tells("nobody", b.Save(z), nobody)
	by(pig)
	b.tells("a pig", b.Save(z), who(`{last_hurt_by_mob:PIG,ticks_since_last_hurt_by_mob:0,last_hurt_by_player:-1b}`))
	b.pass(30)
	if err := b.Rewrite(z, b.Save(z)); err != nil {
		t.Fatal(err)
	}
	b.pass(70)
	b.tells("after 100 ticks", b.Save(z), who(`{last_hurt_by_mob:PIG,ticks_since_last_hurt_by_mob:100}`))
	b.pass(1)
	b.tells("after 101 ticks", b.Save(z), nobody)
	by(p.Entity)
	b.pass(40)
	b.tells("a player", b.Save(z), who(`{last_hurt_by_mob:ANNA,ticks_since_last_hurt_by_mob:40,last_hurt_by_player:ANNA,last_hurt_by_player_memory_time:60}`))
	c := b.Save(z)
	c.Delete(savedHurtBy)
	if err := b.Rewrite(z, c); err != nil {
		t.Fatal(err)
	}
	nobodyYet := nbt.NewCompound().Put("id", "minecraft:zombie").Put("Pos", doubles(geom.Vec3{Y: 64})).Put(savedHurtBy, []int32{1, 2, 3, 4}).Put(savedHurtFor, int32(3))
	stranger, err := b.Load(nobodyYet)
	if err != nil {
		t.Fatal(err)
	}
	b.tells("from a file, by somebody who is not there", b.Save(stranger), `{last_hurt_by_mob:[I;1,2,3,4],ticks_since_last_hurt_by_mob:3}`)
	if b.tells("a command makes it forget", b.Save(z), who(`{last_hurt_by_mob:-1b,last_hurt_by_player:ANNA}`)); b.AttackerOf(z) != nil {
		t.Error("it still knows who it was")
	}
	for _, odd := range []int32{math.MinInt32, math.MaxInt32} {
		c := nbt.NewCompound().Put("id", "minecraft:zombie").Put("Pos", doubles(geom.Vec3{X: 9, Y: 64})).Put("NoAI", int8(1)).Put(savedHurtBy, uuidInts(pig.UUID)).Put(savedHurtFor, odd).
			Put(savedSlayer, uuidInts(p.UUID)).Put(savedSlayerLeft, odd)
		z, err := b.Load(c)
		if err == nil {
			err = b.Enter(z, b.level)
		}
		if err != nil {
			t.Fatal(err)
		}
		b.pass(blameTicks + 2)
		b.tells(fmt.Sprint("with ", odd, " ticks in the file"), b.Save(z), nobody)
	}
	b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: pig}, 1)
	b.tells("the data of a player", b.SavePlayer(p), who(`{last_hurt_by_mob:PIG,ticks_since_last_hurt_by_mob:0}`))
}

// TestWhenItWasHurt reads the age at the last hit by somebody, which data name until 26.1.
func TestWhenItWasHurt(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.t = t
		b.blocks.Fill(-3, 63, -3, 6, 63, 3, "stone")
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		z, _ := b.put("zombie", 3.5, 64, 0.5)
		b.pass(2)
		b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: z}, 1)
		at := p.Age
		named := func(want int32) {
			t.Helper()
			if b.data.Version.Protocol >= protocol26_2 {
				want = -1
			}
			equal(t, "the age", number(b.SavePlayer(p), savedHurtAt, -1), want)
		}
		named(at)
		p.Age += blameTicks + 9
		named(at + blameTicks + 1) // when it forgot
	})
}

// TestDataOfEffects leaves out what is as usual, as the official server does.
func TestDataOfEffects(t *testing.T) {
	b := newLab(t, nil)
	cow := b.cow(1.5, 64, 1.5)
	id := b.effect("speed")
	b.AddEffect(cow, Effect{ID: id, Ticks: Endless, Flags: Visible | Icon}, ByOrder, nil)
	b.tells("plain", b.Save(cow), `{active_effects:[{id:"minecraft:speed",duration:-1,show_icon:1b}]}`)
	b.AddEffect(cow, Effect{ID: id, Level: 2, Ticks: 90, Flags: Ambient}, ByOrder, nil)
	b.tells("another above it", b.Save(cow),
		`{active_effects:[{id:"minecraft:speed",amplifier:2b,duration:90,ambient:1b,show_particles:0b,show_icon:0b,hidden_effect:{duration:-1,show_icon:1b}}]}`)
}

// TestSleepTimer counts the ticks in bed, and after them those in which the client gets bright again.
func TestSleepTimer(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	timer := func() int16 { v, _ := b.SavePlayer(p).Get("SleepTimer"); return v.(int16) }
	equal(t, "before", timer(), 0)
	b.GoToBed(p, Bed{Head: geom.BlockPos{Y: 64}, Foot: geom.BlockPos{Y: 64, Z: 1}, Way: geom.North}, Sleeps)
	b.pass(12)
	equal(t, "asleep", timer(), int16(p.Slept()))
	b.WakeUp(p)
	for n := range int16(12) {
		want := 100 + n
		if n >= 10 {
			want = 0
		}
		equal(t, "after it", timer(), want)
		b.pass(1)
	}
	b.GoToBed(p, Bed{Head: geom.BlockPos{Y: 64}, Foot: geom.BlockPos{Y: 64, Z: 1}, Way: geom.North}, Sleeps)
	b.pass(12)
	b.Hurt(p.Entity, b.Damage(anything), 1)
	equal(t, "woken by pain", timer(), 0)
	p.rose = p.Age
	b.Hurt(p.Entity, b.Damage("minecraft:generic_kill"), 1e9)
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	equal(t, "after its death", timer(), 0)
}
