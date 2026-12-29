package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/console"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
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
		if err == nil {
			_, err = files.Java(ctx)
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

// loadData also reads the datapacks of the world in dir, unless it should be safe.
func loadData(files provision.Pack, dir string, safe bool, logger log.Logger) (*registry.Data, error) {
	warn := func(err error) { logger.Warnf("%v", err) }
	shelf := datapacks{pack: files, dir: dir}
	var names []string
	if !safe {
		var err error
		if names, err = shelf.chosen(); err != nil {
			warn(err)
		}
	}
	packs, done := shelf.open(names, warn)
	defer done()
	return versionpack.Load(shelf.options(packs, warn))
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
