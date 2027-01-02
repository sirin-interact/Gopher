package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestGauge lets a plugin measure how the server keeps up, and what all of it takes from the machine.
func TestGauge(t *testing.T) { oldestAndNewest(t, testGauge) }

func testGauge(t *testing.T, k *kit) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "gauge.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	with := *k
	with.args = hostOptions
	dir := with.pluginFolder(t, "", jar)
	r := with.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	r.command("gauge ticks")
	r.says("ticks ")
	time.Sleep(3 * time.Second)
	r.command("gauge ticks")
	r.says("ticks true crooked 0 average true tps true times true")
	r.command("gauge machine")
	r.says("machine cpu true memory true load true")
	if strings.Contains(r.output(), "listens to events that this server does not have yet") {
		t.Error("the server says that it does not tell when ticks begin and end")
	}
	r.command("setblock 0 -50 0 minecraft:furnace")
	r.command("gauge world")
	r.says("world 1 1 3 false true")

	r.command("gauge slow 6 0")
	r.command("gopher report 3")
	r.says("Measuring for 3 seconds")
	r.command("gopher report")
	r.says("Somebody is measuring already")
	r.says("MiB of memory for plugins")
	report := r.output()
	report = report[strings.LastIndex(report, "Ticks in "):]
	if took, ok := listedBefore(report, ": Gauge, "); !ok || took < 5.9 {
		t.Errorf("the plugin takes %v ms", took)
	}
	if took, ok := listedBefore(report, ", "); !ok || took < 5.9 {
		t.Errorf("the most expensive part takes %v ms", took)
	}
	for _, want := range []string{"task Gauge$1 9", "chunks, entities: ", "block entities: 1 (1 furnace)", "threads busy with the server", "MiB of memory for worlds and players"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report has no %q", want)
		}
	}
	r.command("gopher plugins")
	r.says("Time in event handlers since the start, slowest plugin first:")

	r.command("gopher profile 2")
	r.says("Wrote the profile to .gopher/profiles/cpu-")
	r.command("paper dumpplugins")
	r.says("Wrote the plugins to debug/plugins-")
	r.command("paper dumplisteners tofile")
	r.says("Wrote the listeners to debug/listeners-")
	r.command("paper dumplisteners PlayerMoveEvent")
	r.says("NORMAL Gauge: gauge.Gauge")
	r.command("paper heap")
	r.says("Wrote the memory of the plugins to dumps/heap-dump-")
	r.says("Wrote the memory of the server to dumps/heap-dump-")
	for _, pattern := range []string{".gopher/profiles/cpu-*.pprof", "debug/plugins-*.txt", "debug/listeners-*.txt", "dumps/*-plugins.hprof", "dumps/*-server.pprof"} {
		if found, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern))); len(found) != 1 {
			t.Errorf("%s is %q", pattern, found)
		} else if about, err := os.Stat(found[0]); err != nil || about.Size() < 100 {
			t.Errorf("%s: %v, %v", found[0], about, err)
		}
	}
	t.Log(report)
	r.command("gauge slow 70 0")
	r.says("Gauge has held up the server 3 times in ")
	r.stop()
}

// listedBefore returns the milliseconds of the first line of a report that has the text behind them.
func listedBefore(report, text string) (float64, bool) {
	found := regexp.MustCompile(`  ([0-9.]+) ms` + regexp.QuoteMeta(text)).FindStringSubmatch(report)
	if found == nil {
		return 0, false
	}
	took, err := strconv.ParseFloat(found[1], 64)
	return took, err == nil
}

// TestSpark uses the profiler that most owners know, when its file is in GOPHER_PLUGINS.
func TestSpark(t *testing.T) { oldestAndNewest(t, testSpark) }

func testSpark(t *testing.T, k *kit) {
	jar := filepath.Join(os.Getenv("GOPHER_PLUGINS"), "spark.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("GOPHER_PLUGINS has no spark.jar, or the plugin host is not built")
	}
	with := *k
	with.args = hostOptions
	dir := with.pluginFolder(t, "", jar, filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "gauge.jar"))
	// It uploads reports unless it cannot, and nobody has asked for that.
	nowhere := `{"bytebinUrl": "http://127.0.0.1:9/", "bytesocksHost": "127.0.0.1:9", "viewerUrl": "http://127.0.0.1:9/", "backgroundProfiler": false}`
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "plugins", "spark"), 0o755), os.WriteFile(filepath.Join(dir, "plugins", "spark", "config.json"), []byte(nowhere), 0o644)); err != nil {
		t.Fatal(err)
	}
	r := with.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	alice.must("arrive", alice.Ready(soon(t)))
	r.command("gauge slow 5 0")
	r.command("spark profiler start --timeout 120")
	time.Sleep(12 * time.Second)
	for _, line := range []string{"spark tps", "spark health show --memory --network", "spark ping", "spark gc", "spark tickmonitor --threshold 1000", "spark profiler info"} {
		r.command(line)
		time.Sleep(3 * time.Second)
	}
	r.command("spark profiler stop --save-to-file")
	r.says("Data has been written to: ")
	r.command("spark heapsummary --save-to-file")
	r.says("Heap dump summary written to: ")
	profile, _ := filepath.Glob(filepath.Join(dir, "plugins", "spark", "*.sparkprofile"))
	if len(profile) != 1 {
		t.Fatalf("the profiles are %q", profile)
	}
	if content, err := os.ReadFile(profile[0]); err != nil || !bytes.Contains(content, []byte("gauge.Gauge$1")) {
		t.Errorf("the profile does not show the slow plugin: %v", err)
	}
	said := r.output()
	if !strings.Contains(said, "*20.0, *20.0, *20.0") {
		t.Error("spark does not say that there are 20 ticks in each second")
	}
	for _, unwanted := range []string{"[missing]", "Exception"} {
		if strings.Contains(said, unwanted) {
			t.Errorf("%s with spark:\n%s", unwanted, said)
		}
	}
	r.stop()
}
