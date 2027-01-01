package building

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// What is said here and in jigsaw.go about the game was measured with the scripts jig1.py to jig33.py of the oracle: on 2335 structures of
// 28 kinds, and with small structures made for one question each, which jig_lab.py puts into a data pack.

const nothing = "minecraft:empty" // the name of a pool, a target or a joint that leads nowhere

// pool is what may come to a joint. Its cards are drawn without putting one back, so each of them is there as often as its weight says.
type pool struct {
	cards   []*element
	then    *pool // whose cards come after all of these
	tallest int32 // of its own cards
	dead    bool  // nothing comes to a joint with it, and no number is drawn
}

// high returns the height of the tallest card that can come from the pool.
func (p *pool) high() int32 { return max(p.tallest, p.then.tallest) }

// element is a card of a pool: one file, several files at the same place, a feature, or nothing.
type element struct {
	kind  string // as in the file of the pool, without what all have in common
	rigid bool   // it keeps its height, and does not follow the ground
	sides [4]posed
	takes uint64 // a bit for each name that its joints answer to, by the last bits of its number
	tall  int32  // the height of its box where small pieces make room for what comes into them

	template *template
	parts    []*element // of a list
	procs    []processor
	liquids  string
	feature  *feature.Placed
	saved    *nbt.Compound
}

// posed is an element in one of the four turns. Its places count from the corner that the turn goes around.
type posed struct {
	box    Box
	joints []joint // in the order in which the game has them before it mixes them
	ranked bool    // some of them come before others, whatever the numbers say
}

// joint is a jigsaw block.
type joint struct {
	at           geom.BlockPos
	front, top   geom.Face
	rolls        bool  // it takes joints with any top
	inner        bool  // it looks at a block of its own element
	name, target int32 // numbers of names, see Planner.word
	pool         *pool
	first        int32 // of two joints of a piece the one with the higher number comes first
	soon         int32 // of two pieces the one whose joint had the higher number goes on first
}

// anyName answers to every target.
const anyName = -1

// word gives a name a number, so that no joint has to compare letters.
func (p *Planner) word(name string) int32 {
	name = fullName(name)
	n, ok := p.words[name]
	if !ok {
		n = int32(len(p.words))
		p.words[name] = n
	}
	return n
}

func bit(name int32) uint64 {
	if name == anyName {
		return math.MaxUint64
	}
	return 1 << (uint(name) & 63)
}

// takesAt reports whether two joints can be put to each other.
func (j *joint) takesAt(o *joint) bool {
	return o.front == block.Opposite(j.front) && (o.name == j.target || o.name == anyName) && (j.rolls || o.top == j.top)
}

// fullName adds the namespace that is meant when a name has none.
func fullName(id string) string {
	if strings.Contains(id, ":") {
		return id
	}
	return "minecraft:" + id
}

