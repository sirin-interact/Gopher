package scoreboard

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

type deaf struct{}

func (deaf) ObjectiveChanged(*Objective, Change)     {}
func (deaf) SlotChanged(Slot, *Objective)            {}
func (deaf) ScoreChanged(*Objective, string, *Score) {}
func (deaf) ScoreRemoved(*Objective, string)         {}
func (deaf) TeamChanged(*Team, Change)               {}
func (deaf) MembersChanged(*Team, []string, bool)    {}

// FuzzLoad reads boards that somebody has edited. What was read once stays the same from then on.
func FuzzLoad(f *testing.F) {
	f.Add(`{Objectives:[{Name:"a",CriteriaName:"minecraft.mined:minecraft.stone",DisplayName:"",format:{type:"blank"}},{Name:"b"}],PlayerScores:[{Name:"Alex",Objective:"a",Score:1,display:"x"}],
		DisplaySlots:{list:"a","sidebar.team.red":"b"},Teams:[{Name:"x",TeamColor:"red",Players:["Alex","Steve"],CollisionRule:"never",NameTagVisibility:"always"}],more:1b}`)
	f.Add(`{Objectives:[{Name:"a",Name:"b",RenderType:5}],PlayerScores:3,Teams:[{}],DisplaySlots:[]}`)
	f.Fuzz(func(t *testing.T, saved string) {
		v, _ := nbt.Parse(saved)
		c, ok := v.(*nbt.Compound)
		if !ok {
			return
		}
		b, _ := Load(deaf{}, c)
		written := b.Save(true)
		again, broken := Load(deaf{}, written)
		if len(broken) > 0 {
			t.Errorf("not readable any more: %v", broken)
		}
		if x, y := nbt.Sorted(again.Save(true)), nbt.Sorted(written); x != y {
			t.Errorf("%s became %s", y, x)
		}
		for _, o := range slices.Clone(b.Objectives()) {
			for _, owner := range o.Owners() {
				b.Reset(o, owner)
			}
			b.Remove(o)
		}
		for _, team := range slices.Clone(b.Teams()) {
			b.RemoveTeam(team)
		}
	})
}
