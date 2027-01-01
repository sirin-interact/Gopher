package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/network"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/rawpipe"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// hostDir holds the plugin host. The path is relative, because Java cannot read every absolute one.
var hostDir = filepath.Join(".gopher", "cache", "host")

// serverList names the jars of the official server for plugins that use parts of it.
const serverList = "server-jars.txt"

func (s *site) newHost(packets *rawpipe.Hub) *pluginhost.Host {
	orders := s.hearsLog
	worlds, size := s.arena.File()
	return pluginhost.New(pluginhost.Options{
		Main:      pluginhost.Main,
		Data:      s.hostData,
		Component: s.component,
		Output:    pluginhost.NewJournal(passOn(s.log.Heard()), orders),
		Orders:    orders,
		Log:       slog.New(records{logger: s.log}),
		Packets:   packets,
		Worlds:    worlds, WorldsSize: size,
	})
}

// hearsLog lets the filters and appenders of plugins have a say in the log of the server.
func (s *site) hearsLog(o pluginhost.Order) {
	output := s.terminal.output
	switch {
	case o.Verdict:
		output.Answer(o.Number, o.Keep)
	case o.Listening:
		output.Ask(func(l log.Line) bool { return s.host.Tell(l.Number, uint8(l.Level), l.Thread, l.Name, l.Text) })
	default:
		output.Ask(nil)
	}
}

// passOn writes the messages of the host into the log of the server.
func passOn(logger log.Logger) func(pluginhost.Entry) {
	return func(e pluginhost.Entry) {
		level := log.Info
		switch e.Severity {
		case pluginhost.Debug:
			return
		case pluginhost.Warning:
			level = log.Warn
		case pluginhost.Failure:
			level = log.Error
		}
		to := logger
		if e.Thread != "" {
			to = to.Thread(e.Thread)
		}
		if e.Tag != "" {
			to = to.Named(e.Tag)
		}
		to.Log(level, e.Text)
	}
}

// prepareHost gets everything that takes long before the first start. Only one goroutine at a time can use the cache, so it
// waits until the data of the version is there.
func (s *site) prepareHost(ctx context.Context, packed <-chan struct{}) error {
	jar, err := pluginhost.Jar(hostJar).Unpack(hostDir)
	if err != nil {
		return fmt.Errorf("unpack the plugin host: %w", err)
	}
	select {
	case <-packed:
	case <-ctx.Done():
		return ctx.Err()
	}
	java, err := s.files.Java(ctx)
	if err != nil {
		return err
	}
	if err := fetchLibraries(ctx, s.files, s.terminal.version); err != nil {
		return err
	}
	jars, err := s.files.ServerJars(ctx, s.terminal.version)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		s.log.Warnf("Plugins that need server internals will not load: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, serverList), []byte(strings.Join(jars, "\n")), 0o644); err != nil {
		return fmt.Errorf("unpack the plugin host: %w", err)
	}
	s.host.SetProgram(java.Path, jar)
	s.early = s.hasBootstrappers()
	return nil
}

func fetchLibraries(ctx context.Context, files *provision.Provisioner, version string) error {
	list, err := pluginhost.Jar(hostJar).Libraries(version)
	if err != nil {
		return err
	}
	wanted := make([]provision.Artifact, len(list))
	for i, l := range list {
		wanted[i] = provision.Artifact(l)
	}
	_, err = files.Libraries(ctx, wanted)
	return err
}

// hostData comes at every start of the host, so that nothing stays of the one before.
func (s *site) hostData(port.Boot) ([]byte, error) {
	if s.game != nil { // it is not there yet for plugins that change the data
		s.game.API().Reset()
	}
	static, err := os.ReadFile(s.pack.Static)
	if err != nil {
		return nil, err
	}
	files, err := os.ReadFile(s.pack.Datapack)
	if err != nil || len(s.data.Changed()) == 0 {
		return append(static, files...), err
	}
	return slices.Concat(static, files, versionpack.Bundle(s.data)), nil
}

func (s *site) boot() (port.Boot, error) {
	dir, err := os.Getwd()
	return port.Boot{Data: s.data, Version: s.terminal.version, Dir: dir, Flags: s.hostFlags()}, err
}

