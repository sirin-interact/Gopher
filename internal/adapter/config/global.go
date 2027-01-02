package config

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"go.yaml.in/yaml/v3"
)

// Global is paper-global.yml.
type Global struct {
	Save struct{ Players, Stats, Advancements bool }

	DisabledAdvancements []string // names, "minecraft:*" or "*"
	StrictAdvancements   bool     // worlds of plugins do not count as the dimension whose type they have

	MovedTooQuickly  float64 // multiplier of the allowed speed
	MovedWrongly     float64 // tolerated squared distance
	PlayerCollisions bool
	ChunkRate        float64 // chunks that a player gets in a second, negative for no limit
	MakeRate         float64 // new chunks that are made for a player in a second, negative for no limit
	LoadRate         float64 // chunks that are read for a player in a second, negative for no limit

	TabCompletion       bool
	NamespacedCommands  bool // list "plugin:command" too
	LogCommands         bool
	LogNamedDeaths      bool // of beings
	LogVillagerDeaths   bool
	ConsoleMayAll       bool // the console has every permission
	SilentCommandBlocks bool
	FreeCommands        []string // a player may repeat these without end

	Kick            Kick
	RidePlayers     bool // /ride also puts somebody on a player
	AskDimensions   bool // clients ask for the names of dimensions
	SuggestPlayers  bool // where a plugin suggests nothing
	ExplainMistakes bool // in commands, to players
	BookSelectors   bool // written books may contain them
	QuitAsDisplayed bool // the message about it has the name that plugins have given
	SharedTime      bool // all worlds follow one clock

	NoPermission string // in MiniMessage
	Unknown      *Reply // to a command that nobody knows, nil for the message of the game

	// Exploits are bugs of the game that Paper mends unless the owner wants them.
	Exploits struct{ PistonDuplication, PermanentBlocks, PortalDuplication, HeadlessPistons, TripwireHooks bool }
	// QuickShields leave no pause after a hit that they stop.
	QuickShields bool
	// GearAtOnce lets what a player takes into the hand count before the next tick.
	GearAtOnce bool

	Hidden     HiddenItems
	WholeItems []string // components whose content others get in full, however large it is

	// Blocks that keep their state whatever is next to them, as plugins that make blocks of their own want it.
	FrozenBlocks struct{ Chorus, Mushrooms, Notes, Strings bool }

	OrbGroups     Int                // orbs of experience of different ones never flow together
	ForcedStats   map[string]int     // custom statistics that never change
	Highest       map[string]float64 // of attributes, where it is not that of the game
	Timeout       time.Duration      // after which a server that hangs is ended, 0 for never
	WarnAfter     time.Duration      // of a hang, negative for never
	WarnEvery     time.Duration
	QuietOverload bool   // nobody hears that ticks come late
	Deprecated    string // whether plugins shall warn of what is deprecated: DEFAULT, ON or OFF
	RestartScript string
	// RestartOnCrash also runs the script when the server has crashed or hung.
	RestartOnCrash bool

	BookPage  int     // bytes that the first page of a book may have, 0 for no limit
	BookShare float64 // of them for each page more than for the one before
	Texts     item.TextLimits

	AutoSaveInterval   int // ticks between saves of players and global data, 0 for never
	PlayerSaveInterval int // ticks between saves of a player, negative for that of everything
	CompressionLevel   int // -1 for the default of the library
	ConnectionThrottle time.Duration
	JoinsPerTick       int
	Nether, End        bool
	UserCacheSize      int
	StatusSample       int // names in the server list
	QueryPlugins       bool
	LookForUpdates     bool
	CheckNames         bool
	PacketLimit        PacketLimit
	TabLimit           SpamLimit // requests for suggestions
	RecipeLimit        SpamLimit // clicks in the recipe book
	CatchUp            Int       // ticks that follow each other without a pause after a slow one
	Leniency           float64   // blocks that a client may touch beyond its reach
	EmptyTeams         bool      // are saved
	VisitorsAnywhere   bool      // phantoms, patrols and the like come to all dimensions of the type of the overworld
	LuckyLoot          bool      // luck counts for all loot, not only for what has a quality
	KindTraders        bool      // prices never fall because nobody buys something

	MinimumAPI       string // empty for any
	PermissionsFile  string
	PermissionsFirst bool   // load them before the plugins
	UpdateFolder     string // inside the plugin folder, empty to install no updates
	WorldContainer   string
	Generators       map[string]Generator // by world name

	ProxyProtocol        bool
	Velocity, BungeeCord Forwarding
}

