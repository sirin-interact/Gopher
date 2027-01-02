package registry

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Vanilla is the feature that every world has.
const Vanilla key.Key = "minecraft:vanilla"

// Experiments are the features that a world may have besides that.
var Experiments = []key.Key{"minecraft:trade_rebalance", "minecraft:minecart_improvements", "minecraft:redstone_experiments"}

const unknownKeepsOut = 4790 // the data version from which a datapack that needs an unknown feature does not count

// Lacks returns the features that the world does not have of those that a datapack needs.
func (d *Data) Lacks(needs []key.Key) (missing []key.Key) {
	for _, feature := range needs {
		if feature == Vanilla || slices.Contains(d.Features, feature) {
			continue
		}
		if d.Version.Data < unknownKeepsOut && !slices.Contains(Experiments, feature) {
			return nil // the game forgets everything that the datapack needs then
		}
		missing = append(missing, feature)
	}
	return missing
}