// component runs on every goroutine that talks to the plugins, once the game is there.
func (s *site) component(id registry.ID, disk any) any { return s.game.Component(id, disk) }

// hostFlags ends with those of the operator, which win.
func (s *site) hostFlags() []string {
	c := s.settings
	flags := []string{
		"-Dgopher.libraries.refused=" + filepath.Join(".gopher", "cache", provision.RefusedFile),
		"-Dgopher.plugins.update=" + c.UpdateFolder, "-Dgopher.api.minimum=" + c.MinimumAPI, "-Dgopher.worlds=" + c.WorldContainer,
		"-Dgopher.permissions.file=" + c.PermissionsFile, "-Dgopher.permissions.first=" + strconv.FormatBool(c.PermissionsFirst),
		"-Dgopher.permissions.message=" + c.NoPermission, "-Dgopher.console.all=" + strconv.FormatBool(c.ConsoleMayAll), "-Dgopher.server.jars=" + filepath.Join(hostDir, serverList),
		"-Dgopher.interaction.leniency=" + strconv.FormatFloat(c.Leniency, 'g', -1, 64),
		"-Dgopher.interaction.equipment=" + strconv.FormatBool(c.GearAtOnce),
		pluginhost.JournalFlag, "-Dgopher.version=" + s.terminal.version, "-Dfile.encoding=UTF-8", "-Djava.awt.headless=true",
		// Libraries of plugins use these without asking, and the warnings about it only alarm operators.
		"--enable-native-access=ALL-UNNAMED", "--sun-misc-unsafe-memory-access=allow",
	}
	if !slices.ContainsFunc(s.flags, picksCollector) {
		flags = append(flags, "-XX:+UseG1GC")
	}
	if !c.SuggestPlayers {
		flags = append(flags, "-Dgopher.commands.players=false")
	}
	if c.QuitAsDisplayed {
		flags = append(flags, "-Dgopher.quit.displayed=true")
	}
	if len(c.CoreOrders) > 0 {
		flags = append(flags, "-Dgopher.commands.core="+strings.Join(c.CoreOrders, ","))
	}
	if c.Unknown != nil {
		flags = append(flags, "-Dgopher.commands.unknown="+c.Unknown.Codes)
	}
	if s.line.Plugins != "" {
		flags = append(flags, "-Dgopher.plugins="+s.line.Plugins)
	}
	if more := slices.Concat(s.line.ExtraPluginDirs, s.line.ExtraPlugins); len(more) > 0 {
		flags = append(flags, "-Dgopher.plugins.more="+strings.Join(more, string(os.PathListSeparator)))
	}
	for _, flag := range s.flags {
		if strings.HasPrefix(flag, "-Dlog4j") && strings.Contains(flag, "onfigurationFile=") {
			s.log.Warnf("%s has no effect, because Gopher writes the console and the log itself. Filters that plugins add do work", flag)
		}
	}
	return append(flags, s.flags...)
}

// tunnel lets plugins see the packets of a connection when any of them wants to.
func (s *site) tunnel() func(context.Context, network.Socket, netip.AddrPort) (network.Tunnel, error) {
	if s.packets == nil {
		return nil
	}
	return func(ctx context.Context, tcp network.Socket, remote netip.AddrPort) (network.Tunnel, error) {
		c, err := s.packets.Accept(ctx, tcp, remote)
		if c == nil {
			return nil, err
		}
		return c, nil
	}
}

func picksCollector(flag string) bool {
	return strings.HasPrefix(flag, "-XX:+Use") && strings.HasSuffix(flag, "GC")
}

func (s *site) pluginAccess(online bool) *game.Plugins {
	c := s.settings
	motd, _ := c.MOTD.Value.(string)
	return &game.Plugins{
		Bus: s.server.Plugins(), Host: s.host.API, Touch: s.host.Touch, Worlds: s.listed,
		Properties: plugapi.Properties{
			ProxyOnline: online, Velocity: c.Velocity.Enabled, Bungee: c.BungeeCord.Enabled, EnforceWhitelist: c.EnforceWhitelist, AllowNether: c.Nether, AllowEnd: c.End, Port: int32(c.Port),
			Mode: c.Gamemode, IP: c.Host, MOTD: motd,
		},
	}
}
