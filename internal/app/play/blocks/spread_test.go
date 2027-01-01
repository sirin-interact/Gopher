package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestCactiFlowerOnce lets cacti of three blocks get old, 60 times.
func TestCactiFlowerOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		seen := 0
		for range 60 {
			s.raw(p3(0, 1, 0), "sand")
			s.fill(p3(0, 2, 0), p3(0, 4, 0), "cactus")
			top, above, flowers := p3(0, 4, 0), p3(0, 5, 0), 0
			for range 60 {
				randomCactus(s.l, top, s.l.get(top))
				if s.name(above) == "cactus_flower" {
					flowers++
					s.expect(top, "cactus[age=9]")
					s.raw(above, "air")
				}
			}
			s.expect(top, "cactus[age=15]")
			if seen += flowers; flowers > 1 {
				t.Fatalf("%d flowers on one cactus", flowers)
			}
		}
		if seen == 0 {
			t.Error("60 cacti without a flower")
		}
		s.raw(p3(0, 4, 0), "air")
		s.raw(p3(0, 3, 0), "cactus[age=15]")
		randomCactus(s.l, p3(0, 3, 0), s.l.get(p3(0, 3, 0)))
		s.expect(p3(0, 3, 0), "cactus[age=0]")
		s.expect(p3(0, 4, 0), "cactus[age=0]")
	})
}

func TestKelpGrowsIntoFlowingWater(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
		up := block.Next(at, geom.Up)
		for _, water := range []string{"water[level=1]", "water[level=7]", "water[level=8]", "water"} {
			s.raw(at, "kelp[age=3]")
			s.raw(up, water)
			s.l.b.rand = rand.New(rand.NewPCG(1, 2))
			for i := 0; i < 400 && s.name(up) != "kelp"; i++ {
				randomVine(s.l, at, s.l.get(at))
			}
			s.expect(up, "kelp[age=4]")
			s.raw(at, "kelp[age=3]")
			s.raw(up, water)
			feedVine(s.l, at, s.l.get(at), nil)
			s.expect(up, "kelp[age=4]")
			if _, err := d.ParseState("tall_seagrass"); err != nil {
				continue
			}
			s.raw(at, "seagrass")
			s.raw(up, water)
			feedSeagrass(s.l, at, s.l.get(at), nil)
			s.expect(up, "tall_seagrass[half=upper]")
		}
	})
}

func TestVinesGrowAroundCorners(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			hold   string
			around bool
		}{{"stone", true}, {"oak_leaves", true}, {"oak_stairs[facing=south]", false}} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 5, 0)
			west, east := p3(-1, 5, 1), p3(1, 5, 1) // beside the block that holds the vine
			turned := 0
			for range 1500 {
				s.fill(p3(-2, 3, -2), p3(2, 7, 2), "air")
				s.raw(p3(0, 5, 1), c.hold)
				s.raw(at, "vine[south=true]")
				randomClimber(s.l, at, s.l.get(at))
				if s.name(east) == "vine" {
					turned |= 1
					s.expect(east, "vine[west=true,east=false,north=false,south=false,up=false]")
				}
				if s.name(west) == "vine" {
					turned |= 2
					s.expect(west, "vine[east=true,west=false,north=false,south=false,up=false]")
				}
			}
			if want := map[bool]int{true: 3}[c.around]; turned != want {
				t.Errorf("vines around the corners of %s: %d, want %d", c.hold, turned, want)
			}
		}
	})
}

// surveyor counts what is asked about places beyond the loaded land.
type surveyor struct {
	Quiet
	l      *level
	beyond int
}

func (f *surveyor) Becoming(at Place, _ state, _ Reason, _ pos) bool {
	if !f.l.loaded(at.Pos) {
		f.beyond++
	}
	return true
}

func TestVinesStayOnLoadedLand(t *testing.T) {
	f := &surveyor{}
	s, at := newScene(t, func(e *Env) { e.Listener = f }), p3(15, 5, 14)
	f.l = s.l
	s.l.world.Remove(geom.ChunkPos{X: 1})
	s.raw(block.Next(at, geom.South), "stone")
	for range 500 {
		s.raw(at, "vine[south=true]")
		randomClimber(s.l, at, s.l.get(at))
	}
	if f.beyond > 0 {
		t.Errorf("asked %d times about places that are not loaded", f.beyond)
	}
}

// low has no room for big trees.
type low struct{ bush }

func (low) Grow(l *tick.Level, feature key.Key, at geom.BlockPos, r *rand.Rand) ([]Change, bool) {
	if feature == "minecraft:mega_spruce" || feature == "minecraft:mega_pine" {
		return nil, false
	}
	return bush{}.Grow(l, feature, at, r)
}

func TestSquaresOfSaplingsWaitForRoom(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Flora = low{} })
	s.fill(p3(-4, 0, -4), p3(4, 0, 4), "dirt")
	s.fill(p3(0, 1, 0), p3(1, 1, 1), "spruce_sapling[stage=1]")
	for range 20 {
		for _, at := range []pos{p3(0, 1, 0), p3(1, 1, 0), p3(0, 1, 1), p3(1, 1, 1)} {
			s.l.growSapling(at, s.l.get(at), nil)
			s.expect(at, "spruce_sapling")
		}
	}
	s.raw(p3(1, 1, 1), "air")
	s.l.growSapling(p3(0, 1, 0), s.l.get(p3(0, 1, 0)), nil)
	s.expect(p3(0, 1, 0), "stone")
}
