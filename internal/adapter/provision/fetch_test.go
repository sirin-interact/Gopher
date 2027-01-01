package provision

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func testFetcher() *fetcher {
	return &fetcher{
		client: http.DefaultClient, log: slog.New(slog.DiscardHandler), retryDelay: time.Millisecond, stallTimeout: time.Minute, patience: time.Minute, places: newPlaces(""),
	}
}

func TestDownload(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 8192)
	half := len(body) / 2
	cut := func(w http.ResponseWriter, from, to int) {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)-from))
		if from > 0 {
			w.WriteHeader(http.StatusPartialContent)
		}
		_, _ = w.Write(body[from:to])
	}
	altered := bytes.Clone(body)
	altered[half] ^= 1
	tests := []struct {
		name    string
		answer  func(n int, w http.ResponseWriter, r *http.Request)
		ok      bool
		calls   int
		problem error
	}{
		{"complete", func(_ int, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }, true, 1, nil},
		{"resumed after a break", func(n int, w http.ResponseWriter, r *http.Request) {
			if n == 1 {
				cut(w, 0, half)
			} else if r.Header.Get("Range") == fmt.Sprintf("bytes=%d-", half) {
				cut(w, half, len(body))
			}
		}, true, 2, nil},
		{"restarted without ranges", func(n int, w http.ResponseWriter, _ *http.Request) {
			if n == 1 {
				cut(w, 0, half)
			} else {
				_, _ = w.Write(body)
			}
		}, true, 2, nil},
		{"busy at first", func(n int, w http.ResponseWriter, _ *http.Request) {
			if n < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
			} else {
				_, _ = w.Write(body)
			}
		}, true, 3, nil},
		{"broken once by a proxy", func(n int, w http.ResponseWriter, _ *http.Request) {
			if n == 1 {
				_, _ = w.Write(altered)
			} else {
				_, _ = w.Write(body)
			}
		}, true, 2, nil},
		{"missing", func(_ int, w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }, false, 1, statusError(http.StatusNotFound)},
		{"altered", func(_ int, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(altered) }, false, 2, errContent},
		{"truncated", func(_ int, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body[:half]) }, false, 2, errContent},
		{"too long", func(_ int, w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(append(bytes.Clone(altered), body...))
		}, false, 2, errContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.UserAgent() != userAgent {
					t.Errorf("user agent %q", r.UserAgent())
				}
				test.answer(calls, w, r)
			}))
			defer server.Close()
			path := filepath.Join(t.TempDir(), "file")
			err := testFetcher().download(t.Context(), server.URL, path, digestOf(body))
			if test.ok != (err == nil) || calls != test.calls || !errors.Is(err, test.problem) {
				t.Fatalf("%d calls, error %v", calls, err)
			}
			if got, readErr := os.ReadFile(path); test.ok && (readErr != nil || !bytes.Equal(got, body)) {
				t.Errorf("wrong content, %v", readErr)
			}
		})
	}
}

// TestDownloadOverABadLine breaks every transfer after a while, which must not matter as long as the file grows.
func TestDownloadOverABadLine(t *testing.T) {
	const piece = 3 << 19
	body := bytes.Repeat([]byte("0123456789abcdef"), 10*piece/16)
	for name, ranges := range map[string]bool{"with ranges": true, "without ranges": false} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				from := 0
				if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from); err == nil && ranges {
					w.Header().Set("Content-Length", fmt.Sprint(len(body)-from))
					w.WriteHeader(http.StatusPartialContent)
				} else {
					from = 0
					w.Header().Set("Content-Length", fmt.Sprint(len(body)))
				}
				_, _ = w.Write(body[from:min(from+piece, len(body))])
			}))
			defer server.Close()
			f := testFetcher()
			f.patience = 300 * time.Millisecond
			err := f.download(t.Context(), server.URL, filepath.Join(t.TempDir(), "file"), digestOf(body))
			if ranges && (err != nil || calls != 10) {
				t.Errorf("%d calls, error %v", calls, err)
			}
			if !ranges && (err == nil || calls < 3) {
				t.Errorf("%d calls without progress, error %v", calls, err)
			}
		})
	}
}

