package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/png"
	"maps"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/network"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/adapter/profiles"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/worldgen"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/game"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

const (
	brand      = "Gopher"
	iconFile   = "server-icon.png"
	iconSide   = 64
	fastest    = 1 // compression level
	complaints = time.Second

	settleEvery = 20 * time.Second
)

var chatKeysFile = filepath.Join(ownDir, "account-keys.json")

// assemble builds everything that needs the version data. It runs on the tick goroutine.
func (s *site) assemble(ctx context.Context, _ *server.Server) (*server.Game, error) {
	if s.early {
		if err := s.askEarly(ctx); err != nil {
			return nil, err
		}
	}
	s.log.Infof("Loaded the data of Minecraft %s with %d blocks and %d items", s.data.Version.Name, len(s.data.Blocks), len(s.data.Items))
	files, err := s.openFiles()
	if err != nil {
		return nil, err
	}
	links, err := s.openLinks()
	if err != nil {
		return nil, err
	}
	o, err := s.rules(files, s.settings)
	if err != nil {
		return nil, err
	}
	rules := o
	o.Codec, o.Framer, o.Encode, o.Network = links.codec, links.framer, links.encode, links.network
	o.Component, o.Refuse = links.codec.Component, links.codec.CheckComponent
	g, err := game.New(o)
	if err != nil {
		return nil, err
	}
	s.game = g
	s.watchSettings(g, files, &rules)
	boot := port.Boot{Data: s.data, Version: s.terminal.version}
	if s.host != nil {
		s.host.Attach(pluginhost.Game{Core: g.API().Core(), Async: g.API().Async(), Loop: s.server.Engine()})
		if boot, err = s.boot(); err != nil {
			return nil, err
		}
	}
	report := measure(s.server.Engine(), s.log)
	s.terminal.screen.Complete(func(line string) []string {
		ctx, cancel := context.WithTimeout(context.Background(), completeLimit)
		defer cancel()
		return g.Complete(ctx, line)
	})
	levels, worlds, players := g.Parts()
	var far *remote
	var manager *managed
	var asked *net.UDPConn
	return &server.Game{
		Boot: boot, Levels: levels, Worlds: worlds, Players: players,
		Waits: func() string {
			if s.helper != nil && s.helper.Writes() {
				return "Minecraft's own code, which writes the land that it has begun"
			}
			return ""
		},
		Listen: func(ctx context.Context) error {
			if s.chatKeys != nil {
				s.chatKeys.Await(ctx)
			}
			if err := links.network.Listen(s.settings.Address()); err != nil {
				return err
			}
			s.log.Infof("Players can connect to %s", links.network.Addr())
			far, asked, manager = s.listenRemote(g.Remote), s.listenQuery(), s.listenManager(g, links.network)
			return nil
		},
		Serve: func(ctx context.Context) error {
			defer report()
			if far != nil {
				go far.serve(ctx, s.log)
			}
			var last sync.WaitGroup
			defer last.Wait()
			if manager != nil {
				last.Go(func() { manager.serve(ctx, s.log) })
			}
			go s.lookForUpdates(ctx)
			if s.chatKeys != nil {
				go s.chatKeys.Keep(ctx)
			}
			if asked != nil {
				go s.answerQueries(ctx, asked, g, links.door())
			}
			return links.network.Serve(ctx, g.Door())
		},
	}, nil
}

// archive is what the server keeps on the disk.
type archive struct {
	level  *store.Level
	chunks *anvil.Store
	names  *store.NameCache
	keeper *config.Keeper
	lists  session.Access
	guests *store.List
}

