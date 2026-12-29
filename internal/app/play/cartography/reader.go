package cartography

import (
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func itoa(n int32) string { return strconv.Itoa(int(n)) }

// Reader is a player as maps know him.
type Reader struct {
	body   *entities.Player
	client Client
	goods  Goods
	rev    uint64
	looked bool
	maps   []carried
	whole  int    // pictures that he may still get in this tick
	asked  uint64 // tick that whole is about
}

type carried struct {
	slot  int
	id    int32
	marks *nbt.Compound // of the item
}

// Join begins to show maps to a player.
func (a *Atlas) Join(body *entities.Player, client Client, goods Goods) {
	r := &Reader{body: body, client: client, goods: goods}
	a.readers = append(a.readers, r)
	a.byBody[body.ID] = r
}

func (a *Atlas) Leave(body *entities.Player) {
	r := a.byBody[body.ID]
	if r == nil {
		return
	}
	delete(a.byBody, body.ID)
	a.readers = slices.DeleteFunc(a.readers, func(o *Reader) bool { return o == r })
	for _, s := range a.live {
		s.unseat(r)
	}
}

// Renew sends a client everything again, because it may have forgotten it.
func (a *Atlas) Renew(body *entities.Player) {
	r := a.byBody[body.ID]
	for _, s := range a.live {
		if at := s.seats[r]; r != nil && at != nil {
			s.recall(at)
		}
	}
}

func (r *Reader) carries(a *Atlas) []carried {
	if rev := r.goods.Rev(); !r.looked || rev != r.rev {
		r.rev, r.looked, r.maps = rev, true, r.maps[:0]
		for i := range r.goods.Len() {
			st := r.goods.Get(i)
			if id, ok := a.number(st); ok {
				v, _ := a.opt.Items.Get(st, a.opt.Items.Types.MapDecorations)
				marks, _ := v.(*nbt.Compound)
				r.maps = append(r.maps, carried{i, id, marks})
			}
		}
	}
	return r.maps
}

func (r *Reader) holds(slot int) bool { return slot == r.body.Held || slot == inventory.Offhand }

// masked reports whether somebody wears something that keeps him off the maps of others.
func (a *Atlas) masked(r *Reader) bool {
	for slot := inventory.Feet; slot <= inventory.Head; slot++ {
		if st := r.goods.Get(slot); !st.Empty() && a.opt.Items.Tagged("minecraft:item", "minecraft:map_invisibility_equipment", st.Item) {
			return true
		}
	}
	return false
}

// frame is an item frame with a map in it.
type frame struct {
	e     *entity.Entity
	id    int32
	marks *nbt.Compound
	phase uint64
}

// Framed has to be called for every item frame that appears or gets another item.
func (a *Atlas) Framed(e *entity.Entity, st item.Stack) {
	id, ok := a.number(st)
	f := a.framed[e]
	if f != nil && (!ok || id != f.id) {
		a.unframe(f, e.Removed != entity.Unloaded)
		f = nil
	}
	if !ok {
		return
	}
	if f == nil {
		f = &frame{e: e, id: id, phase: uint64(uint32(e.ID)) % framesEvery}
		a.framed[e] = f
		a.frames = append(a.frames, f)
	}
	v, _ := a.opt.Items.Get(st, a.opt.Items.Types.MapDecorations)
	f.marks, _ = v.(*nbt.Compound)
}

// unframe forgets a frame, and takes its mark off the map when it is gone for good.
func (a *Atlas) unframe(f *frame, gone bool) {
	delete(a.framed, f.e)
	a.frames = slices.DeleteFunc(a.frames, func(o *frame) bool { return o == f })
	h, ok := f.e.Logic.(*entities.Hanging)
	if s := a.sheets[f.id]; gone && ok && s != nil && s.Map != nil && s.DropFrame(h.At) {
		s.stale = true
	}
}
