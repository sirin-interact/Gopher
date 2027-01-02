package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/console"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/proc"
	"golang.org/x/term"
)

// Panels look for this sentence.
const eulaMessage = "You need to agree to the EULA in order to run the server. Go to eula.txt for more info."

// terminal is what connects the process with its operator.
type terminal struct {
	began   time.Duration
	screen  *console.Console
	output  *log.Output
	logger  log.Logger
	signals chan os.Signal
	version string // of Minecraft
	remarks remarks
	again   bool // start once more after the end
	unread  bool // the last words are for the operator, who may not have seen them
}

const readingTime = 10 * time.Minute

// waitForReader keeps a window open that would close with this process. Nobody can read there why the server did not start.
func (t *terminal) waitForReader() {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) || !proc.OwnsWindow() {
		return
	}
	t.logger.Infof("Press Enter to close this window")
	select {
	case <-t.screen.Lines():
	case <-t.signals:
	case <-time.After(readingTime):
	}
}

func start(line cli.Line) (code int, again bool) {
	t := terminal{began: clock.Now(), signals: make(chan os.Signal, 8)}
	signal.Ignore(syscall.SIGPIPE) // a panel that goes away must not take the server with it
	signal.Notify(t.signals, stopSignals()...)
	t.screen = console.Open(console.Options{
		In: os.Stdin, Out: os.Stdout, Colour: line.Colour, NoInput: line.NoConsole, NoEditor: line.NoEditor, History: ".console_history", Interrupt: func() {
			select {
			case t.signals <- os.Interrupt:
			default:
			}
		},
	})
	defer func() {
		_ = t.screen.Close()
		if t.again {
			t.screen.Release()
		}
	}()
	var err error
	if t.output, err = log.Open("logs", t.screen, t.screen.Colour()); err != nil {
		fmt.Fprintf(t.screen, "gopher: %v%s\n", err, advice(err))
		return exitFailed, false
	}
	defer t.output.Close()
	t.logger = t.output.Logger()
	version, reason := chooseVersion(line)
	if t.version = version; reason != "" {
		reason = ", because " + reason
	}
	t.logger.Infof("Starting Gopher %s for Minecraft %s%s", buildinfo.String(), version, reason)
	if proc.Privileged() {
		t.logger.Warnf("This server runs as root or administrator, so a hole in a plugin is a hole in the whole machine. Give it a user of its own")
	}
	for _, note := range line.Notes {
		t.logger.Warnf("%s", note)
	}
	if code, err = boot(line, &t); err != nil {
		t.logger.Errorf("The server could not start: %v%s", err, advice(err))
		code = exitFailed
	}
	if t.unread || code == exitFailed {
		t.waitForReader()
	}
	return code, t.again
}

// boot also ends without an error when the operator asked for less than a running server or has not agreed to the EULA.
func boot(line cli.Line, t *terminal) (code int, err error) {
	if line.PIDFile != "" {
		if err := os.WriteFile(line.PIDFile, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
			return 0, err
		}
	}
	t.remarks.Logger = t.logger
	settings, err := config.Load(configFiles(line, t.version, &t.remarks))
	if err != nil {
		return 0, err
	}
	if err := keepSettings(line); err != nil {
		return 0, err
	}
	if err := settings.WriteMissing(); err != nil {
		t.logger.Warnf("%v", err)
	}
	if folder := cmp.Or(line.Plugins, "plugins"); !line.NoPlugins {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.logger.Warnf("There is no folder for plugins: %v", err)
		}
	}
	agreed, err := config.EULA(".")
	if err != nil {
		return 0, err
	}
	if line.InitSettings {
		t.logger.Infof("The configuration files are complete")
		return exitOK, nil
	}
	if agreed = agreed || line.EULA; !agreed && needsEULA {
		t.logger.Infof(eulaMessage)
		t.unread = true
		return exitOK, nil
	}
	if err := checkRights(levelDir(settings)); err != nil {
		return 0, err
	}
	plugins, err := hasPlugins(line)
	if err != nil {
		return 0, err
	}
	if plugins && len(hostJar) == 0 {
		return 0, errors.New("this build of Gopher has no plugin host, and without the plugins the server might be open to everybody. " +
			"Use a release, or build Gopher with the tag release after the plugin host. Start it with --no-plugins if you do not need them")
	}
	if !plugins {
		settings.WithoutPlugins()
	}
	return serve(line, settings, agreed, plugins, t)
}

func divideMemory(line cli.Line, plugins bool, logger log.Logger) (mem.Plan, *mem.Shares, error) {
	limit, err := mem.Detect()
	if err != nil {
		return mem.Plan{}, nil, err
	}
	logger.Infof("This server may use %s", limit)
	plan := mem.WithoutPlugins(limit.Bytes)
	if plugins {
		plan = mem.WithPlugins(limit.Bytes, jvmFlags(line), line.KeepHeap)
	}
	for _, warning := range plan.Warnings {
		logger.Warnf("%s", warning)
	}
	plan.Apply()
	return plan, plan.Share(limit.Bytes), nil
}

// jvmFlags are the options for Java. The JVM lets this variable win over its command line.
func jvmFlags(line cli.Line) []string {
	return append(slices.Clone(line.JVM), strings.Fields(os.Getenv("_JAVA_OPTIONS"))...)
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
