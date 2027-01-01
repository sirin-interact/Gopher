package migrate

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const (
	largestEntry = 64 << 20 // of a jar, everything above is no class and no library
	scanners     = 4
	nested       = 2 // jars inside of jars that are looked into
)

// plugin is what a jar says about itself and what its classes refer to.
type plugin struct {
	file, name, version string
	needs, provides     []string // names of plugins
	use                 use
	problem             error
}

// descriptor is the part of plugin.yml and paper-plugin.yml that matters here.
type descriptor struct {
	Name         string
	Version      yaml.Node
	Depend       yaml.Node
	Provides     yaml.Node
	Dependencies struct {
		Server map[string]struct{ Required *bool }
	}
}

// jars lists the plugins in folders. Paper keeps its own files in folders whose name starts with a dot.
func jars(folders, files []string) ([]string, error) {
	for _, folder := range folders {
		entries, err := os.ReadDir(folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".jar") {
				files = append(files, filepath.Join(folder, e.Name()))
			}
		}
	}
	return files, nil
}

func inspectPlugins(ctx context.Context, files []string) []plugin {
	found := make([]plugin, len(files))
	next := make(chan int)
	var workers sync.WaitGroup
	for range scanners {
		workers.Go(func() {
			for i := range next {
				found[i] = inspectPlugin(ctx, files[i])
			}
		})
	}
	for i := range files {
		next <- i
	}
	close(next)
	workers.Wait()
	slices.SortStableFunc(found, func(a, b plugin) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return found
}

func inspectPlugin(ctx context.Context, file string) plugin {
	p := plugin{file: file, name: filepath.Base(file)}
	jar, err := zip.OpenReader(file)
	if err != nil {
		p.problem = fmt.Errorf("it is not a usable jar: %w", err)
		return p
	}
	defer jar.Close()
	if p.problem = p.describe(&jar.Reader); p.problem == nil {
		p.use, p.problem = inspectJar(ctx, &jar.Reader, nested)
	}
	return p
}

// describe prefers the description for Paper, as Paper does.
func (p *plugin) describe(jar *zip.Reader) error {
	content, err := filesys.ReadPacked(jar, "paper-plugin.yml")
	if errors.Is(err, fs.ErrNotExist) {
		content, err = filesys.ReadPacked(jar, "plugin.yml")
	}
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("it is not a plugin, because it has no plugin.yml")
	}
	var d descriptor
	if err == nil {
		err = yaml.Unmarshal(content, &d)
	}
	if err != nil {
		return fmt.Errorf("its description cannot be read: %w", err)
	}
	if d.Name != "" {
		p.name = d.Name
	}
	p.version = d.Version.Value
	p.needs, p.provides = words(d.Depend), words(d.Provides)
	for name, how := range d.Dependencies.Server {
		if how.Required == nil || *how.Required {
			p.needs = append(p.needs, name)
		}
	}
	slices.Sort(p.needs)
	return nil
}

// words returns nothing for what is not a list, because the server has to complain about it and not the report.
func words(list yaml.Node) (all []string) {
	if list.Kind == yaml.SequenceNode {
		for _, n := range list.Content {
			all = append(all, n.Value)
		}
	}
	return all
}

func inspectJar(ctx context.Context, jar *zip.Reader, depth int) (use, error) {
	var u use
	var buffer bytes.Buffer
	for _, f := range jar.File {
		inner := strings.HasSuffix(f.Name, ".jar") || strings.HasSuffix(f.Name, ".jarinjar")
		if !strings.HasSuffix(f.Name, ".class") && !(inner && depth > 0) || f.UncompressedSize64 > largestEntry {
			continue
		}
		if err := ctx.Err(); err != nil {
			return u, err
		}
		content, err := unzip(f, &buffer)
		if err != nil {
			return u, fmt.Errorf("%s in it is damaged: %w", f.Name, err)
		}
		if !inner {
			if found, err := inspectClass(content); err == nil { // the JVM tells about broken classes, if it ever needs them
				u.add(found)
			}
			continue
		}
		if library, err := zip.NewReader(bytes.NewReader(slices.Clone(content)), int64(len(content))); err == nil {
			found, err := inspectJar(ctx, library, depth-1)
			if err != nil {
				return u, err
			}
			u.add(found)
		}
	}
	return u, nil
}

// unzip returns the content of a file until the next call with the same buffer.
func unzip(f *zip.File, buffer *bytes.Buffer) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	buffer.Reset()
	_, err = io.Copy(buffer, io.LimitReader(r, largestEntry))
	return buffer.Bytes(), err
}
