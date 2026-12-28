package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
)

// supported lists the versions of Minecraft that Gopher runs, oldest first.
func supported() string { return strings.Join(provision.Versions(), ", ") }

func newest() string {
	all := provision.Versions()
	return all[len(all)-1]
}

func checkVersion(version string) error {
	if !slices.Contains(provision.Versions(), version) {
		return fmt.Errorf("Minecraft %s is not supported, only %s", version, supported())
	}
	return nil
}

// silent takes what the configuration has to say when it is read only to find the world.
type silent struct{}

func (silent) Infof(string, ...any) {}
func (silent) Warnf(string, ...any) {}

func configFiles(line cli.Line, version string, logger config.Logger) config.Options {
	return config.Options{
		Version:        version,
		Properties:     line.Properties,
		Universe:       line.WorldContainer,
		PropertiesFile: line.PropertiesFile,
		BukkitFile:     line.BukkitFile,
		SpigotFile:     line.SpigotFile,
		CommandsFile:   line.CommandsFile,
		PaperDir:       line.PaperDir,
		Log:            logger,
	}
}

// chooseVersion returns the version that this folder is for, and how it shows. A world counts more than the servers that ran here.
func chooseVersion(line cli.Line) (version, reason string) {
	if line.Minecraft != "" {
		return line.Minecraft, ""
	}
	// Mistakes in the configuration are reported when it is read again for the chosen version.
	if c, err := config.Load(configFiles(line, newest(), silent{})); err == nil {
		dir := filepath.Join(c.WorldContainer, c.LevelName)
		switch saved, err := store.SavedBy(dir); {
		case err == nil && checkVersion(saved) == nil:
			return saved, fmt.Sprintf("it saved the world %q", c.LevelName)
		case !errors.Is(err, fs.ErrNotExist):
			return newest(), "" // opening the world tells what is wrong with it
		}
	}
	for _, v := range slices.Backward(provision.Versions()) {
		if _, err := os.Stat(filepath.Join("versions", v)); err == nil {
			return v, "it ran in this folder before"
		}
	}
	return newest(), ""
}
