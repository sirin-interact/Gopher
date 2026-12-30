// Package update looks for newer releases of Gopher and replaces the program by one of them.
package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	usualAPI    = "https://api.github.com/repos/sirin-interact/Gopher"
	userAgent   = "gopher-server" // tells nothing about the server
	sumsFile    = "SHA256SUMS"
	maxDocument = 4 << 20
	maxProgram  = 512 << 20
	patience    = 30 * time.Second // until something comes
	unfinished  = ".gopher-update-"
)

// Release is one that people can download.
type Release struct {
	Version string  `json:"tag_name"`
	Page    string  `json:"html_url"`
	Draft   bool    `json:"draft"`
	Assets  []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Source is where the releases are. The zero value is that of Gopher.
type Source struct {
	API    string
	Client *http.Client
}

// Newest returns the newest release that suits those who run a version. Only they get versions for testing who have one.
func (s Source) Newest(ctx context.Context, running string) (Release, error) {
	var all []Release
	if err := s.ask(ctx, "/releases?per_page=30", &all); err != nil {
		return Release{}, err
	}
	own, _ := parse(running)
	all = slices.DeleteFunc(all, func(r Release) bool {
		v, ok := parse(r.Version)
		return !ok || r.Draft || v.testing != nil && own.testing == nil
	})
	if len(all) == 0 {
		return Release{}, errors.New("there is no release of Gopher yet")
	}
	return slices.MaxFunc(all, func(a, b Release) int { return compare(a.Version, b.Version) }), nil
}

// Named returns the release of a version.
func (s Source) Named(ctx context.Context, name string) (r Release, err error) {
	if name[0] >= '0' && name[0] <= '9' {
		name = "v" + name
	}
	err = s.ask(ctx, "/releases/tags/"+url.PathEscape(name), &r)
	if status := statusError(0); errors.As(err, &status) && status == http.StatusNotFound {
		err = fmt.Errorf("there is no release %s of Gopher", name)
	}
	return r, err
}

func (s Source) ask(ctx context.Context, path string, v any) error {
	api := s.API
	if api == "" {
		api = usualAPI
	}
	text, err := s.document(ctx, api+path)
	if err != nil {
		return err
	}
	return json.Unmarshal(text, v)
}

func (s Source) document(ctx context.Context, address string) ([]byte, error) {
	var text bytes.Buffer
	err := s.get(ctx, address, &text, maxDocument)
	return text.Bytes(), err
}

type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("server answered %d %s", int(e), http.StatusText(int(e)))
}

var errStalled = fmt.Errorf("nothing has come for %v", patience)

// lively is a body that somebody waits for only as long as something comes.
type lively struct {
	io.Reader
	slow *time.Timer
}

func (l lively) Read(b []byte) (int, error) {
	n, err := l.Reader.Read(b)
	l.slow.Reset(patience)
	return n, err
}

func (s Source) get(ctx context.Context, address string, to io.Writer, most int64) (err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", userAgent)
	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
	slow := time.AfterFunc(patience, func() { cancel(errStalled) })
	defer slow.Stop()
	defer func() {
		if err != nil && errors.Is(context.Cause(ctx), errStalled) {
			err = fmt.Errorf("%s: %w", address, errStalled)
		}
	}()
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %w", address, statusError(response.StatusCode))
	}
	n, err := io.Copy(to, io.LimitReader(lively{response.Body, slow}, most+1))
	if err == nil && n > most {
		err = fmt.Errorf("%s is larger than %d MiB", address, most>>20)
	}
	return err
}

