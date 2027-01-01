package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// compoundIn reads data as files have it, or as people write it.
func compoundIn(data []byte) *nbt.Compound {
	if _, c, err := nbt.Decode(data); err == nil {
		return c
	}
	v, _ := nbt.Parse(string(data))
	c, _ := v.(*nbt.Compound)
	return c
}

// FuzzLoadPlayer lets somebody join whose file has anything in it.
func FuzzLoadPlayer(f *testing.F) {
	f.Add([]byte(`{Pos:[0d,64d,0d],Dimension:"minecraft:overworld",Health:-5f,playerGameType:9,SelectedItemSlot:-1,XpLevel:-7,XpP:NaNf,foodLevel:-1,foodSaturationLevel:1e38f,abilities:{flying:1b,flySpeed:-1f},
		Inventory:[{Slot:-106b,id:"minecraft:stone",count:99}],equipment:{head:{id:"minecraft:iron_helmet"}},active_effects:[{id:"minecraft:speed",duration:-1,amplifier:200b}],attributes:[{id:"minecraft:max_health",base:0d}]}`))
	f.Add([]byte(`{Pos:[1e300d,-1e300d,0d],Motion:[1e300d,0d,0d],Rotation:[1e38f,-1e38f],DeathTime:30000s,Air:-32768s,Fire:32767s,fall_distance:1e300d,LastDeathLocation:{dimension:"a:b",pos:[I;1,2,3]},respawn:{dimension:"",pos:[I;1]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		c := compoundIn(data)
		if c == nil {
			return
		}
		b := newMeadow(t, nil)
		p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
		p.Client = &testClient{}
		at := b.LoadPlayer(p, c)
		if at.Level == nil || b.blocks.Column(at.Pos.Block().Chunk()) == nil {
			at = Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}
		}
		b.Join(p, at)
		b.pass(25)
		if q := p.Body; math.IsNaN(q.Pos.X+q.Pos.Y+q.Pos.Z+q.Vel.X+q.Vel.Y+q.Vel.Z) || math.IsNaN(float64(p.Health+p.Food.Saturation)) {
			t.Errorf("is at %v and moves by %v, with %v and %+v", q.Pos, q.Vel, p.Health, p.Food)
		}
		saved := b.SavePlayer(p)
		if _, _, err := nbt.Decode(nbt.Encode(nil, "", saved)); err != nil {
			t.Fatalf("%s is no file: %v", nbt.Format(saved), err)
		}
	})
}

// FuzzLoad lets a being from a file or a command live for a while, whatever is in its data. What was saved can be loaded once more.
func FuzzLoad(f *testing.F) {
	for i, text := range []string{
		`{id:"minecraft:cow",Pos:[0d,64d,0d],Age:-5,InLove:3,Health:4f,Passengers:[{id:"minecraft:zombie",IsBaby:1b,equipment:{mainhand:{id:"minecraft:iron_sword"}}}]}`,
		`{id:"minecraft:villager",Pos:[1d,64d,1d],VillagerData:{type:"minecraft:plains",profession:"minecraft:farmer",level:9},Offers:{Recipes:[{buy:{id:"minecraft:wheat",count:2},sell:{id:"minecraft:emerald"},uses:-1,maxUses:0,priceMultiplier:1e9f}]},Brain:{memories:{"minecraft:home":{value:{pos:[I;0,64,0],dimension:"minecraft:overworld"}}}}}`,
		`{id:"minecraft:item",Pos:[0d,65d,0d],Item:{id:"minecraft:stone",count:99},Age:-32768s,PickupDelay:32767s,Motion:[1e300d,0d,-1e300d]}`,
		`{id:"minecraft:creeper",Pos:[2d,64d,0d],Fuse:-1s,ExplosionRadius:127b,ignited:1b,attributes:[{id:"minecraft:max_health",base:1e300d,modifiers:[{id:"a:b",amount:-1d,operation:"add_value"}]}]}`,
		`{id:"minecraft:arrow",Pos:[0d,66d,0d],Motion:[0d,NaNd,0d],damage:1e300d,PierceLevel:-1b,item:{id:"minecraft:arrow"},weapon:{id:"minecraft:bow"},Owner:[I;1,2,3,4]}`,
		`{id:"minecraft:slime",Pos:[0d,64d,2d],Size:2147483647,active_effects:[{id:"minecraft:speed",amplifier:-1b,duration:-1,show_icon:0b}],leash:[I;0,64,0]}`,
		`{id:"minecraft:horse",Pos:[0d,64d,0d],Tame:1b,Owner:[I;1,2],Items:[{Slot:-1b,id:"minecraft:stone"}],Rotation:[1e38f],CustomName:{text:"a",extra:[{}]}}`,
	} {
		f.Add(uint8(i), []byte(text))
	}
	f.Fuzz(func(t *testing.T, held uint8, data []byte) {
		c := compoundIn(data)
		if c == nil {
			return
		}
		b := newMeadow(t, nil)
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, err := b.Load(c)
		if err != nil {
			return
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		b.hold(p, []string{"wheat", "bucket", "shears", "stone"}[held%4], 3)
		b.Interact(p, e, Touch{})
		b.pass(5)
		if alive(e) {
			b.Attack(p, e)
		}
		b.pass(20)
		b.check(1)
		if !alive(e) {
			return
		}
		if q := e.Body; math.IsNaN(q.Pos.X + q.Pos.Y + q.Pos.Z + q.Vel.X + q.Vel.Y + q.Vel.Z) {
			t.Errorf("is at %v and moves by %v", q.Pos, q.Vel)
		}
		saved := b.Save(e)
		_, written, err := nbt.Decode(nbt.Encode(nil, "", saved))
		if err != nil {
			t.Fatalf("%s is no file: %v", nbt.Format(saved), err)
		}
		if again, err := b.Load(written); err != nil || again.Type != e.Type {
			t.Errorf("%s cannot be loaded again: %v", nbt.Format(saved), err)
		}
	})
}
