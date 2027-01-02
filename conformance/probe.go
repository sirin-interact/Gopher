package main

import (
	"archive/zip"
	"bufio"
	"context"
	"embed"
	"encoding/hex"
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
	"github.com/sirin-interact/gopher/tools/bots/capture"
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

func newProbe(ctx context.Context, g game) (*probe, error) {
	if err := g.checkFiles(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "conformance-")
	if err != nil {
		return nil, err
	}
	p := &probe{dir: dir}
	if err := p.prepare(ctx, g); err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *probe) prepare(ctx context.Context, g game) error {
	java, err := provision.FindJava(ctx, g.java)
	if err != nil {
		return err
	}
	p.java = java.Path
	jars, err := g.unpack(ctx, p.dir)
	if err != nil {
		return err
	}
	client, err := filepath.Abs(g.client)
	if err != nil {
		return err
	}
	classes := filepath.Join(p.dir, "classes")
	if err := compile(ctx, p.java, classes); err != nil {
		return err
	}
	// The classes that both have come from the server.
	p.classPath = strings.Join(slices.Concat([]string{classes, jars[0], client}, jars[1:]), string(os.PathListSeparator))
	return os.Mkdir(filepath.Join(p.dir, "run"), 0o755)
}

func (p *probe) close() { os.RemoveAll(p.dir) }

// checkFiles names what is missing before anything is unpacked.
func (g *game) checkFiles() error {
	for _, f := range []struct{ option, path string }{{"-server", g.server}, {"-mappings", g.mappings}, {"-client", g.client}} {
		if f.path == "" && f.option == "-mappings" {
			continue
		}
		if info, err := os.Stat(f.path); err != nil {
			return fmt.Errorf("%s: %w", f.option, err)
		} else if info.IsDir() {
			return fmt.Errorf("%s: %s is a directory", f.option, f.path)
		}
	}
	jar, err := zip.OpenReader(g.client)
	if err != nil {
		return fmt.Errorf("-client: %s: %w", g.client, err)
	}
	defer jar.Close()
	const loader = "net/minecraft/client/multiplayer/KnownPacksManager.class"
	if !slices.ContainsFunc(jar.File, func(f *zip.File) bool { return f.Name == loader }) {
		return fmt.Errorf("-client: %s is not the client of the game, or its names are obfuscated", g.client)
	}
	return nil
}

// compile needs no jar of the game, because the program finds its classes by name.
func compile(ctx context.Context, java, classes string, options ...string) error {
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
	arguments := slices.Concat(options, []string{"-proc:none", "--release", "25", "-encoding", "UTF-8", "-d", classes}, files)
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
	jars, err := p.ServerJars(ctx, g.version)
	if errors.Is(err, provision.ErrOffline) {
		err = fmt.Errorf("the files given with -server and -mappings are not those that Mojang published for Minecraft %s", g.version)
	}
	return jars, err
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
	Chat        *signedAgain   // for a signed message
	Menu        []string       // packets that take the items of the creative inventory, when CONFORMANCE_MENU is set

	sent []byte
}

// signedAgain is the signature of the game for the same message with another key, and what the client answers to a question.
type signedAgain struct {
	Signature, Key []byte
	Passed, Sum    int
	Shown          uint32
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
func (p *probe) check(ctx context.Context, path string) (results []result, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	report := filepath.Join(p.dir, "report.jsonl")
	ctx, cancel := context.WithTimeout(ctx, javaTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, p.java, javaMemory, "-cp", p.classPath, mainClass, path, report)
	command.Dir = filepath.Join(p.dir, "run")
	if output, err := command.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("probe %s: %w\n%s", path, err, output)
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
	if err := lines.Err(); err != nil {
		return nil, err
	}
	_, packets, err := capture.Read(path)
	if err != nil {
		return nil, err
	}
	if len(packets) != len(results) {
		return nil, fmt.Errorf("%s: the client saw %d of %d packets", path, len(results), len(packets))
	}
	for i := range results {
		results[i].sent = packets[i].Data
	}
	return results, nil
}

// unread are packets with a part for others that the game throws away, unless it knows the channel.
var unread = []string{"minecraft:custom_query", "minecraft:custom_query_answer", "minecraft:custom_payload"}

func (r *result) problem() string {
	switch {
	case r.Error != "":
		return r.Error
	case slices.Contains(unread, r.Packet) && strings.HasPrefix(hex.EncodeToString(r.sent), r.Again):
	case r.Again != "" && !sameText(r.sent, r.Again):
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
