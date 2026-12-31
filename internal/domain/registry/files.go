package registry

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// PathOf returns where datapacks have something, such as data/minecraft/loot_table/chests/igloo_chest.json.
func PathOf(folder string, name key.Key, ending string) string {
	space, path, _ := strings.Cut(string(name), ":")
	return "data/" + space + "/" + folder + "/" + path + ending
}

// NameOf turns what PathOf returns into the name again. It is false for the paths of other folders and endings.
func NameOf(path, folder, ending string) (key.Key, bool) {
	rest, ok := strings.CutPrefix(path, "data/")
	space, rest, _ := strings.Cut(rest, "/")
	rest, inside := strings.CutPrefix(rest, folder)
	rest, below := strings.CutPrefix(rest, "/")
	name, ends := strings.CutSuffix(rest, ending)
	if !ok || !inside || !below || !ends {
		return "", false
	}
	return key.Key(space + ":" + name), true
}

// ShortStates is the data version from which on saved states are written as id and properties, or as the id alone.
const ShortStates = 5006

// SaveState writes a state the way the files of the version have it.
func (d *Data) SaveState(s State) any {
	b := d.BlockOf(s)
	id, properties := "Name", "Properties"
	if d.Version.Data >= ShortStates {
		if s == b.Default {
			return string(b.Key)
		}
		id, properties = "id", "properties"
	}
	c := nbt.NewCompound().Put(id, string(b.Key))
	if len(b.Props) > 0 {
		props := nbt.NewCompound()
		for i := range b.Props {
			props.Put(b.Props[i].Name, b.Props[i].Values[b.Index(s, i)])
		}
		c.Put(properties, props)
	}
	return c
}

// Names of numbers that data files, commands and packets share, in the order of the numbers.
var (
	GameModes  = [...]string{"survival", "creative", "adventure", "spectator"}
	Operations = [...]string{"add_value", "add_multiplied_base", "add_multiplied_total"} // of attribute modifiers
	SlotGroups = [...]string{"any", "mainhand", "offhand", "hand", "feet", "legs", "chest", "head", "armor", "body", "saddle"}
)
