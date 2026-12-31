package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const (
	pass       = "PASS"
	fail       = "FAIL"
	incomplete = "INCOMPLETE"
	module     = "github.com/sirin-interact/gopher/"
)

type test struct {
	Status   string            `json:"status"`
	Detail   string            `json:"detail,omitempty"`
	Evidence map[string]string `json:"evidence,omitempty"`
}

// One fresh go test -json stream. In particular a parent can pass after
// every version below it has skipped, without ever creating the leaf.
type stream struct {
	phases         map[string]string
	values         map[string]map[string]string
	failed, broken bool
}

type event struct{ Action, Package, Test, Output string }

// Only copy the test's own counters and digests into the persistent report.
// Plugin output and server logs may contain unrelated text or private data.
var evidenceLine = regexp.MustCompile(`^\s*(?:packetcheck|internals|load)_test\.go:\d+: packetcheck (.+)\n?$`)
var evidenceField = regexp.MustCompile(`^(?:(?:Alice|Bob)=[a-f0-9]{64}|callbacks=[ACDZ]+|(?:grants|echoes|echoBytes|completed|late)=[0-9]+|(?:p50ms|p99ms|plannedP99ms|phaseP99ms)=[0-9]+\.[0-9]+)$`)

func readEvents(r io.Reader, verbose io.Writer) stream {
	s := stream{phases: map[string]string{}, values: map[string]map[string]string{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var e event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil || e.Action == "" {
			s.broken = true
			continue
		}
		if e.Action == "fail" || e.Action == "build-fail" {
			s.failed = true
		}
		key := strings.TrimPrefix(e.Package, module)
		if e.Test != "" {
			key += "/" + e.Test
		}
		switch e.Action {
		case "output", "build-output":
			fmt.Fprint(verbose, e.Output)
			if line := evidenceLine.FindStringSubmatch(e.Output); line != nil && e.Test != "" {
				if s.values[key] == nil {
					s.values[key] = map[string]string{}
				}
				for _, field := range strings.Fields(line[1]) {
					k, v, _ := strings.Cut(field, "=")
					if _, dup := s.values[key][k]; dup || !evidenceField.MatchString(field) {
						s.broken = true
						continue
					}
					s.values[key][k] = v
				}
			}
		case "start", "run", "fail", "pass", "skip":
			s.phases[key] += e.Action + " "
		}
	}
	if sc.Err() != nil {
		s.broken = true
		// Finish draining stdout so the child can exit even after an oversized line.
		io.Copy(io.Discard, r)
	}
	return s
}

func (s stream) result(pkg, name string) test {
	key := pkg + "/" + name
	t := test{Status: pass, Evidence: s.values[key]}
	// Check the package, all enclosing subtests and the individual leaf.
	for path := key; ; {
		want := "run pass "
		if path == pkg {
			want = "start pass "
		}
		if got := s.phases[path]; strings.Contains(got, "fail ") {
			// A sibling failure fails the parent and the package too.
			// Preserve the successful leaf in the failed run's report.
			if path == key {
				t.Status, t.Detail = fail, "failed"
				return t
			}
		} else if got != want {
			t.Status = incomplete
			t.Detail = path + " missing, skipped or repeated (" + strings.TrimSpace(got) + ")"
		}
		if path == pkg {
			break
		}
		path = path[:strings.LastIndexByte(path, '/')]
	}
	return t
}
