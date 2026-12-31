package blocks

import (
	"math"
	"math/rand/v2"
)

const halfTurn = math.Pi

func abs(v float64) float64  { return math.Abs(v) }
func cos(v float64) float64  { return math.Cos(v) }
func ceil(v float64) int     { return int(math.Ceil(v)) }
func round(v float64) int    { return int(math.Round(v)) }
func frac(v float64) float64 { return v - math.Floor(v) }

// sunAngle returns how far the sun has turned since noon.
func sunAngle(dayTime int64) float64 {
	day := frac(float64(dayTime)/24000 - 0.25)
	return 2 * math.Pi * (day*2 + 0.5 - math.Cos(day*math.Pi)/2) / 3
}

func sin(v float64) float64 { return math.Sin(v) }

// shuffled fills a list with the numbers from 0 on in the order that r.Perm would give them, but in memory of the caller.
func shuffled(r *rand.Rand, list []int) []int {
	for i := range list {
		list[i] = i
	}
	r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	return list
}
