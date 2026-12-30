package provision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const librariesAtOnce = 6

// Artifact is a library from a Maven repository, pinned by content.
type Artifact struct {
	Path   string // below libraries/, for example "org/joml/joml/1.10.9/joml-1.10.9.jar"
	URL    string
	SHA256 string
	Size   int64
}

func (a Artifact) digest() digest { return digest{sha256: a.SHA256, size: a.Size} }

// Libraries returns verified local copies in the order of the list.
func (p *Provisioner) Libraries(ctx context.Context, list []Artifact) ([]string, error) {
	paths := make([]string, len(list))
	var missing []int
	for i, a := range list {
		if len(a.SHA256) != 64 || a.Size <= 0 || !filepath.IsLocal(filepath.FromSlash(a.Path)) || path.Ext(a.Path) != ".jar" {
			return nil, fmt.Errorf("library %q is not pinned correctly", a.Path)
		}
		paths[i] = filepath.Join(p.options.CacheDir, libraryDir, filepath.FromSlash(a.Path))
		if a.digest().checkFile(paths[i]) != nil {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 {
		return paths, nil
	}
	err := p.locked(ctx, func(scratch string) error {
		missing = slices.DeleteFunc(missing, func(i int) bool { return list[i].digest().checkFile(paths[i]) == nil })
		ctx, cancel := context.WithCancelCause(ctx)
		defer cancel(nil)
		var jobs sync.WaitGroup
		next, news := make(chan int), progress{log: p.options.Log, all: len(missing)}
		for range min(librariesAtOnce, len(missing)) {
			jobs.Go(func() {
				for i := range next {
					downloaded, err := p.library(ctx, list[i], paths[i], filepath.Join(scratch, strconv.Itoa(i)+".jar"))
					if err != nil {
						cancel(err) // the others only end because of it
					} else {
						news.add(downloaded)
					}
				}
			})
		}
		for _, i := range missing {
			next <- i
		}
		close(next)
		jobs.Wait()
		return context.Cause(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("prepare libraries: %w", err)
	}
	return paths, nil
}

// progress tells now and then how many libraries are there.
type progress struct {
	log *slog.Logger
	all int

	mu     sync.Mutex
	done   int
	loaded int
	told   time.Time
}

func (p *progress) add(downloaded bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done++
	if downloaded {
		p.loaded++
	}
	if now := time.Now(); p.loaded > 0 && (now.Sub(p.told) >= progressEvery || p.done == p.all) {
		p.told = now
		p.log.Info(fmt.Sprintf("%d of %d libraries are here", p.done, p.all))
	}
}

// library puts a library in its place, and reports whether it had to be downloaded.
func (p *Provisioner) library(ctx context.Context, a Artifact, to, scratch string) (downloaded bool, err error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	relative := filepath.FromSlash(a.Path)
	copies := []string{filepath.Join(p.options.ServerDir, libraryDir, relative)}
	for _, rel := range p.releases {
		copies = append(copies, filepath.Join(p.serverDir(rel), libraryDir, relative))
	}
	good := func() error { return a.digest().checkFile(to) }
	for _, path := range copies {
		if copyVerified(path, scratch, a.digest()) == nil {
			return false, place(scratch, to, good)
		}
	}
	if p.options.Offline {
		return false, fmt.Errorf("%w: %s is missing; copy it to %s (sha256 %s)", ErrOffline, path.Base(a.Path), copies[0], a.SHA256)
	}
	if !strings.HasPrefix(a.URL, "https://") && !strings.HasPrefix(a.URL, "http://") {
		return false, errors.New("no download address for " + a.Path)
	}
	if err := p.fetcher.download(ctx, a.URL, scratch, a.digest()); err != nil {
		return true, err
	}
	return true, place(scratch, to, good)
}
