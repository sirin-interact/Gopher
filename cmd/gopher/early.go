package main

import (
	"archive/zip"
	"cmp"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	paperPlugin   = "paper-plugin.yml"
	maxDescriptor = 1 << 20
)

// bootstrapper also matches descriptions that are written as JSON, which YAML allows.
var bootstrapper = regexp.MustCompile(`(?m)(?:^|[{,])\s*["']?bootstrapper["']?\s*:`)

// hasBootstrappers looks for plugins that may bring datapacks along or change registries and tags.
func (s *site) hasBootstrappers() bool {
	folder := cmp.Or(s.line.Plugins, "plugins")
	files := slices.Clone(s.line.ExtraPlugins)
	for _, dir := range append([]string{folder, filepath.Join(folder, s.settings.UpdateFolder)}, s.line.ExtraPluginDirs...) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".jar") {
				files = append(files, filepath.Join(dir, e.Name()))
			}
		}
	}
	return slices.ContainsFunc(files, hasBootstrapper)
}

func hasBootstrapper(jar string) bool {
	z, err := zip.OpenReader(jar)
	if err != nil {
		return false // the plugin host will complain
	}
	defer z.Close()
	f, err := z.Open(paperPlugin)
	if err != nil {
		return false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxDescriptor))
	return err == nil && bootstrapper.Match(b)
}

// askEarly starts the plugin host before there is a game, and reads the data again with what the plugins want to change.
func (s *site) askEarly(ctx context.Context) error {
	s.host.Attach(pluginhost.Game{Loop: s.server.Engine()})
	boot, err := s.boot()
	if err != nil {
		return err
	}
	list, err := s.shelf.Datapacks()
	if err != nil {
		return err
	}
	known := make([]plugapi.PackInfo, len(list))
	for i, p := range list {
		if p.Description.Value == nil {
			p.Description = text.Plain("")
		}
		known[i] = plugapi.PackInfo{Name: p.Name, About: p.Description, Own: p.Source == port.OfGame, Problem: p.Problem, Source: uint8(p.Source), Features: plugapi.Names(p.Features)}
	}
	changes, err := s.host.Begin(ctx, boot, known, func(d plugapi.Discovery) ([]byte, error) {
		s.shelf.plugins, s.shelf.gone = d.Packs, d.Gone
		s.shelf.added = additions(d)
		if len(d.Packs)+len(d.Gone)+len(d.Blocks)+len(d.Items) > 0 {
			if err := s.readData(); err != nil {
				return nil, err
			}
		}
		return versionpack.Bundle(s.data), nil
	})
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		p, err := versionpack.Unbundle("of the plugins", changes)
		if err != nil {
			return err
		}
		s.shelf.changes = &p
		if err := s.readData(); err != nil {
			return err
		}
	}
	folder := filepath.Join(helperDir, "datapacks")
	land, err := s.shelf.layOut(folder)
	if err != nil {
		s.log.Warnf("New land does not know the datapacks of the plugins: %v", err)
	}
	if !land {
		folder = ""
	}
	s.helper.Renew(s.data, folder)
	return nil
}

func additions(d plugapi.Discovery) versionpack.Additions {
	a := versionpack.Additions{Blocks: make([]versionpack.AddedBlock, len(d.Blocks)), Items: make([]versionpack.AddedItem, len(d.Items))}
	for i, b := range d.Blocks {
		block := &a.Blocks[i]
		block.Name, block.First, block.Default = key.Key(b.Name), registry.State(b.First), registry.State(b.Usual)
		block.Props = make([]registry.Property, len(b.Properties))
		for j, p := range b.Properties {
			block.Props[j] = registry.Property{Name: p.Name, Values: p.Values}
		}
		block.States = make([]versionpack.AddedState, len(b.States))
		for j, s := range b.States {
			block.States[j] = versionpack.AddedState(s)
		}
	}
	for i, it := range d.Items {
		a.Items[i] = versionpack.AddedItem{Name: key.Key(it.Name), Display: registry.ID(it.Display), Block: registry.ID(it.Block), Stack: it.Stack}
	}
	return a
}
