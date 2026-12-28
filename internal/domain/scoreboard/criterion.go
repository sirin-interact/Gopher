package scoreboard

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Criterion says what an objective counts. Kind is the type of a statistic, or empty for all other criteria.
type Criterion struct{ Kind, Name key.Key }

const (
	Dummy       key.Key = "dummy"
	Trigger     key.Key = "trigger"
	Deaths      key.Key = "deathCount"
	PlayerKills key.Key = "playerKillCount"
	TotalKills  key.Key = "totalKillCount"
	Health      key.Key = "health"
	Food        key.Key = "food"
	Air         key.Key = "air"
	Armor       key.Key = "armor"
	Experience  key.Key = "xp"
	Level       key.Key = "level"

	killsOfTeam  = "teamkill."
	killedByTeam = "killedByTeam."
)

// Colors are the colours a team can have, by their number.
var Colors = [...]string{"black", "dark_blue", "dark_green", "dark_aqua", "dark_red", "dark_purple", "gold", "gray",
	"dark_gray", "blue", "green", "aqua", "red", "light_purple", "yellow", "white"}

var simple = func() []key.Key {
	list := []key.Key{Dummy, Trigger, Deaths, PlayerKills, TotalKills, Health, Food, Air, Armor, Experience, Level}
	for _, color := range Colors {
		list = append(list, killsOfTeam+key.Key(color), killedByTeam+key.Key(color))
	}
	return list
}()

// KillOf counts how often somebody has killed a member of a team of this colour.
func KillOf(color int8) Criterion { return Criterion{Name: killsOfTeam + key.Key(Colors[color])} }

// KilledBy counts how often a member of a team of this colour has killed somebody.
func KilledBy(color int8) Criterion { return Criterion{Name: killedByTeam + key.Key(Colors[color])} }

// Plain lists the criteria that are no statistics.
func Plain() []key.Key { return slices.Clone(simple) }

// ParseCriterion reads the form of commands and files, such as "health" or "minecraft.mined:minecraft.stone". It does not know
// which statistics there are.
func ParseCriterion(s string) (c Criterion, ok bool) {
	if slices.Contains(simple, key.Key(s)) {
		return Criterion{Name: key.Key(s)}, true
	}
	kind, name, ok := strings.Cut(s, ":")
	if !ok {
		return c, false
	}
	c = Criterion{undotted(kind), undotted(name)}
	return c, c.Kind != "" && c.Name != ""
}

// CriterionOf is ParseCriterion that also takes names nobody counts anything for, as plugins and old files have them.
func CriterionOf(s string) Criterion {
	c, ok := ParseCriterion(s)
	if !ok {
		return Criterion{Name: key.Key(s)}
	}
	return c
}

func undotted(s string) key.Key {
	space, path, ok := strings.Cut(s, ".")
	if !ok {
		space, path = "minecraft", s
	}
	if space == "" || path == "" {
		return ""
	}
	return key.Key(space + ":" + path)
}

func dotted(k key.Key) string { return strings.Replace(string(k), ":", ".", 1) }

func (c Criterion) String() string {
	if c.Kind == "" {
		return string(c.Name)
	}
	return dotted(c.Kind) + ":" + dotted(c.Name)
}

// Fixed reports whether nobody but the game may set scores of the criterion.
func (c Criterion) Fixed() bool {
	if c.Kind != "" {
		return false
	}
	switch c.Name {
	case Health, Food, Air, Armor, Experience, Level:
		return true
	}
	return false
}

// Hearts reports whether objectives show the criterion as hearts unless they say otherwise.
func (c Criterion) Hearts() bool { return c == Criterion{Name: Health} }
