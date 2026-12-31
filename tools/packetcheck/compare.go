package main

import (
	"encoding/hex"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

func (t *test) verify(name string) {
	v := t.Evidence
	switch {
	case strings.HasSuffix(name, "/ProtocolLib") || name == "TestPacketCallbacks":
		for _, bot := range []string{"Alice", "Bob"} {
			if d, err := hex.DecodeString(v[bot]); err != nil || len(d) != 32 {
				t.Status, t.Detail = incomplete, "no marker digest for "+bot
				return
			}
		}
		if name == "TestPacketCallbacks" {
			if v["callbacks"] == "" {
				t.Status, t.Detail = incomplete, "missing callbacks"
			} else if v["callbacks"] != "AACDZ" {
				t.Status, t.Detail = fail, "changed callback order"
			}
			return
		}
		grants, e1 := strconv.ParseUint(v["grants"], 10, 64)
		echoes, e2 := strconv.ParseUint(v["echoes"], 10, 64)
		payload, e3 := strconv.ParseUint(v["echoBytes"], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil {
			t.Status, t.Detail = incomplete, "missing chunk counters"
		} else if grants == 0 || echoes == 0 || payload%8 != 0 || payload/8 != echoes {
			t.Status, t.Detail = fail, "no valid chunk reuse"
		}
	case strings.HasPrefix(name, "TestThousandPlayers/"):
		for _, field := range []string{"p50ms", "p99ms", "plannedP99ms", "phaseP99ms", "completed", "late"} {
			f, err := strconv.ParseFloat(v[field], 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
				t.Status, t.Detail = incomplete, "missing or invalid "+field
				return
			}
		}
		if v["completed"] != "400000" {
			t.Status, t.Detail = incomplete, "different load size"
		}
	}
}

func (r *report) compare(base report) {
	r.Baseline = base.Revision
	if base.Schema != r.Schema || base.Status != pass || len(base.Problems) != 0 || !slices.Equal(base.Suites, r.Suites) ||
		r.Runtime != base.Runtime || r.Java != base.Java || len(r.Checks) != len(base.Checks) {
		r.problem(incomplete, "baseline is incomplete or has a different suite or runtime")
		return
	}
	a, b := maps.Clone(base.Inputs), maps.Clone(r.Inputs)
	delete(a, "host")
	delete(b, "host")
	if !maps.Equal(a, b) {
		r.problem(incomplete, "different test inputs")
		return
	}
	for _, name := range slices.Sorted(maps.Keys(r.Checks)) {
		now := r.Checks[name]
		old := base.Checks[name]
		if now.Status != pass {
			continue
		}
		old.verify(strings.TrimPrefix(strings.TrimPrefix(name, plugins+"/"), network+"/"))
		if old.Status != pass {
			r.problem(incomplete, "invalid baseline result for "+name)
			continue
		}
		if strings.HasPrefix(name, network+"/TestThousandPlayers/") {
			p99, _ := strconv.ParseFloat(now.Evidence["plannedP99ms"], 64)
			ref, _ := strconv.ParseFloat(old.Evidence["plannedP99ms"], 64)
			delta := (p99 - ref) / ref * 100
			if ref <= 0 || math.IsInf(delta, 0) || math.IsNaN(delta) {
				r.problem(incomplete, "unusable p99 baseline for "+name)
				continue
			}
			if r.P99Growth == nil {
				r.P99Growth = map[string]float64{}
			}
			r.P99Growth[name] = delta
			if r.MaxGrowth != nil && delta > *r.MaxGrowth {
				r.problem(fail, name+" exceeded planned p99 growth budget")
			}
		}
		// Packet count, chunk frequency and timings vary even between two
		// executions of the same binary. Only deterministic observations match.
		for _, k := range []string{"Alice", "Bob", "callbacks"} {
			if now.Evidence[k] != old.Evidence[k] {
				r.problem(fail, name+" differs from baseline for "+k)
			}
		}
	}
}
