package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/provision/remap"
)

func emptyReport() report {
	return report{Schema: 1, Suites: []string{"core"}, Revision: "test", Inputs: map[string]string{}, Checks: map[string]test{}, Status: pass}
}

func TestMissingEvidenceNeverPasses(t *testing.T) {
	const pkg = "p"
	const leaf = "TestVersion/1/Plugin"
	s := suite{map[string][]string{pkg: {leaf}}}
	start := event{Action: "start", Package: module + pkg}
	out := func(name, action string) event { return event{Action: action, Package: module + pkg, Test: name} }
	good := []event{start, out("TestVersion", "run"), out("TestVersion/1", "run"), out(leaf, "run"), out(leaf, "pass"), out("TestVersion/1", "pass"), out("TestVersion", "pass"), out("", "pass")}
	skip := []event{start, good[1], good[2], out("TestVersion/1", "skip"), good[6], good[7]}
	for _, tc := range []struct {
		name   string
		events []event
		exit   error
		want   string
	}{
		{"complete", good, nil, pass},
		{"parent skip", skip, nil, incomplete},
		{"missing leaf", []event{start, good[1], good[2], good[5], good[6], good[7]}, nil, incomplete},
		{"direct skip", []event{start, good[1], good[2], good[3], out(leaf, "skip"), good[5], good[6], good[7]}, nil, incomplete},
		{"empty", nil, nil, incomplete},
		{"truncated", good[:7], nil, incomplete},
		{"two runs", append(good, good...), nil, incomplete},
		{"nonzero exit", good, errors.New("exit 1"), fail},
		{"failed test", append(good, out(leaf, "fail")), nil, fail},
		{"build error", []event{{Action: "build-fail"}}, nil, fail},
		{"corrupt", good, nil, incomplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			for _, e := range tc.events {
				if err := json.NewEncoder(&b).Encode(e); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "corrupt" {
				b.WriteString("{")
			}
			r := emptyReport()
			r.collect(s, readEvents(&b, io.Discard), tc.exit)
			if r.Status != tc.want {
				t.Fatalf("got %s, want %s: %v", r.Status, tc.want, r.Problems)
			}
		})
	}
}

func TestSiblingFailure(t *testing.T) {
	s := stream{failed: true, phases: map[string]string{"p": "start fail ", "p/T": "run fail ", "p/T/a": "run pass ", "p/T/b": "run fail "}}
	r := emptyReport()
	r.collect(suite{map[string][]string{"p": {"T/a", "T/b"}}}, s, nil)
	if r.Status != fail || r.Checks["p/T/a"].Status != pass || r.Checks["p/T/b"].Status != fail {
		t.Fatal(r)
	}
}

func TestEvidence(t *testing.T) {
	var b bytes.Buffer
	write := func(line string) {
		e := event{Action: "output", Package: module + plugins, Test: "TestPacketCallbacks", Output: line + "\n"}
		if err := json.NewEncoder(&b).Encode(e); err != nil {
			t.Fatal(err)
		}
	}
	const key = plugins + "/TestPacketCallbacks"
	const prefix = "    packetcheck_test.go:121: packetcheck "
	write("server: packetcheck name=private")
	write(prefix + "callbacks=AACDZ Alice=" + strings.Repeat("a", 64))
	s := readEvents(&b, io.Discard)
	if s.broken || len(s.values[key]) != 2 || s.values[key]["callbacks"] != "AACDZ" {
		t.Fatal(s)
	}
	write(prefix + "grants=1 grants=2")
	write(prefix + "private=secret Bob=secret")
	s = readEvents(&b, io.Discard)
	if !s.broken || len(s.values[key]) != 1 || s.values[key]["grants"] != "1" {
		t.Fatal(s)
	}
}

func TestJUnit(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"", pass}, {"<skipped/>", incomplete}, {"<error/>", fail}, {"<failure/>", fail},
	} {
		var j junit
		if err := xml.Unmarshal([]byte(`<testsuite><testcase classname="T" name="m()">`+tc.body+`</testcase></testsuite>`), &j); err != nil {
			t.Fatal(err)
		}
		if got := j.result("T", "m"); got.Status != tc.want {
			t.Fatal(got)
		}
		if got := j.result("T", "missing"); got.Status != incomplete {
			t.Fatal(got)
		}
		if tc.want == pass {
			j.Cases = append(j.Cases, j.Cases...)
			if got := j.result("T", "m"); got.Status != incomplete {
				t.Fatal(got)
			}
		}
	}
}

