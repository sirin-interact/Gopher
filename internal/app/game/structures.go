package game

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// templates are the structures by name: those in memory, in files of the world, of datapacks and of the game.
type templates struct {
	*Game
	known map[key.Key]*template
	saved map[key.Key]bool // names of files in the world
	cells int              // in known
}

type template struct {
	*structure.Structure
	unsaved bool // it is nowhere else
}

const (
	mostKept   = 1 << 21 // blocks of structures that stay in memory although a file has them
	readsSoon  = 20 * time.Millisecond
	renewsSoon = 2 * time.Minute
)

func newTemplates(g *Game) *templates {
	return &templates{Game: g, known: map[key.Key]*template{}, saved: map[key.Key]bool{}}
}

// open lists the files of the world.
func (t *templates) open() {
	store, ok := t.opt.Levels.(port.StructureStore)
	if !ok {
		return
	}
	go func() {
		names := store.Structures()
		t.opt.Engine.Post(func() {
			for _, name := range names {
				t.saved[name] = true
			}
		})
	}()
}

// forget drops what files have, because they may have changed.
func (t *templates) forget() {
	t.cells = 0
	for name, x := range t.known {
		if !x.unsaved {
			delete(t.known, name)
			continue
		}
		t.cells += len(x.Cells)
	}
}

// drop forgets a structure, also one that is only in memory.
func (t *templates) drop(name key.Key) {
	if x := t.known[name]; x != nil {
		t.cells -= len(x.Cells)
		delete(t.known, name)
	}
}

func (t *templates) keep(name key.Key, s *structure.Structure, unsaved bool) {
	if old := t.known[name]; old != nil {
		t.cells -= len(old.Cells)
	}
	if t.cells+len(s.Cells) > mostKept {
		t.forget()
	}
	t.known[name] = &template{s, unsaved}
	t.cells += len(s.Cells)
}

// structureFile is the place of a structure in the datapacks.
func structureFile(name key.Key) string {
	space, path, _ := strings.Cut(string(name), ":")
	return "data/" + space + "/structure/" + path + ".nbt"
}

