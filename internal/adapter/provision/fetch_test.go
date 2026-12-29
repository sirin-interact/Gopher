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
	"testing"
	"time"
)

func testFetcher() *fetcher {
	return &fetcher{client: http.DefaultClient, log: slog.New(slog.DiscardHandler), retryDelay: time.Millisecond, stallTimeout: time.Minute}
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
			err := testFetcher().download(t.Context(), server.URL, filepath.Join(t.TempDir(), "file"), digestOf(body))
			if ranges && (err != nil || calls != 10) {
				t.Errorf("%d calls, error %v", calls, err)
			}
			if !ranges && (err == nil || calls != maxAttempts) {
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

func TestStalledTransfersAreRepeated(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789abcdef"), 8192)
	for name, headers := range map[string]bool{"no answer": false, "no body": true} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls++; calls > 1 {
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
			if err := f.download(t.Context(), server.URL, filepath.Join(t.TempDir(), "file"), digestOf(body)); err != nil || calls < 2 {
				t.Errorf("%d calls, error %v", calls, err)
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
