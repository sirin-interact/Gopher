package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func TestPluginsKnowTheMeal(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var seen []*item.Stack
	r.host.On(event.KindFoodLevelChange, func(e event.Event) { seen = append(seen, e.(*event.FoodLevelChange).It) })
	r.do(func() {
		p := r.people[entity.ID(c.id)].body
		r.entities.SetFood(p, 3)
		p.Meal = r.stones(1)
		r.entities.SetFood(p, 5)
	})
	if len(seen) != 2 || seen[0] != nil || seen[1] == nil || seen[1].Item != r.stones(1).Item {
		t.Errorf("heard of %v", seen)
	}
}