func TestMirrorsHelpOut(t *testing.T) {
	body := []byte("the content of a library")
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusOK} {
		var asked []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)
			if strings.HasPrefix(r.URL.Path, "/central/") && status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			_, _ = w.Write(body)
		}))
		mirrors[server.URL+"/central/"] = server.URL + "/mirror/"
		path := filepath.Join(t.TempDir(), "file")
		err := testFetcher().download(t.Context(), server.URL+"/central/a/b.jar", path, digestOf(body))
		delete(mirrors, server.URL+"/central/")
		server.Close()
		want := []string{"/central/a/b.jar", "/mirror/a/b.jar"}
		if status == http.StatusOK {
			want = want[:1]
		}
		if got, _ := os.ReadFile(path); err != nil || !bytes.Equal(got, body) || !slices.Equal(asked, want) {
			t.Errorf("after status %d: asked for %q, got %q, %v", status, asked, got, err)
		}
	}
}

// TestRefusalsAreRemembered: a hoster's network may be refused for hours, and then nobody has to ask for every file.
func TestRefusalsAreRemembered(t *testing.T) {
	var asked []string
	refuses := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/central/") && refuses {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = fmt.Fprint(w, r.URL.Path)
	}))
	defer server.Close()
	other := httptest.NewServer(server.Config.Handler)
	defer other.Close()
	mirrors[server.URL+"/central/"] = other.URL + "/mirror/"
	defer delete(mirrors, server.URL+"/central/")
	var log bytes.Buffer
	dir := t.TempDir()
	file := filepath.Join(dir, "cache", "places")
	begin := func() *fetcher {
		f := testFetcher()
		f.places, f.log = newPlaces(file), slog.New(slog.NewTextHandler(&log, nil))
		return f
	}
	f := begin()
	get := func(name string, want ...string) {
		t.Helper()
		asked = nil
		if err := f.download(t.Context(), server.URL+"/central/"+name, filepath.Join(dir, "file"), digestOf([]byte("/mirror/"+name))); err != nil {
			t.Error(err)
		}
		if !slices.Equal(asked, want) {
			t.Errorf("asked for %q, want %q", asked, want)
		}
	}
	get("a", "/central/a", "/mirror/a")
	get("b", "/mirror/b")
	f = begin()
	get("c", "/mirror/c")
	if n := strings.Count(log.String(), "level=WARN"); n != 1 || !strings.Contains(log.String(), "429") {
		t.Errorf("%d warnings: %s", n, &log)
	}
	if err := os.WriteFile(file, []byte(fmt.Sprintf("%s %d\nnonsense\n", strings.TrimPrefix(server.URL, "http://"), time.Now().Add(-time.Second).Unix())), 0o644); err != nil {
		t.Fatal(err)
	}
	f = begin()
	get("d", "/central/d", "/mirror/d")
	refuses = false
	if err := os.WriteFile(file, []byte(fmt.Sprintf("%s %d\n", strings.TrimPrefix(server.URL, "http://"), time.Now().Add(1000*time.Hour).Unix())), 0o644); err != nil {
		t.Fatal(err)
	}
	f = begin()
	asked = nil
	if err := f.download(t.Context(), server.URL+"/central/e", filepath.Join(dir, "file"), digestOf([]byte("/central/e"))); err != nil || !slices.Equal(asked, []string{"/central/e"}) {
		t.Errorf("after a wrong clock: asked for %q, %v", asked, err)
	}
}

