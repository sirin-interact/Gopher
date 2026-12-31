// Command packetcheck runs explicit packet contracts from the repository root.
// Its exit codes distinguish failed tests (1) from incomplete evidence (2).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type report struct {
	Schema    int                `json:"schema"`
	Suites    []string           `json:"suites"`
	Revision  string             `json:"revision"`
	Runtime   string             `json:"runtime"`
	Java      string             `json:"java,omitempty"`
	Baseline  string             `json:"baseline,omitempty"`
	P99Growth map[string]float64 `json:"p99GrowthPercent,omitempty"`
	MaxGrowth *float64           `json:"maxP99GrowthPercent,omitempty"`
	Inputs    map[string]string  `json:"sha256"`
	Checks    map[string]test    `json:"checks"`
	Status    string             `json:"status"`
	Problems  []string           `json:"problems,omitempty"`
}

func (r *report) problem(status, detail string) {
	if r.Status != fail {
		r.Status = status
	}
	r.Problems = append(r.Problems, detail)
}

func (r *report) add(name string, t test) {
	if _, dup := r.Checks[name]; dup {
		r.problem(incomplete, "repeated test "+name)
		return
	}
	r.Checks[name] = t
	if t.Status != pass {
		r.problem(t.Status, strings.TrimSpace(name+" "+t.Detail))
	}
}

func (r *report) runGo(name string, s suite, verbose io.Writer) {
	args := []string{"test", "-json", "-count=1", "-timeout=20m", "-run", s.pattern()}
	for _, pkg := range slices.Sorted(maps.Keys(s.packages)) {
		args = append(args, "./"+pkg)
	}
	cmd := exec.Command("go", args...)
	cmd.Env = append(os.Environ(), "GOPHER_PERF=")
	if name == "plugins" {
		full, err := filepath.Abs(hostJar)
		if err != nil {
			r.problem(incomplete, err.Error())
			return
		}
		cmd.Env = append(cmd.Env, "GOPHER_HOST_JAR="+full)
	}
	if name == "load" {
		cmd.Env = append(cmd.Env, "GOPHER_PERF=1")
	}
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		r.problem(incomplete, err.Error())
		return
	}
	events := readEvents(stdout, verbose)
	r.collect(s, events, cmd.Wait())
}

func (r *report) collect(s suite, events stream, exit error) {
	if events.failed || exit != nil {
		msg := "go test failed"
		if exit != nil {
			msg += " (" + exit.Error() + ")"
		}
		r.problem(fail, msg)
	}
	if events.broken {
		r.problem(incomplete, "invalid test stream")
	}
	for _, pkg := range slices.Sorted(maps.Keys(s.packages)) {
		for _, name := range s.packages[pkg] {
			t := events.result(pkg, name)
			if t.Status == pass {
				t.verify(name)
			}
			r.add(pkg+"/"+name, t)
		}
	}
}

func outputOf(program string, args ...string) string {
	b, err := exec.Command(program, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (r *report) run(offline bool, verbose io.Writer) {
	known := suites()
	for i, name := range r.Suites {
		if _, ok := known[name]; !ok || slices.Contains(r.Suites[:i], name) {
			r.problem(incomplete, "unknown or repeated suite "+name)
			return
		}
	}
	needsBridge := slices.Contains(r.Suites, "bridge") || slices.Contains(r.Suites, "plugins")
	if needsBridge || slices.Contains(r.Suites, "codec") {
		r.Java, _, _ = strings.Cut(outputOf("java", "--version"), "\n")
		if r.Java == "" {
			r.problem(incomplete, "Java not found")
			return
		}
	}
	ready := make(map[string]bool)
	for _, name := range r.Suites {
		ready[name] = r.inputs(name)
	}
	if needsBridge && (ready["bridge"] || ready["plugins"]) {
		if !r.bridge(offline) {
			ready["plugins"] = false
		}
	}
	for _, name := range r.Suites {
		if ready[name] && name != "bridge" {
			fmt.Fprintln(os.Stderr, "Running", name)
			r.runGo(name, known[name], verbose)
		}
	}
}

func run() int {
	selected := flag.String("suite", "core", "comma-separated core,bridge,plugins,codec,load")
	out := flag.String("out", "", "write JSON to a new file (default stdout)")
	baseline := flag.String("baseline", "", "compare with a packetcheck JSON report")
	growth := flag.Float64("max-p99-growth", -1, "allowed planned p99 growth in percent against the load baseline (default report only)")
	offline := flag.Bool("offline", false, "use Gradle's offline mode")
	verbose := flag.Bool("v", false, "also show test logs on stderr")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		return 2
	}
	if *growth != -1 && (*baseline == "" || !slices.Contains(strings.Split(*selected, ","), "load") || *growth < 0 || math.IsNaN(*growth) || math.IsInf(*growth, 0)) {
		fmt.Fprintln(os.Stderr, "-max-p99-growth requires a nonnegative percentage, -baseline and -suite load")
		return 2
	}
	var dst io.Writer = os.Stdout
	if *out != "" {
		f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer f.Close()
		dst = f
	}
	revision := outputOf("git", "rev-parse", "HEAD")
	if outputOf("git", "status", "--porcelain", "--untracked-files=no") != "" {
		revision += "+dirty"
	}
	r := report{Schema: 1, Suites: strings.Split(*selected, ","), Revision: revision,
		Runtime: fmt.Sprintf("%s %s/%s GOMAXPROCS=%d", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0)),
		Inputs:  map[string]string{}, Checks: map[string]test{}, Status: pass}
	if *growth >= 0 {
		r.MaxGrowth = growth
	}
	var logs io.Writer = io.Discard
	if *verbose {
		logs = os.Stderr
	}
	r.run(*offline, logs)
	if *baseline != "" {
		var base report
		data, err := os.ReadFile(*baseline)
		if err != nil || json.Unmarshal(data, &base) != nil {
			r.problem(incomplete, "cannot read baseline")
		} else {
			r.compare(base)
		}
	}
	if len(r.Checks) == 0 && r.Status == pass {
		r.problem(incomplete, "no checks ran")
	}
	enc := json.NewEncoder(dst)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, problem := range r.Problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	fmt.Fprintf(os.Stderr, "%s (%d test results)\n", r.Status, len(r.Checks))
	switch r.Status {
	case pass:
		return 0
	case fail:
		return 1
	default:
		return 2
	}
}

func main() { os.Exit(run()) }