func (t *templates) Names() []key.Key {
	list := slices.Collect(maps.Keys(t.known))
	list = slices.AppendSeq(list, maps.Keys(t.saved))
	for _, path := range t.data.List("data/") {
		space, rest, _ := strings.Cut(strings.TrimPrefix(path, "data/"), "/")
		if name, ok := strings.CutPrefix(rest, "structure/"); ok {
			if name, ok = strings.CutSuffix(name, ".nbt"); ok {
				list = append(list, key.Key(space+":"+name))
			}
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}

// Template reads a structure in the background. The tick waits for it a moment, so that most are there at once.
func (t *templates) Template(name key.Key, done func(*structure.Structure)) {
	if x := t.known[name]; x != nil {
		done(x.Structure)
		return
	}
	finish := func(s *structure.Structure, err error) {
		if err != nil {
			t.log.Warnf("The structure %s cannot be used: %v", name, err)
		}
		if s != nil && t.known[name] == nil {
			t.keep(name, s, false)
		}
		done(s)
	}
	store, _ := t.opt.Levels.(port.StructureStore)
	files := t.data.Files
	aside(t.opt.Engine, readsSoon, func() (*structure.Structure, error) {
		file, err := []byte(nil), error(nil)
		if store != nil {
			file, err = store.ReadStructure(name)
		}
		if file == nil && err == nil {
			file, _ = files(structureFile(name))
		}
		if file == nil || err != nil {
			return nil, err
		}
		return t.read(file)
	}, finish)
}

// aside runs work on another goroutine and then finish on that of the ticks: at once when it is ready soon, and later otherwise.
func aside[T any](engine *tick.Engine, soon time.Duration, work func() (T, error), finish func(T, error)) {
	type result struct {
		value T
		err   error
	}
	ready := make(chan result, 1)
	go func() {
		v, err := work()
		ready <- result{v, err}
	}()
	select {
	case r := <-ready:
		finish(r.value, r.err)
	case <-time.After(soon):
		go func() {
			r := <-ready
			engine.Post(func() { finish(r.value, r.err) })
		}()
	}
}

// read understands a file of any version. Any goroutine.
func (g *Game) read(file []byte) (*structure.Structure, error) {
	c, _, err := g.renewed(file)
	if err != nil {
		return nil, err
	}
	s, err := structure.Read(g.data, c)
	if err == nil && s.Unknown > 0 {
		g.log.Warnf("%d kinds of blocks in a structure are unknown and become air", s.Unknown)
	}
	return s, err
}

// componentsSince is the data version since which items and block entities are saved as they are now, apart from details.
const componentsSince = 3837

// renewed returns the content of a file in the form of this version, and whether it had to be changed for that. That takes a while,
// so a file whose blocks all have the names of today stays as it is.
func (g *Game) renewed(file []byte) (c *nbt.Compound, changed bool, err error) {
	if c, err = structure.Unpack(file); err != nil {
		return nil, false, err
	}
	from := structure.Version(c)
	if from >= g.data.Version.Data {
		return c, false, nil
	}
	if s, err := structure.Read(g.data, c); err == nil && s.Unknown == 0 && (from >= componentsSince || !s.HasData()) {
		if s.Renamed == 0 {
			return c, false, nil
		}
		return structure.Write(g.data, s, ""), true, nil
	}
	now, err := g.renewStructure(from, c)
	if err != nil {
		g.log.Warnf("A structure of an older version is read as it is: %v", err)
		return c, false, nil
	}
	return now, true, nil
}

// shapes are the structures as plugins get them.
type shapes struct{ *Game }

func (s shapes) File(name key.Key) []byte {
	if x := s.templates.known[name]; x != nil && x.unsaved {
		if file, err := structure.Pack(structure.Write(s.data, x.Structure, "")); err == nil {
			return file
		}
	}
	file, _ := s.data.File(structureFile(name))
	return file
}

func (s shapes) Register(name key.Key, file []byte) error {
	if file == nil {
		s.templates.drop(name)
		s.templates.open()
		return nil
	}
	c, err := structure.Unpack(file)
	if err != nil {
		return err
	}
	made, err := structure.Read(s.data, c)
	if err == nil {
		s.templates.keep(name, made, true)
	}
	return err
}

func (s shapes) Renew(file []byte) ([]byte, error) {
	c, changed, err := s.renewed(file)
	if err != nil || !changed {
		return nil, err
	}
	return nbt.Encode(nil, "", c), nil
}

func (g *Game) renewStructure(from int32, c *nbt.Compound) (*nbt.Compound, error) {
	r, ok := g.opt.Terrain.(port.Renewer)
	if !ok {
		return nil, errors.New("Minecraft's own code is not there to upgrade it")
	}
	ctx, cancel := context.WithTimeout(context.Background(), renewsSoon)
	defer cancel()
	b, err := r.Structure(ctx, from, nbt.Encode(nil, "", c))
	if err != nil {
		return nil, err
	}
	_, c, err = nbt.Decode(b)
	return c, err
}

func (t *templates) Lay(l *tick.Level, s *structure.Structure, how structure.Order) {
	t.blocks.Lay(l, s, how, func() {
		if how.Bodies {
			t.populate(l, s, how)
		}
	})
}

// populate brings in the entities of a structure.
func (g *Game) populate(l *tick.Level, s *structure.Structure, how structure.Order) {
	for _, b := range s.Bodies {
		at := how.Pose.Point(b.At)
		at = geom.Vec3{X: at.X + float64(how.At.X), Y: at.Y + float64(how.At.Y), Z: at.Z + float64(how.At.Z)}
		if l.Blocks.Column(block.At(at).Chunk()) == nil {
			continue
		}
		c := b.Data.Clone()
		was, _ := c.List("Pos")
		var from geom.Vec3
		if was.Len() == 3 {
			for i, to := range [...]*float64{&from.X, &from.Y, &from.Z} {
				*to, _ = nbt.AsFloat64(was.Items[i])
			}
		}
		var look geom.Rot
		if r, _ := c.List("Rotation"); r.Len() == 2 {
			yaw, _ := nbt.AsFloat64(r.Items[0])
			pitch, _ := nbt.AsFloat64(r.Items[1])
			look = geom.Rot{Yaw: float32(yaw), Pitch: float32(pitch)}
		}
		look = how.Pose.Look(look)
		c.Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z)).Put("Rotation", nbt.NewList(nbt.Float, look.Yaw, look.Pitch)).Delete("UUID")
		turnHanging(c, how.Pose, from, at)
		e, err := g.entities.Load(c)
		if err != nil {
			g.log.Warnf("An entity of a structure is left out: %v", err)
			continue
		}
		if ok, err := g.entities.Introduce(e, l, entities.ByDefault); ok && err == nil {
			g.blocks.Track(l, e)
		}
	}
}

