package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/console"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem"
)

// Panels look for this sentence.
const eulaMessage = "You need to agree to the EULA in order to run the server. Go to eula.txt for more info."

var errIncomplete = errors.New("this build of Gopher has no worlds, players and plugins yet, it only checks the configuration")

func start(line cli.Line) int {
	screen := console.Open(console.Options{In: os.Stdin, Out: os.Stdout, Colour: line.Colour, NoInput: line.NoConsole, NoEditor: line.NoEditor})
	defer screen.Close()
	output, err := log.Open("logs", screen, screen.Colour())
	if err != nil {
		fmt.Fprintf(screen, "gopher: %v\n", err)
		return exitFailed
	}
	defer output.Close()
	logger := output.Logger()
	logger.Infof("Starting Gopher %s for Minecraft %s", buildinfo.String(), minecraft)
	for _, note := range line.Notes {
		logger.Warnf("%s", note)
	}
	if err := boot(line, logger); err != nil {
		logger.Errorf("The server could not start: %v", err)
		return exitFailed
	}
	return exitOK
}

// boot returns nil when the operator asked for less than a running server or has not agreed to the EULA.
func boot(line cli.Line, logger log.Logger) error {
	if line.PIDFile != "" {
		if err := os.WriteFile(line.PIDFile, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
			return err
		}
	}
	settings, err := config.Load(config.Options{
		Version:        minecraft,
		Properties:     line.Properties,
		Universe:       line.WorldContainer,
		PropertiesFile: line.PropertiesFile,
		BukkitFile:     line.BukkitFile,
		SpigotFile:     line.SpigotFile,
		CommandsFile:   line.CommandsFile,
		PaperDir:       line.PaperDir,
		Log:            logger,
	})
	if err != nil {
		return err
	}
	if err := settings.WriteMissing(); err != nil {
		logger.Warnf("%v", err)
	}
	agreed, err := config.EULA(".")
	if err != nil {
		return err
	}
	if line.InitSettings {
		logger.Infof("The configuration files are complete")
		return nil
	}
	if !agreed && !line.EULA {
		logger.Infof(eulaMessage)
		return nil
	}
	return serve(line, settings, logger)
}

func serve(line cli.Line, settings *config.Config, logger log.Logger) error {
	if err := divideMemory(line, logger); err != nil {
		return err
	}
	logger.Infof("World %s in %s, players on %s", settings.LevelName, settings.WorldContainer, settings.Address())
	return errIncomplete
}

func divideMemory(line cli.Line, logger log.Logger) error {
	limit, err := mem.Detect()
	if err != nil {
		return err
	}
	logger.Infof("This server may use %s", limit)
	jars, err := filepath.Glob(filepath.Join(cmp.Or(line.Plugins, "plugins"), "*.jar"))
	if err != nil {
		return fmt.Errorf("look for plugins: %w", err)
	}
	plan := mem.WithoutPlugins(limit.Bytes)
	if !line.NoPlugins && len(jars)+len(line.ExtraPlugins)+len(line.ExtraPluginDirs) > 0 {
		plan = mem.WithPlugins(limit.Bytes, line.JVM, line.KeepHeap)
	}
	for _, warning := range plan.Warnings {
		logger.Warnf("%s", warning)
	}
	plan.Apply()
	return nil
}
