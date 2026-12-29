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
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
)

// supported lists the versions of Minecraft that Gopher runs, oldest first.
func supported() string { return strings.Join(provision.Versions(), ", ") }

func newest() string {
	all := provision.Versions()
	return all[len(all)-1]
}

// dataVersions are the numbers in the saved data of the supported versions.
var dataVersions = map[string]int32{"1.21.11": 4671, "26.1.2": 4790, "26.2": 4903, "26.3": 5023, "26.4.1": 5141}

// nextTo returns the oldest version that can open what a version has saved, because plugins and players are closest to that one.
func nextTo(version int32) string {
	for _, v := range provision.Versions() {
		if dataVersions[v] >= version {
			return v
		}
	}
	return newest()
}

func checkVersion(version string) error {
	if !slices.Contains(provision.Versions(), version) {
		return fmt.Errorf("Minecraft %s is not supported, only %s", version, supported())
	}
	return nil
}

const (
	versionVariable = "GOPHER_MINECRAFT"
	anyVersion      = "auto"
)

// versionOfPanel takes the version from the environment when the start line has none, because users of a panel cannot change that line.
func versionOfPanel(line *cli.Line) error {
	if line.Minecraft != "" {
		return checkVersion(line.Minecraft)
	}
	wanted := strings.TrimSpace(os.Getenv(versionVariable))
	if wanted == "" || wanted == anyVersion || line.Action == cli.Help || line.Action == cli.Version {
		return nil
	}
	if err := checkVersion(wanted); err != nil {
		return fmt.Errorf("%s: %w", versionVariable, err)
	}
	line.Minecraft = wanted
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
		PaperFile:      line.PaperFile,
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
		dir := levelDir(c)
		switch saved, version, err := migrate.SavedBy(dir); {
		case err == nil && checkVersion(saved) == nil:
			return saved, fmt.Sprintf("it saved the world %q", c.LevelName)
		case err == nil:
			return nextTo(version), fmt.Sprintf("the world %q is from Minecraft %s", c.LevelName, saved)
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
