package feature

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// layersOf draws what is around a place, one letter for each block: the first of its name, or a dot for air. Layers go upwards, rows southwards.
func layersOf(a *Area, x, y, z, reach, low, high int32) string {
	var s strings.Builder
	for dy := low; dy <= high; dy++ {
		for dz := -reach; dz <= reach; dz++ {
			for dx := -reach; dx <= reach; dx++ {
				b := a.Get(x+dx, y+dy, z+dz)
				if b == a.Nothing {
					s.WriteByte(' ')
				} else if b == a.Air {
					s.WriteByte('.')
				} else {
					s.WriteString(strings.TrimPrefix(a.name(b), "minecraft:")[:1])
				}
			}
			s.WriteByte('|')
		}
		s.WriteByte('\n')
	}
	return s.String()
}

func TestEndPlatform(t *testing.T) {
	f := endOf(t, `{"type":"end_platform"}`)
	a := flatArea(realFacts(t), 320)
	r, same := random.NewXoroshiro(1), random.NewXoroshiro(1)
	f.Place(a, r, 15, 100, 0) // at the corner of four chunks
	stone, floor, air := strings.Repeat("sssssss|", 7)+"\n", "sssssss|"+strings.Repeat("sooooos|", 5)+"sssssss|\n", "sssssss|"+strings.Repeat("s.....s|", 5)+"sssssss|\n"
	if got, want := layersOf(a, 15, 100, 0, 3, -2, 3), stone+floor+air+air+air+stone; got != want {
		t.Errorf("the platform is\n%swant\n%s", got, want)
	}
	f.Place(a, r, 8, -64, 8) // its floor is below the world
	if got, want := layersOf(a, 8, -64, 8, 3, 0, 3), air+air+air+stone; got != want {
		t.Errorf("the lowest platform is\n%swant\n%s", got, want)
	}
	checkHeights(t, a)
	if r.Long() != same.Long() {
		t.Error("a platform took a number")
	}
}

func TestEndGateway(t *testing.T) {
	const want = "sssss|s...s|s.b.s|s...s|sssss|\nsssss|s.b.s|sbbbs|s.b.s|sssss|\nsssss|s...s|s.e.s|s...s|sssss|\nsssss|s.b.s|sbbbs|s.b.s|sssss|\nsssss|s...s|s.b.s|s...s|sssss|\n"
	for _, c := range []struct {
		form  string
		exit  []int32
		exact bool
	}{
		{`"exact":false`, nil, false}, {`"exact":true`, nil, false}, {`"exact":false,"exit":[-5,300,7]`, []int32{-5, 300, 7}, false}, {`"exact":true,"exit":[1,2,3]`, []int32{1, 2, 3}, true},
	} {
		f := endOf(t, `{"type":"end_gateway",`+c.form+`}`)
		a := flatArea(realFacts(t), 320)
		f.Place(a, nil, 0, 100, 15)
		if got := layersOf(a, 0, 100, 15, 2, -2, 2); got != want {
			t.Errorf("%s: the gateway is\n%swant\n%s", c.form, got, want)
		}
		d := a.Tile(0, 100, 15)
		if d == nil {
			t.Fatalf("%s: the gateway holds nothing", c.form)
		}
		exit, _ := d.Get("exit_portal")
		if l, _ := exit.([]int32); !slices.Equal(l, c.exit) || d.Has("ExactTeleport") != c.exact {
			t.Errorf("%s: the gateway holds %v", c.form, d)
		}
		checkHeights(t, a)
	}
}

func BenchmarkEndGateway(b *testing.B) {
	f := endOf(b, `{"type":"end_gateway","exact":false}`)
	a := flatArea(realFacts(b), 20)
	b.ReportAllocs()
	for b.Loop() {
		f.Place(a, nil, 8, 100, 8)
	}
}

func BenchmarkEndPlatform(b *testing.B) {
	f := endOf(b, `{"type":"end_platform"}`)
	a := flatArea(realFacts(b), 20)
	b.ReportAllocs()
	for b.Loop() {
		f.Place(a, nil, 8, 100, 8)
	}
}
