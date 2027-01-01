package building

import (
	"slices"
	"strings"
)

// flaw is what is wrong with a kind of structure.
type flaw struct {
	what string
	// lone is for one that stands where little grows. Then nothing farther away than the next chunk differs, as six places in the game say. Without
	// it nobody knows where the land is right again: in a jungle every plant leaves room for the next one or not, and a temple more or less changes
	// most chunks around it, as far as somebody has looked.
	lone bool
}

// unfinished are the kinds of structures that are not the same as in the game yet. A dimension that may have one of them is refused, unless somebody
// says that he looks after the chunks around them, so that nobody gets a wrong one without a word. TestStructures of the chunks package looks at all
// kinds: every other one that is wrong fails, and so does one of these that is right, because it has to leave the list then.
var unfinished = map[string]flaw{
	"minecraft:ocean_ruin_warm": {"a drowned that rides a zombie nautilus in the game comes alone, which no sample of the cold ones shows", true},
	// It stands in a dense forest, but all of this is inside of the house, so the land around it is right.
	"minecraft:mansion": {"some double chests are single in the game, other loot seeds, two levers, no allays", true},
}

// Unfinished returns the kinds that are not the same as in the game yet, with what is wrong.
func Unfinished() map[string]string {
	all := map[string]string{}
	for id, f := range unfinished {
		all[id] = f.what
	}
	return all
}

// rough returns those of some kinds that are not finished, with what is wrong, or nothing, and whether all of them stand alone.
func rough(ids []string) (names string, lone bool) {
	var wrong []string
	lone = true
	for _, id := range ids {
		if f, is := unfinished[id]; is {
			wrong = append(wrong, strings.TrimPrefix(id, "minecraft:")+" ("+f.what+")")
			lone = lone && f.lone
		}
	}
	slices.Sort(wrong)
	return strings.Join(slices.Compact(wrong), ", "), lone
}

// Rough returns the kinds of the dimension that are not the same as in the game yet, with what is wrong, or nothing. With lone the land is right
// everywhere but in the chunks that they touch and the next ones.
func (p *Planner) Rough() (names string, lone bool) { return p.rough, p.lone }

// IsRough reports whether a structure is not the same as in the game yet.
func (s *Start) IsRough() bool { _, is := unfinished[s.ID]; return is }
