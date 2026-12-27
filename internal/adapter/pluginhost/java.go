package pluginhost

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/cpu"
)

// javaVersion reads the version from the home directory of a java executable. It returns nil when it cannot tell.
func javaVersion(java string) []int {
	if target, err := filepath.EvalSymlinks(java); err == nil {
		java = target
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(java)), "release"))
	if err != nil {
		return nil
	}
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "JAVA_VERSION="); ok {
			return parseVersion(strings.Trim(v, `"`))
		}
	}
	return nil
}

func parseVersion(s string) []int {
	s, _, _ = strings.Cut(s, "-")
	var out []int
	for part := range strings.SplitSeq(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// base64Fixes lists the first releases without CVE-2026-114938, a heap overflow in the AVX-512 Base64 decoder of HotSpot.
var base64Fixes = map[int][]int{17: {17, 0, 21, 1}, 21: {21, 0, 13, 1}, 25: {25, 0, 5, 1}, 27: {27, 0, 1, 1}}

func hasBase64Bug(version []int) bool {
	if len(version) == 0 {
		return true
	}
	if version[0] > 27 {
		return false
	}
	fix, ok := base64Fixes[version[0]]
	return !ok || slices.Compare(version, fix) < 0
}

func needsBase64Workaround(version []int) bool {
	return runtime.GOARCH == "amd64" && cpu.X86.HasAVX512VBMI && hasBase64Bug(version)
}