// turnHanging gives a frame or painting the block it hangs in, and its side.
func turnHanging(c *nbt.Compound, pose structure.Pose, from, to geom.Vec3) {
	v, _ := c.Get("block_pos")
	if was, ok := v.([]int32); ok && len(was) == 3 {
		old := block.At(from)
		off, in := pose.Block(geom.BlockPos{X: was[0] - old.X, Y: was[1] - old.Y, Z: was[2] - old.Z}), block.At(to)
		c.Put("block_pos", []int32{in.X + off.X, in.Y + off.Y, in.Z + off.Z})
	}
	if side, ok := c.Int32("Facing"); ok && side >= 0 && side <= int32(geom.East) {
		c.Put("Facing", int8(pose.Face(geom.Face(side))))
	}
	if turns, ok := c.Int32("facing"); ok {
		c.Put("facing", int8(pose.Quarter(turns)))
	}
}

// capture returns the blocks and entities of a box.
func (g *Game) capture(l *tick.Level, low, size geom.BlockPos, bodies bool) *structure.Structure {
	s := g.blocks.Copy(l, low, size)
	if !bodies {
		return s
	}
	from := geom.Vec3{X: float64(low.X), Y: float64(low.Y), Z: float64(low.Z)}
	box := geom.AABB{Min: from, Max: geom.Vec3{X: from.X + float64(size.X), Y: from.Y + float64(size.Y), Z: from.Z + float64(size.Z)}}
	var inside []*entity.Entity
	l.Ents.InBox(box, func(e *entity.Entity) bool {
		if _, player := e.Logic.(*entities.Player); !player && e.Vehicle == 0 && !entities.Fleeting(e) {
			inside = append(inside, e)
		}
		return true
	})
	for _, e := range inside {
		c := g.entities.Save(e)
		c.Delete("UUID")
		p := e.Body.Pos
		s.Bodies = append(s.Bodies, structure.Body{At: geom.Vec3{X: p.X - from.X, Y: p.Y - from.Y, Z: p.Z - from.Z}, Data: c})
	}
	return s
}

// write saves a structure to a file of the world and tells whether that worked.
func (t *templates) write(name key.Key, s *structure.Structure, author string, done func(ok bool)) {
	store, ok := t.opt.Levels.(port.StructureStore)
	if !ok {
		done(false)
		return
	}
	t.keep(name, s, true)
	aside(t.opt.Engine, readsSoon, func() (struct{}, error) {
		file, err := structure.Pack(structure.Write(t.data, s, author))
		if err == nil {
			err = store.WriteStructure(name, file)
		}
		return struct{}{}, err
	}, func(_ struct{}, err error) {
		if err != nil {
			t.log.Errorf("The structure %s is not saved: %v", name, err)
			done(false)
			return
		}
		if x := t.known[name]; x != nil && x.Structure == s {
			x.unsaved = false
		}
		t.saved[name] = true
		done(true)
	})
}
