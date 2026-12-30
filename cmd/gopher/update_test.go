package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/update"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
)

// pretend makes this program a release, and lets it find others.
func pretend(t *testing.T, version string, source update.Source) {
	t.Helper()
	before, usual := buildinfo.Version, releases
	buildinfo.Version, releases = version, source
	t.Cleanup(func() { buildinfo.Version, releases = before, usual })
}

type answer func(*http.Request) (string, error)

func (a answer) RoundTrip(r *http.Request) (*http.Response, error) {
	text, err := a(r)
	if err != nil {
		return nil, err
	}
	w := httptest.NewRecorder()
	fmt.Fprint(w, text)
	return w.Result(), nil
}

func TestNoticeAboutNewReleases(t *testing.T) {
	allowed := &config.Config{Global: config.Global{LookForUpdates: true}}
	const news = `[{"tag_name":"v0.2.0","html_url":"https://example.org/v0.2.0"},{"tag_name":"v0.1.0"}]`
	for name, c := range map[string]struct {
		own      string
		settings *config.Config
		line     cli.Line
		answer   string
		asked    int32 // in two days
		told     int
	}{
		"newer":      {"v0.1.0", allowed, cli.Line{}, news, 3, 1},
		"the newest": {"v0.2.0", allowed, cli.Line{}, news, 3, 0},
		"no network": {"v0.1.0", allowed, cli.Line{}, "", 3, 0},
		"nonsense":   {"v0.1.0", allowed, cli.Line{}, "<html>", 3, 0},
		"own build":  {"dev", allowed, cli.Line{}, news, 0, 0},
		"offline":    {"v0.1.0", allowed, cli.Line{Offline: true}, news, 0, 0},
		"forbidden":  {"v0.1.0", &config.Config{}, cli.Line{}, news, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var asked atomic.Int32
				pretend(t, c.own, update.Source{Client: &http.Client{Transport: answer(func(r *http.Request) (string, error) {
					asked.Add(1)
					if r.URL.Host != "api.github.com" || r.URL.Path != "/repos/sirin-interact/Gopher/releases" || len(r.Header) != 1 {
						t.Errorf("asked %s with %v", r.URL, r.Header)
					}
					if c.answer == "" {
						return "", os.ErrDeadlineExceeded
					}
					return c.answer, nil
				})}})
				logger, lines := collect(t)
				s := &site{settings: c.settings, line: c.line, log: logger}
				ctx, cancel := context.WithTimeout(t.Context(), 2*lookEvery+time.Hour)
				defer cancel()
				s.lookForUpdates(ctx)
				if asked.Load() != c.asked {
					t.Errorf("asked %d times, want %d", asked.Load(), c.asked)
				}
				out := lines()
				if n := strings.Count(out, "Gopher v0.2.0 is out: https://example.org/v0.2.0"); n != c.told || n == 0 && out != "" || (s.newer() != "") != (n > 0) {
					t.Errorf("the log is %q, /version adds %q", out, s.newer())
				}
			})
		})
	}
}

func TestUpdateReplacesTheProgram(t *testing.T) {
	pretend(t, "v0.1.0", update.Source{Client: &http.Client{Transport: answer(func(r *http.Request) (string, error) {
		return `[{"tag_name":"v0.1.0"}]`, nil
	})}})
	path := filepath.Join(t.TempDir(), "gopher")
	var out strings.Builder
	if err := install(t.Context(), "", path, &out); err != nil || out.String() != "Gopher v0.1.0 is already installed\n" {
		t.Errorf("got %q, %v", &out, err)
	}
	releases = update.Source{Client: &http.Client{Transport: answer(func(r *http.Request) (string, error) {
		return `{"tag_name":"v0.2.0"}`, nil
	})}}
	if err := install(t.Context(), "v0.2.0", path, &out); err == nil || !strings.Contains(err.Error(), "v0.2.0 has no gopher-"+runtime.GOOS) {
		t.Errorf("got %v", err)
	}
}

func TestUpdateSaysWhatToDoBeforeTheRestart(t *testing.T) {
	const program, content = "https://example.org/program", "the new one"
	name := "gopher-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	pretend(t, "v0.1.0", update.Source{Client: &http.Client{Transport: answer(func(r *http.Request) (string, error) {
		switch r.URL.Path {
		case "/program":
			return content, nil
		case "/sums":
			return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), name), nil
		}
		return fmt.Sprintf(`[{"tag_name":"v0.2.0","assets":[{"name":%q,"browser_download_url":%q},{"name":"SHA256SUMS","browser_download_url":"https://example.org/sums"}]}]`, name, program), nil
	})}})
	path := filepath.Join(t.TempDir(), "gopher")
	if err := os.WriteFile(path, []byte("the old one"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := install(t.Context(), "", path, &out); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != content {
		t.Errorf("the program is %q, %v", got, err)
	}
	if !strings.Contains(out.String(), "gopher.old the one before (v0.1.0)") || !strings.Contains(out.String(), `Run "gopher provision"`) {
		t.Errorf("got %q", &out)
	}
}
