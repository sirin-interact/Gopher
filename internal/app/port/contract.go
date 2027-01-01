// Package port lists what the application needs from the outside. Adapters implement it, tests fake it.
package port

import (
	"context"
	"errors"
	"net/netip"
	"strconv"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// --- protocol: adapter/protocol -------------------------------------------------------------------------------------

// Codec is one dialect for the play state. Safe for concurrent use. Per-tick messages must not allocate.
type Codec interface {
	Version() registry.Version
	Decode(packet []byte) (in.Message, error)
	// Append may add nothing, one packet or a batch of several. Hand the result to the Framer as it is.
	Append(dst []byte, m out.Message) ([]byte, error)
	AppendChunk(dst []byte, c *world.Column) ([]byte, error)
}

// Framer compresses and prefixes packets. worker selects the zlib writer, so a worker index must not be shared.
type Framer interface {
	Shared(worker int, packet []byte) (*buf.Frame, error)
	Append(worker int, dst, packet []byte) ([]byte, error)
}

// --- network: adapter/network ---------------------------------------------------------------------------------------

// Link is one connection in play state. Queue methods belong to whoever holds the session: the tick goroutine outside the
// publish phase, the worker that claimed the session inside it.
type Link interface {
	ID() uint32
	Remote() netip.AddrPort
	// Queue copies the bytes before it returns.
	Queue(*buf.Frame)
	// QueueChat copies the frame and puts in what is different for every connection. proof is that of the message.
	QueueChat(f *buf.Frame, proof *signed.Message)
	QueueOwn(frame []byte)
	Inject(frame []byte) // any goroutine; merged in front of the next flush
	Pending() int        // bytes in the slow-client backlog
	Close(reason text.Text)
}

// QueueShared offers an immutable frame to a link that can retain a reference.
// The caller still releases its own reference. Other links take a copy.
func QueueShared(l Link, f *buf.Frame) {
	if s, ok := l.(interface{ QueueShared(*buf.Frame) }); ok {
		s.QueueShared(f)
	} else {
		l.Queue(f)
	}
}

// Steady is a Link that may lead through the handlers of plugins. While nobody calls release, they stay as they are, even when the
// client goes. If they are on their way out already, there is a channel in its place, which closes once they are gone.
type Steady interface {
	Keep() (release func(), gone <-chan struct{})
}

// Detour is a Link that may lead through plugins, which hold some packets back for a moment while others overtake them.
type Detour interface {
	// Trail returns nil while no plugin is in the way. Otherwise passed reports whether everything that was queued before the call
	// has had the time to get through. Any goroutine may call it.
	Trail() (passed func() bool)
}

// ChunkLink can also take one shared PLAY chunk with the exact unframed
// packet that produced it (nil on a cache hit). Both are borrowed for the call.
type ChunkLink interface {
	QueueChunk(f *buf.Frame, raw []byte)
}

type Network interface {
	// Flush collects the queued bytes for one write per link. Encryption can batch links from several workers.
	Flush(worker int, links []Link)
	// Dispatch follows the last Flush of a tick. Until then the frames may stay where they are.
	Dispatch()
	Serve(ctx context.Context, d Door) error
}

// Door is implemented by app/session. All methods run on connection goroutines.
type Door interface {
	Status(context.Context, StatusQuery) StatusReply
	// Greeter returns who hears what a client says first when it wants to play, nil for nobody. heard is false when that changes nothing.
	Greeter() func(context.Context, *Greeting) (heard bool, err error)
	// Admit runs after authentication: bans, whitelist, full server, AsyncPlayerPreLoginEvent.
	Admit(context.Context, LoginAttempt) (Admission, error)
	// Receive begins a visit when the client enters the configuration state. again is for somebody who comes back from the game.
	Receive(g Guest, again bool) Visit
	// Join hands the connection to the tick goroutine and returns once the player is in the world.
	Join(context.Context, Link, Player) (Inbox, error)
}

// ErrOver means that a client is not being configured any more.
var ErrOver = errors.New("the configuration is over")

// Guest is a connection in the configuration state. Its methods may be called from any goroutine, and none of them waits.
type Guest interface {
	Remote() netip.AddrPort
	// Send fails with ErrOver when the client is on its way to the play state, and when only that state knows the message.
	Send(out.Message) error
	Close(reason text.Text)
}

// Visit is one pass through the configuration state.
type Visit interface {
	// Prepare runs on a goroutine of its own once the client knows the data of the server, and takes as long as it likes.
	// The client goes on to the play state when it returns nil.
	Prepare(context.Context, Player) error
	// Rules returns those that the player has to agree to before that, an empty text for none. usual are those of the owner. It may wait.
	Rules(ctx context.Context, who Player, usual string) string
	// Hear gets what the client says meanwhile, on the goroutine of the connection. It must not wait.
	Hear(in.Message)
	// Over comes at the end, after Prepare. The error is nil when the player is about to join.
	Over(error)
}

type Inbox interface {
	Push(in.Message) error // error: session over, stop reading
	Closed(err error)      // why the connection is over
}

// ErrReset means that the client has broken its connection off instead of ending it.
var ErrReset = errors.New("the client has broken the connection off")

// Notary asks the service that knows the accounts of players which keys belong to them. Any goroutine may call it.
type Notary interface {
	// Ready reports whether anything can be checked. It does not wait.
	Ready() bool
	// Vouches checks the signature under a claim of the service, and may wait a little for new keys of the service. The error is
	// ErrForged when the service has not signed it, and something else when nobody can know.
	Vouches(ctx context.Context, claim, signature []byte) error
}

var ErrForged = errors.New("the account service has not signed this")

type StatusQuery struct {
	Legacy   bool // a client before 1.7
	Protocol int32
	Host     string
	Remote   netip.AddrPort
}

type StatusReply struct {
	Hidden         bool
	MOTD           text.Text
	Online, Max    int // no number at all when Online is negative
	Sample         []Profile
	Icon           []byte
	VersionName    string
	Protocol       int32 // 0 for that of the server
	EnforcesSecure bool
	Contact        string
}

type Profile struct {
	ID         [16]byte
	Name       string
	Properties []out.Property
}

// Greeting is the first thing that a client says.
type Greeting struct {
	Host      string // as received: proxies and some clients append data
	Remote    netip.AddrPort
	Forwarded bool // the host should tell who the player is
	// Known is an account that nobody else has to check, without its name.
	Known   *Profile
	Refusal text.Text // sends the client away
}

type LoginAttempt struct {
	Profile     Profile
	Remote      netip.AddrPort
	Host        string
	Transferred bool
	Online      bool
	// Cookie asks the client for something it keeps, nil for nothing. Any goroutine may do so, but only while Admit runs.
	Cookie func(key.Key) ([]byte, error)
}

type Admission struct {
	OK      bool
	Reason  text.Text
	Profile Profile // plugins may replace it
}

type Player struct {
	Profile  Profile
	Settings in.Settings
	Brand    string
	Mods     []Mod
	Cookies  map[key.Key][]byte
}

// Mod is what a client says about a change of the game that it has.
type Mod struct {
	Name       key.Key
	Properties []ModProperty
}

type ModProperty struct {
	Name  key.Key
	Value string
}

// Auth verifies a login: Mojang session service, Velocity or BungeeCord forwarding, or offline.
type Auth interface {
	Verify(ctx context.Context, name, serverID string, addr netip.Addr) (Profile, error)
}

// --- storage: adapter/anvil and adapter/store -----------------------------------------------------------------------

type ChunkStore interface {
	// Load returns nil without error when the chunk was never generated. Background goroutines only.
	Load(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error)
	// Freeze copies a column. Tick goroutine only, about 5 us per chunk.
	Freeze(c *world.Column, entities []*nbt.Compound) *world.Image
	Save(ctx context.Context, images []*world.Image) error
	Sync(ctx context.Context, d *world.Dimension) error
	// Hold leaves the files of a dimension as they are from now on, or no longer. What is saved meanwhile is kept aside, where Load finds it.
	// It never waits.
	Hold(d *world.Dimension, on bool)
	// Return puts the chunks of one region file that were kept aside into the files, also those that a server has left that was killed, and
	// reports whether to call it again. While Hold is on it does nothing without an order. These have numbers that grow, and once it has nothing
	// more to do for one, those before it change nothing either. After an error the rest stays aside. Background goroutines only.
	Return(ctx context.Context, d *world.Dimension, order uint64) (more bool, err error)
	// Abandon gives up the images of a closed dimension that could not be saved. Another world may get its name and its folder. What could not
	// go back from aside waits for the next one who opens this world. Background goroutines only.
	Abandon(d *world.Dimension)
	Close() error
}

// Generator fills a chunk that does not exist yet. Plugins, the flat generator and the vanilla helper implement it.
type Generator interface {
	Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error)
}

