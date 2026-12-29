package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	userAgent       = "gopher-server"
	maxAttempts     = 4
	maxMismatches   = 2
	stallTimeout    = 30 * time.Second
	progressEvery   = 5 * time.Second
	minProgress     = 1 << 20
	maxDocumentSize = 32 << 20
)

var errStalled = errors.New("the transfer stalled")

type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("server answered %d %s", int(e), http.StatusText(int(e)))
}

func (e statusError) temporary() bool {
	return e >= 500 || e == http.StatusRequestTimeout || e == http.StatusTooManyRequests
}

type fetcher struct {
	client       *http.Client
	log          *slog.Logger
	retryDelay   time.Duration
	stallTimeout time.Duration
}

// mirrors have the same files as the place that people know. Maven Central turns away networks that ask for much, such as those of hosters.
var mirrors = map[string]string{"https://repo.maven.apache.org/maven2/": "https://maven-central.storage-download.googleapis.com/maven2/"}

// sources returns all addresses of a file.
func sources(url string) []string {
	all := []string{url}
	for place, mirror := range mirrors {
		if rest, ok := strings.CutPrefix(url, place); ok {
			all = append(all, mirror+rest)
		}
	}
	return all
}

// retry repeats work after errors that may pass and counts anew when work got further than before.
// Wrong content gets one more try, because proxies do break files. Every address in urls has its turn, whatever the others answer.
func (f *fetcher) retry(ctx context.Context, urls []string, work func(url string) (further bool, err error)) error {
	delay, mismatches := f.retryDelay, 0
	for attempt, turn := 1, 0; ; attempt, turn = attempt+1, turn+1 {
		url := urls[turn%len(urls)]
		further, err := work(url)
		if err == nil {
			return nil
		}
		if further {
			delay, attempt = f.retryDelay, 1
		}
		if errors.Is(err, errContent) {
			mismatches++
		}
		var status statusError
		final := errors.As(err, &status) && !status.temporary() || mismatches >= maxMismatches || attempt >= maxAttempts
		if final && turn+1 >= len(urls) || ctx.Err() != nil {
			return fmt.Errorf("download %s: %w", url, err)
		}
		f.log.Warn("Download interrupted, trying again", "url", url, "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("download %s: %w", url, ctx.Err())
		case <-time.After(delay):
		}
		delay *= 2
	}
}

// download stores url at path and accepts it only with the pinned content. A broken transfer is resumed.
func (f *fetcher) download(ctx context.Context, url, path string, want digest) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	longest := int64(0)
	return f.retry(ctx, sources(url), func(url string) (further bool, err error) {
		have, err := out.Seek(0, io.SeekEnd)
		if err != nil {
			return false, err
		}
		if have < want.size {
			if err := f.receive(ctx, url, out, have, want.size); err != nil {
				end, seekErr := out.Seek(0, io.SeekEnd)
				if further = seekErr == nil && end >= longest+minProgress; further {
					longest = end
				}
				return further, err
			}
		}
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return false, err
		}
		if err := want.check(out); err != nil {
			return false, errors.Join(err, out.Truncate(0))
		}
		return false, out.Sync()
	})
}

// receive appends to out, or starts over when the server does not know ranges.
func (f *fetcher) receive(ctx context.Context, url string, out *os.File, have, size int64) error {
	return f.get(ctx, url, have, func(body io.Reader, resumed bool) error {
		if !resumed {
			if err := out.Truncate(0); err != nil {
				return err
			}
			if _, err := out.Seek(0, io.SeekStart); err != nil {
				return err
			}
			have = 0
		}
		progress := &progressReader{r: body, log: f.log, done: have, size: size, next: time.Now().Add(progressEvery)}
		_, err := io.Copy(out, io.LimitReader(progress, size-have))
		return err
	})
}

func (f *fetcher) document(ctx context.Context, url string, want digest, v any) error {
	return f.retry(ctx, []string{url}, func(url string) (bool, error) {
		var text []byte
		err := f.get(ctx, url, 0, func(body io.Reader, _ bool) (err error) {
			text, err = io.ReadAll(io.LimitReader(body, maxDocumentSize))
			return err
		})
		if err != nil {
			return false, err
		}
		if err := want.check(bytes.NewReader(text)); err != nil {
			return false, err
		}
		return false, json.Unmarshal(text, v)
	})
}

// get gives up when nothing arrives for the stall timeout, headers included.
func (f *fetcher) get(ctx context.Context, url string, offset int64, use func(body io.Reader, resumed bool) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stall := time.AfterFunc(f.stallTimeout, func() { cancel(errStalled) })
	defer stall.Stop()
	err := f.exchange(ctx, url, offset, func(response *http.Response) error {
		return use(&watchedReader{response.Body, stall, f.stallTimeout}, response.StatusCode == http.StatusPartialContent)
	})
	if err != nil && errors.Is(context.Cause(ctx), errStalled) {
		return errStalled
	}
	return err
}

func (f *fetcher) exchange(ctx context.Context, url string, offset int64, use func(*http.Response) error) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", userAgent)
	if offset > 0 {
		request.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	response, err := f.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		return statusError(response.StatusCode)
	}
	return use(response)
}

type watchedReader struct {
	r       io.Reader
	stall   *time.Timer
	timeout time.Duration
}

func (w *watchedReader) Read(b []byte) (int, error) {
	n, err := w.r.Read(b)
	w.stall.Reset(w.timeout)
	return n, err
}

type progressReader struct {
	r          io.Reader
	log        *slog.Logger
	done, size int64
	next       time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if now := time.Now(); now.After(p.next) {
		p.log.Info(fmt.Sprintf("Downloaded %d of %d MB", p.done>>20, p.size>>20))
		p.next = now.Add(progressEvery)
	}
	return n, err
}
