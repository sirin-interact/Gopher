package chunks

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// hills is terrain with caves, so that light and palettes have work to do.
type hills struct{}

func (hills) Generate(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c := d.NewColumn(p)
	r := rand.New(rand.NewPCG(uint64(uint32(p.X)), uint64(uint32(p.Z))))
	for i := 1; i <= int(d.Sections); i++ {
		var cells [world.Volume]uint16
		for n := range cells {
			x, y, z := int(p.X)*16+n&15, (i-1)*16+n>>8, int(p.Z)*16+n>>4&15
			top := 50 + (x*x/40+z*z/60)%23
			switch {
			case y == 0:
				cells[n] = bedrock
			case y > top || (x/3+y/4*5+z/3)%7 == 0:
			case y == top:
				cells[n] = grass
			case y > top-4:
				cells[n] = dirt
			default:
				cells[n] = stone
			}
			if cells[n] == air && r.IntN(2000) == 0 {
				cells[n] = torch
			}
		}
		if err := c.Fill(i, &cells); err != nil {
			c.Release()
			return nil, nil, err
		}
	}
	c.BuildHeights()
	return c, nil, nil
}

// BenchmarkMove is what a player costs who enters the next chunk when everything around is loaded, with the usual and the highest view
// distance, while nobody else needs chunks and while somebody does.
func BenchmarkMove(b *testing.B) {
	for _, radius := range []int{11, 33} {
		for _, busy := range []bool{false, true} {
			b.Run(fmt.Sprintf("radius%d/busy=%v", radius, busy), func(b *testing.B) {
				f := open(b)
				f.Ticket(f.level(0), at(0, 0), radius+1, -1)
				p := f.Ticket(f.level(0), at(0, 0), radius, 9)
				f.until("loaded", func() bool { return f.allIn(at(0, 0), int32(radius+1)) })
				if busy {
					gate := make(chan struct{})
					f.disk.set(func() { f.disk.gate = gate })
					defer close(gate)
					f.Ticket(f.level(0), at(200, 0), 3, -1)
				}
				x := int32(0)
				for b.Loop() {
					x ^= 1
					p.Move(at(x, 0))
				}
			})
		}
	}
}

// BenchmarkMoveWaiting is a step at the highest view distance while none of the chunks has come yet, alone and among others who wait.
func BenchmarkMoveWaiting(b *testing.B) {
	for _, others := range []int{0, 20} {
		b.Run(fmt.Sprint("others", others), func(b *testing.B) {
			f := open(b)
			gate := make(chan struct{})
			f.disk.set(func() { f.disk.gate = gate })
			defer close(gate)
			for i := range int32(others) {
				f.Ticket(f.level(0), at(0, 100*(i+1)), 33, 9)
			}
			p := f.Ticket(f.level(0), at(0, 0), 33, 9)
			x := int32(0)
			for b.Loop() {
				x ^= 1
				p.Move(at(x, 0))
			}
		})
	}
}

// BenchmarkMoveFar is a teleport: 529 chunks are asked for and as many let go.
func BenchmarkMoveFar(b *testing.B) {
	f := open(b)
	p := f.Ticket(f.level(0), at(0, 0), 11, 9)
	f.Ticket(f.level(0), at(0, 0), 11, -1)
	f.Ticket(f.level(0), at(40, 0), 11, -1)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 11) && f.allIn(at(40, 0), 11) })
	x := int32(0)
	for b.Loop() {
		x = 40 - x
		p.Move(at(x, 0))
	}
}

// BenchmarkJoin is the arrival of a row of chunks next to loaded ones, as when a player walks, with the light of their borders.
func BenchmarkJoin(b *testing.B) {
	for _, name := range []string{"flat", "hills", "saved"} {
		for _, row := range []int{1, 23} {
			b.Run(fmt.Sprint(name, row), func(b *testing.B) {
				f := open(b, func(f *fixture) {
					if name != "flat" {
						f.generator = hills{}
					}
				})
				l, lv := f.level(0), f.levels[0]
				if name == "saved" {
					left := 0
					for x := range int32(b.N) {
						for z := range int32(row) {
							left++
							f.Request(l, at(x, z), true, func(error) { left-- })
						}
					}
					f.until("made", func() bool { return left == 0 })
					f.until("gone", func() bool { return len(lv.chunks) == 0 })
				}
				var join, light, end time.Duration
				tickets := []*Ticket{}
				x := int32(0)
				for range b.N {
					for z := range int32(row) {
						tickets = append(tickets, f.Ticket(l, at(x, z), 0, -1))
					}
					x++
					for lv.waitingFor(row) {
						time.Sleep(time.Millisecond)
					}
					if len(tickets) > 4*row {
						for _, old := range tickets[:row] {
							old.Release()
						}
						tickets = tickets[row:]
					}
					t0 := clock.Now()
					f.receiveAll()
					f.startTick(&tick.Tick{})
					t1 := clock.Now()
					work := lighting{f.Service}
					for i := range work.Items(nil) {
						work.Run(nil, 0, i)
					}
					t2 := clock.Now()
					f.publish()
					f.endTick(&tick.Tick{})
					t3 := clock.Now()
					f.arena.Reclaim()
					join, light, end = join+t1-t0, light+t2-t1, end+t3-t2
				}
				n := float64(b.N * row)
				b.ReportMetric(0, "ns/op")
				b.ReportMetric(float64(join)/n, "ns/join")
				b.ReportMetric(float64(light)/n, "ns/light")
				b.ReportMetric(float64(end)/n, "ns/end")
			})
		}
	}
}

func (f *fixture) receiveAll() {
	f.quota = 1 << 20
	for f.loading > 0 {
		f.receive()
	}
}

// waitingFor reports whether fewer than n chunks have been delivered.
func (lv *level) waitingFor(n int) bool {
	ready := 0
	for _, c := range lv.chunks {
		if c.request != nil && c.request.over {
			ready++
		}
	}
	return ready < n
}