type PlayerStore interface {
	// Load returns nil for somebody new. See HasPlayed.
	Load(ctx context.Context, id [16]byte) (*nbt.Compound, error)
	Save(ctx context.Context, id [16]byte, data *nbt.Compound) error
	Names(ctx context.Context) (map[[16]byte]string, error)
}

// HasPlayed reports whether the data of a player has more than what lasts when an owner deletes the rest: statistics and advancements.
func HasPlayed(data *nbt.Compound) bool {
	for name := range data.All() {
		if name != "stats" && name != "advancements" {
			return true
		}
	}
	return false
}

type LevelStore interface {
	Open(ctx context.Context) (*LevelInfo, error) // takes session.lock
	Saved(d *world.Dimension, name key.Key) (*nbt.Compound, error)
	PutSaved(d *world.Dimension, name key.Key, data *nbt.Compound) error
	Save(*LevelInfo) error
	Close() error
}

type LevelInfo struct {
	Name       string
	Root       string
	Seed       int64
	GameTime   int64
	Spawn      geom.BlockPos
	SpawnRot   geom.Rot
	Difficulty uint8
	Locked     bool // players cannot choose another difficulty
	Hardcore   bool
	Dimensions []*world.Dimension
	WorldIDs   map[key.Key][16]byte
	Apart      map[key.Key]WorldState // of those dimensions that have a spawn and a difficulty of their own, as on Paper
	Raw        *nbt.Compound
}

