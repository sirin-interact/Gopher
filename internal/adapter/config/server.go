package config

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	maxDistance    = 32
	maxWorldSize   = 29999984
	maxIdleMinutes = 100 * 365 * 24 * 60
)

// Properties is server.properties.
type Properties struct {
	Host string // empty for every address, "unix:" and a path for a socket file
	Port uint16

	OnlineMode           bool
	SecureChat           bool // players with an account have to sign what they say
	Whitelist            bool
	EnforceWhitelist     bool
	AcceptsTransfers     bool
	MaxPlayers           int
	LoginsPerIP          int           // connections of one address that are not in the game yet, 0 or less for no limit
	IdleTimeout          time.Duration // 0 for never
	PauseWhenEmpty       int           // seconds without players after which the worlds stand still, not more than 0 for never
	CompressionThreshold int           // negative for never
	PacketRate           int           // packets a player may send in a second, 0 for no limit besides PacketLimit
	SameAddress          bool          // players must log in to their account from the address that connects
	LogIPs               bool

	Status            bool // answer the server list
	HideOnlinePlayers bool
	MOTD              text.Text
	ResourcePack      *out.Pack // nil without one
	OldStatus         bool      // also for clients before 1.7
	Doors             []string  // what has to stand before the @ in the address that a player types, nil when it does not matter
	Contact           string    // for owners of server lists
	BugReports        string    // address of the page where players report bugs
	CodeOfConduct     bool      // players have to agree to the files of a folder before they join

	Management Management
	RCON       RCON
	Query      Query

	Difficulty              uint8 // 0 peaceful to 3 hard
	Gamemode                uint8 // 0 survival, 1 creative, 2 adventure, 3 spectator
	ForceGamemode           bool
	Hardcore                bool
	AllowFlight             bool
	SpawnProtection         int // blocks
	ViewDistance            int
	SimulationDistance      int
	EntityRange             int // percent
	OpLevel, FunctionLevel  int
	TellConsole, TellRemote bool // operators read what the console and RCON do
	ChatLines, CommandLines int  // that a player can write at once, 0 for no limit

	LevelName         string
	LevelType         key.Key
	GeneratorSettings string // of flat worlds, as JSON
	Structures        bool
	InitialPacks      []string // datapacks that a new world begins with
	InitialOff        []string // and those that it leaves out
	Seed              *int64   // nil for a random one
	MaxWorldSize      int
	NeighborUpdates   int // longest chain, negative for no limit
	SyncChunkWrites   bool
	RegionCompression string // deflate, lz4 or none
}

type RCON struct {
	Enabled  bool
	Host     string // empty for every address
	Port     uint16
	Password string
}

// Query is for monitoring programs.
type Query struct {
	Enabled bool
	Host    string // empty for every address
	Port    uint16
}

// Address is where the server listens.
func (p Properties) Address() string {
	if p.SocketFile() {
		return p.Host
	}
	return net.JoinHostPort(p.Host, strconv.Itoa(int(p.Port)))
}

// SocketFile reports whether only programs of this machine can connect.
func (p Properties) SocketFile() bool { return strings.HasPrefix(p.Host, unixSocket) }

const unixSocket = "unix:"