// HiddenItems is what players do not learn of the items of others.
type HiddenItems struct {
	Enabled bool
	All     Hidden
	Models  map[string]Hidden // instead of All
}

type Hidden struct {
	More, Less []string // components
	Count      bool
}

// Kick holds what a player reads when the connection ends. A zero OutdatedClient or OutdatedServer stands for the message of the game.
type Kick struct {
	AuthenticationDown, ConnectionThrottle, FlyingPlayer, FlyingVehicle      text.Text
	OutdatedClient, OutdatedServer, Restart, ServerFull, Shutdown, Whitelist text.Text
}

// Reply is a message in both of its forms. An empty one is not sent.
type Reply struct {
	Text  text.Text
	Codes string // with section signs
}

// PacketLimit ends connections that send more than Rate packets per second, measured over Interval.
type PacketLimit struct {
	Rate     float64 // 0 for no limit
	Interval time.Duration
	Drop     bool // drop packets instead of ending the connection
	Message  text.Text
	Own      map[string]PacketRule // for kinds of packets, by their names
}

type PacketRule struct {
	Rate     float64
	Interval time.Duration
	Drop     bool
}

// SpamLimit is how much of something a client may ask for. The count rises by Step each time and falls by one per tick. Without Most there is no limit.
type SpamLimit struct{ Step, Most int }

// Forwarding is the way a proxy tells who a player is.
type Forwarding struct {
	Enabled bool
	Online  bool // the proxy checks accounts
	Secret  string
}

