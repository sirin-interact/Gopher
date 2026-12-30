package provision

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	userAgent       = "gopher-server"
	maxMismatches   = 2
	patience        = 5 * time.Minute // while no source has a file
	longestDelay    = 30 * time.Second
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

// busyError is an answer that says when to come back.
type busyError struct {
	error
	after time.Duration
}

func (e busyError) Error() string {
	return fmt.Sprintf("%v and asks to come back in %v", e.error, e.after)
}
func (e busyError) Unwrap() error { return e.error }

// retryAfter reads the header of this name, which has seconds or a date.
func retryAfter(text string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(text, 10, 32); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(text); err == nil {
		return at.Sub(now)
	}
	return 0
}

type fetcher struct {
	client       *http.Client
	log          *slog.Logger
	retryDelay   time.Duration
	stallTimeout time.Duration
	patience     time.Duration
	places       *places
}

// mirrors have the same files as the place that people know. Maven Central turns away networks that ask for much, such as those of hosters.
var mirrors = map[string]string{"https://repo.maven.apache.org/maven2/": "https://maven-central.storage-download.googleapis.com/maven2/"}

// source is one address of a file.
type source struct {
	url, host  string
	next       time.Time // when it may be asked again
	delay      time.Duration
	mismatches int
	over       bool // it will never have the file
}

// sources returns all addresses of a file, first those that have not refused anything lately.
func (f *fetcher) sources(address string) []*source {
	all := []string{address}
	for place, mirror := range mirrors {
		if rest, ok := strings.CutPrefix(address, place); ok {
			all = append(all, mirror+rest)
		}
	}
	list := make([]*source, len(all))
	for i, address := range all {
		list[i] = &source{url: address, delay: f.retryDelay}
		if u, err := url.Parse(address); err == nil {
			list[i].host = u.Host
		}
	}
	slices.SortStableFunc(list, func(a, b *source) int { return cmp.Compare(f.places.rank(a.host), f.places.rank(b.host)) })
	return list
}

// retry has work ask one source after the other. Errors that may pass are tried again until the patience is at an end, which begins anew when work
// got further than before. Wrong content gets one more try, because proxies do break files.
func (f *fetcher) retry(ctx context.Context, list []*source, work func(url string) (further bool, err error)) error {
	var end time.Time // of the patience
	var last error
	for {
		s, at := f.next(list)
		if s == nil {
			return last
		}
		if wait := time.Until(at); wait > 0 {
			if end.IsZero() {
				last, end = fmt.Errorf("download %s: the server asks to come back at %s", s.url, at.Format(time.TimeOnly)), time.Now().Add(f.patience)
			}
			if at.After(end) {
				return last
			}
			f.places.complain(f.log, last, wait, time.Until(end))
			select {
			case <-ctx.Done():
				return fmt.Errorf("download %s: %w", s.url, ctx.Err())
			case <-time.After(wait):
			}
		}
		further, err := work(s.url)
		if err == nil {
			return nil
		}
		last = fmt.Errorf("download %s: %w", s.url, err)
		if ctx.Err() != nil {
			return last
		}
		if now := time.Now(); further || end.IsZero() {
			end = now.Add(f.patience)
		}
		if further {
			s.delay = f.retryDelay
		}
		f.judge(s, err, len(list) > 1)
		if !s.over {
			f.log.Debug("Download interrupted, trying again", "url", s.url, "error", err)
		}
	}
}

// next returns the source to ask, and when that may be.
func (f *fetcher) next(list []*source) (best *source, at time.Time) {
	now := time.Now()
	for _, s := range list {
		if s.over {
			continue
		}
		when := s.next
		if w := f.places.closed(s.host); w.After(when) {
			when = w
		}
		if when.Before(now) {
			when = now
		}
		if best == nil || when.Before(at) {
			best, at = s, when
		}
	}
	return best, at
}

// judge decides what an error means for a source.
func (f *fetcher) judge(s *source, err error, others bool) {
	var status statusError
	var busy busyError
	answered := errors.As(err, &status)
	errors.As(err, &busy)
	switch {
	case answered && !status.temporary():
		s.over = true
	case errors.Is(err, errContent):
		s.mismatches++
		s.over = s.mismatches >= maxMismatches
	}
	refuses := answered && (status == http.StatusForbidden || status == http.StatusTooManyRequests)
	if refuses || !answered && !errors.Is(err, errContent) || answered && status.temporary() {
		f.places.avoid(f.log, s.host, refuses, busy.after, others, err)
	}
	s.next = time.Now().Add(s.delay)
	s.delay = min(2*s.delay, longestDelay)
}

// download stores url at path and accepts it only with the pinned content. A broken transfer is resumed.
func (f *fetcher) download(ctx context.Context, url, path string, want digest) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	longest := int64(0)
	return f.retry(ctx, f.sources(url), func(url string) (further bool, err error) {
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
		progress := &progressReader{r: body, log: f.log, file: path.Base(url), done: have, size: size, next: time.Now().Add(progressEvery)}
		_, err := io.Copy(out, io.LimitReader(progress, size-have))
		return err
	})
}

func (f *fetcher) document(ctx context.Context, url string, want digest, v any) error {
	return f.retry(ctx, f.sources(url), func(url string) (bool, error) {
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
		if after := retryAfter(response.Header.Get("Retry-After"), time.Now()); after > 0 {
			return busyError{statusError(response.StatusCode), after}
		}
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
	file       string
	done, size int64
	next       time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if now := time.Now(); now.After(p.next) {
		p.log.Info(fmt.Sprintf("Downloaded %d of %d MB", p.done>>20, p.size>>20), "file", p.file)
		p.next = now.Add(progressEvery)
	}
	return n, err
}
