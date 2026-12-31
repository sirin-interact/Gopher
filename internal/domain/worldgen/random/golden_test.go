package random

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// The bounds the game drew intn over.
var goldenBounds = []int32{1, 2, 3, 7, 16, 100, 1000003, 1 << 30, (1 << 30) + 1, math.MaxInt32}

// TestLikeTheGame replays the lines the real game wrote for every generator.
func TestLikeTheGame(t *testing.T) {
	kinds := []string{"xoroshiro", "legacy", "wg-xoroshiro", "wg-legacy"}
	seeds := []int64{0, 1234, -987654321012345}

	for _, kind := range kinds {
		for _, seed := range seeds {
			kind, seed := kind, seed
			t.Run(kind+"/"+strconv.FormatInt(seed, 10), func(t *testing.T) {
				name := filepath.Join("out", "26.4.1", "random-"+kind+"-"+strconv.FormatInt(seed, 10)+".txt")
				goldenReplay(t, kind, seed, oracle.Lines(t, name))
			})
		}
	}
}

// goldenReplay draws what the game drew and stops at the first line that
// differs.
func goldenReplay(t *testing.T, kind string, seed int64, want []string) {
	t.Helper()

	var r Source
	switch kind {
	case "xoroshiro":
		r = NewXoroshiro(seed)
	case "legacy":
		r = NewLegacy(seed)
	case "wg-xoroshiro":
		r = NewWorldGen(NewXoroshiro(seed))
	case "wg-legacy":
		r = NewWorldGen(NewLegacy(seed))
	default:
		t.Fatalf("unknown kind %q", kind)
	}

	line := 0
	expect := func(label, values string) {
		t.Helper()
		printed := label + " " + values
		if line >= len(want) {
			t.Fatalf("line %d: the game printed %d lines, we have %d", line+1, len(want), line)
		}
		if printed != want[line] {
			t.Fatalf("line %d: want %q, got %q", line+1, want[line], printed)
		}
		line++
	}

	for round := range 200 {
		expect("int", goldenInt(r.Int()))
		for _, bound := range goldenBounds {
			expect("intn "+strconv.Itoa(int(bound)), goldenInt(r.IntN(bound)))
		}
		expect("long", goldenLong(r.Long()))
		expect("bool", strconv.FormatBool(r.Bool()))
		expect("float", goldenFloat(r.Float()))
		expect("double", goldenDouble(r.Double()))
		expect("gaussian", goldenDouble(r.Gaussian()))
		expect("triangle", goldenDouble(Triangle(r, 3.5, 1.25)))

		if round%10 == 9 {
			r.Consume(5)

			fork := r.Fork()
			expect("fork", goldenLong(fork.Long())+" "+goldenInt(fork.IntN(77)))

			p := r.ForkPositional()
			at := p.At(int32(round*31-7), int32(round-64), int32(-round*977))
			expect("at", goldenLong(at.Long()))
			expect("hash", goldenLong(p.FromHashOf("minecraft:round_"+strconv.Itoa(round)).Long()))
			expect("seeded", goldenLong(p.FromSeed(int64(99*round)).Long()))

			r.SetSeed(int64(12345 * round))
			expect("gaussian", goldenDouble(r.Gaussian()))
		}

		if round%10 == 5 && strings.HasPrefix(kind, "wg-") {
			w := r.(*WorldGen)
			s := w.SetDecorationSeed(seed, int32(round*16), int32(-round*48))
			expect("decoration", goldenLong(s)+" "+goldenLong(w.Long()))

			w.SetFeatureSeed(seed, int32(round), int32(round%11))
			expect("feature", goldenLong(w.Long()))

			w.SetLargeFeatureSeed(seed, int32(round*7), int32(-round*3))
			expect("large", goldenLong(w.Long()))

			w.SetLargeFeatureWithSalt(seed, int32(round*7), int32(-round*3), 10387312+int32(round))
			expect("salt", goldenLong(w.Long()))

			expect("slime", goldenInt(Slime(int32(round*71), int32(-round*13), seed, 987234911).IntN(10)))
		}
	}

	if line != len(want) {
		t.Fatalf("the game printed %d lines, we replayed %d", len(want), line)
	}
}

func goldenInt(v int32) string     { return strconv.FormatInt(int64(v), 10) }
func goldenLong(v int64) string    { return strconv.FormatInt(v, 10) }
func goldenFloat(v float32) string { return hexOf(uint64(math.Float32bits(v))) }
func goldenDouble(v float64) string {
	return hexOf(math.Float64bits(v))
}

// hexOf writes the raw bits as hex digits, without leading zeros.
func hexOf(bits uint64) string { return strconv.FormatUint(bits, 16) }

func TestLogLikeTheGame(t *testing.T) {
	want := oracle.Lines(t, filepath.Join("out", "26.4.1", "log.txt"))
	for i, line := range oracle.Lines(t, "pts-log.txt") {
		x, err := strconv.ParseFloat(line, 64)
		if err != nil {
			t.Fatal(err)
		}
		if got := Log(x); got != oracle.Float64(t, want[i]) {
			t.Errorf("Log(%v) = %v, want %v", x, got, oracle.Float64(t, want[i]))
		}
	}
}
