package cmds

import (
	"math/rand/v2"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fileNames lists what the datapacks have in a folder such as loot_table. Datapacks stay the same while the server runs.
func (c *Commands) fileNames(folder, ending string) []key.Key {
	if names, ok := c.files[folder]; ok || c.env.Data.Dir == nil {
		return names
	}
	names := []key.Key{}
	for _, path := range c.env.Data.Dir("data/") {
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

// document is an argument for the name of a file in a folder of datapacks, or its contents, which begin with one of starts.
func (c *Commands) document(kind, context, folder, starts string, read func(v any) (any, error)) command.Type {
	return command.Documents(command.Document{
		Type: kind, Context: key.MC(context), Registry: key.MC(folder), Starts: starts,
		Names: func() []key.Key { return c.fileNames(folder, ".json") },
		Read: func(v any) (value any, known bool, err error) {
			if name, ok := v.(key.Key); ok {
				if _, ok := c.env.Data.Files(filePath(name, folder, ".json")); !ok {
					return nil, false, nil
				}
			}
			value, err = read(v)
			return value, true, err
		},
	})
}

// occasion is what loot tables, predicates and numbers may ask when src uses them at a place.
func (c *Commands) occasion(src *Source, at geom.Vec3) *loot.Context {
	x := &loot.Context{Rand: enchant.NewSeeded(rand.Int64()), At: command.BlockAt(at)}
	if src.Level != nil {
		x.World = ground{src.Level}
		x.Rain = c.env.Raining != nil && c.env.Raining(src.Level)
		x.Thunder = c.env.Thundering != nil && c.env.Thundering(src.Level)
	}
	if src.Body != nil && c.env.Subject != nil {
		x.This = c.env.Subject(src.Body)
	}
	return x
}

// ground is a level as loot tables see it.
type ground struct{ *tick.Level }

func (g ground) Block(p geom.BlockPos) (registry.State, bool) { return g.Blocks.Get(p) }

func (g ground) Biome(p geom.BlockPos) registry.ID {
	column := g.Blocks.Column(p.Chunk())
	if column == nil || !inWorld(g.Level, p) {
		return registry.None
	}
	return column.Biome(p.X, p.Y, p.Z)
}
