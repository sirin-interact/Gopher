package encounters

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// picky hears of what fireballs hit, and may object.
type picky struct {
	entities.Quiet
	no  bool
	met []*entity.Entity
}

func (x *picky) Striking(_ *entity.Entity, h *entities.Impact) bool {
	x.met = append(x.met, h.Entity)
	return !x.no
}

// TestPluginsAimFireballs needs no version pack: an item that hovers stands for the fireball of a dragon.
func TestPluginsAimFireballs(t *testing.T) {
	d, b := entitytest.New(), &lab{t: t}
	ents := must(entities.New(entities.Env{Data: d, Rules: b, Audience: crowd{b}}))
	level := &tick.Level{Dim: &world.Dimension{Key: overworld, Type: d.ID("minecraft:dimension_type", overworld), MinY: -64, Sections: 24}, Blocks: entitytest.NewBlocks(d, 8)}
	ents.AddLevel(level)
	enter := func(c *nbt.Compound) *entity.Entity {
		t.Helper()
		e := must(ents.Load(c))
		if e.Dim = level.Dim.Key; ents.Enter(e, level) != nil {
			t.Fatalf("no place for %s", nbt.Format(c))
		}
		return e
	}
	cow, orb := enter(being("minecraft:cow", at(20.5, 64, 0.5), 0)), enter(being("minecraft:experience_orb", at(20.5, 64, 5.5), 0))
	ears := &picky{no: true}
	s := &Service{ears: ears, known: known{fireball: d.ID("minecraft:entity_type", "minecraft:ominous_item_spawner")}, env: Env{
		Entities: func() *entities.Entities { return ents }, Audience: crowd{b}, Warn: t.Errorf,
	}}
	l := &land{Level: level, ents: level.Ents.(*entity.Index)}
	s.lands = []*land{l}
	clouds := func(what string, want int) {
		t.Helper()
		if n := l.ents.Count(d.ID("minecraft:entity_type", "minecraft:area_effect_cloud")); n != want {
			t.Errorf("%s: %d clouds, want %d", what, n, want)
		}
	}

	ball := enter(being("minecraft:ominous_item_spawner", at(20.5, 65, 1.5), 0))
	if s.IsBall(cow) || s.HitBall(cow, ball) || s.CanHitBall(cow, ball) || s.HitBall(ball, ball) {
		t.Error("a cow is a fireball, or one hits itself")
	}
	if !s.CanHitBall(ball, cow) || s.CanHitBall(ball, orb) {
		t.Error("it hits an orb, and no cow")
	}
	if !s.HitBall(ball, cow) || len(ears.met) != 1 || ears.met[0] != cow || ball.Removed != entity.Alive {
		t.Errorf("one that may not hit meets %v", ears.met)
	}
	clouds("one that may not hit", 0)
	if s.CanHitBall(ball, cow) {
		t.Error("it hits somebody who has let it through")
	}
	ears.no = false
	if !s.HitBall(ball, cow) || ball.Removed == entity.Alive {
		t.Error("it flies on")
	}
	clouds("one that hits", 1)
	if s.HitBall(ball, cow) {
		t.Error("it hits once more")
	}

	ball = enter(being("minecraft:ominous_item_spawner", at(0.5, 65, 1.5), 0).Put(dragonOwner, cow.UUID.Ints()))
	if s.CanHitBall(ball, cow) {
		t.Error("it hits before it has left its dragon")
	}
	if l.balls.mind(ball).away = true; !s.CanHitBall(ball, cow) {
		t.Error("it never hits its dragon")
	}
}