func TestDownloadsObeyWhoAsksForPatience(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		begin, body := time.Now(), []byte("the content of a library")
		var asked []time.Duration
		f := testFetcher()
		f.patience, f.retryDelay = patience, time.Second
		f.client = &http.Client{Transport: answers(func(*http.Request) (int, string, []byte) {
			if asked = append(asked, time.Since(begin)); len(asked) == 1 {
				return http.StatusTooManyRequests, "90", nil
			}
			return http.StatusOK, "", body
		})}
		path := filepath.Join(t.TempDir(), "file")
		if err := f.download(t.Context(), "http://example.org/a", path, digestOf(body)); err != nil || !slices.Equal(asked, []time.Duration{0, 90 * time.Second}) {
			t.Errorf("asked after %v, %v", asked, err)
		}
		begin, asked = time.Now(), nil
		f.client = &http.Client{Transport: answers(func(*http.Request) (int, string, []byte) {
			asked = append(asked, time.Since(begin))
			return http.StatusTooManyRequests, begin.Add(time.Hour).UTC().Format(http.TimeFormat), nil
		})}
		err := f.download(t.Context(), "http://example.org/a", path, digestOf(body))
		if err == nil || !strings.Contains(err.Error(), "429") || len(asked) != 1 || time.Since(begin) > time.Second {
			t.Errorf("asked after %v, %v", asked, err)
		}
		if err := f.download(t.Context(), "http://example.org/b", path, digestOf(body)); err == nil || !strings.Contains(err.Error(), "come back at") || len(asked) != 1 {
			t.Errorf("asked after %v, %v", asked, err)
		}
	})
}

func TestDownloadsAreTriedForMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		begin, asked := time.Now(), 0
		var log bytes.Buffer
		f := testFetcher()
		f.patience, f.retryDelay, f.log = patience, time.Second, slog.New(slog.NewTextHandler(&log, nil))
		f.client = &http.Client{Transport: answers(func(*http.Request) (int, string, []byte) {
			asked++
			return http.StatusServiceUnavailable, "", nil
		})}
		err := f.download(t.Context(), "https://repo.maven.apache.org/maven2/a", filepath.Join(t.TempDir(), "file"), digest{size: 1})
		if took := time.Since(begin); err == nil || took < patience-longestDelay || took > patience || asked < 20 || asked > 60 {
			t.Errorf("asked %d times in %v, %v", asked, took, err)
		}
		if n := strings.Count(log.String(), "The next try is in"); n < 5 || n > 25 {
			t.Errorf("the log has %d lines: %s", n, &log)
		}
	})
}

type answers func(*http.Request) (status int, later string, body []byte)

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	status, later, body := a(r)
	w := httptest.NewRecorder()
	if later != "" {
		w.Header().Set("Retry-After", later)
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return w.Result(), nil
}

func TestStalledTransfersAreRepeated(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 8192)
	for name, headers := range map[string]bool{"no answer": false, "no body": true} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) > 1 {
					http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
					return
				}
				if headers {
					w.Header().Set("Content-Length", fmt.Sprint(len(body)))
					_, _ = w.Write(body[:len(body)/2])
					_ = http.NewResponseController(w).Flush()
				}
				<-r.Context().Done()
			}))
			defer server.Close()
			f := testFetcher()
			f.stallTimeout = time.Second
			if err := f.download(t.Context(), server.URL, filepath.Join(t.TempDir(), "file"), digestOf(body)); err != nil || calls.Load() < 2 {
				t.Errorf("%d calls, error %v", calls.Load(), err)
			}
		})
	}
}

func TestDownloadStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	if err := testFetcher().download(ctx, server.URL, filepath.Join(t.TempDir(), "file"), digest{size: 10}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestDocumentMustMatchItsHash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"a":1}`)) }))
	defer server.Close()
	var v map[string]int
	if err := testFetcher().document(t.Context(), server.URL, digest{sha1: sha1Of([]byte(`{"a":1}`))}, &v); err != nil || v["a"] != 1 {
		t.Errorf("%v %v", v, err)
	}
	if err := testFetcher().document(t.Context(), server.URL, digest{sha1: strings.Repeat("0", 40)}, &v); !errors.Is(err, errContent) {
		t.Errorf("got %v", err)
	}
}