func TestCompare(t *testing.T) {
	const key = plugins + "/TestInsidersAlone/1/ProtocolLib"
	digest := strings.Repeat("af", 32)
	values := map[string]string{"Alice": digest, "Bob": digest, "grants": "4", "echoes": "4", "echoBytes": "32"}
	base := emptyReport()
	base.Inputs = map[string]string{"host": "a", "plugin": "b"}
	base.Checks[key] = test{Status: pass, Evidence: values}
	for _, tc := range []struct{ field, value, want string }{
		{"echoes", "2", pass}, {"Alice", strings.Repeat("bc", 32), fail},
		{"plugin", "changed", incomplete}, {"Alice", "", incomplete},
		{"echoes", "0", fail}, {"echoBytes", "54416", fail}, {"grants", "", incomplete},
	} {
		t.Run(tc.field+tc.value, func(t *testing.T) {
			r := emptyReport()
			r.Inputs = maps.Clone(base.Inputs)
			r.Inputs["host"] = "new"
			x := test{Status: pass, Evidence: maps.Clone(values)}
			if tc.field == "plugin" {
				r.Inputs["plugin"] = tc.value
			} else {
				x.Evidence[tc.field] = tc.value
			}
			if tc.field == "echoes" {
				x.Evidence["echoBytes"] = "16"
			}
			x.verify("TestInsidersAlone/1/ProtocolLib")
			r.add(key, x)
			r.compare(base)
			if r.Status != tc.want {
				t.Fatalf("got %s, want %s: %v", r.Status, tc.want, r.Problems)
			}
		})
	}
}

func TestLoadBudget(t *testing.T) {
	const key = network + "/TestThousandPlayers/plain"
	b, r := emptyReport(), emptyReport()
	values := map[string]string{"p50ms": "7", "p99ms": "10", "phaseP99ms": "4", "plannedP99ms": "10", "late": "0", "completed": "400000"}
	b.Checks[key] = test{Status: pass, Evidence: values}
	candidate := maps.Clone(values)
	candidate["plannedP99ms"] = "12"
	r.Checks[key] = test{Status: pass, Evidence: candidate}
	r.compare(b)
	if r.Status != pass || r.P99Growth[key] != 20 {
		t.Fatal(r)
	}
	limit := 10.0
	r.MaxGrowth = &limit
	r.compare(b)
	if r.Status != fail {
		t.Fatal(r)
	}
}

func TestMissingInputs(t *testing.T) {
	t.Setenv("GOPHER_CACHE", "")
	t.Setenv("GOPHER_INSIDERS", "")
	r := emptyReport()
	if r.inputs("plugins") || r.Status != incomplete {
		t.Fatal(r)
	}
}

func TestDuplicateInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	r := emptyReport()
	r.file("plugin", path)
	first := r.Inputs["plugin"]
	if len(first) != 64 || r.Status != pass {
		t.Fatal(r)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	r.file("plugin", path)
	if r.Status != incomplete || r.Inputs["plugin"] != first {
		t.Fatal(r)
	}
}

func TestServerFingerprints(t *testing.T) {
	// Only the input scan reads these files. No game or plugin JARs are needed.
	root := t.TempDir()
	for _, key := range []string{"GOPHER_CACHE", "GOPHER_INSIDERS", "GOPHER_MOJANG", "GOPHER_CLIENTS", "GOPHER_PACK_DIR"} {
		t.Setenv(key, root)
	}
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("libraries/dependency.jar", "library")
	write("protocollib.jar", "plugin")
	versions := provision.Versions()
	for _, v := range versions {
		server := v
		if v == "1.21.11" {
			server += fmt.Sprintf("-named%d", remap.Revision)
			write(v+"/server_mappings.txt", "mappings")
		}
		write(v+"/server.jar", "original")
		write("server/"+server+"/server.jar", "prepared")
		write("server/"+server+"/files.sha256", "index")
		write("client-"+v+".jar", "client")
		for _, suffix := range []string{".gvp", ".gvpd"} {
			write(v+suffix, "pack")
			write("packs/"+v+"-test"+suffix, "pack")
		}
		write("packs/"+v+"-test.gvpd.sha256", "checksum")
	}
	scan := func(order string) report {
		t.Helper()
		r := emptyReport()
		r.Suites = strings.Split(order, ",")
		for _, name := range r.Suites {
			if !r.inputs(name) {
				t.Fatal(r.Problems)
			}
		}
		return r
	}
	v := versions[len(versions)-1]
	for _, order := range []string{"codec,plugins", "plugins,codec"} {
		base := scan(order)
		for _, version := range versions {
			bundle := base.Inputs["codec/"+version+"/server"]
			prepared := base.Inputs["plugins/"+version+"/server"]
			if bundle == "" || prepared == "" || bundle == prepared {
				t.Errorf("%s: missing distinct server fingerprints for %s", order, version)
			}
		}
		same := scan(order)
		same.compare(base)
		if same.Status != pass {
			t.Fatal(same.Problems)
		}
		for path, original := range map[string]string{
			v + "/server.jar":             "original",
			"server/" + v + "/server.jar": "prepared",
		} {
			write(path, "changed")
			changed := scan(order)
			write(path, original)
			changed.compare(base)
			if changed.Status != incomplete {
				t.Errorf("%s: changing %s gave %s, want INCOMPLETE", order, path, changed.Status)
			}
		}
	}
}
