package provision

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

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
		for _, i := range missing {
			if list[i].digest().checkFile(paths[i]) == nil {
				continue
			}
			if err := p.library(ctx, list[i], paths[i], filepath.Join(scratch, "library.jar")); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("prepare libraries: %w", err)
	}
	return paths, nil
}

func (p *Provisioner) library(ctx context.Context, a Artifact, to, scratch string) error {
	relative := filepath.FromSlash(a.Path)
	copies := []string{filepath.Join(p.options.ServerDir, libraryDir, relative)}
	for _, rel := range p.releases {
		copies = append(copies, filepath.Join(p.serverDir(rel), libraryDir, relative))
	}
	good := func() error { return a.digest().checkFile(to) }
	for _, path := range copies {
		if copyVerified(path, scratch, a.digest()) == nil {
			return place(scratch, to, good)
		}
	}
	if p.options.Offline {
		return fmt.Errorf("%w: %s is missing; copy it to %s (sha256 %s)", ErrOffline, path.Base(a.Path), copies[0], a.SHA256)
	}
	if !strings.HasPrefix(a.URL, "https://") && !strings.HasPrefix(a.URL, "http://") {
		return errors.New("no download address for " + a.Path)
	}
	p.options.Log.Info("Downloading library", "name", path.Base(a.Path))
	if err := p.fetcher.download(ctx, a.URL, scratch, a.digest()); err != nil {
		return err
	}
	return place(scratch, to, good)
}
