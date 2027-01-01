package event

import "github.com/sirin-interact/gopher/internal/domain/text"

// kickOther is the position of KICK_OTHER in the result enums of both login events of the Bukkit API.
const kickOther = 4

var unavailable = text.Plain("The plugins of this server are not available right now.")

// Refuse cancels e, or denies the login, because no plugin could see it. Other events pass, and so do things that have left the place where
// they were: they would be gone for good.
func Refuse(e Event) {
	switch e := e.(type) {
	case *ItemSpawn, *BlockDrops, *EntitySheds, *LootMade, *LootEjected:
	case interface{ SetCancelled(bool) }:
		e.SetCancelled(true)
	case interface{ Deny() }:
		e.Deny()
	}
}

// Deny refuses the login because no plugin could decide about it.
func (e *PlayerLogin) Deny()         { e.Result, e.Kick = kickOther, unavailable }
func (e *AsyncPlayerPreLogin) Deny() { e.Result, e.Kick = kickOther, unavailable }
