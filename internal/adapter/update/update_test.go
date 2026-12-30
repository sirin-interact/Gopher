package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"
)

func TestOrderOfVersions(t *testing.T) {
	ordered := []string{"v0.1.0-rc.1", "v0.1.0-rc.2", "v0.1.0-rc.10", "v0.1.0-rc.x", "v0.1.0", "v0.1.1", "v0.2.0", "v0.10.0", "v1.0.0-1", "v1.0.0"}
	mixed := slices.Clone(ordered)
	slices.Reverse(mixed)
	slices.SortFunc(mixed, compare)
	if !slices.Equal(mixed, ordered) {
		t.Errorf("got %v", mixed)
	}
	if Newer("v0.1.0", "v0.1.0") {
		t.Error("a version is newer than itself")
	}
	for _, name := range []string{"dev", "dev-1234567", "0.1.0", "v1.2", "v1.2.x", "v1.2.-3", "network-clean", ""} {
		if Known(name) {
			t.Errorf("%q counts as a release", name)
		}
	}
}

// github serves releases and their files.
type github struct {
	*httptest.Server
	releases []Release
	files    map[string]string
	asked    []string
}

func newGitHub(t *testing.T, versions ...string) *github {
	g := &github{files: map[string]string{}}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.asked = append(g.asked, r.URL.Path)
		if agent := r.Header.Get("User-Agent"); agent != "gopher-server" {
			t.Errorf("the server calls itself %q", agent)
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/releases/tags/"); ok {
			for _, found := range g.releases {
				if found.Version == name {
					_ = json.NewEncoder(w).Encode(found)
					return
				}
			}
		} else if r.URL.Path == "/releases" {
			_ = json.NewEncoder(w).Encode(g.releases)
			return
		} else if content, ok := g.files[r.URL.Path]; ok {
			_, _ = fmt.Fprint(w, content)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(g.Close)
	for _, v := range versions {
		r := Release{Version: v, Page: "page of " + v}
		sums := ""
		for _, name := range []string{"gopher-linux-amd64", "gopher-linux-arm64", "gopher-windows-amd64.exe", "gopher-darwin-arm64", "gopher-darwin-amd64"} {
			content := name + " " + v
			sums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), name)
			g.files["/"+v+"/"+name] = content
			r.Assets = append(r.Assets, asset{name, g.URL + "/" + v + "/" + name})
		}
		g.files["/"+v+"/"+sumsFile] = sums
		r.Assets = append(r.Assets, asset{sumsFile, g.URL + "/" + v + "/" + sumsFile})
		g.releases = append(g.releases, r)
	}
	return g
}

func (g *github) source() Source { return Source{API: g.URL} }

func TestNewest(t *testing.T) {
	g := newGitHub(t, "v0.1.1", "v0.3.0-rc.1", "v0.2.0", "nightly", "v0.9.0")
	g.releases[4].Draft = true
	for running, want := range map[string]string{"v0.1.0": "v0.2.0", "v0.2.0": "v0.2.0", "v0.2.0-rc.1": "v0.3.0-rc.1", "dev": "v0.2.0"} {
		if r, err := g.source().Newest(t.Context(), running); err != nil || r.Version != want || r.Page != "page of "+want {
			t.Errorf("%s: got %+v, %v", running, r, err)
		}
	}
	g.releases = nil
	if _, err := g.source().Newest(t.Context(), "v0.1.0"); err == nil {
		t.Error("found a release where none is")
	}
}

