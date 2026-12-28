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
	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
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
	for _, version := range versions {
		if _, err := pack(ctx, line, version, agreed || line.EULA, logger); err != nil {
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

func pack(ctx context.Context, line cli.Line, version string, agreed bool, logger log.Logger) (provision.Pack, error) {
	p, err := provisioner(line, agreed, logger)
	if err != nil {
		return provision.Pack{}, err
	}
	return p.Pack(ctx, version)
}

func loadData(ctx context.Context, line cli.Line, version string, agreed bool, logger log.Logger) (*registry.Data, error) {
	files, err := pack(ctx, line, version, agreed, logger)
	if err != nil {
		return nil, err
	}
	return versionpack.Load(versionpack.Options{
		Pack:    files.Static,
		Bundle:  files.Datapack,
		Layouts: codec.Layouts,
		Warn:    func(err error) { logger.Warnf("%v", err) },
	})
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
