package cmds

import (
	"errors"
	"math/rand/v2"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fileNames lists what the datapacks have in a folder such as loot_table.
func (c *Commands) fileNames(folder, ending string) []key.Key {
	if names, ok := c.files[folder]; ok || c.env.Data.Dir == nil {
		return names
	}
	names := []key.Key{}
	for _, path := range c.env.Data.List("data/") {
		space, rest, _ := strings.Cut(strings.TrimPrefix(path, "data/"), "/")
		if name, ok := strings.CutPrefix(rest, folder+"/"); ok {
			if name, ok = strings.CutSuffix(name, ending); ok {
				names = append(names, key.Key(space+":"+name))
			}
		}
	}
	c.files[folder] = names
	return names
}

func filePath(name key.Key, folder, ending string) string {
	space, path, _ := strings.Cut(string(name), ":")
	return "data/" + space + "/" + folder + "/" + path + ending
}

const protocol26_4 = 779

// offered are the values that documents of commands may ask for, by context. Before 26.4 they may ask for anything.
var offered = map[string][]string{
	"chest": {"origin", "this_entity"}, "fishing": {"origin", "this_entity", "tool"}, "command_predicate": {"origin", "this_entity"},
	"command_modifier": {"origin", "this_entity"}, "command_slot_source": {"origin", "this_entity", "container"},
	"command_compute_default": {"origin", "this_entity"}, "command_compute_entity": {"origin", "this_entity", "target_entity"},
	"command_compute_position": {"origin", "this_entity", "block_state", "block_entity"},
}

// document is an argument for the name of a file in a folder of datapacks, or its contents.
func (c *Commands) document(kind, context, folder string, read reader) command.Type {
	return command.Documents(c.written(kind, context, folder, structured(read)))
}

// structured refuses a text in quotes, which is no name.
func structured(read reader) reader {
	return func(v any, given ...string) (any, error) {
		if _, ok := v.(string); ok {
			return nil, errors.New("want an object")
		}
		return read(v, given...)
	}
}

// reader reads a document that may only ask for what is given, or for anything without that.
type reader func(v any, given ...string) (any, error)

func (c *Commands) written(kind, context, folder string, read reader) command.Document {
	return command.Document{
		Type: kind, Context: key.MC(context), Registry: key.MC(folder),
		Names: func() []key.Key { return c.fileNames(folder, ".json") },
		Read: func(v any) (value any, known bool, err error) {
			if name, ok := v.(key.Key); ok {
				if _, ok := c.env.Data.File(filePath(name, folder, ".json")); !ok {
					return nil, false, nil
				}
			}
			value, err = read(v)
			if err == nil && c.env.Data.Version.Protocol >= protocol26_4 {
				if _, wrong := read(v, offered[context]...); wrong != nil {
					c.env.Print("Failed to validate " + folder + ": " + wrong.Error())
					err = command.Fail("argument.resource.validation_failed")
				}
			}
			return value, true, err
		},
	}
}

// occasion is what loot tables, predicates and numbers may ask when src uses them at a place.
func (c *Commands) occasion(src *Source, at geom.Vec3) *loot.Context {
	x := &loot.Context{Rand: enchant.NewSeeded(rand.Int64()), At: command.BlockAt(at), Exact: at, IsExact: true}
	if src.Level != nil {
		x.World = sites.Site{Level: src.Level, Data: c.env.Data}
		x.Rain = c.env.Raining != nil && c.env.Raining(src.Level)
		x.Thunder = c.env.Thundering != nil && c.env.Thundering(src.Level)
	}
	if src.Body != nil && c.env.Subject != nil {
		x.This = seenFrom(at, c.env.Subject(src.Body))
	}
	return x
}

// showBlock lets x ask for the block at a place, whose state is known.
func (c *Commands) showBlock(x *loot.Context, at geom.BlockPos, state registry.State) {
	if x.State = &state; c.env.Loot.Block != nil {
		c.env.Loot.Block(x, at)
	}
}

// seen is an entity whose distance is measured from a place, and not from itself.
type seen struct {
	loot.Placed
	from geom.Vec3
}

func seenFrom(from geom.Vec3, e loot.Entity) loot.Entity {
	if p, ok := e.(loot.Placed); ok {
		return seen{p, from}
	}
	return e
}

func (s seen) Place() (w loot.World, at, origin geom.Vec3) {
	w, at, _ = s.Placed.Place()
	return w, at, s.from
}

// Being returns nil when nobody knows which entity it is.
func (s seen) Being() *entity.Entity {
	if b, ok := s.Placed.(loot.Being); ok {
		return b.Being()
	}
	return nil
}

func (s seen) Vehicle() loot.Entity { return seenFrom(s.from, s.Placed.Vehicle()) }

func (s seen) Passengers() (list []loot.Entity) {
	for _, e := range s.Placed.Passengers() {
		list = append(list, seenFrom(s.from, e))
	}
	return list
}
