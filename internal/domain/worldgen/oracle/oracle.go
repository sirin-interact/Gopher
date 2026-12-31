// Package oracle reads what the real game wrote, so tests can replay it. It is
// used by tests only: every helper skips or fails the test that calls it.
package oracle

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Dir is the folder the environment variable GOPHER_WORLDGEN_ORACLE names. The
// test skips when the variable is empty.
func Dir(tb testing.TB) string {
	tb.Helper()

	dir := os.Getenv("GOPHER_WORLDGEN_ORACLE")
	if dir == "" {
		tb.Skip("GOPHER_WORLDGEN_ORACLE is not set")
	}
	return dir
}

// Lines returns every line of Dir/name without the line end.
func Lines(tb testing.TB, name string) []string {
	tb.Helper()

	file, err := os.Open(filepath.Join(Dir(tb), name))
	if err != nil {
		tb.Fatal(err)
	}
	defer file.Close()

	lines, err := readLines(file)
	if err != nil {
		tb.Fatal(err)
	}
	return lines
}

func readLines(file *os.File) ([]string, error) {
	var lines []string

	scan := bufio.NewScanner(file)
	scan.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scan.Scan() {
		lines = append(lines, scan.Text())
	}
	return lines, scan.Err()
}

// Float32 is the float32 of the raw bits the hex digits name.
func Float32(tb testing.TB, hex string) float32 {
	tb.Helper()

	bits, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		tb.Fatalf("Float32(%q): %v", hex, err)
	}
	return math.Float32frombits(uint32(bits))
}

// Float64 is the float64 of the raw bits the hex digits name.
func Float64(tb testing.TB, hex string) float64 {
	tb.Helper()

	bits, err := strconv.ParseUint(hex, 16, 64)
	if err != nil {
		tb.Fatalf("Float64(%q): %v", hex, err)
	}
	return math.Float64frombits(bits)
}