// pool reads one with everything that it leads to. One that is not there is a dead one.
func (p *Planner) pool(id string) (*pool, error) {
	id = fullName(id)
	if v := p.pools[id]; v != nil {
		return v, nil
	}
	v := &pool{}
	v.then = v
	p.pools[id] = v
	raw, err := p.Files.JSON("template_pool", id)
	if errors.Is(err, fs.ErrNotExist) {
		v.dead = id != nothing
		return v, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	var f struct {
		Fallback string
		Elements []struct {
			Element json.RawMessage
			Weight  int
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	for _, one := range f.Elements {
		e, err := p.element(one.Element)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		for range one.Weight {
			v.cards = append(v.cards, e)
		}
		if e.kind != "empty" {
			v.tallest = max(v.tallest, e.sides[0].box.tall())
		}
	}
	if v.then, err = p.pool(f.Fallback); err != nil {
		return nil, err
	}
	v.dead = len(v.cards) == 0 && id != nothing || len(v.then.cards) == 0 && fullName(f.Fallback) != nothing
	return v, nil
}

type elementFile struct {
	Type       string            `json:"element_type"`
	Location   string            `json:"location"`
	Processors json.RawMessage   `json:"processors"`
	Projection string            `json:"projection"`
	Liquids    string            `json:"override_liquid_settings"`
	Elements   []json.RawMessage `json:"elements"`
	Feature    json.RawMessage   `json:"feature"`
}

func (p *Planner) element(raw json.RawMessage) (*element, error) {
	var f elementFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	e := &element{
		kind: strings.TrimSuffix(strings.TrimPrefix(f.Type, "minecraft:"), "_pool_element"), rigid: f.Projection == "rigid", liquids: f.Liquids,
		saved: nbt.NewCompound().Put("element_type", f.Type),
	}
	if e.kind == "empty" {
		return e, nil
	}
	e.saved.Put("projection", f.Projection)
	var err error
	switch e.kind {
	case "single", "legacy_single":
		err = p.readSingle(e, &f)
	case "list":
		err = p.readList(e, &f)
	case "feature":
		err = p.readFeature(e, &f)
	default:
		return nil, fmt.Errorf("%w: a %q in a pool", ErrUnsupported, f.Type)
	}
	if err != nil {
		return nil, err
	}
	p.fresh = append(p.fresh, e)
	for _, j := range e.sides[0].joints {
		e.takes |= bit(j.name)
	}
	return e, nil
}

func (p *Planner) readSingle(e *element, f *elementFile) error {
	var err error
	if e.template, err = p.template(f.Location); err != nil {
		return err
	}
	e.saved.Put("location", f.Location)
	var id string
	if json.Unmarshal(f.Processors, &id) == nil {
		e.saved.Put("processors", id)
	} else {
		var inside struct{ Processors []json.RawMessage }
		if err := json.Unmarshal(f.Processors, &inside); err != nil {
			return err
		}
		if len(inside.Processors) > 0 {
			return fmt.Errorf("%w: processors that are written in a pool", ErrUnsupported)
		}
		e.saved.Put("processors", nbt.NewCompound().Put("processors", nbt.NewList(nbt.End)))
	}
	if f.Liquids != "" {
		e.saved.Put("override_liquid_settings", f.Liquids)
	}
	own, err := p.processors(f.Processors)
	if err != nil {
		return err
	}
	// Markers of a single piece go away before jigsaw blocks give what they say, and those of an older one at the end, with the air and with what
	// the rules have made of other blocks. The ground counts for a piece that follows it after the rules, which see the old place.
	if e.kind == "single" {
		e.procs = append(e.procs, p.noMarkers)
	}
	e.procs = append(append(e.procs, unveil{}), own...)
	if !e.rigid {
		e.procs = append(e.procs, gravity{feature.SurfaceOfGround, -1})
	}
	if e.kind != "single" {
		e.procs = append(e.procs, p.noAir)
	}
	return p.readSides(e)
}

// readSides finds the joints of the template of an element and turns them. The game has them by height, then x, then z, whatever the order
// of the file is.
func (p *Planner) readSides(e *element) error {
	t := e.template
	if t.cells.len() == 0 {
		// A file that is not there. Nothing can be put to it, but it counts as two blocks for the tallest card of a pool.
		for i := range e.sides {
			e.sides[i].box = Box{-1, -1, -1, 0, 0, 0}
		}
		return nil
	}
	whole := t.box(structure.Unturned, geom.BlockPos{})
	var l []joint
	for i := range t.jigsaws {
		cell := int(t.jigsaws[i].cell)
		s, data := t.Palettes[0][t.cells.kinds[cell]], t.cells.holds(cell)
		way, _ := p.Data.BlockOf(s).Value(s, "orientation")
		front, top, _ := strings.Cut(way, "_")
		words := [3]string{nothing, nothing, nothing}
		for k, key := range [3]string{"name", "target", "pool"} {
			if w, ok := data.String(key); ok && w != "" {
				words[k] = w
			}
		}
		j := joint{at: t.cells.place(cell), front: faces[front], top: faces[top], name: p.word(words[0]), target: p.word(words[1])}
		// Only joints that look up or down may have another top, and they roll when nothing is said.
		how, _ := data.String("joint")
		j.rolls = how != "aligned"
		j.first, _ = data.Int32("selection_priority")
		j.soon, _ = data.Int32("placement_priority")
		n := block.Next(j.at, j.front)
		j.inner = whole.has(n.X, n.Y, n.Z)
		var err error
		if j.pool, err = p.pool(words[2]); err != nil { // pools lead to each other in circles, and each of them is known before it is read
			return err
		}
		l = append(l, j)
	}
	slices.SortStableFunc(l, func(a, b joint) int {
		return cmp.Or(cmp.Compare(a.at.Y, b.at.Y), cmp.Compare(a.at.X, b.at.X), cmp.Compare(a.at.Z, b.at.Z))
	})
	for turn := range e.sides {
		pose := structure.Pose{Turn: structure.Turn(turn)}
		s := &e.sides[turn]
		s.box = t.box(pose.Turn, geom.BlockPos{})
		for _, j := range l {
			j.at, j.front, j.top = pose.Block(j.at), pose.Face(j.front), pose.Face(j.top)
			s.ranked = s.ranked || j.first != l[0].first
			s.joints = append(s.joints, j)
		}
	}
	return nil
}

var faces = map[string]geom.Face{"down": geom.Down, "up": geom.Up, "north": geom.North, "south": geom.South, "west": geom.West, "east": geom.East}

// readList reads files that are put to the same place. Only the joints of the first one count, and the box is around all of them.
func (p *Planner) readList(e *element, f *elementFile) error {
	if len(f.Elements) == 0 {
		return errors.New("a list without elements")
	}
	l := nbt.NewList(nbt.CompoundKind)
	for i, raw := range f.Elements {
		part, err := p.element(raw)
		if err != nil {
			return err
		}
		if part.kind == "empty" {
			return fmt.Errorf("%w: nothing as a part of a list", ErrUnsupported)
		}
		part.rigid = e.rigid
		part.saved.Put("projection", f.Projection)
		l.Items = append(l.Items, part.saved)
		e.parts = append(e.parts, part)
		for turn := range e.sides {
			if s := &e.sides[turn]; i == 0 {
				*s = part.sides[turn]
			} else {
				s.box = s.box.with(part.sides[turn].box)
			}
		}
	}
	e.saved.Put("elements", l)
	return nil
}

// readFeature reads a feature. It is one block with a joint at its bottom that answers to every name. Its top is always in the south, so a
// joint that does not roll takes it only when it looks that way too.
func (p *Planner) readFeature(e *element, f *elementFile) error {
	var id string
	if json.Unmarshal(f.Feature, &id) != nil {
		return fmt.Errorf("%w: a feature without a name in a pool", ErrUnsupported)
	}
	e.saved.Put("feature", id)
	var err error
	if e.feature, err = p.book.Placed(f.Feature); err != nil && !errors.Is(err, feature.ErrUnsupported) {
		return err
	}
	if e.feature == nil {
		e.feature = &feature.Placed{Feature: nowhere{}}
	}
	none, err := p.pool(nothing)
	if err != nil {
		return err
	}
	l := []joint{{front: geom.Down, top: geom.South, rolls: true, name: anyName, target: p.word(nothing), pool: none}}
	for i := range e.sides {
		e.sides[i].joints = l
	}
	return nil
}

// settle says how tall the boxes of small elements become, once all pools are read.
func (p *Planner) settle() {
	for _, e := range p.fresh {
		e.tall = e.stretched(nil)
	}
	p.fresh = p.fresh[:0]
}

// stretched returns the height that the box of an element gets where small pieces make room for what comes into them: two more than the
// tallest card for the joints that look into the element itself. Elements of more than 16 blocks stay as they are.
func (e *element) stretched(names aliases) int32 {
	s := &e.sides[0]
	own, inside := s.box.tall(), int32(0)
	if own > 16 {
		return own
	}
	for i := range s.joints {
		if j := &s.joints[i]; j.inner {
			inside = max(inside, names.pool(j.pool).high())
		}
	}
	if inside == 0 {
		return own
	}
	return max(own, inside+2)
}