type AccessList interface { // ops.json, whitelist.json, banned-*.json
	Get(id string) (Access, bool)
	Put(Access) error
	Remove(id string) error
	Empty() bool // whether All would return no entries
	All() []Access
}

type Access struct {
	ID, Name, Source, Reason string
	Level                    int
	Bypasses                 bool // an operator gets in although the server is full
	Created, Expires         time.Time
}

// AddressID names an address in the list of those that are banned. Java servers and plugins write all groups of IPv6.
func AddressID(a netip.Addr) string {
	a = a.Unmap().WithZone("")
	if !a.Is6() {
		return a.String()
	}
	b := a.As16()
	id := make([]byte, 0, len("2001:db8:1234:1234:1234:1234:1234:1234"))
	for i := 0; i < len(b); i += 2 {
		if i > 0 {
			id = append(id, ':')
		}
		id = strconv.AppendUint(id, uint64(b[i])<<8|uint64(b[i+1]), 16)
	}
	return string(id)
}

// --- plugins: adapter/pluginhost ------------------------------------------------------------------------------------

// Plugins is the event bus plus the life cycle of the JVM. Without plugins a no-op implementation is used.
type Plugins interface {
	event.Bus
	// Prewake tells the JVM that work comes within 300 us. One-way, returns at once.
	Prewake()
	// Heartbeat runs due sync tasks and completions. Tick goroutine.
	Heartbeat(tick uint64)
	// Load starts the JVM and runs onLoad, Enable the two enable stages.
	Load(ctx context.Context, start Boot) error
	Enable(ctx context.Context, postWorld bool) error
	Disable(ctx context.Context) error
	Health() HostHealth
}

// PlayerReports sends session changes to the current plugin host. Each optional
// receiver takes the entity id and its current values. Withdrawal sets all
// values to -1. The held slot alone is -1 until the inventory arrives.
// Receivers must not call back into the service.
//
// A host may keep only the last of two players whose ids differ by a multiple of
// PlayerRows, so no two players in the game should have such ids.
type PlayerReports struct {
	Latency    func(id, millis int32)
	World      func(id, level int32)
	Inventory  func(id, revision int32)
	Attributes func(id, revision int32)
	Input      func(id, keys, held int32)
}

// PlayerRows is how many players a host can tell apart by what PlayerReports sends.
const PlayerRows = 4096

type Boot struct {
	Data    *registry.Data
	Dir     string
	Flags   []string
	Version string
}

type HostHealth struct {
	Running  bool
	Baton    bool          // the JVM main thread is working for the tick goroutine
	For      time.Duration // since when
	Where    string        // plugin and event, from the superblock
	Stalled  time.Duration // how long packets of players have been waiting for the JVM to take any of them
	Restarts int
}

// --- the rest -------------------------------------------------------------------------------------------------------

type Console interface {
	Lines() <-chan string
	Complete(func(line string) []string)
	Close() error
}

type Upgrader interface { // adapter/helper: Mojang's own data fixers in a helper JVM
	Chunk(ctx context.Context, dim key.Key, from int32, data []byte) ([]byte, error)
	Player(ctx context.Context, from int32, data []byte) ([]byte, error)
	Folder(ctx context.Context, dir string) error
}
