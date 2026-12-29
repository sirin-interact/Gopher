package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/console"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// prepare is the command "gopher provision".
func prepare(line cli.Line, problems io.Writer) int {
	versions := line.Versions
	if len(versions) == 0 {
		version, _ := chooseVersion(line)
		versions = []string{version}
	}
	for _, version := range versions {
		if err := checkVersion(version); err != nil {
			fmt.Fprintf(problems, "gopher: %v\n", err)
			return exitFailed
		}
	}
	ctx, cancel := untilInterrupted()
	defer cancel()
	screen := console.Open(console.Options{In: os.Stdin, Out: os.Stdout, Colour: line.Colour, NoInput: true})
	defer screen.Close()
	output, err := log.Open("", screen, screen.Colour())
	if err != nil {
		fmt.Fprintf(screen, "gopher: %v\n", err)
		return exitFailed
	}
	defer output.Close()
	logger := output.Logger()
	agreed, err := config.EULA(".")
	if err != nil {
		logger.Errorf("%v", err)
		return exitFailed
	}
	files, err := provisioner(line, agreed || line.EULA, logger)
	if err != nil {
		logger.Errorf("%v", err)
		return exitFailed
	}
	for _, version := range versions {
		_, err := files.Pack(ctx, version)
		if err == nil {
			_, err = files.ServerJars(ctx, version) // for new land
		}
		if err == nil && len(hostJar) > 0 {
			err = fetchLibraries(ctx, files, version)
		}
		if err != nil {
			logger.Errorf("%v", err)
			return exitFailed
		}
		logger.Infof("The data of Minecraft %s is ready", version)
	}
	return exitOK
}

func provisioner(line cli.Line, agreed bool, logger log.Logger) (*provision.Provisioner, error) {
	return provision.New(provision.Options{
		ServerDir:    ".",
		JavaPath:     line.Java,
		EULAAccepted: agreed,
		Offline:      line.Offline,
		Log:          slog.New(records{logger: logger}),
	})
}

// loadData also reads the datapacks of the world in dir.
func loadData(files provision.Pack, dir string, logger log.Logger) (*registry.Data, error) {
	warn := func(err error) { logger.Warnf("%v", err) }
	packs, done := datapacks(dir, warn)
	defer done()
	return versionpack.Load(versionpack.Options{Pack: files.Static, Bundle: files.Datapack, Datapacks: packs, Layouts: codec.Layouts, Warn: warn})
}

// datapacks opens the enabled datapacks of a world, lowest priority first. Those that the world does not know yet come last.
func datapacks(dir string, warn func(error)) (packs []versionpack.Datapack, done func()) {
	const own = "file/"
	var open []io.Closer
	done = func() {
		for _, c := range open {
			_ = c.Close()
		}
	}
	folder := filepath.Join(dir, "datapacks")
	entries, err := os.ReadDir(folder)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			warn(err)
		}
		return nil, done
	}
	level, _ := store.ReadLevel(dir) // a new world has none
	state, _ := level.Compound("DataPacks")
	known := func(list string) (names []string) {
		l, _ := state.List(list)
		for i := range l.Len() {
			if name, ok := l.Items[i].(string); ok && strings.HasPrefix(name, own) {
				names = append(names, name)
			}
		}
		return names
	}
	names, off := known("Enabled"), known("Disabled")
	for _, e := range entries {
		if name := own + e.Name(); !slices.Contains(names, name) && !slices.Contains(off, name) {
			names = append(names, name)
		}
	}
	for _, name := range names {
		file := filepath.Join(folder, filepath.Base(name))
		info, err := os.Stat(file)
		switch {
		case errors.Is(err, fs.ErrNotExist): // it was taken away
		case err != nil:
			warn(err)
		case info.IsDir():
			if _, err := os.Stat(filepath.Join(file, "pack.mcmeta")); err == nil {
				packs = append(packs, versionpack.Datapack{Name: name, FS: os.DirFS(file)})
			}
		case strings.HasSuffix(file, ".zip"):
			z, err := zip.OpenReader(file)
			if err != nil {
				warn(fmt.Errorf("datapack %s: %w", name, err))
				continue
			}
			open = append(open, z)
			packs = append(packs, versionpack.Datapack{Name: name, FS: z})
		}
	}
	return packs, done
}

// records passes the records of slog to the log of the server.
type records struct {
	logger log.Logger
	attrs  []slog.Attr
}

func (records) Enabled(_ context.Context, level slog.Level) bool { return level >= slog.LevelInfo }

func (r records) Handle(_ context.Context, record slog.Record) error {
	level := log.Info
	switch {
	case record.Level >= slog.LevelError:
		level = log.Error
	case record.Level >= slog.LevelWarn:
		level = log.Warn
	}
	attrs := slices.Clip(r.attrs)
	record.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	text := record.Message
	for i, a := range attrs {
		separator := ", "
		if i == 0 {
			separator = ": "
		}
		text += separator + a.Key + " " + a.Value.String()
	}
	r.logger.Log(level, text)
	return nil
}

func (r records) WithAttrs(attrs []slog.Attr) slog.Handler {
	r.attrs = append(slices.Clip(r.attrs), attrs...)
	return r
}

func (r records) WithGroup(string) slog.Handler { return r }
