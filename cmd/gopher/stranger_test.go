package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestStranger: a plugin that links to nothing but the API finds by name what a Paper server has around it.
func TestStranger(t *testing.T) { eachVersion(t, testStranger) }

func testStranger(t *testing.T, k *kit) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := strangerJar(t)
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "difficulty=peaceful\n", jar))
	wanted := []string{"paper=true", "official=true", "registries=true", "meta=true true Component", "head=profile", "type=COW ANIMAL", "limits=false", "permission=none", "ansi=true", "asm=true", "help=true short/long", "commands=taken", "folders=plugins/Stranger plugins . true"}
	if !strings.HasPrefix(k.version, "26.4") { // Paper has another one since then
		wanted = append(wanted, "configurate=true")
	}
	for _, line := range wanted {
		if !strings.Contains(r.output(), "CHECK "+line+"\n") {
			t.Errorf("the plugin did not say %s", line)
		}
	}
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.command("fill 0 199 0 15 199 15 minecraft:stone")
	r.command("minecraft:tp Alice 8 200 8")
	alice.until("the ground", func() bool { return alice.feet() == geom.BlockPos{X: 8, Y: 200, Z: 8} })
	alice.runs("stranger")
	r.says("CHECK waits=false")
	r.says("CHECK attribute=3.0 true")
	r.says("CHECK creature=true HostMob Cow")
	r.says("CHECK hurt=true 6.0")
	r.says("CHECK fight=4.0 generic true false 2 9.0 0")
	r.says("CHECK item=STONE 10")
	r.says("CHECK features=true")
	r.says("CHECK lookup=Cow true")
	r.says("CHECK save=done")
	r.says("CHECK back=COW true false")
	alice.runs("deep")
	r.says("CHECK deep=Alice")
	alice.seesCount("minecraft:cow", 1)
	r.command("stop")
	r.wantEnd(exitOK)
}

func strangerJar(t *testing.T) string {
	t.Helper()
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "stranger.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that looks around is not built")
	}
	return jar
}

// TestSilentLibraries: the server starts although the place with the libraries of a plugin answers nothing at first.
func TestSilentLibraries(t *testing.T) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	k := *endToEnd(t, newest())
	var empty bytes.Buffer
	if err := zip.NewWriter(&empty).Close(); err != nil {
		t.Fatal(err)
	}
	content := map[string][]byte{
		".pom": []byte("<project><modelVersion>4.0.0</modelVersion><groupId>x</groupId><artifactId>y</artifactId><version>1</version></project>"),
		".jar": empty.Bytes(),
	}
	var mu sync.Mutex
	asked := map[string]int{}
	place := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, isSum := strings.CutSuffix(r.URL.Path, ".sha1")
		file := content[path.Ext(name)]
		if file == nil {
			http.NotFound(w, r)
			return
		}
		if isSum {
			sum := sha1.Sum(file)
			_, _ = w.Write([]byte(hex.EncodeToString(sum[:])))
			return
		}
		mu.Lock()
		asked[name]++
		first := asked[name] == 1
		mu.Unlock()
		if first {
			<-r.Context().Done()
			return
		}
		_, _ = w.Write(file)
	}))
	defer place.Close()
	jar := filepath.Join(t.TempDir(), "stranger.jar")
	needing(t, strangerJar(t), jar, "x:y:1")
	k.args = append([]string{"-Dorg.bukkit.plugin.java.LibraryLoader.centralURL=" + place.URL + "/", "-Dgopher.libraries.silence=1000"}, hostOptions...)
	r := k.start(t, k.pluginFolder(t, "", jar))
	for _, line := range []string{"The libraries of Stranger cannot be fetched at the moment", "CHECK paper=true"} {
		if !strings.Contains(r.output(), line) {
			t.Errorf("the server did not say %s", line)
		}
	}
	r.command("stop")
	r.wantEnd(exitOK)
}

// needing copies the plugin that looks around and lets it ask for a library.
func needing(t *testing.T, from, to, library string) {
	t.Helper()
	in, err := zip.OpenReader(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var copied bytes.Buffer
	out := zip.NewWriter(&copied)
	for _, f := range in.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Name != "plugin.yml" {
			if err := out.Copy(f); err != nil {
				t.Fatal(err)
			}
			continue
		}
		w, err := out.Create(f.Name)
		if err == nil {
			_, err = w.Write([]byte("name: Stranger\nversion: '1'\nmain: stranger.StrangerPlugin\napi-version: '1.21'\nlibraries: ['" + library + "']\n"))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, copied.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
