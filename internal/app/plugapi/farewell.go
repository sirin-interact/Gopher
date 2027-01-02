package plugapi

import "github.com/sirin-interact/gopher/internal/app/play/entities"

const mostFarewells = 4096

// farewells is why the last entities went that plugins know, who may ask for it afterwards.
type farewells struct {
	why  map[int32]entities.Exit
	ids  []int32 // the keys of why, from next on the oldest first
	next int
}

// note keeps the newest reason of each, as players come back under their number.
func (x *farewells) note(id int32, why entities.Exit) {
	if x.why == nil {
		x.why = map[int32]entities.Exit{}
	}
	if _, known := x.why[id]; known {
		// it keeps its place
	} else if len(x.ids) < mostFarewells {
		x.ids = append(x.ids, id)
	} else {
		delete(x.why, x.ids[x.next])
		x.ids[x.next] = id
		x.next = (x.next + 1) % mostFarewells
	}
	x.why[id] = why
}

// exitOf is empty for who is there or went too long ago.
func (a *API) exitOf(id int32) any {
	if why, ok := a.farewells.why[id]; ok {
		if _, err := a.entity(id); err != nil {
			return string(why)
		}
	}
	return none()
}
