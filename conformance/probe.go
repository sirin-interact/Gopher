package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
)

const (
	mainClass   = "gopher.conformance.Main"
	javaMemory  = "-Xmx1g"
	javaTimeout = 5 * time.Minute
	longestLine = 256 << 20
)

//go:embed java
var sources embed.FS

// game names the files of one version.
type game struct{ version, server, mappings, client, cache, java string }

// probe is the compiled Java program together with the jars that it examines.
type probe struct {
	dir       string
	java      string
	classPath string
}

func newProbe(ctx context.Context, g game) (p *probe, err error) {
	dir, err := os.MkdirTemp("", "conformance-")
	if err != nil {
		return nil, err
	}
	p = &probe{dir: dir}
	defer func() {
		if err != nil {
			p.close()
		}
	}()
	java, err := provision.FindJava(ctx, g.java)
	if err != nil {
		return nil, err
	}
	p.java = java.Path
	classes := filepath.Join(dir, "classes")
	if err := compile(ctx, p.java, classes); err != nil {
		return nil, err
	}
	jars, err := g.unpack(ctx, dir)
	if err != nil {
		return nil, err
	}
	client, err := filepath.Abs(g.client)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(client); err != nil {
		return nil, err
	}
	// The classes that both have come from the server.
	p.classPath = strings.Join(slices.Concat([]string{classes, jars[0], client}, jars[1:]), string(os.PathListSeparator))
	return p, os.Mkdir(filepath.Join(dir, "run"), 0o755)
}

func (p *probe) close() { os.RemoveAll(p.dir) }

// compile needs no jar of the game, because the program finds its classes by name.
func compile(ctx context.Context, java, classes string) error {
	source := classes + "-source"
	if err := os.CopyFS(source, sources); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(source, "java", "gopher", "conformance", "*.java"))
	if err != nil {
		return err
	}
	name := "javac"
	if runtime.GOOS == "windows" {
		name = "javac.exe"
	}
	arguments := append([]string{"-Xlint:all", "-Werror", "-proc:none", "--release", "25", "-encoding", "UTF-8", "-d", classes}, files...)
	output, err := exec.CommandContext(ctx, filepath.Join(filepath.Dir(java), name), arguments...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("compile the probe: %w\n%s", err, output)
	}
	return nil
}

// unpack returns the class path of the server, the server itself first.
func (g *game) unpack(ctx context.Context, dir string) ([]string, error) {
	local := filepath.Join(dir, "server")
	for name, path := range map[string]string{"mojang_" + g.version + ".jar": g.server, "mojang_" + g.version + "_mappings.txt": g.mappings} {
		if path == "" {
			continue
		}
		if err := place(path, filepath.Join(local, "cache", name)); err != nil {
			return nil, err
		}
	}
	p, err := provision.New(provision.Options{ServerDir: local, CacheDir: g.cache, Offline: true})
	if err != nil {
		return nil, err
	}
	return p.ServerJars(ctx, g.version)
}

func place(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Link(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// result is what the client made of one packet.
type result struct {
	State       string
	Clientbound bool
	Packet      string
	Error       string
	Again       string         // the packet as the game writes it, when that differs
	Value       any            // the decoded fields
	Registries  map[string]int // sizes, once the configuration is complete
	Sections    []section      // of a chunk
}

type section struct {
	NonAir int  `json:"nonEmptyBlockCount"`
	Fluids *int `json:"fluidCount"`
	Blocks uint32
	Biomes uint32
}

func (r *result) name() string {
	direction := "to server"
	if r.Clientbound {
		direction = "to client"
	}
	return fmt.Sprintf("%s, %s: %s", r.State, direction, strings.TrimPrefix(r.Packet, "minecraft:"))
}

// check returns one result for each packet of a capture.
func (p *probe) check(ctx context.Context, capture string) (results []result, err error) {
	capture, err = filepath.Abs(capture)
	if err != nil {
		return nil, err
	}
	report := filepath.Join(p.dir, "report.jsonl")
	ctx, cancel := context.WithTimeout(ctx, javaTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, p.java, javaMemory, "-cp", p.classPath, mainClass, capture, report)
	command.Dir = filepath.Join(p.dir, "run")
	if output, err := command.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("probe %s: %w\n%s", capture, err, output)
	}
	f, err := os.Open(report)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, longestLine)
	for lines.Scan() {
		var r result
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("report of the probe, line %d: %w", len(results)+1, err)
		}
		results = append(results, r)
	}
	return results, lines.Err()
}

func (r *result) problem() string {
	switch {
	case r.Error != "":
		return r.Error
	case r.Again != "":
		return "the game writes it differently: " + r.Again
	}
	return ""
}

const (
	shownProblems = 20
	shownLength   = 400
)

// summarize prints one line for each kind of packet, and fails when the client had a problem with one.
func summarize(to io.Writer, path string, results []result) error {
	counts, problems := map[string]int{}, []string{}
	for i := range results {
		r := &results[i]
		counts[r.name()]++
		if p := r.problem(); p != "" {
			problems = append(problems, fmt.Sprintf("packet %d, %s: %.*s", i+1, r.name(), shownLength, p))
		}
	}
	w := tabwriter.NewWriter(to, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "%s\t%d packets, %d problems\n", filepath.Base(path), len(results), len(problems))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(w, "  %s\t%d\n", name, counts[name])
	}
	for _, p := range problems[:min(len(problems), shownProblems)] {
		fmt.Fprintln(w, p)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s: %d of %d packets have problems", path, len(problems), len(results))
	}
	return nil
}