func (s *site) openFiles() (*archive, error) {
	c := s.settings
	dir := levelDir(c)
	f := &archive{level: store.NewLevel(store.Options{Dir: dir, Data: s.data, New: s.newWorld(dir), Dimensions: addedDimensions(s.data, s.log), Upgrader: s.helper, Links: s.allowed, Log: s.log})}
	compression, err := anvil.ParseCompression(c.RegionCompression)
	if err != nil {
		return nil, err
	}
	if f.chunks, err = anvil.New(anvil.Options{Data: s.data, Folder: f.level.Folder, Settle: f.level.Settle, Compression: compression, Durable: c.SyncChunkWrites, Upgrader: s.helper, Log: s.log}); err != nil {
		return nil, err
	}
	if f.names, err = store.OpenNames(c.UserCacheFile, c.UserCacheSize); err != nil {
		s.log.Warnf("The names of earlier players are lost: %v", err)
	}
	// Changes come from the tick goroutine, which must not wait for the disk.
	later := func(f func()) { s.background.Go(context.Background(), 0, func(context.Context, func()) { f() }) }
	f.names.WriteLater(later, func(err error) { s.log.Warnf("Names of players could not be noted: %v", err) })
	f.keeper = c.Keeper(later, func(err error) {
		s.log.Warnf("The next start only knows what was changed when the file can be written until then: %v", err)
	})
	unsettled := []func() error{f.names.Settle, f.keeper.Settle}
	for _, l := range []struct {
		name string
		kind store.ListKind
		to   *port.AccessList
	}{
		{"ops.json", store.Ops, &f.lists.Ops}, {"whitelist.json", store.Whitelist, &f.lists.Whitelist},
		{"banned-players.json", store.BannedPlayers, &f.lists.Bans}, {"banned-ips.json", store.BannedIPs, &f.lists.AddressBans},
	} {
		list, err := store.OpenList(l.name, l.kind)
		if err != nil {
			return nil, err // a broken list of bans must not open the server
		}
		if err := list.Create(); err != nil {
			s.log.Warnf("%v", err)
		}
		list.WriteLater(later, func(err error) { s.log.Errorf("The last changes wait until the file can be written: %v", err) })
		unsettled = append(unsettled, list.Settle)
		if *l.to = list; l.kind == store.Whitelist {
			f.guests = list
		}
	}
	s.unsettled.Store(&unsettled)
	return f, nil
}

// settle writes the lists and settings that could not be written when they changed, for example because the disk was full.
func (s *site) settle() error {
	var errs []error
	if all := s.unsettled.Load(); all != nil {
		for _, f := range *all {
			errs = append(errs, f())
		}
	}
	return errors.Join(errs...)
}

func (s *site) settleAgain(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case <-time.After(settleEvery):
			_ = s.settle() // the first failure is in the log
		}
	}
}

// links is everything between the game and the sockets.
type links struct {
	codec   *codec.Codec
	framer  *frame.Framer
	encoder *frame.Encoder
	network *network.Network
	scratch sync.Pool // *[256]byte for a packet before framing
	limit   int       // smallest packet that is compressed
}

func (s *site) openLinks() (l *links, err error) {
	c := s.settings
	l = &links{limit: c.CompressionThreshold}
	if l.codec, err = codec.New(codec.Config{Table: codec.NewTable(), Data: s.data, Packets: s.data.Packets, Whole: c.WholeItems, Warn: seldom(s.log.Warnf), Views: codec.Views{
		Blocks: func(c *world.Column, i int) codec.Cells { return codec.Cells(c.Blocks(i)) },
		Biomes: func(c *world.Column, i int) codec.Cells { return codec.Cells(c.Biomes(i)) },
		Sky:    func(c *world.Column, i int) *[2048]byte { return (*[2048]byte)(c.Levels(world.Sky, i)) },
		Glow:   func(c *world.Column, i int) *[2048]byte { return (*[2048]byte)(c.Levels(world.Glow, i)) },
	}}); err != nil {
		return nil, err
	}
	level := max(c.CompressionLevel, fastest)
	if l.framer, err = frame.NewFramer(s.pool.Workers(), level, l.limit, buf.Get); err != nil {
		return nil, err
	}
	if l.encoder, err = frame.NewEncoder(level); err != nil {
		return nil, err
	}
	o := s.loginOptions()
	o.Codec = l.codec
	door, err := login.New(o)
	if err != nil {
		return nil, err
	}
	rate, interval := packetLimit(c)
	writers := s.pool.Workers()
	if writers == 1 {
		writers = 0
	}
	l.network, err = network.New(network.Options{
		Login: door, Codec: l.codec, Workers: s.pool.Workers(), Writers: writers, Level: level, Throttle: c.ConnectionThrottle, LoginsPerAddr: cmp.Or(c.LoginsPerIP, -1),
		PacketRate: rate, PacketInterval: interval, DropPackets: c.PacketLimit.Drop, Rules: s.packetRules(), ProxyProtocol: c.ProxyProtocol, HideAddrs: !c.LogIPs,
		Throttled: c.Kick.ConnectionThrottle, TooManyPackets: c.PacketLimit.Message, Tunnel: s.tunnel(), Log: s.log,
	})
	return l, err
}

