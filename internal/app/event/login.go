package event

import "github.com/sirin-interact/gopher/internal/domain/text"

// kickOther is the position of KICK_OTHER in the result enums of both login events of the Bukkit API.
const kickOther = 4

var unavailable = text.Plain("The plugins of this server are not available right now.")

// Deny refuses the login because no plugin could decide about it.
func (e *PlayerLogin) Deny()         { e.Result, e.Kick = kickOther, unavailable }
func (e *AsyncPlayerPreLogin) Deny() { e.Result, e.Kick = kickOther, unavailable }
