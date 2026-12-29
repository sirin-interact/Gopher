package manage

import (
	"context"
	"net/netip"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Backend is the server that is managed. Do and SetProperty may be called from any goroutine, everything else belongs to the
// functions that Do runs.
type Backend interface {
	// Do runs f on the tick goroutine and returns once it is done.
	Do(ctx context.Context, f func()) error
	// SetProperty writes a line of server.properties and makes it count.
	SetProperty(ctx context.Context, name, value string) error

	Online() []port.Profile
	AddrOf(player [16]byte) netip.Addr // not valid for somebody who is not online
	// Find calls done on the tick goroutine, at once or later.
	Find(nameOrID string, done func(port.Profile, bool))
	Kick(player [16]byte, why text.Text)
	// Say writes something to these players, or to everybody without any.
	Say(what text.Text, bar bool, to [][16]byte)

	Ops() port.AccessList
	Allowed() port.AccessList
	Bans() port.AccessList
	BannedAddresses() port.AccessList
	// Promoted tells the client of a player that its level is another one.
	Promoted(player [16]byte)
	// KickUnlisted removes those who are not on the whitelist, when that is enforced.
	KickUnlisted()

	Properties() Properties
	SetAutosave(on bool)
	SetDifficulty(d uint8)
	SetAllowlist(on, enforced bool)
	SetIdleTimeout(minutes int)

	Rules() []Rule
	SetRule(name key.Key, value int32)

	// Save calls done on the tick goroutine.
	Save(flush bool, done func(error))
	Stop()
	// Saves counts how often the world began to be saved and was saved, Visits how many connections there were.
	Saves() (begun, done uint64)
	Visits() uint64
}

// Properties are the settings that clients can read and change.
type Properties struct {
	Autosave, EnforceAllowlist, UseAllowlist, AllowFlight, ForceMode, Transfers, HidePlayers, Status bool
	Difficulty, Mode                                                                                 uint8
	MaxPlayers, PauseWhenEmpty, IdleMinutes, SpawnProtection, View, Simulation, OpLevel, EntityRange int
	HeartbeatSeconds                                                                                 int
	MOTD                                                                                             string
}

// Rule is a game rule. A switch is 0 or 1.
type Rule struct {
	Name     key.Key
	Switch   bool
	Min, Max int32
	Value    int32
}

// Version is the one of the game.
type Version struct {
	Name     string `json:"name"`
	Protocol int32  `json:"protocol"`
}