func separated(list string) (names []string) {
	for name := range strings.SplitSeq(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// Management is the server for programs that speak the management protocol.
type Management struct {
	Enabled            bool
	Host               string
	Port               uint16
	Secret             string
	Origins            []string // of web pages
	TLS                bool
	Keystore, Password string
	Heartbeat          int // seconds, 0 for none
}

func (s *settings) server(version string) Properties {
	p := Properties{
		AcceptsTransfers: s.flag("accepts-transfers", false),
		AllowFlight:      s.flag("allow-flight", false),
		TellConsole:      s.flag("broadcast-console-to-ops", true),
		TellRemote:       s.flag("broadcast-rcon-to-ops", true),
		ChatLines:        s.number("chat-spam-threshold-seconds", 10, 0, maxIdleMinutes),
		CommandLines:     s.number("command-spam-threshold-seconds", 10, 0, maxIdleMinutes),
		PacketRate:       s.number("rate-limit", 0, 0, math.MaxInt32),
		SameAddress:      s.flag("prevent-proxy-connections", false),
		Difficulty:       uint8(s.choice("difficulty", 1, "peaceful", "easy", "normal", "hard")),
		RCON: RCON{
			Enabled:  s.flag("enable-rcon", false),
			Password: s.text("rcon.password", ""),
			Port:     uint16(s.number("rcon.port", 25575, 0, math.MaxUint16)),
		},
		Query: Query{
			Enabled: s.flag("enable-query", false),
			Port:    uint16(s.number("query.port", 25565, 0, math.MaxUint16)),
		},
		Management: Management{
			Enabled:   s.flag("management-server-enabled", false),
			Host:      s.text("management-server-host", "localhost"),
			Port:      uint16(s.number("management-server-port", 0, 0, math.MaxUint16)),
			Secret:    s.text("management-server-secret", ""),
			Origins:   separated(s.free("management-server-allowed-origins", "")),
			TLS:       s.flag("management-server-tls-enabled", true),
			Keystore:  s.free("management-server-tls-keystore", ""),
			Password:  s.free("management-server-tls-keystore-password", ""),
			Heartbeat: s.number("status-heartbeat-interval", 0, 0, math.MaxInt32),
		},
		Status:               s.flag("enable-status", true),
		EnforceWhitelist:     s.flag("enforce-whitelist", false),
		EntityRange:          s.number("entity-broadcast-range-percentage", 100, 10, 1000),
		ForceGamemode:        s.flag("force-gamemode", false),
		Gamemode:             uint8(s.choice("gamemode", 0, registry.GameModes[:]...)),
		Hardcore:             s.flag("hardcore", false),
		HideOnlinePlayers:    s.flag("hide-online-players", false),
		LevelName:            s.text("level-name", "world"),
		Seed:                 parseSeed(s.text("level-seed", "")),
		LevelType:            s.levelType(),
		GeneratorSettings:    s.text("generator-settings", "{}"),
		Structures:           s.flag("generate-structures", true),
		InitialPacks:         separated(s.text("initial-enabled-packs", "vanilla")),
		InitialOff:           separated(s.text("initial-disabled-packs", "")),
		LogIPs:               s.flag("log-ips", true),
		LoginsPerIP:          s.number("max-logins-per-ip", 64, -1, math.MaxInt32),
		MaxPlayers:           s.number("max-players", 20, 0, math.MaxInt32),
		MaxWorldSize:         s.number("max-world-size", maxWorldSize, 1, maxWorldSize),
		NeighborUpdates:      s.number("max-chained-neighbor-updates", 1_000_000, math.MinInt32, math.MaxInt32),
		MOTD:                 text.Plain(s.free("motd", "A Minecraft Server")),
		CompressionThreshold: s.number("network-compression-threshold", 256, -1, math.MaxInt32),
		OnlineMode:           s.flag("online-mode", true),
		SecureChat:           s.flag("enforce-secure-profile", true),
		OpLevel:              s.number("op-permission-level", 4, 0, 4),
		FunctionLevel:        s.number("function-permission-level", 2, 0, 4),
		IdleTimeout:          time.Duration(s.number("player-idle-timeout", 0, 0, maxIdleMinutes)) * time.Minute,
		PauseWhenEmpty:       s.number("pause-when-empty-seconds", -1, math.MinInt32, math.MaxInt32),
		RegionCompression:    s.regionCompression(),
		ResourcePack:         s.resourcePack(),
		OldStatus:            s.flag("enable-legacy-status", true),
		Doors:                separated(s.free("allowed-connection-ids", "")),
		Contact:              s.free("status-contact-details", ""),
		BugReports:           s.word("bug-report-link", ""),
		CodeOfConduct:        s.flag("enable-code-of-conduct", false),
		Host:                 s.word("server-ip", ""),
		Port:                 uint16(s.number("server-port", 25565, 0, math.MaxUint16)),
		SimulationDistance:   s.number("simulation-distance", 10, 0, maxDistance),
		SpawnProtection:      s.number("spawn-protection", 16, 0, math.MaxInt32),
		SyncChunkWrites:      s.flag("sync-chunk-writes", true),
		ViewDistance:         s.number("view-distance", 10, 2, maxDistance),
		Whitelist:            s.flag("white-list", atLeast(version, "26.3")),
	}
	if p.RCON.Host = p.Host; p.SocketFile() {
		p.RCON.Host = "127.0.0.1"
	}
	p.Query.Host = p.RCON.Host
	if v, ok := s.find("rcon.ip"); ok && strings.TrimSpace(v.Value) != "" {
		p.RCON.Host = strings.TrimSpace(v.Value)
	}
	return p
}

func (s *settings) regionCompression() string {
	kinds := []string{"deflate", "lz4", "none"}
	return kinds[s.choice("region-file-compression", 0, kinds...)]
}

var identifier = regexp.MustCompile(`^[a-z0-9_.-]+:[a-z0-9_./-]+$`)

func (s *settings) levelType() key.Key {
	const usual = "minecraft:normal"
	name := strings.ToLower(s.word("level-type", usual))
	switch name {
	case "default":
		name = "normal"
	case "largebiomes":
		name = "large_biomes"
	}
	name = string(key.Named(name))
	if !identifier.MatchString(name) {
		s.warnf("level-type %q is not the name of a world type, so %s is used", name, usual)
		name = usual
	}
	return key.Key(name)
}

// parseSeed treats words like the game: their Java hash is the seed.
func parseSeed(word string) *int64 {
	word = strings.TrimSpace(word)
	if word == "" {
		return nil
	}
	seed, err := strconv.ParseInt(word, 10, 64)
	if err != nil {
		var hash int32
		for _, unit := range utf16.Encode([]rune(word)) {
			hash = 31*hash + int32(unit)
		}
		seed = int64(hash)
	}
	return &seed
}

func (s *settings) resourcePack() *out.Pack {
	url, sha1, id := s.word("resource-pack", ""), s.word("resource-pack-sha1", ""), s.word("resource-pack-id", "")
	prompt := s.component("resource-pack-prompt")
	required := s.flag("require-resource-pack", false)
	if url == "" {
		return nil
	}
	pack := &out.Pack{ID: nameUUID(url), URL: url, SHA1: strings.ToLower(sha1), Required: required, Prompt: prompt}
	if sum, err := hex.DecodeString(sha1); err != nil || len(sum) != 20 && sha1 != "" {
		s.warnf("resource-pack-sha1 is not a SHA-1 sum and is not sent, so players download the resource pack more often")
		pack.SHA1 = ""
	}
	if id != "" {
		raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		if err != nil || len(raw) != len(pack.ID) {
			s.warnf("resource-pack-id is not a UUID, so one is derived from the address")
		} else {
			pack.ID = [16]byte(raw)
		}
	}
	return pack
}

// nameUUID is the version 3 UUID that Java derives from a name without a namespace.
func nameUUID(name string) [16]byte {
	id := md5.Sum([]byte(name))
	id[6] = id[6]&0x0f | 0x30
	id[8] = id[8]&0x3f | 0x80
	return id
}

// component reads a message that server.properties writes as JSON.
func (s *settings) component(name string) *text.Text {
	source := s.text(name, "")
	if source == "" {
		return nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(source), &parsed); err != nil {
		s.warnf("%s is not valid JSON and is shown as it is: %v", name, err)
		parsed = source
	}
	return &text.Text{Value: toNBT(parsed)}
}

func toNBT(v any) any {
	switch v := v.(type) {
	case bool:
		if v {
			return int8(1)
		}
		return int8(0)
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= math.MaxInt32 {
			return int32(v)
		}
		return v
	case string:
		return v
	case []any:
		list := nbt.NewList(nbt.CompoundKind)
		for _, item := range v {
			value := toNBT(item)
			if _, ok := value.(*nbt.Compound); !ok {
				value = nbt.NewCompound().Put("text", fmt.Sprint(item))
			}
			list.Append(value)
		}
		return list
	case map[string]any:
		c := nbt.NewCompound()
		for name, field := range v {
			c.Put(name, toNBT(field))
		}
		return c
	}
	return ""
}
