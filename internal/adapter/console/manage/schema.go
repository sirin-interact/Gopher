package manage

import "strings"

const (
	discover  = "rpc.discover"
	openRPC   = "1.3.2"
	rpcSchema = "3.0.0" // of what Minecraft 26.2 offers; the older ones have the same methods
)

type fields map[string]any

func object(properties fields) fields { return fields{"type": "object", "properties": properties} }

// typed returns the schema of a type. A name with [] stands for a list.
func typed(name string) fields {
	if item, many := strings.CutSuffix(name, "[]"); many {
		return fields{"type": "array", "items": typed(item)}
	}
	switch name {
	case "string", "integer", "boolean":
		return fields{"type": name}
	}
	return fields{"$ref": "#/components/schemas/" + name}
}

func schemas() fields {
	word, number, flag := typed("string"), typed("integer"), typed("boolean")
	either := fields{"type": []string{"boolean", "integer"}}
	who := typed("player")
	return fields{
		"difficulty":        fields{"type": "string", "enum": difficulties},
		"game_type":         fields{"type": "string", "enum": modes},
		"player":            object(fields{"id": word, "name": word}),
		"operator":          object(fields{"player": who, "permissionLevel": number, "bypassesPlayerLimit": flag}),
		"user_ban":          object(fields{"player": who, "reason": word, "source": word, "expires": word}),
		"ip_ban":            object(fields{"ip": word, "reason": word, "source": word, "expires": word}),
		"incoming_ip_ban":   object(fields{"ip": word, "player": who, "reason": word, "source": word, "expires": word}),
		"message":           object(fields{"literal": word, "translatable": word, "translatableParams": typed("string[]")}),
		"kick_player":       object(fields{"player": who, "message": typed("message")}),
		"system_message":    object(fields{"message": typed("message"), "overlay": flag, "receivingPlayers": typed("player[]")}),
		"version":           object(fields{"name": word, "protocol": number}),
		"server_state":      object(fields{"players": typed("player[]"), "started": flag, "version": typed("version")}),
		"typed_game_rule":   object(fields{"key": word, "type": fields{"type": "string", "enum": []string{"integer", "boolean"}}, "value": either}),
		"untyped_game_rule": object(fields{"key": word, "value": either}),
	}
}

// notifications are what clients hear, with the name and the type of what comes along.
var notifications = []struct{ name, about, param, takes string }{
	{"server/stopping", "The server stops", "", ""},
	{"server/saving", "Saving has begun", "", ""},
	{"server/saved", "Everything is saved", "", ""},
	{"server/activity", "Somebody has connected, at most once in 30 seconds", "", ""},
	{"server/status", "A heartbeat", "status", "server_state"},
	{"players/joined", "A player has joined", "player", "player"},
	{"players/left", "A player has left", "player", "player"},
	{"operators/added", "There is a new operator", "player", "operator"},
	{"operators/removed", "Somebody is no operator any more", "player", "operator"},
	{"allowlist/added", "A player is on the allowlist", "player", "player"},
	{"allowlist/removed", "A player is not on the allowlist any more", "player", "player"},
	{"bans/added", "A player is banned", "player", "user_ban"},
	{"bans/removed", "A player is not banned any more", "player", "player"},
	{"ip_bans/added", "An address is banned", "player", "ip_ban"},
	{"ip_bans/removed", "An address is not banned any more", "player", "string"},
	{"gamerules/updated", "A game rule has another value", "gamerule", "typed_game_rule"},
}

// schema describes all of this in the form of OpenRPC.
func (s *Server) schema() any {
	params := func(name, takes string) []fields {
		if name == "" {
			return []fields{}
		}
		return []fields{{"name": name, "required": true, "schema": typed(takes)}}
	}
	var list []fields
	for _, name := range order {
		m := methods[name]
		list = append(list, fields{"name": m.name, "description": m.about, "params": params(m.param, m.takes), "result": fields{"name": m.result, "schema": typed(m.gives)}})
	}
	for _, n := range notifications {
		list = append(list, fields{"name": notification + n.name, "description": n.about, "params": params(n.param, n.takes)})
	}
	return fields{
		"openrpc": openRPC, "info": fields{"title": "Minecraft Server JSON-RPC", "version": rpcSchema},
		"methods": list, "components": fields{"schemas": schemas()},
	}
}
