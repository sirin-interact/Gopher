package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
)

// Farmers find out while the server runs whether the blocks can do all of this.
var _ entities.Gardens = (*blocks.Blocks)(nil)
