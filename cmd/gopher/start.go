package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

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
	ctx, cancel := untilInterrupted()
	defer cancel()
	screen := console.Open(console.Options{
		In: os.Stdin, Out: os.Stdout, Colour: line.Colour, NoInput: line.NoConsole, NoEditor: line.NoEditor, Interrupt: cancel,
	})
	defer screen.Close()
	go stopOnCommand(screen.Lines(), cancel)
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
	return exitCode(ctx, boot(ctx, line, logger), logger)
}

func exitCode(ctx context.Context, err error, logger log.Logger) int {
	switch {
	case err == nil:
	case ctx.Err() != nil:
		logger.Infof("Stopped before the server was ready")
	default:
		logger.Errorf("The server could not start: %v", err)
		return exitFailed
	}
	return exitOK
}

// stopOnCommand obeys the panel while there is no server that takes commands.
func stopOnCommand(lines <-chan string, stop func()) {
	for line := range lines {
		if strings.TrimPrefix(strings.TrimSpace(line), "/") == "stop" {
			stop()
		}
	}
}

// boot returns nil when the operator asked for less than a running server or has not agreed to the EULA.
func boot(ctx context.Context, line cli.Line, logger log.Logger) error {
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
	if agreed = agreed || line.EULA; !agreed {
		logger.Infof(eulaMessage)
		return nil
	}
	return serve(ctx, line, settings, agreed, logger)
}

func serve(ctx context.Context, line cli.Line, settings *config.Config, agreed bool, logger log.Logger) error {
	if err := divideMemory(line, logger); err != nil {
		return err
	}
	data, err := loadData(ctx, line, agreed, logger)
	if err != nil {
		return err
	}
	logger.Infof("Loaded the data of Minecraft %s with %d blocks and %d items", data.Version.Name, len(data.Blocks), len(data.Items))
	logger.Infof("World %s in %s, players on %s", settings.LevelName, settings.WorldContainer, settings.Address())
	return errIncomplete
}

func divideMemory(line cli.Line, logger log.Logger) error {
	limit, err := mem.Detect()
	if err != nil {
		return err
	}
	logger.Infof("This server may use %s", limit)
	plugins, err := hasPlugins(line)
	if err != nil {
		return err
	}
	plan := mem.WithoutPlugins(limit.Bytes)
	if plugins {
		// The JVM lets this variable win over its command line.
		flags := append(slices.Clone(line.JVM), strings.Fields(os.Getenv("_JAVA_OPTIONS"))...)
		plan = mem.WithPlugins(limit.Bytes, flags, line.KeepHeap)
	}
	for _, warning := range plan.Warnings {
		logger.Warnf("%s", warning)
	}
	plan.Apply()
	return nil
}

func hasPlugins(line cli.Line) (bool, error) {
	if line.NoPlugins {
		return false, nil
	}
	if len(line.ExtraPlugins) > 0 {
		return true, nil
	}
	for _, dir := range append([]string{cmp.Or(line.Plugins, "plugins")}, line.ExtraPluginDirs...) {
		files, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("look for plugins: %w", err)
		}
		if slices.ContainsFunc(files, func(f os.DirEntry) bool { return strings.HasSuffix(f.Name(), ".jar") }) {
			return true, nil
		}
	}
	return false, nil
}
