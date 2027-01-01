package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/provision/remap"
)

const (
	raw     = "internal/adapter/rawpipe"
	network = "internal/adapter/network"
	plugins = "cmd/gopher"
)

type suite struct {
	packages map[string][]string
}

func suites() map[string]suite {
	versions := provision.Versions()
	checks := []string{"TestPacketCallbacks"}
	codec := []string{"TestFaultsAreNoticed", "TestWrongConfigurations"}
	for _, v := range versions {
		checks = append(checks, "TestInsidersAlone/"+v+"/ProtocolLib")
		for _, test := range []string{"TestSession/", "TestArrivals/", "TestEveryMessage/", "TestEveryAnswer/"} {
			codec = append(codec, test+v)
		}
	}
	for _, v := range []string{versions[0], versions[len(versions)-1]} {
		checks = append(checks, "TestRush/"+v)
	}
	return map[string]suite{
		"core": {map[string][]string{
			raw: {"TestChunkEcho", "TestChunkEvictionAndLoss", "TestConcurrentChunkOffers", "TestChunkLifecycle",
				"TestBlockedArrival/mark", "TestBlockedArrival/detach", "TestBlockedArrival/close", "TestRepeatsAcrossConnections"},
			"internal/adapter/pluginhost/ring": {"TestNoBellIsLost", "TestRecordsArriveInOrder"},
			"internal/adapter/protocol/frame":  {"TestAdmissionAndCollision", "TestReuseAgainstDeflater", "TestConcurrentReuse"},
			"internal/adapter/protocol/login":  {"TestFormatSwitchInsideOneRead"},
			network:                            {"TestChunkTunnel", "TestDetour", "TestPluginsPause", "TestBacklogTakesTurns", "TestFailedSendReleasesClaim"},
			"tools/bots/capture":               {"TestRoundTrip"},
		}},
		"plugins": {map[string][]string{plugins: checks}},
		"codec":   {map[string][]string{"conformance": codec}},
		"load":    {map[string][]string{network: {"TestThousandPlayers/plain", "TestThousandPlayers/encrypted"}}},
		"bridge":  {},
	}
}

// Match at precisely the depth at which the plugin name occurs. A broad
// match on TestInsidersAlone would start every unrelated plugin too.
func (s suite) pattern() string {
	var roots []string
	for _, tests := range s.packages {
		for _, test := range tests {
			top, _, _ := strings.Cut(test, "/")
			if !slices.Contains(roots, top) {
				roots = append(roots, regexp.QuoteMeta(top))
			}
		}
	}
	slices.Sort(roots)
	pattern := "^(" + strings.Join(roots, "|") + ")$"
	if _, ok := s.packages[plugins]; ok {
		pattern += "/.*/^ProtocolLib$"
	}
	return pattern
}

// Fingerprint the actual selected files, including the per-version fallback.
// The host JAR is the implementation under test, so it may differ between runs.
func (r *report) file(key, path string) {
	if _, exists := r.Inputs[key]; exists {
		r.problem(incomplete, "duplicate input "+key)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		r.problem(incomplete, "missing input "+key)
		return
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, f); err != nil || n == 0 {
		r.problem(incomplete, "unreadable or empty input "+key)
		return
	}
	r.Inputs[key] = fmt.Sprintf("%x", h.Sum(nil))
}

func (r *report) inputs(name string) bool {
	var env []string
	switch name {
	case "plugins":
		env = []string{"GOPHER_CACHE", "GOPHER_INSIDERS"}
	case "codec":
		env = []string{"GOPHER_MOJANG", "GOPHER_CLIENTS", "GOPHER_PACK_DIR"}
	default:
		return true
	}
	start := len(r.Problems)
	for _, key := range env {
		if !filepath.IsAbs(os.Getenv(key)) {
			r.problem(incomplete, key+" must name an absolute path")
		}
	}
	if len(r.Problems) != start {
		return false
	}
	cache := os.Getenv("GOPHER_CACHE")
	if name == "plugins" {
		if files, err := os.ReadDir(filepath.Join(cache, "libraries")); err != nil || len(files) == 0 {
			r.problem(incomplete, "missing plugin libraries in GOPHER_CACHE")
		}
	}
	for _, v := range provision.Versions() {
		// The codec uses the downloaded server bundle and plugins use the prepared JAR.
		serverKey := name + "/" + v + "/server"
		if name == "codec" {
			folder := filepath.Join(os.Getenv("GOPHER_MOJANG"), v)
			r.file(serverKey, filepath.Join(folder, "server.jar"))
			if v == "1.21.11" {
				r.file(v+"/mappings", filepath.Join(folder, "server_mappings.txt"))
			}
			r.file(v+"/client", filepath.Join(os.Getenv("GOPHER_CLIENTS"), "client-"+v+".jar"))
			for _, suffix := range []string{".gvp", ".gvpd"} {
				r.file("codec/"+v+suffix, filepath.Join(os.Getenv("GOPHER_PACK_DIR"), v+suffix))
			}
			continue
		}
		folder := os.Getenv("GOPHER_INSIDERS")
		jar := filepath.Join(folder, v, "protocollib.jar")
		if _, err := os.Stat(jar); err != nil {
			jar = filepath.Join(folder, "protocollib.jar")
		}
		r.file(v+"/ProtocolLib", jar)
		server := v
		if v == "1.21.11" {
			server += fmt.Sprintf("-named%d", remap.Revision)
		}
		dir := filepath.Join(cache, "server", server)
		r.file(serverKey, filepath.Join(dir, "server.jar"))
		r.file(v+"/server-index", filepath.Join(dir, "files.sha256"))
		files, _ := filepath.Glob(filepath.Join(cache, "packs", v+"-*.gvp"))
		if len(files) == 0 {
			r.problem(incomplete, "missing pack for "+v)
			continue
		}
		for _, suffix := range []string{"", "d", "d.sha256"} {
			r.file(v+".gvp"+suffix, files[0]+suffix)
		}
	}
	return len(r.Problems) == start
}