func TestInstall(t *testing.T) {
	g := newGitHub(t, "v0.1.0", "v0.2.0")
	path := filepath.Join(t.TempDir(), "gopher.exe")
	if err := os.WriteFile(path, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := func(path string) string {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
		}
		return string(text)
	}
	var before string
	for _, name := range []string{"v0.2.0", "0.1.0"} {
		before = content(path)
		r, err := g.source().Named(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		old, err := g.source().Install(t.Context(), r, path)
		if err != nil || old != path+".old" || content(old) != before {
			t.Errorf("%s: %s, %v", name, old, err)
		}
		if got := content(path); !strings.HasPrefix(got, "gopher-"+runtime.GOOS+"-"+runtime.GOARCH) || !strings.HasSuffix(got, " "+r.Version) {
			t.Errorf("%s: got the program %q", name, got)
		}
		if about, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && about.Mode().Perm() != 0o755 {
			t.Errorf("%v, %v", about.Mode(), err)
		}
	}
	before = content(path)
	if err := errors.Join(os.Remove(path+".old"), os.MkdirAll(filepath.Join(path+".old", "busy"), 0o755)); err != nil {
		t.Fatal(err)
	}
	if old, err := g.source().Install(t.Context(), g.releases[1], path); err != nil || old == path+".old" || content(old) != before {
		t.Errorf("while the last one is busy: %s, %v", old, err)
	}
	if err := os.RemoveAll(path + ".old"); err != nil {
		t.Fatal(err)
	}
	if old, err := g.source().Install(t.Context(), g.releases[0], path); err != nil || old != path+".old" {
		t.Errorf("when it no longer is: %s, %v", old, err)
	}
	before = content(path)
	killed := filepath.Join(filepath.Dir(path), unfinished+"1")
	if err := errors.Join(os.WriteFile(killed, []byte("half"), 0o600), os.Chtimes(killed, time.Now(), time.Now().Add(-2*time.Hour))); err != nil {
		t.Fatal(err)
	}
	for file := range g.files {
		if !strings.HasSuffix(file, sumsFile) {
			g.files[file] = "torn"
		}
	}
	if _, err := g.source().Install(t.Context(), g.releases[0], path); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("got %v", err)
	}
	if _, err := g.source().Named(t.Context(), "v7.0.0"); err == nil || !strings.Contains(err.Error(), "no release v7.0.0") {
		t.Errorf("got %v", err)
	}
	if left, err := os.ReadDir(filepath.Dir(path)); err != nil || len(left) != 2 || content(path) != before {
		t.Errorf("%d files, %v", len(left), err)
	}
}

// TestStalledDownload: a connection that delivers nothing any more must not keep the command waiting for good.
func TestStalledDownload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body, writer := io.Pipe()
		s := Source{Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			context.AfterFunc(r.Context(), func() { _ = writer.CloseWithError(r.Context().Err()) })
			return &http.Response{StatusCode: http.StatusOK, Body: body, Request: r}, nil
		})}}
		go func() {
			for range 5 {
				time.Sleep(patience / 2)
				_, _ = writer.Write([]byte("slow"))
			}
		}()
		begun := time.Now()
		var got bytes.Buffer
		err := s.get(t.Context(), "http://example.org", &got, maxProgram)
		if took := time.Since(begun); err == nil || !strings.Contains(err.Error(), "nothing has come") || took != 5*patience/2+patience || got.Len() != 20 {
			t.Errorf("%v after %v with %d bytes", err, took, got.Len())
		}
	})
}