func (s *settings) global(version string) Global {
	warnAfter, warnEvery := s.earlyWarning()
	g := Global{
		MovedTooQuickly:  s.decimal("anticheat.moved-too-quickly-multiplier", 10),
		MovedWrongly:     s.decimal("anticheat.moved-wrongly-threshold", 0.0625),
		PlayerCollisions: s.flag("collisions.enable-player-collisions", true),
		ChunkRate:        s.decimal("chunk-loading-basic.player-max-chunk-send-rate", 75),
		MakeRate:         s.decimal("chunk-loading-basic.player-max-chunk-generate-rate", -1),
		LoadRate:         s.decimal("chunk-loading-basic.player-max-chunk-load-rate", 100),

		TabCompletion:       s.flag("commands.tab-completion", true),
		SilentCommandBlocks: s.flag("commands.silent-command-block-console", false),
		NamespacedCommands:  s.flag("commands.send-namespaced-commands", true),
		RidePlayers:         s.flag("commands.ride-command-allow-player-as-vehicle", false),
		AskDimensions:       s.flag("commands.server-side-dimension-suggestions", true),
		SuggestPlayers:      s.flag("commands.suggest-player-names-when-null-tab-completions", true),
		ExplainMistakes:     s.flag("messages.send-command-parse-failure-message", true),
		BookSelectors:       s.flag("item-validation.resolve-selectors-in-books", false),
		QuitAsDisplayed:     s.flag("messages.use-display-name-in-quit-message", false),
		SharedTime:          s.flag("time.affects-all-worlds", false),
		LogCommands:         s.flag("logging.command-execution", true),
		LogNamedDeaths:      s.flag("logging.named-living-entity-deaths", true),
		LogVillagerDeaths:   s.flag("logging.villager-deaths", true),
		ConsoleMayAll:       s.flag("console.has-all-permissions", false),

		Kick: s.kick(version),
		NoPermission: s.free("messages.no-permission", "<red>I'm sorry, but you do not have permission to perform this command. "+
			"Please contact the server administrators if you believe that this is in error."),

		Highest:       s.highest(),
		Timeout:       time.Duration(max(0, s.number("watchdog.timeout-seconds", 60, -1, math.MaxInt32))) * time.Second,
		WarnAfter:     warnAfter,
		WarnEvery:     warnEvery,
		QuietOverload: !s.flagElsewhere(overloadWarning, true),
		Deprecated:    []string{"DEFAULT", "ON", "OFF"}[s.choice("misc.deprecated-verbose", 0, byGame, "true", "false")],
		RestartScript: s.free("watchdog.restart-script", "./start.sh"), RestartOnCrash: s.flag("watchdog.restart-on-crash", true),

		AutoSaveInterval:   s.number("misc.auto-save-interval", 6000, 0, math.MaxInt32),
		PlayerSaveInterval: s.number("players.auto-save.rate", -1, -1, math.MaxInt32),
		CompressionLevel:   -1,
		ConnectionThrottle: time.Duration(max(0, s.number("misc.connection-throttle", 4000, -1, math.MaxInt32))) * time.Millisecond,
		JoinsPerTick:       s.number("misc.max-joins-per-tick", 5, 1, math.MaxInt32),
		Nether:             s.flag("misc.enable-nether", true),
		End:                s.flag("misc.enable-end", true),
		UserCacheSize:      s.number("players.user-cache-size", 1000, 0, math.MaxInt32),
		QueryPlugins:       s.flag("misc.query-plugins", true),
		LookForUpdates:     s.flag("update-checker.enabled", true),
		StatusSample:       s.number("players.sample-count", 12, 0, math.MaxInt32),
		CheckNames:         s.flag("unsupported-settings.perform-username-validation", true),
		PacketLimit: PacketLimit{
			Rate:     max(0, s.decimal("packet-limiter.all-packets.max-packet-rate", 500)),
			Interval: time.Duration(min(max(0, s.decimal("packet-limiter.all-packets.interval", 7)), 3600) * float64(time.Second)),
			Drop:     s.choice("packet-limiter.all-packets.action", 0, "KICK", "DROP") == 1,
			Message:  s.message("packet-limiter.kick-message", "<red><lang:disconnect.exceeded_packet_rate>", ""),
			Own:      s.packetRules("packet-limiter.overrides"),
		},
		TabLimit:    SpamLimit{s.number("spam-limiter.tab-spam-increment", 1, 0, math.MaxInt16), s.number("spam-limiter.tab-spam-limit", 500, 0, math.MaxInt32)},
		RecipeLimit: SpamLimit{s.number("spam-limiter.recipe-spam-increment", 1, 0, math.MaxInt16), s.number("spam-limiter.recipe-spam-limit", 20, 0, math.MaxInt32)},
		CatchUp:     s.optional("misc.catchup-ticks", byGame, 0),
		Leniency:    s.decimalOr("misc.client-interaction-leniency-distance", byGame, 3),
		EmptyTeams:  s.flag("scoreboards.save-empty-scoreboard-teams", true),
		LuckyLoot:   s.flag("misc.use-alternative-luck-formula", false),

		VisitorsAnywhere: s.flag("misc.use-dimension-type-for-custom-spawners", false),

		KindTraders: s.flag("misc.prevent-negative-villager-demand", false),

		MinimumAPI:       s.text("misc.minimum-api", "none"),
		PermissionsFile:  s.text("misc.permissions-file", "permissions.yml"),
		PermissionsFirst: s.flag("misc.load-permissions-yml-before-plugins", true),
		UpdateFolder:     s.free("misc.update-folder", "update"),
		WorldContainer:   s.text("misc.world-container", "."),

		ProxyProtocol: s.flag("proxies.proxy-protocol", false),
		Velocity: Forwarding{
			Enabled: s.flag("proxies.velocity.enabled", false),
			Online:  s.flag("proxies.velocity.online-mode", true),
			Secret:  s.text("proxies.velocity.secret", ""),
		},
		BungeeCord: Forwarding{
			Enabled: s.flag("proxies.bungee-cord.enabled", false),
			Online:  s.flag("proxies.bungee-cord.online-mode", true),
		},
	}
	s.flag(belowZero, true) // which each world reads, because spigot.yml has it for each
	g.Hidden = s.hidden()
	g.WholeItems = s.list("unsupported-settings.oversized-item-component-sanitizer.dont-sanitize", []string{}...)
	g.Exploits.PistonDuplication = s.flag("unsupported-settings.allow-piston-duplication", false)
	g.Exploits.PermanentBlocks = s.flag("unsupported-settings.allow-permanent-block-break-exploits", false)
	g.Exploits.PortalDuplication = s.flag("unsupported-settings.allow-unsafe-end-portal-teleportation", false)
	g.Exploits.HeadlessPistons = s.flag("unsupported-settings.allow-headless-pistons", false)
	g.Exploits.TripwireHooks = s.flag("unsupported-settings.skip-tripwire-hook-placement-validation", false)
	g.QuickShields = s.flag("unsupported-settings.skip-vanilla-damage-tick-when-shield-blocked", false)
	g.GearAtOnce = s.flag("unsupported-settings.update-equipment-on-player-actions", true)
	g.FrozenBlocks.Chorus = s.flag("block-updates.disable-chorus-plant-updates", false)
	g.FrozenBlocks.Mushrooms = s.flag("block-updates.disable-mushroom-block-updates", false)
	g.FrozenBlocks.Notes = s.flag("block-updates.disable-noteblock-updates", false)
	g.FrozenBlocks.Strings = s.flag("block-updates.disable-tripwire-updates", false)
	g.Save.Players = !s.flag("players.disable-saving", false)
	g.Save.Stats = !s.flag("stats.disable-saving", false)
	g.Save.Advancements = !s.flag("advancements.disable-saving", false)
	g.OrbGroups = s.optional("misc.xp-orb-groups-per-area", byGame, 1)
	g.ForcedStats = s.numbers("stats.forced-custom-stat-values", map[string]int{})
	g.DisabledAdvancements = s.list("advancements.disabled", []string{}...)
	g.StrictAdvancements = s.flag("advancements.strict-dimension-check", false)
	free, commands := s.flag("spam-limiter.commands.enabled", false), s.list("spam-limiter.commands.exclusions", "/skill")
	if free {
		g.FreeCommands = commands
	}
	if level := s.optional("misc.compression-level", byGame, 0); level.Set {
		g.CompressionLevel = min(level.Value, 9)
	}
	const page = 2560
	limit := read(s, "item-validation.book-size.page-max", Int{page, true}, page, func(v value) (Int, error) {
		if v.Value == "disabled" {
			return Int{}, nil
		}
		n, err := v.number()
		if err == nil && n < 1 {
			err = fmt.Errorf("%d is less than 1", n)
		}
		return Int{n, true}, err
	})
	g.BookPage, g.BookShare = limit.Value, min(max(s.decimal("item-validation.book-size.total-multiplier", 0.98), 0.3), 1)
	letters := func(key string, usual int) int { return s.number("item-validation."+key, usual, 1, math.MaxInt32) }
	g.Texts = item.TextLimits{
		Author: letters("book.author", item.UsualTexts.Author), Page: letters("book.page", item.UsualTexts.Page), Title: letters("book.title", item.UsualTexts.Title),
		Name: letters("display-name", item.UsualTexts.Name), Line: letters("lore-line", item.UsualTexts.Line),
	}
	if v, ok := s.find(unknownCommand); ok && v.Kind == yaml.ScalarNode {
		codes := strings.ReplaceAll(ampersandCodes.ReplaceAllString(v.Value, "§$1"), `\n`, "\n")
		shown, _ := section.parse(codes)
		g.Unknown = &Reply{shown, codes}
	}
	if g.MinimumAPI == "none" {
		g.MinimumAPI = ""
	}
	return g
}

