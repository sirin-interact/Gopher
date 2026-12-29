package entities

import "github.com/sirin-interact/gopher/internal/domain/entity/path"

// giant only stands there, but it has a voice and is worth something.
func giant() *species {
	return &species{costs: path.Plain, voice: "hostile", loud: 1, worth: 5, prowls: true}
}
