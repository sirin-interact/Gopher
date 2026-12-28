package blocks

import (
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// lazy are the classes that are only put down, although they do something in the game. Nothing else may join them unnoticed.
var lazy = []string{
	"CalibratedSculkSensorBlock", "CommandBlock", "CrafterBlock", "CreakingHeartBlock", "JigsawBlock", "JukeboxBlock", "LecternBlock", "LightBlock",
	"SculkCatalystBlock", "SculkSensorBlock", "SculkShriekerBlock", "StrangeBlock", "StructureBlock", "TestBlock", "TestInstanceBlock",
}

// plain are the classes that do nothing in the game either.
var plain = []string{
	"AirBlock", "AmethystBlock", "BarrierBlock", "Block", "ChainBlock", "CryingObsidianBlock", "DropExperienceBlock", "EndRodBlock", "GlazedTerracottaBlock",
	"HalfTransparentBlock", "HayBlock", "HeavyCoreBlock", "HoneyBlock", "MangroveRootsBlock", "MudBlock", "PlayerHeadBlock", "PowderSnowBlock", "RotatedPillarBlock",
	"SculkBlock", "SkullBlock", "SlimeBlock", "StainedGlassBlock", "StructureVoidBlock", "TintedGlassBlock", "TransparentBlock", "WallSkullBlock",
	"PiglinWallSkullBlock", "PlayerWallHeadBlock", "WitherSkullBlock", "WitherWallSkullBlock", "WaterloggedTransparentBlock", "WebBlock",
}

func TestOnlyPlainBlocksStandStill(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		var still []string
		for _, class := range classNames(d) {
			b := reflect.ValueOf(classes[class])
			acts := false
			for i := range b.NumField() {
				name := b.Type().Field(i).Name
				if f := b.Field(i); f.Kind() == reflect.Func && name != "place" && name != "followed" && !f.IsNil() {
					acts = true
				}
			}
			if !acts && !slices.Contains(plain, class) {
				still = append(still, class)
			}
			if acts && (slices.Contains(lazy, class) || slices.Contains(plain, class)) {
				t.Errorf("%s does something and is in the list of those that do not", class)
			}
		}
		slices.Sort(still)
		for _, class := range still {
			if !slices.Contains(lazy, class) {
				t.Errorf("%s only stands still", class)
			}
		}
		t.Log(still)
	})
}