const (
	recipeClick = "minecraft:place_recipe"
	leastHang   = 2 * time.Second // the rest between two ticks at the slowest rate is shorter
)

// earlyWarning returns when a server that hangs says so and how often. Without a time between two warnings there are none.
func (s *settings) earlyWarning() (after, every time.Duration) {
	every = time.Duration(s.number("watchdog.early-warning-every", 5000, -1, math.MaxInt32)) * time.Millisecond
	after = time.Duration(s.number("watchdog.early-warning-delay", 10000, -1, math.MaxInt32)) * time.Millisecond
	if after <= 0 || every <= 0 {
		return -1, 0
	}
	return max(after, leastHang), every
}

func (s *settings) packetRules(key string) map[string]PacketRule {
	second := float64(time.Second)
	usual := PacketRule{Rate: 5, Interval: 4 * time.Second, Drop: true}
	written := map[string]any{recipeClick: map[string]any{"action": "DROP", "interval": usual.Interval.Seconds(), "max-packet-rate": usual.Rate}}
	return read(s, key, map[string]PacketRule{recipeClick: usual}, written, func(v value) (map[string]PacketRule, error) {
		if v.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s is not a group of settings", v)
		}
		rules := map[string]PacketRule{}
		entries(v.Node, func(name string, n *yaml.Node) {
			one := &settings{layers: []layer{{file: v.in.file, root: n, prefix: v.key + "." + name + "."}}, warnf: s.warnf}
			r := PacketRule{Rate: max(0, one.decimal("max-packet-rate", 0)), Drop: one.choice("action", 0, "KICK", "DROP") == 1}
			if r.Interval = time.Duration(min(max(0, one.decimal("interval", 0)), 3600) * second); r.Rate > 0 && r.Interval > 0 {
				rules[packetName(name)] = r
			}
		})
		return rules, nil
	})
}