func TestBrokenDownload(t *testing.T) {
	g := newGitHub(t, "v0.2.0")
	broken := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		response, err := http.DefaultTransport.RoundTrip(r)
		if err == nil && !strings.HasSuffix(r.URL.Path, sumsFile) {
			response.Body = io.NopCloser(io.MultiReader(io.LimitReader(response.Body, 4), iotest.ErrReader(io.ErrUnexpectedEOF)))
		}
		return response, err
	})}
	path := filepath.Join(t.TempDir(), "gopher.exe")
	if err := os.WriteFile(path, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (Source{API: g.URL, Client: broken}).Install(t.Context(), g.releases[0], path); err == nil || !strings.Contains(err.Error(), "nothing has changed") {
		t.Errorf("got %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "mine" {
		t.Errorf("the program is %q, %v", got, err)
	}
}

// TestUpdateLeavesAProgram: whenever the power fails, there has to be one.
func TestUpdateLeavesAProgram(t *testing.T) {
	for name, links := range map[string]bool{"with second names": true, "without them": false} {
		t.Run(name, func(t *testing.T) {
			dir, steps := t.TempDir(), 0
			path, next := filepath.Join(dir, "gopher.exe"), filepath.Join(dir, "next")
			look := func() {
				if got, err := os.ReadFile(path); err != nil || string(got) != "old" && string(got) != "new" {
					t.Errorf("after %d steps the program is %q, %v", steps, got, err)
				}
				steps++
			}
			link = func(from, to string) error {
				look()
				defer look()
				if !links {
					return errors.ErrUnsupported
				}
				return os.Link(from, to)
			}
			rename = func(from, to string) error {
				look()
				defer look()
				return os.Rename(from, to)
			}
			t.Cleanup(func() { link, rename = os.Link, os.Rename })
			if err := errors.Join(os.WriteFile(path, []byte("old"), 0o755), os.WriteFile(next, []byte("new"), 0o755), os.WriteFile(path+".old", []byte("older"), 0o755)); err != nil {
				t.Fatal(err)
			}
			old, err := swap(next, path)
			if err != nil {
				t.Fatal(err)
			}
			if was, err := os.ReadFile(old); err != nil || string(was) != "old" || old != path+".old" || steps < 4 {
				t.Errorf("after %d steps %s is %q, %v", steps, old, was, err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
				t.Errorf("the program is %q, %v", got, err)
			}
		})
	}
}

const killedUpdate = "GOPHER_TEST_KILLED_UPDATE"

func TestUpdateThatIsKilled(t *testing.T) {
	contents := []string{strings.Repeat("one", 1<<16), strings.Repeat("two", 1<<16)}
	if dir := os.Getenv(killedUpdate); dir != "" {
		for i := 0; ; i++ {
			next := filepath.Join(dir, unfinished+"1")
			if err := os.WriteFile(next, []byte(contents[i%2]), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := swap(next, filepath.Join(dir, "gopher.exe")); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "gopher.exe")
	if err := os.WriteFile(path, []byte(contents[1]), 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		c := exec.Command(self, "-test.run=^TestUpdateThatIsKilled$")
		c.Env = append(os.Environ(), killedUpdate+"="+dir)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Duration(50+37*i) * time.Millisecond)
		if err := c.Process.Kill(); err != nil {
			t.Error("it ended by itself: ", err)
		}
		_ = c.Wait()
		if got, err := os.ReadFile(path); err != nil || !slices.Contains(contents, string(got)) {
			t.Fatalf("the program has %d bytes, %v", len(got), err)
		}
	}
}

// TestUpdateOfARunningProgram: this is what "gopher update" does to the server next to it, and to itself.
func TestUpdateOfARunningProgram(t *testing.T) {
	if os.Getenv(killedUpdate) != "" {
		time.Sleep(time.Minute)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "gopher.exe")
	if err := duplicate(self, path); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(path, "-test.run=^TestUpdateOfARunningProgram$")
	c.Env = append(os.Environ(), killedUpdate+"=running")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	defer c.Process.Kill()
	for i, want := range []string{".old", ".old2", ".old2"} {
		if runtime.GOOS != "windows" {
			want = ".old"
		}
		next, content := filepath.Join(dir, "next"), strconv.Itoa(i)
		if err := os.WriteFile(next, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		if old, err := swap(next, path); err != nil || old != path+want {
			t.Fatalf("the old program is %s, %v", old, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Errorf("the program is %q, %v", got, err)
		}
	}
}

// TestUpdateBesideAScanner has something hold the new program for a moment.
func TestUpdateBesideAScanner(t *testing.T) {
	defer func() { rename = os.Rename }()
	for refusals, works := range map[int]bool{0: true, 3: true, 1000: false} {
		dir := t.TempDir()
		path, next := filepath.Join(dir, "gopher"), filepath.Join(dir, "next")
		for name, content := range map[string]string{path: "old", next: "new"} {
			if err := os.WriteFile(name, []byte(content), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		left := refusals
		rename = func(from, to string) error {
			if left--; left >= 0 {
				return os.ErrPermission
			}
			return os.Rename(from, to)
		}
		_, err := swap(next, path)
		want := "old"
		if works {
			want = "new"
		}
		if got, _ := os.ReadFile(path); (err == nil) != works || string(got) != want {
			t.Errorf("after %d refusals the program is %q, %v", refusals, got, err)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
