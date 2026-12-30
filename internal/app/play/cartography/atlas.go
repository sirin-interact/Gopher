// Package cartography keeps the maps of a server, draws the land around those who hold one and shows the maps to everybody who carries
// or sees them.
//
// Everything here belongs to the tick goroutine, except for what a Batch of the publish phase does.
package cartography

import (
	"context"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Client is the connection of a player.
type Client interface {
	Send(out.Message)
	Queue(*buf.Frame)
	Pending() int // bytes that wait for a slow connection
	HidesAnybody() bool
	Hides(entity.UUID) bool
}

// Goods are the items that somebody carries.
type Goods interface {
	Rev() uint64
	Len() int
	Get(slot int) item.Stack
	Set(slot int, st item.Stack)
}

// Listener hears of maps before anybody sees them, and draws those that are not only of land.
type Listener interface {
	Began(*chart.Map)
	Render([]Look)
}

// Look asks for the picture of a map for some players. Those in Fresh have nothing of it yet.
type Look struct {
	ID         int32
	All, Fresh []entity.ID
}

type Options struct {
	Data  *registry.Data
	Items *item.Catalog
	Log   tick.Logger
	// Level returns an open level, or nil.
	Level func(key.Key) *tick.Level
	// Frames returns what the owner has decided about maps in item frames. Nil stands for the usual.
	Frames func(key.Key) Frames
	// Encode makes a frame of a message. The worker is one of the pool, or 0 for the tick goroutine.
	Encode func(worker int, m out.Message) *buf.Frame
	// Watchers calls f with the bodies of all players who see an entity.
	Watchers func(e *entity.Entity, f func(entity.ID))
	// Read returns the data of a map or of the last number, nil when there is none. Any goroutine.
	Read       func(name key.Key) (*nbt.Compound, error)
	Background work.Background
	Post       func(func()) // to the tick goroutine
	Listener   Listener     // may be nil
	// Seek looks for what a map leads to and calls done on the tick goroutine, or never when it cannot. It may be nil.
	Seek func(dim key.Key, zoom uint8, q chart.Quest, done func(*port.Found))
}

// Frames is about the maps in the item frames of a dimension.
type Frames struct {
	Marks int // the most of them that a map shows
	Every int // ticks between two updates
}

// UsualFrames are those without other settings.
var UsualFrames = Frames{Marks: 128, Every: framesEvery}

// Atlas knows the maps that somebody uses.
type Atlas struct {
	opt     Options
	painter *chart.Painter
	signs   *chart.Signs
	filled  registry.ID          // the item
	roofed  map[registry.ID]bool // by type of dimension

	sheets  map[int32]*sheet
	live    []*sheet // that somebody looks at
	born    []*sheet // that the listener has not heard of
	readers []*Reader
	byBody  map[entity.ID]*Reader
	frames  []*frame
	framed  map[*entity.Entity]*frame
	last    int32  // number of the last map that was made
	counted bool   // the last number is not in its file
	newest  uint64 // edition of all maps that were forgotten, so that a map read again never gets one from before
	now     uint64
	pens    []pen
	turn    int // of the pens, when there are more than a tick has time for
	work    []*sheet
	looks   []Look
}

const (
	LastNumber key.Key = "minecraft:maps/last_id" // the data with the number of the last map
	folder             = "minecraft:maps/"

	marksEvery  = 5  // ticks for maps that somebody carries
	framesEvery = 10 // for those in frames
	forgotten   = 25 // ticks after which somebody does not look any more
	keptFor     = 6000
	sweepEvery  = 20

	mostPens     = 64 // that draw in one tick
	restingEvery = 3  // turns of a pen around which nothing changes
	mostWhole    = 8  // pictures that one client gets in a tick
	mostEncoded  = 64 // whole pictures in one tick
	farBehind    = 256 << 10
	mostLooks    = 512 // of plugins in one tick
)

func New(o Options) *Atlas {
	a := &Atlas{opt: o, painter: chart.NewPainter(o.Data), signs: chart.NewSigns(o.Data), sheets: map[int32]*sheet{}, byBody: map[entity.ID]*Reader{},
		framed: map[*entity.Entity]*frame{}, last: -1, roofed: map[registry.ID]bool{}}
	a.filled = o.Items.Item("minecraft:filled_map")
	if types := o.Data.Reg["minecraft:dimension_type"]; types != nil {
		for id, about := range types.Values {
			roof, _ := about.Bool("has_ceiling")
			a.roofed[registry.ID(id)] = roof
		}
	}
	return a
}

// Open learns the last number from its file.
func (a *Atlas) Open(saved *nbt.Compound) {
	if n, ok := saved.Int32("map"); ok {
		a.last = n
	}
}

func nameOf(id int32) key.Key { return key.Key(folder + itoa(id)) }

// sheet returns the entry of a map, which may still be read or not exist.
func (a *Atlas) sheet(id int32) *sheet {
	s := a.sheets[id]
	if s == nil {
		s = &sheet{id: id, state: unread}
		a.sheets[id] = s
	}
	s.used = a.now
	return s
}

// want has a map read in the background.
func (a *Atlas) want(s *sheet) {
	if s.state != unread {
		return
	}
	s.state = reading
	a.opt.Background.Go(context.Background(), 0, func(context.Context, func()) {
		saved, err := a.opt.Read(nameOf(s.id))
		a.opt.Post(func() {
			if s.state == reading {
				a.arrive(s, saved, err)
			}
		})
	})
}

func (a *Atlas) arrive(s *sheet, saved *nbt.Compound, err error) {
	s.state = missing
	if err == nil && saved != nil {
		s.Map, err = chart.Read(s.id, saved)
	}
	if err != nil {
		a.opt.Log.Warnf("A map cannot be shown: %v", err)
		s.Map = nil
		return
	}
	if s.Map != nil {
		s.Edition, s.saved = a.newest, a.newest
		a.begin(s)
	}
}

func (a *Atlas) begin(s *sheet) {
	s.state, s.stale = ready, true
	if s.Quest != nil {
		s.note(s.Quest.Goal)
		if !s.Quest.Done && a.opt.Seek != nil {
			a.opt.Seek(s.Dim, s.Scale, *s.Quest, func(found *port.Found) { a.reach(s, found) })
		}
	}
	if a.opt.Listener != nil {
		a.born = append(a.born, s)
	}
}

// Map returns a map, and reads it at once when it has to. It is nil when there is none of this number.
func (a *Atlas) Map(id int32) *chart.Map {
	s := a.sheet(id)
	if s.state == unread || s.state == reading {
		saved, err := a.opt.Read(nameOf(id))
		a.arrive(s, saved, err)
	}
	return s.Map
}

// Of returns the map that an item stands for, or nil.
func (a *Atlas) Of(st item.Stack) *chart.Map {
	if id, ok := a.number(st); ok {
		return a.Map(id)
	}
	return nil
}

func (a *Atlas) number(st item.Stack) (int32, bool) {
	if st.Empty() || st.Patch == nil {
		return 0, false
	}
	v, ok := a.opt.Items.Get(st, a.opt.Items.Types.MapID)
	id, isNumber := nbt.AsInt64(v)
	return int32(id), ok && isNumber
}

func (a *Atlas) next() int32 {
	if a.last < math.MaxInt32 {
		a.last++
	}
	a.counted = true
	return a.last
}

func (a *Atlas) add(m *chart.Map) *chart.Map {
	s := a.sheet(m.ID)
	if m.Edition = a.newest; s.Map != nil {
		m.Edition = max(m.Edition, s.Edition)
	}
	m.Touched()
	s.Map = m
	a.begin(s)
	a.announce()
	return m
}

// announce tells the listener of all maps that it has not heard of.
func (a *Atlas) announce() {
	for len(a.born) > 0 {
		s := a.born[0]
		if a.born = a.born[1:]; s.Map != nil {
			a.opt.Listener.Began(s.Map)
		}
	}
	a.born = nil
}

// Create makes an empty map of the land around a place.
func (a *Atlas) Create(dim key.Key, x, z float64, scale uint8, tracking, unlimited bool) *chart.Map {
	m := chart.New(a.next(), dim, x, z, scale)
	m.Tracking, m.Unlimited = tracking, unlimited
	return a.add(m)
}

// Put makes a map under a number of its own, in place of the one that has it.
func (a *Atlas) Put(m *chart.Map) {
	if m.ID > a.last {
		a.last, a.counted = m.ID, true
	}
	a.add(m)
	a.sheets[m.ID].renew()
}

// Last returns the number of the last map, or -1.
func (a *Atlas) Last() int32 { return a.last }

// Crowds calls f with every map that somebody looks at. f must not keep the list.
func (a *Atlas) Crowds(f func(id int32, crowd []entity.ID)) {
	var crowd []entity.ID
	for _, s := range a.live {
		crowd = crowd[:0]
		for _, at := range s.order {
			crowd = append(crowd, at.r.body.ID)
		}
		if len(crowd) > 0 {
			f(s.id, crowd)
		}
	}
}

// Item returns the item of a map.
func (a *Atlas) Item(m *chart.Map) item.Stack {
	return a.opt.Items.With(item.Stack{Item: a.filled, Count: 1}, a.opt.Items.Types.MapID, m.ID)
}

// landmarks are the marks that keep a map from growing in a crafting grid before 26.3. Buried treasure is none of them.
var landmarks = map[string]bool{
	"minecraft:mansion": true, "minecraft:monument": true, "minecraft:jungle_temple": true, "minecraft:swamp_hut": true, "minecraft:trial_chambers": true,
	"minecraft:village_desert": true, "minecraft:village_plains": true, "minecraft:village_savanna": true, "minecraft:village_snowy": true, "minecraft:village_taiga": true,
}

// Grows reports whether a map can show more land in a crafting grid: it is not locked, has not the largest scale and shows no landmark.
func (a *Atlas) Grows(st item.Stack) bool {
	m := a.Of(st)
	if m == nil || m.Locked || m.Scale >= chart.Coarse || m.Quest != nil && !m.Quest.Done {
		return false
	}
	if _, known := a.opt.Data.TagsOf("minecraft:item")["minecraft:extendable_maps"]; known {
		return true // for the recipe asks for this tag, and maps to landmarks are other items
	}
	if m.Quest != nil && landmarks[item.Canonical(string(m.Quest.Decoration))] {
		return false
	}
	s := a.sheet(m.ID)
	for _, marks := range s.extra { // those of the item itself count once somebody has carried it
		for _, v := range marks.All() {
			mark, _ := v.(*nbt.Compound)
			if name, _ := mark.String("type"); landmarks[item.Canonical(name)] && len(a.placed(s, nil, v)) > 0 {
				return false
			}
		}
	}
	return true
}

// Known returns a map that is in memory already. One that is not will be there a little later.
func (a *Atlas) Known(id int32) *chart.Map {
	s := a.sheet(id)
	a.want(s)
	return s.Map
}

// Extend makes a map of the land around another one, a scale larger, and returns its number.
func (a *Atlas) Extend(id int32) int32 {
	if m := a.Map(id); m != nil && m.Scale < chart.Coarse {
		return a.add(m.Zoomed(a.next())).ID
	}
	return id
}

// Lock makes a copy that never changes again, and returns its number.
func (a *Atlas) Lock(id int32) int32 {
	if m := a.Map(id); m != nil {
		return a.add(m.Copy(a.next())).ID
	}
	return id
}

// Finish does what an item asks for that somebody has made of a map: a larger one has a map of its own. Nobody knows how often an offer is
// looked at, so this waits until it is taken.
func (a *Atlas) Finish(st item.Stack) item.Stack {
	v, _ := a.opt.Items.Get(st, a.opt.Items.Types.MapPostProcessing)
	what, _ := v.(string)
	if what == "" {
		return st
	}
	st = a.opt.Items.Without(st, a.opt.Items.Types.MapPostProcessing)
	id, ok := a.number(st)
	if !ok {
		return st
	}
	switch what {
	case "scale":
		id = a.Extend(id)
	case "lock":
		id = a.Lock(id)
	}
	return a.opt.Items.With(st, a.opt.Items.Types.MapID, id)
}

// Change lets f edit a map. All of it is shown and saved again.
func (a *Atlas) Change(id int32, f func(*chart.Map)) bool {
	m := a.Map(id)
	if m == nil {
		return false
	}
	f(m)
	m.Touched()
	a.sheets[id].renew()
	return true
}

// Unsaved is what a file does not know yet. Written has to be called on the tick goroutine once it does.
type Unsaved struct {
	Name    key.Key
	Edition uint64
	Body    *nbt.Compound
	Written func()
}

// Unsaved returns everything that has to be written, the last number first.
func (a *Atlas) Unsaved() (list []Unsaved) {
	if a.counted {
		last := a.last
		list = append(list, Unsaved{Name: LastNumber, Edition: uint64(uint32(last)) + 1, Body: nbt.NewCompound().Put("map", last), Written: func() { a.counted = a.last != last }})
	}
	for _, s := range a.sheets {
		if s.Map == nil || s.Edition == s.saved {
			continue
		}
		edition := s.Edition
		list = append(list, Unsaved{Name: nameOf(s.id), Edition: edition, Body: s.Save(), Written: func() { s.saved = max(s.saved, edition) }})
	}
	return list
}

// sweep forgets who does not look any more, and maps that nobody has used for long.
func (a *Atlas) sweep() {
	a.live = slices.DeleteFunc(a.live, func(s *sheet) bool {
		if (a.now+uint64(uint32(s.id)))%sweepEvery != 0 {
			return false
		}
		s.dropSeats(a.now)
		if len(s.seats) > 0 {
			return false
		}
		s.live = false
		s.release()
		return true
	})
	if a.now%keptFor != 0 {
		return
	}
	for id, s := range a.sheets {
		if !s.live && s.cover == nil && s.state != reading && s.used+keptFor < a.now && (s.Map == nil || s.Edition == s.saved) {
			if s.Map != nil {
				a.newest = max(a.newest, s.Edition)
			}
			delete(a.sheets, id)
		}
	}
}
