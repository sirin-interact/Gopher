package building

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// unfinished are the kinds of structures that are not the same as in the game yet, each with what is still wrong. A dimension that may have one of
// them is refused, so that nobody gets a wrong one without a word. TestStructures of the chunks package looks at all kinds: every other one that is
// wrong fails, and so does one of these that is right, because it has to leave the list then.
var unfinished = map[string]string{
	"minecraft:ancient_city":    "the sculk in it grows in other places",
	"minecraft:desert_pyramid":  "the sand of its hidden room has nothing to dig up, and the roof of the room is sand",
	"minecraft:mansion":         "some chests have a seed for their loot where the game has none",
	"minecraft:monument":        "it has no blocks and no elder guardians",
	"minecraft:ocean_ruin_warm": "a drowned that rides a zombie nautilus in the game comes alone, which no sample of the cold ones shows",
	"minecraft:trial_chambers":  "some blocks have a seed for their loot where the game has none",
	"minecraft:village_desert":  "bales are missing",
	"minecraft:village_plains":  "bales and flowers are missing, and some chests have a seed for their loot where the game has none",
	"minecraft:village_savanna": "bales and melons are missing",
	"minecraft:village_snowy":   "snow and ice are missing",
	"minecraft:village_taiga":   "pumpkins are missing",
}

// Unfinished returns the kinds that are not the same as in the game yet, with what is wrong.
func Unfinished() map[string]string { return maps.Clone(unfinished) }

// refuse returns an error that names those of some kinds that are not finished, or nil.
func refuse(ids []string) error {
	var wrong []string
	for _, id := range ids {
		if what, is := unfinished[id]; is {
			wrong = append(wrong, strings.TrimPrefix(id, "minecraft:")+" ("+what+")")
		}
	}
	if len(wrong) == 0 {
		return nil
	}
	slices.Sort(wrong)
	return fmt.Errorf("%w: structures that are not the same as in the game yet: %s", feature.ErrUnsupported, strings.Join(slices.Compact(wrong), ", "))
}