// packetName also understands the names of classes in older files, such as ServerboundPlaceRecipePacket.
func packetName(name string) string {
	class, ok := strings.CutPrefix(name, "Serverbound")
	if class, ok = strings.CutSuffix(class, "Packet"); !ok || class == "" {
		return name
	}
	var b strings.Builder
	for i, c := range class {
		if c >= 'A' && c <= 'Z' && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return "minecraft:" + b.String()
}

func (s *settings) hidden() HiddenItems {
	const prefix = "anticheat.obfuscation.items."
	one := func(s *settings, prefix string, less ...string) Hidden {
		return Hidden{s.list(prefix+"also-obfuscate", []string{}...), s.list(prefix+"dont-obfuscate", less...), s.flag(prefix+"sanitize-count", true)}
	}
	const elytra, worn = "minecraft:elytra", "minecraft:damage" // a broken one looks different
	written := map[string]any{elytra: map[string]any{"also-obfuscate": []string{}, "dont-obfuscate": []string{worn}, "sanitize-count": true}}
	return HiddenItems{
		Enabled: s.flag(prefix+"enable-item-obfuscation", false),
		All:     one(s, prefix+"all-models.", "minecraft:lodestone_tracker"),
		Models: read(s, prefix+"model-overrides", map[string]Hidden{elytra: {[]string{}, []string{worn}, true}}, written, func(v value) (map[string]Hidden, error) {
			if v.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("%s is not a group of settings", v)
			}
			models := map[string]Hidden{}
			entries(v.Node, func(name string, n *yaml.Node) {
				less := []string{}
				if name == elytra {
					less = append(less, worn)
				}
				models[name] = one(&settings{layers: []layer{{file: v.in.file, root: n, prefix: v.key + "." + name + "."}}, warnf: s.warnf}, "", less...)
			})
			return models, nil
		}),
	}
}

func (s *settings) kick(version string) Kick {
	outdated := func(key, usual string) text.Text {
		t := s.message(key, usual, version)
		if v, ok := s.find(key); !ok || v.Value == usual {
			return text.Text{}
		}
		return t
	}
	return Kick{
		AuthenticationDown: s.message("messages.kick.authentication-servers-down", "<lang:multiplayer.disconnect.authservers_down>", ""),
		ConnectionThrottle: s.message("messages.kick.connection-throttle", "Connection throttled! Please wait before reconnecting.", ""),
		FlyingPlayer:       s.message("messages.kick.flying-player", "<lang:multiplayer.disconnect.flying>", ""),
		FlyingVehicle:      s.message("messages.kick.flying-vehicle", "<lang:multiplayer.disconnect.flying>", ""),
		OutdatedClient:     outdated("messages.kick.outdated-client", "<lang:multiplayer.disconnect.outdated_client>"),
		OutdatedServer:     outdated("messages.kick.outdated-server", "<lang:multiplayer.disconnect.outdated_server>"),
		Restart:            s.message("messages.kick.restart", "Server is restarting", ""),
		ServerFull:         s.message("messages.kick.server-full", "<lang:multiplayer.disconnect.server_full>", ""),
		Shutdown:           s.message("messages.kick.shutdown", "<lang:multiplayer.disconnect.server_shutdown>", ""),
		Whitelist:          s.message("messages.kick.whitelist", "<lang:multiplayer.disconnect.not_whitelisted>", ""),
	}
}

// highest reads the limits of attributes. Those of the game are left out.
func (s *settings) highest() map[string]float64 {
	out := map[string]float64{}
	known := map[string]float64{"minecraft:attack_damage": 2048, "minecraft:max_absorption": 2048, "minecraft:max_health": 1024, "minecraft:movement_speed": 1024}
	for name, usual := range known {
		if most := s.decimal("attributes.overrides."+name+".max", usual); most != usual {
			out[name] = most
		}
	}
	if others, ok := s.find("attributes.overrides"); ok {
		entries(others.Node, func(name string, n *yaml.Node) {
			if known[name] != 0 {
				return
			}
			if v := child(n, "max"); v != nil {
				if most, err := (value{v, others.in, name}).decimal(); err == nil {
					out[name] = most
				}
			}
		})
	}
	return out
}