// Install replaces the program at path by that of the release and returns where the old one is now.
// A server that runs goes on with the old one until it is started again.
func (s Source) Install(ctx context.Context, r Release, path string) (old string, err error) {
	name := "gopher-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	address := func(name string) (string, error) {
		i := slices.IndexFunc(r.Assets, func(a asset) bool { return a.Name == name })
		if i < 0 {
			return "", fmt.Errorf("%s has no %s", r.Version, name)
		}
		return r.Assets[i].URL, nil
	}
	program, err := address(name)
	if err != nil {
		return "", err
	}
	list, err := address(sumsFile)
	if err != nil {
		return "", err
	}
	sums, err := s.document(ctx, list)
	if err != nil {
		return "", err
	}
	want, err := sumOf(sums, name)
	if err != nil {
		return "", err
	}
	// Next to the program, so that it can be renamed, and with the rights of the old one.
	about, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	removeUnfinished(filepath.Dir(path))
	f, err := os.CreateTemp(filepath.Dir(path), unfinished+"*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name()) // fails once it has its new name
	sum := sha256.New()
	if err = s.get(ctx, program, io.MultiWriter(f, sum), maxProgram); errors.Is(err, io.ErrUnexpectedEOF) {
		err = errors.New("the connection broke during the download, so nothing has changed. Try again")
	}
	if err == nil {
		if got := hex.EncodeToString(sum.Sum(nil)); got != want {
			err = fmt.Errorf("the download is damaged: its sha256 is %s instead of %s", got, want)
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if err := os.Chmod(f.Name(), about.Mode().Perm()|0o100); err != nil {
		return "", err
	}
	return swap(f.Name(), path)
}

var link, rename = os.Link, os.Rename

// swap puts the program at next in the place of the one at path, and returns where the old one is now.
// A complete program is at path at any moment, so that a power cut leaves one of them.
func swap(next, path string) (old string, err error) {
	old, copied, err := keep(path)
	if err != nil {
		return "", err
	}
	if err = patiently(func() error { return rename(next, path) }); err != nil && copied && rename(path, old) == nil { // Windows replaces no program that runs, unless it has a second name
		if err = rename(next, path); err != nil {
			err = errors.Join(err, rename(old, path))
		}
	}
	if err != nil {
		return "", err
	}
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync() // Windows does not need it and refuses
		_ = dir.Close()
	}
	return old, nil
}

// removeUnfinished deletes what is left of updates that were killed.
func removeUnfinished(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, unfinished+"*"))
	for _, name := range files {
		if about, err := os.Stat(name); err == nil && time.Since(about.ModTime()) > time.Hour { // the others may be at work
			_ = os.Remove(name)
		}
	}
}

// patiently repeats what fails on Windows while a virus scanner looks at a new file.
func patiently(work func() error) error {
	for wait := 10 * time.Millisecond; ; wait *= 2 {
		err := work()
		if err == nil || runtime.GOOS != "windows" || wait > time.Second {
			return err
		}
		time.Sleep(wait)
	}
}

// keep gives the program a second name, or copies it where the disk knows no second names. Windows does not give the name of one that still runs
// to another, as after a restart in the same window.
func keep(path string) (old string, copied bool, err error) {
	names := []string{path + ".old", path + ".old2", path + ".old3"}
	for _, name := range names {
		_ = os.Remove(name)
	}
	for _, name := range names {
		if link(path, name) == nil {
			return name, false, nil
		}
	}
	for _, name := range names {
		if err = duplicate(path, name); err == nil {
			return name, true, nil
		}
	}
	return "", false, err
}

func duplicate(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	about, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, about.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		_ = os.Remove(to)
	}
	return err
}

func sumOf(sums []byte, name string) (string, error) {
	for line := range strings.Lines(string(sums)) {
		if words := strings.Fields(line); len(words) == 2 && words[1] == name && len(words[0]) == 2*sha256.Size {
			return words[0], nil
		}
	}
	return "", fmt.Errorf("%s has no line for %s", sumsFile, name)
}

type version struct {
	numbers [3]int
	testing []string // what follows the hyphen, nil for a final version
}

// parse knows versions such as v1.2.3 and v1.2.3-rc.1. What else a program calls itself is not a release.
func parse(name string) (v version, ok bool) {
	name, ok = strings.CutPrefix(name, "v")
	name, testing, found := strings.Cut(name, "-")
	if found {
		v.testing = strings.Split(testing, ".")
	}
	parts := strings.Split(name, ".")
	if !ok || len(parts) != len(v.numbers) {
		return version{}, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil {
			return version{}, false
		}
		v.numbers[i] = int(n)
	}
	return v, true
}

// Known reports whether a version is one that can be compared with releases.
func Known(name string) bool {
	_, ok := parse(name)
	return ok
}

// Newer reports whether a comes after b. Both have to be known.
func Newer(a, b string) bool { return compare(a, b) > 0 }

// compare follows Semantic Versioning.
func compare(a, b string) int {
	x, _ := parse(a)
	y, _ := parse(b)
	if c := slices.Compare(x.numbers[:], y.numbers[:]); c != 0 {
		return c
	}
	switch {
	case x.testing == nil && y.testing == nil:
		return 0
	case x.testing == nil:
		return 1
	case y.testing == nil:
		return -1
	}
	return slices.CompareFunc(x.testing, y.testing, func(a, b string) int {
		n, errA := strconv.Atoi(a)
		m, errB := strconv.Atoi(b)
		switch {
		case errA == nil && errB == nil:
			return n - m
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		}
		return strings.Compare(a, b)
	})
}
