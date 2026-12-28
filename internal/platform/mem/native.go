package mem

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Native has a JVM give back memory outside of its heap, of which the C library of most Linux systems keeps hundreds of MiB for later.
// The flags must come before those of the operator.
func Native(environment []string) (env, flags []string) {
	if musl, _ := filepath.Glob("/lib/ld-musl-*"); runtime.GOOS != "linux" || len(musl) > 0 {
		return environment, nil
	}
	const arenas = "MALLOC_ARENA_MAX="
	if !slices.ContainsFunc(environment, func(entry string) bool { return strings.HasPrefix(entry, arenas) }) {
		environment = append(slices.Clone(environment), arenas+"2")
	}
	return environment, []string{"-XX:TrimNativeHeapInterval=10000"}
}
