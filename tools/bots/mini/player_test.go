package mini

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// A client that hears of a block before it has the chunk ends the connection.
func TestBlocksOfOthersWaitForTheChunks(t *testing.T) {
	told := 0
	s, err := New(Options{Data: Data(Newest), Auth: auth.Offline{}, Threshold: -1, Drop: func(m out.Message) bool {
		if _, ok := m.(*out.BlockChange); ok {
			told++
		}
		return true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p := &Player{server: s}
	s.players[1] = p
	for _, greeted := range []bool{false, true} {
		p.greeted, told = greeted, 0
		s.setBlock(geom.BlockPos{Y: Ground}, Air)
		if (told == 1) != greeted {
			t.Errorf("chunks sent %v: told of the block %d times", greeted, told)
		}
	}
}
