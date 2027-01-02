package main

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/store"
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
	files := []string{line.PropertiesFile, line.BukkitFile, line.SpigotFile, line.PaperFile, line.CommandsFile}
	if line.PaperDir != "" { // can be the folder of the server itself
		files = append(files, filepath.Join(line.PaperDir, "paper-global.yml"), filepath.Join(line.PaperDir, "paper-world-defaults.yml"))
	}
	return migrate.KeepSettings(".", ownDir, files...)
}

func levelDir(c *config.Config) string { return filepath.Join(c.WorldContainer, c.LevelName) }

// takeOver gets the world of another server or of an older version ready before anybody opens it.
func (s *site) takeOver(ctx context.Context) error {
	s.helper = s.newHelper()
	s.allowed = store.ReadLinks(s.log, ".", s.settings.WorldContainer)
	o := migrate.Options{
		Dir: levelDir(s.settings), Own: ownDir, Version: s.data.Version, Upgrader: s.helper, NoBackup: s.line.NoBackup, Links: s.allowed,
		Settings: s.terminal.remarks.kept, Log: s.log,
	}
	if !s.line.NoPlugins {
		o.PluginFolders, o.Plugins = append([]string{cmp.Or(s.line.Plugins, "plugins")}, s.line.ExtraPluginDirs...), s.line.ExtraPlugins
	}
	if s.manager != nil {
		o.Moving = s.manager.Upgrading
	}
	if err := migrate.Run(ctx, o); err != nil {
		return err
	}
	o.Moving = nil // it is about the world of the server
	s.guests = migrate.NewWorlds(o)
	s.guests.Finish(ctx)
	return nil
}
