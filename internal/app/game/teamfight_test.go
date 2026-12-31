package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestIllagersOfTwoTeamsFight(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("gamemode creative Alice") // or he goes after her
		r.must("team add red")
		r.must("team add blue")
		r.must(`summon vindicator ~ ~ ~ {Johnny:1b}`)
		r.must(`summon pillager ~3 ~ ~ {NoAI:1b}`)
		johnny, pillager := r.being("vindicator"), r.being("pillager")
		hunts := func() (yes bool) {
			r.do(func() { yes = entities.TargetOf(johnny) == pillager.ID })
			return yes
		}
		var from int32
		r.do(func() { from = johnny.Age })
		r.until("some ticks have passed", func() (later bool) {
			if hunts() {
				t.Fatal("Johnny hunts an illager without a team")
			}
			r.do(func() { later = johnny.Age > from+100 })
			return later
		})
		r.must("team join red @e[type=vindicator]")
		r.must("team join blue @e[type=pillager]")
		r.until("Johnny hunts an illager of the other team", hunts)
	})
}

func TestVexesJoinTheTeamOfTheirEvoker(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		r.do(func() {
			if r.wild().Team(nil) != "" { // which panics as soon as somebody writes the name of the being
				t.Error("somebody is in a team on an empty board")
			}
		})
		r.join("Alice")
		r.must("team add red")
		r.must("summon villager ~4 ~ ~ {NoAI:1b,Health:1000f,attributes:[{id:\"minecraft:max_health\",base:1000d}]}")
		r.must("summon evoker ~ ~ ~")
		r.must("team join red @e[type=evoker]")
		r.until("the evoker has called its vexes", func() bool { return r.beings("vex") >= 3 })
		r.do(func() {
			for e := range r.main().level.Ents.(*entity.Index).All() {
				if e.Type != r.data.ID("minecraft:entity_type", "minecraft:vex") {
					continue
				}
				if team := r.teamOf(e); team == nil || team.Name != "red" {
					t.Errorf("a vex is in the team %v", team)
				}
			}
		})
	})
}
