package entities

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// unusual are values that beings may have instead of the usual ones. Where nothing is said, a number is one more and a switch turned.
var unusual = map[string]string{
	"Brain": `{memories:{"minecraft:gaze_cooldown_ticks":{value:5}}}`, "Inventory": `[{id:"minecraft:stone",count:2}]`, "variant": `"minecraft:cold"`,
	"sound_variant": `"minecraft:big"`, "Type": `"brown"`, "MainGene": `"lazy"`, "HiddenGene": `"weak"`, "Color": `3b`, "Pose": `{Head:[1f,2f,3f]}`, "SoundEvent": `"minecraft:block.anvil.land"`,
	"billboard": `"center"`, "transformation": `{left_rotation:[0f,0f,0f,1f],right_rotation:[0f,0f,0f,1f],translation:[1f,0f,0f],scale:[1f,2f,1f]}`,
	"block_state": `{Name:"minecraft:stone"}`, "item_display": `"gui"`, "text": `"hi"`, "alignment": `"left"`, "Moistness": `1000`, "ConversionTime": `900`, "anger_end_time": `90000L`,
}

func otherThan(t *testing.T, name string, v any) any {
	switch v := v.(type) {
	case int8:
		if name != "Color" && name != "ExplosionPower" && name != "text_opacity" {
			return 1 - v
		}
		return int8(3)
	case int32:
		if _, ok := unusual[name]; !ok {
			return v + 1
		}
	case float32:
		return v + 1
	case float64:
		return v + 1
	case string:
		if name == "block_state" {
			return "minecraft:stone"
		}
	}
	x, err := nbt.Parse(unusual[name])
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return x
}

// TestUsualData describes each kind of being as it is by itself, and with one value after the other that is not as usual.
func TestUsualData(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.env.Clock = func(*tick.Level) int64 { return 5 } // for those who are angry until then
		for i := range b.data.Entities {
			info := &b.data.Entities[i]
			if info.Is("Player") || !info.Summon {
				continue
			}
			kind := strings.TrimPrefix(string(info.Key), "minecraft:")
			for name, v := range b.usual[i].All() {
				at := geom.Vec3{X: 1.5, Y: 64, Z: 1.5}
				plain := b.load(t, kind, at)
				if got, _ := b.Describe(plain).Get(name); !nbt.Equal(got, v) {
					t.Errorf("%s: %s is %v, want %v", info.Key, name, got, v)
				}
				if b.Save(plain).Has(name) {
					t.Errorf("%s: the file names %s", info.Key, name)
				}
				if kind == "tadpole" && name == "FromBucket" { // which we do not tell from one that swims here by itself
					continue
				}
				other := otherThan(t, name, v)
				e := b.load(t, kind, at, name, other)
				if got, _ := b.Describe(e).Get(name); !nbt.Equal(got, other) {
					t.Errorf("%s: %s is %v, want %v", info.Key, name, got, other)
				}
				b.remove(plain, entity.Discarded)
				b.remove(e, entity.Discarded)
			}
		}
	})
}

// TestUsualDataOfPlayers reads the data of a player who has just come.
func TestUsualDataOfPlayers(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.t = t
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.pass(2)
		b.tells("new", b.SavePlayer(p), `{Brain:{memories:{}},PortalCooldown:0,SleepTimer:0s,seenCredits:0b,current_impulse_context_reset_grace_time:0,`+
			`spawn_extra_particles_on_fall:0b,FallFlying:0b,last_hurt_by_mob:-1b}`)
		now := b.data.Version.Protocol
		for name, want := range map[string]bool{"HurtByTimestamp": now < protocol26_2, "ignore_fall_damage_from_current_explosion": now < protocol26_1} {
			equal(t, name, b.SavePlayer(p).Has(name), want)
		}
		p.data = nbt.NewCompound().Put("seenCredits", int8(1))
		b.tells("of the file", b.SavePlayer(p), `{seenCredits:1b}`)
	})
}
