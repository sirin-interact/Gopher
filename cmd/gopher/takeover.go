package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// ownDir is the only folder of the server that Gopher fills with files of its own.
const ownDir = ".gopher"

// remarks also keeps what the configuration has to say, for the report about an existing server.
type remarks struct {
	log.Logger
	kept []string
}

func (r *remarks) Warnf(format string, args ...any) {
	r.kept = append(r.kept, fmt.Sprintf(format, args...))
	r.Logger.Warnf(format, args...)
}

func keepSettings(line cli.Line) error {
	files := []string{line.PropertiesFile, line.BukkitFile, line.SpigotFile, line.CommandsFile}
	if line.PaperDir != "" { // can be the folder of the server itself
		files = append(files, filepath.Join(line.PaperDir, "paper-global.yml"), filepath.Join(line.PaperDir, "paper-world-defaults.yml"))
	}
	return migrate.KeepSettings(".", ownDir, files...)
}

func levelDir(c *config.Config) string { return filepath.Join(c.WorldContainer, c.LevelName) }

// takeOver gets the world of another server or of an older version ready before anybody opens it.
func (s *site) takeOver(ctx context.Context) error {
	s.helper = helper.New(helper.Options{
		EULAAccepted: s.agreed || !needsEULA,
		Runtime:      s.runtime,
		Data:         s.data,
		Dir:          filepath.Join(ownDir, "helper"),
		Log:          slog.New(records{logger: s.log}),
	})
	o := migrate.Options{
		Dir: levelDir(s.settings), Own: ownDir, Version: s.data.Version, Upgrader: s.helper, NoBackup: s.line.NoBackup,
		Settings: s.terminal.remarks.kept, Log: s.log,
	}
	if !s.line.NoPlugins {
		o.PluginFolders, o.Plugins = append([]string{cmp.Or(s.line.Plugins, "plugins")}, s.line.ExtraPluginDirs...), s.line.ExtraPlugins
	}
	return migrate.Run(ctx, o)
}

// runtime is only asked for when Minecraft's own code is needed.
func (s *site) runtime(ctx context.Context) (helper.Runtime, error) {
	java, err := provision.FindJava(ctx, s.line.Java)
	if err != nil {
		return helper.Runtime{}, err
	}
	jars, err := s.files.ServerJars(ctx, s.data.Version.Name)
	return helper.Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}, err
}

// helped is a level that tells the helper about itself, because old chunks are finished with the terrain of their world.
type helped struct {
	*store.Level
	helper *helper.Helper
	log    log.Logger
}

func (h helped) Open(ctx context.Context) (*port.LevelInfo, error) {
	info, err := h.Level.Open(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.Saved(nil, "minecraft:world_gen_settings")
	if err == nil {
		err = h.helper.Open(helper.World{Dir: info.Root, Folder: h.Folder, Settings: settings, Level: info.Raw})
	}
	if err != nil {
		h.log.Warnf("Chunks of older versions stay as they are: %v", err)
	}
	return info, nil
}