// door is the open port, 0 for a unix socket.
func (l *links) door() uint16 {
	if tcp, ok := l.network.Addr().(*net.TCPAddr); ok {
		return tcp.AddrPort().Port()
	}
	return 0
}

// encode makes a frame on any goroutine.
func (l *links) encode(m out.Message) ([]byte, error) {
	packetBuffer := l.scratch.Get()
	if packetBuffer == nil {
		packetBuffer = new([256]byte)
	}
	defer l.scratch.Put(packetBuffer)
	packet, err := l.codec.Append(packetBuffer.(*[256]byte)[:0], m)
	if err != nil {
		return nil, err
	}
	var framed []byte
	for p := range wire.Packets(packet) {
		if framed, err = l.encoder.Append(framed, p, l.limit); err != nil {
			return nil, fmt.Errorf("frame %T: %w", m, err)
		}
	}
	return framed, nil
}

func (s *site) packetID(state, direction, name string) (int32, bool) {
	id := slices.Index(s.data.Packets[state+"."+direction], name)
	return int32(id), id >= 0
}

func (s *site) packetRules() map[int32]network.Rule {
	rules, unknown := map[int32]network.Rule{}, []string{}
	for _, name := range slices.Sorted(maps.Keys(s.settings.PacketLimit.Own)) {
		if id, ok := s.packetID("play", "serverbound", strings.TrimPrefix(name, "minecraft:")); ok {
			rules[id] = network.Rule(s.settings.PacketLimit.Own[name])
		} else {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		s.log.Warnf("packet-limiter.overrides names packets that players do not send in Minecraft %s: %s", s.data.Version.Name, strings.Join(unknown, ", "))
	}
	return rules
}

func (s *site) loginOptions() login.Options {
	c, d := s.settings, s.data
	o := login.Options{
		Data: d, Packets: s.packetID, Transfers: func() bool { return s.current.Load().AcceptsTransfers }, AnyName: !c.CheckNames, Threshold: c.CompressionThreshold, Brand: brand,
		Pack: c.ResourcePack, OutdatedClient: c.Kick.OutdatedClient, OutdatedServer: c.Kick.OutdatedServer,
		Custom: func(name, entry key.Key) bool {
			r := d.Reg[name]
			id := int(r.ID(entry))
			return id >= 0 && id < len(r.Custom) && r.Custom[id]
		},
		Value: func(name, entry key.Key) any {
			r := d.Reg[name]
			id := int(r.ID(entry))
			if id < 0 || id >= len(r.Wire) {
				return nil
			}
			reader := wire.NewReader(r.Wire[id])
			v := reader.NBT()
			if reader.Err() != nil {
				return nil
			}
			return v
		},
	}
	if c.CodeOfConduct {
		o.Conduct = s.conduct()
	}
	o.Auth = auth.Offline{}
	switch {
	case c.Velocity.Enabled:
		o.Proxy, o.Online = auth.Velocity{Secret: []byte(c.Velocity.Secret)}, c.Velocity.Online
	case c.BungeeCord.Enabled:
		o.Proxy, o.Online = auth.Bungee{}, c.BungeeCord.Online
	case c.OnlineMode:
		mojang := auth.NewMojang()
		mojang.Client, mojang.Down, mojang.CheckAddr = s.directory.Client, c.Kick.AuthenticationDown, c.SameAddress
		mojang.Directory = s.directory
		o.Auth, o.Online = mojang, true
	}
	return o
}

// rules translates the configuration into what the game wants to know.
func (s *site) rules(f *archive, c *config.Config) (game.Options, error) {
	lands := &lands{site: s, config: c, level: f.level, known: map[key.Key]*land{}}
	main, err := lands.of(overworld, c.LevelName)
	if err != nil {
		return game.Options{}, err
	}
	permissions, err := permissionsOf(c)
	if err != nil {
		s.log.Warnf("%v", err)
	}
	permissions.Flat = c.FlatOperators
	aliases, err := cmds.ParseAliases(map[string]any{"aliases": plainLists(c.Aliases)})
	if err != nil {
		s.log.Warnf("%v", err)
	}
	online, proxied := c.OnlineMode, c.Velocity.Enabled || c.BungeeCord.Enabled
	if proxied {
		online = c.Velocity.Enabled && c.Velocity.Online || !c.Velocity.Enabled && c.BungeeCord.Online
	}
	autosave := uint64(c.AutoSaveInterval)
	players := autosave
	if c.PlayerSaveInterval >= 0 {
		players = uint64(c.PlayerSaveInterval)
	}
	if !c.Save.Players {
		players = 0
	}
	accounts := &accounts{names: f.names, online: online}
	convert, err := s.converter(f)
	if err != nil {
		return game.Options{}, err
	}
	terrain := watchLand(s.helper)
	if os.Getenv("GOPHER_NATIVE_WORLDGEN") == "1" {
		var seed int64
		if c.Seed != nil {
			seed = *c.Seed
		}
		native, err := worldgen.New(worldgen.Options{
			Seed:          seed,
			Data:          s.data,
			AntiSeedCrack: main.AntiSeedCrack,
			Carve:         true,
			Decorate:      true,
			Fallback:      terrain,
		})
		if err != nil {
			s.log.Warnf("native worldgen unavailable, falling back to helper: %v", err)
		} else {
			terrain = native
			s.log.Infof("native Go worldgen enabled (anti-seed-crack=%v)", main.AntiSeedCrack)
		}
	}
	o := game.Options{
		Engine: s.server.Engine(), Stop: func() { s.server.Stop(server.Command) }, Restart: s.restart, Reload: s.reload, Clock: clock.Now, Pool: s.pool, Background: s.background,
		Workers: s.helpers, Slots: s.arena, Log: s.log, Version: buildinfo.String(), Newer: s.newer, Data: s.data,
		Memory: s.memory, Usage: s.usage, Machine: s.machine, Profiler: profiler{s}, Blame: s.blame,
		Levels: helped{f.level, s.helper, s.guests, lands, s.log, &root{}, s.shares, convert}, Chunks: f.chunks, Players: f.level.Players(f.names).WithAdvancements(c.Save.Advancements), Lists: f.lists,
		Sessions: session.Settings{
			MOTD: c.MOTD, Icon: s.icon(), VersionName: brand + " " + s.data.Version.Name, Contact: c.Contact, Links: s.links(), Hidden: !c.Status, Anonymous: c.HideOnlinePlayers,
			Max: c.MaxPlayers, Joins: c.JoinsPerTick, Online: online, Secure: c.SecureChat && !proxied, Direct: !proxied, View: int32(main.ViewDistance), Simulation: int32(main.SimulationDistance), Whitelist: c.Whitelist,
			AllowFlight: c.AllowFlight, MovedTooQuickly: c.MovedTooQuickly, MovedWrongly: c.MovedWrongly, IdleTimeout: c.IdleTimeout,
			Autosave: players, LogCommands: c.LogCommands, HideAddrs: !c.LogIPs,
			Sample: cmp.Or(c.StatusSample, -1), ChatLines: cmp.Or(c.ChatLines, -1), CommandLines: cmp.Or(c.CommandLines, -1), Unlimited: c.FreeCommands, NoTab: !c.TabCompletion,
			Tabs: session.Spam(c.TabLimit), Recipes: session.Spam(c.RecipeLimit), NoLegacy: !c.OldStatus, Doors: c.Doors,
			Full: c.Kick.ServerFull, NotWhitelisted: c.Kick.Whitelist, Flying: c.Kick.FlyingPlayer, FlyingVehicle: c.Kick.FlyingVehicle, Closed: c.Kick.Shutdown,
		},
		World: lands.world, Terrain: terrain, Closed: map[key.Key]bool{nether: !c.Nether, theEnd: !c.End},
		SendRate: chunkRate(c), MakeRate: float32(max(c.MakeRate, 0)), Chained: c.NeighborUpdates, Frozen: frozen(c), SaveEvery: autosave,
		Mode: c.Gamemode, ForceMode: c.ForceGamemode, OpLevel: c.OpLevel, FunctionLevel: &c.FunctionLevel,
		SpawnProtection: c.SpawnProtection, BonusChest: s.line.BonusChest, NoCollisions: !c.PlayerCollisions, QuietConsole: !c.TellConsole, QuietRemote: !c.TellRemote,
		Permissions: permissions, Aliases: aliases, Namespaces: c.NamespacedCommands, Statistics: c.Save.Stats, VanillaOrders: c.VanillaOrders, SilentOrders: c.SilentCommandBlocks, Enforced: c.EnforceWhitelist, Relist: f.guests.Reload, Keep: f.keeper.Keep,
		Known: accounts.known, Joined: accounts.joined, Advancements: game.Advancements{Disabled: c.DisabledAdvancements, Strict: c.StrictAdvancements, Unsaved: !c.Save.Advancements},
		PauseAfter: c.PauseWhenEmpty, DoublingPortals: c.Exploits.PortalDuplication, Obituaries: game.Obituaries{Named: c.LogNamedDeaths, Villagers: c.LogVillagerDeaths},
		Books: container.BookLimit{Page: c.BookPage, Share: c.BookShare, Texts: c.Texts}, Hidden: hiddenItems(c), SharedTime: c.SharedTime, Forced: forcedStats(c), NoEmptyTeams: !c.EmptyTeams, VisitAll: c.VisitorsAnywhere, LuckyLoot: c.LuckyLoot,
		Ways: cmds.Ways{RidePlayers: c.RidePlayers, AskDimensions: c.AskDimensions, BookSelectors: c.BookSelectors, QuietErrors: !c.ExplainMistakes},
	}
	if c.Unknown != nil {
		o.Unknown = &c.Unknown.Text
	}
	if !s.line.SafeMode {
		o.Datapacks = s.shelf
	}
	if s.host != nil {
		o.Plugins = s.pluginAccess(online)
	}
	if online {
		directory := s.directory
		o.Lookup = profiles.Service{Client: directory.Client, Where: func(ctx context.Context) (string, string, error) {
			at, err := directory.Services(ctx)
			return at.Name, at.Names, err
		}}.Lookup
		if directory.Elsewhere.Checks() {
			s.chatKeys = auth.NewKeys(directory, chatKeysFile, s.log.Warnf)
			go s.chatKeys.Await(context.Background()) // so that there is less to wait for at the end of the start
			o.Notary = s.chatKeys
		}
		if elsewhere := directory.Elsewhere.String(); elsewhere != "" {
			s.log.Infof("%s knows the accounts of players, not Mojang", elsewhere)
		}
	}
	return o, nil
}

// memory leaves out what the arena has from the system but does not need at the moment.
func (s *site) memory() (used, limit int64) {
	m := s.arena.Stats()
	return m.Used, min(m.Limit, s.shares.WorldLimit())
}

func (s *site) icon() []byte {
	content, err := os.ReadFile(iconFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil {
		shape, problem := png.DecodeConfig(bytes.NewReader(content))
		if err = problem; err == nil && (shape.Width != iconSide || shape.Height != iconSide) {
			err = fmt.Errorf("it is %dx%d instead of %dx%d", shape.Width, shape.Height, iconSide, iconSide)
		}
	}
	if err != nil {
		s.log.Warnf("%s is not shown: %v", iconFile, err)
		return nil
	}
	return content
}

// seldom passes on one error in a while, because some come with every packet.
func seldom(warnf func(string, ...any)) func(error) {
	var last atomic.Int64
	last.Store(math.MinInt64)
	return func(err error) {
		now, before := int64(clock.Now()), last.Load()
		if (before == math.MinInt64 || now-before >= int64(complaints)) && last.CompareAndSwap(before, now) {
			warnf("%v", err)
		}
	}
}
