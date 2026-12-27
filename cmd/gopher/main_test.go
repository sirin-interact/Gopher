package main

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const childVariable = "GOPHER_MAIN_TEST"

func TestMain(m *testing.M) {
	if os.Getenv(childVariable) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type result struct {
	out, problems string
	code          int
}

func gopher(t *testing.T, dir, line string) result {
	t.Helper()
	var out, problems bytes.Buffer
	cmd := exec.Command(os.Args[0], strings.Fields(line)...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), childVariable+"=1")
	cmd.Stdout, cmd.Stderr = &out, &problems
	if err := cmd.Run(); err != nil && !errors.As(err, new(*exec.ExitError)) {
		t.Fatal(err)
	}
	return result{out.String(), problems.String(), cmd.ProcessState.ExitCode()}
}

func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		found[filepath.ToSlash(name)] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func names(files map[string]string) string { return strings.Join(slices.Sorted(maps.Keys(files)), " ") }

const newFiles = "config/paper-global.yml config/paper-world-defaults.yml eula.txt logs/latest.log server.properties"

func TestStopsAtTheEULA(t *testing.T) {
	dir := t.TempDir()
	r := gopher(t, dir, "java -Xms128M -XX:MaxRAMPercentage=95.0 -Dterminal.jline=false -Dterminal.ansi=true -jar server.jar --port 25570 --pidFile pid")
	if r.code != 0 || r.problems != "" {
		t.Errorf("exit code %d, stderr %q", r.code, r.problems)
	}
	const sentence = `You need to agree to the EULA in order to run the server\. Go to eula\.txt for more info\.`
	if !regexp.MustCompile(`(?m)^\[\d\d:\d\d:\d\d INFO\]: ` + sentence + `\n\z`).MatchString(r.out) {
		t.Errorf("the console ends differently: %q", r.out)
	}
	if !regexp.MustCompile(`(?m)^\x1b\[33m\[\d\d:\d\d:\d\d WARN\]: Ignoring "java -jar server\.jar"[^\x1b\n]*\x1b\[0m$`).MatchString(r.out) {
		t.Errorf("no yellow line about the java part: %q", r.out)
	}
	got := files(t, dir)
	if names(got) != strings.Replace(newFiles, "logs/latest.log ", "logs/latest.log pid ", 1) {
		t.Errorf("got the files %s", names(got))
	}
	if !regexp.MustCompile(`(?m)^\[\d\d:\d\d:\d\d\] \[Server thread/INFO\]: ` + sentence + `\n\z`).MatchString(got["logs/latest.log"]) {
		t.Errorf("the log ends differently: %q", got["logs/latest.log"])
	}
	if strings.Contains(got["logs/latest.log"], "\x1b") {
		t.Error("colour codes in the log file")
	}
	if _, err := strconv.Atoi(got["pid"]); err != nil {
		t.Error(err)
	}
	if !strings.HasSuffix(got["eula.txt"], "\neula=false\n") {
		t.Errorf("got %q", got["eula.txt"])
	}
	if !strings.Contains(got["server.properties"], "server-port=25565\n") {
		t.Error("the port of the command line went into the file")
	}
}

func TestPaperFolderStaysAsItIs(t *testing.T) {
	dir := t.TempDir()
	before := map[string]string{
		"bukkit.yml": "settings: {allow-end: false}\n", "spigot.yml": "settings: {restart-on-crash: false}\n", "eula.txt": "eula=false\n",
		"config/paper-global.yml": "_version: 30 # old\n", "world/level.dat": "x", "world_nether/DIM-1/region/r.0.0.mca": "x", "paper.jar": "x",
		"plugins/a.jar": "x", "cache/mojang.jar": "x", "ops.json": "[]", "server.properties": "motd=Hi\nwhite-list=false\npvp=false\n",
	}
	for name, content := range before {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := gopher(t, dir, "nogui")
	if r.code != 0 || strings.Contains(r.out, "\x1b") {
		t.Errorf("exit code %d, output %q", r.code, r.out)
	}
	for _, want := range []string{"pvp=false has no effect any more", "spigot.yml: these changed settings have no effect yet: settings.restart-on-crash=false"} {
		if strings.Count(r.out, want) != 1 {
			t.Errorf("want %q once in %q", want, r.out)
		}
	}
	after := files(t, dir)
	if !strings.HasPrefix(after["server.properties"], before["server.properties"]) {
		t.Errorf("server.properties was rewritten: %q", after["server.properties"])
	}
	delete(after, "server.properties")
	delete(before, "server.properties")
	delete(after, "logs/latest.log")
	if !maps.Equal(after, before) {
		t.Errorf("the folder changed: %s, was %s", names(after), names(before))
	}
}

func TestInitSettings(t *testing.T) {
	dir := t.TempDir()
	if r := gopher(t, dir, "--initSettings"); r.code != 0 || strings.Contains(r.out, "EULA") {
		t.Errorf("got %+v", r)
	}
	if got := names(files(t, dir)); got != newFiles {
		t.Errorf("got the files %s", got)
	}
}

func TestMistakesStopBeforeAnythingIsWritten(t *testing.T) {
	dir := t.TempDir()
	for _, line := range []string{"--wrld lobby", "lobby", "--port none", "provision"} {
		if r := gopher(t, dir, line); r.code != 1 || r.out != "" || !strings.HasPrefix(r.problems, "gopher: ") {
			t.Errorf("%s: got %+v", line, r)
		}
	}
	if got := files(t, dir); len(got) != 0 {
		t.Errorf("got the files %s", names(got))
	}
}

func TestBrokenConfiguration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "spigot.yml"), []byte("a: b: c\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := gopher(t, dir, "")
	if r.code != 1 || !strings.Contains(r.out, "ERROR]: The server could not start: config: spigot.yml: ") {
		t.Errorf("got %+v", r)
	}
}

func TestVersionAndHelp(t *testing.T) {
	dir := t.TempDir()
	if r := gopher(t, dir, "version"); r.code != 0 || !strings.HasPrefix(r.out, "gopher ") || !strings.Contains(r.out, "Minecraft "+minecraft) {
		t.Errorf("got %+v", r)
	}
	if r := gopher(t, dir, "--help"); r.code != 0 || r.out != cli.Usage() {
		t.Errorf("got %+v", r)
	}
}

func TestIncompleteBuildSaysSo(t *testing.T) {
	var out bytes.Buffer
	output, err := log.Open("", &out, false)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := config.Load(config.Options{Dir: t.TempDir(), Version: minecraft, Log: output.Logger()})
	if err != nil {
		t.Fatal(err)
	}
	line := cli.Line{JVM: []string{"-Xmx512G"}, ExtraPlugins: []string{"a.jar"}}
	if err := serve(line, settings, output.Logger()); !errors.Is(err, errIncomplete) {
		t.Errorf("got %v", err)
	}
	output.Close()
	if !strings.Contains(out.String(), "-Xmx512G asks for a 512.0G plugin heap") {
		t.Errorf("no word about the heap: %s", out.String())
	}
}
