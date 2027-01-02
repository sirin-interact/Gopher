package bind

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// The official server shows spectators these windows and no others.
func TestWhatSpectatorsLookInto(t *testing.T) {
	windows := map[string]string{
		"chest": "generic_9x3", "trapped_chest": "generic_9x3", "copper_chest": "generic_9x3", "barrel": "generic_9x3", "shulker_box": "shulker_box", "hopper": "hopper", "dispenser": "generic_3x3",
		"dropper": "generic_3x3", "crafter": "crafter_3x3", "furnace": "furnace", "smoker": "smoker", "blast_furnace": "blast_furnace", "brewing_stand": "brewing_stand", "crafting_table": "crafting",
		"stonecutter": "stonecutter", "cartography_table": "cartography_table", "smithing_table": "smithing", "loom": "loom", "grindstone": "grindstone", "enchanting_table": "enchantment",
		"anvil": "anvil", "chipped_anvil": "anvil", "beacon": "beacon",
		"ender_chest": "", "lectern": "", "jukebox": "", "chiseled_bookshelf": "", "decorated_pot": "", "cake": "", "red_bed": "", "respawn_anchor[charges=1]": "", "composter[level=8]": "",
		"note_block": "", "flower_pot": "", "potted_poppy": "", "oak_trapdoor": "", "repeater": "", "dragon_egg": "", "command_block": "", "fletching_table": "", "bell": "", "stone_button": "",
	}
	eachShop(t, func(t *testing.T, s *shop) {
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		p := s.me.Body().Logic.(*entities.Player)
		looks := func(text, want string) {
			t.Helper()
			if want != "" {
				want = "minecraft:" + want
			}
			before, _ := s.world.Get(at)
			s.click(at)
			if got := string(s.screen.Window().Kind); got != want {
				t.Errorf("%s shows %q, want %q", text, got, want)
			}
			if after, _ := s.world.Get(at); after != before {
				t.Errorf("a spectator changes %s", text)
			}
			s.screen.Close(container.ByPlugin)
		}
		for text, want := range windows {
			p.Mode = entities.Spectator
			s.put(at, text)
			looks(text, want)
		}
		p.Mode = entities.Creative
		s.put(at, "lectern")
		s.holdBook(2)
		s.click(at)
		p.Mode = entities.Spectator
		looks("a lectern with a book", "lectern")
	})
}

// Measured on Paper.
func TestCakeFeeds(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		p := s.me.Body().Logic.(*entities.Player)
		for _, cake := range []string{"cake", "candle_cake"} {
			s.put(at, cake)
			p.Mode, p.Food = entities.Survival, entities.Food{Level: 5}
			if s.click(at); p.Food.Level != 7 || p.Food.Saturation != 0.4 {
				t.Errorf("%s: food %d, saturation %v", cake, p.Food.Level, p.Food.Saturation)
			}
		}
	})
}
