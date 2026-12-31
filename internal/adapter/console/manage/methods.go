package manage

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// The forms in which clients see things. Their schemas are in schema.go.
type (
	player struct {
		ID   string `json:"id,omitempty"`
		Name string `json:"name,omitempty"`
	}
	operator struct {
		Player player `json:"player"`
		Level  *int   `json:"permissionLevel,omitempty"`
		Bypass *bool  `json:"bypassesPlayerLimit,omitempty"`
	}
	ban struct {
		Player  player `json:"player"`
		Reason  string `json:"reason,omitempty"`
		Source  string `json:"source,omitempty"`
		Expires string `json:"expires,omitempty"`
	}
	addressBan struct {
		IP      string  `json:"ip,omitempty"`
		Player  *player `json:"player,omitempty"` // only from clients
		Reason  string  `json:"reason,omitempty"`
		Source  string  `json:"source,omitempty"`
		Expires string  `json:"expires,omitempty"`
	}
	kick struct {
		Player  player   `json:"player"`
		Message *message `json:"message"`
	}
	message struct {
		Literal      *string  `json:"literal"`
		Translatable string   `json:"translatable"`
		Params       []string `json:"translatableParams"`
	}
	systemMessage struct {
		Message   message  `json:"message"`
		Overlay   bool     `json:"overlay"`
		Receivers []player `json:"receivingPlayers"`
	}
	state struct {
		Players []player `json:"players"`
		Started bool     `json:"started"`
		Version Version  `json:"version"`
	}
	rule struct {
		Key   string `json:"key"`
		Type  string `json:"type"`
		Value any    `json:"value"`
	}
	newRule struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
)

const usualSource = "Management server"

// method is something that clients can call. All of them take at most one parameter.
type method struct {
	name, about   string
	param, takes  string // the name of the parameter and the type of its schema
	result, gives string
	run           func(ctx context.Context, s *Server, arg json.RawMessage) (any, error)
}

var methods = map[string]*method{}

func add(name, about, param, takes, result, gives string, run func(context.Context, *Server, json.RawMessage) (any, error)) {
	name = space + name
	methods[name] = &method{name, about, param, takes, result, gives, run}
	order = append(order, name)
}

var order []string // of the names in the schema

const space = "minecraft:"

// taking makes a method out of a function that wants its parameter in a certain form.
func taking[T any](f func(context.Context, *Server, T) (any, error)) func(context.Context, *Server, json.RawMessage) (any, error) {
	return func(ctx context.Context, s *Server, arg json.RawMessage) (any, error) {
		var v T
		if err := json.Unmarshal(arg, &v); err != nil || string(arg) == "null" {
			return nil, wrong("the parameter has another form: %v", err)
		}
		return f(ctx, s, v)
	}
}

// do runs f on the tick goroutine.
func (s *Server) do(ctx context.Context, f func(b Backend) error) (err error) {
	if e := s.Backend.Do(ctx, func() { err = f(s.Backend) }); e != nil {
		return e
	}
	return err
}

// list is one of the four lists with what belongs to a change of it.
type list[T any] struct {
	of    func(Backend) port.AccessList
	show  func(port.Access) T
	read  func(context.Context, *Server, T) ([]port.Access, error)
	put   func(Backend, port.Access) // after an entry came
	taken func(Backend, string)      // after an entry went
}

func (x *list[T]) all(b Backend) []T {
	shown := []T{}
	for _, a := range x.of(b).All() {
		if a.Expires.IsZero() || time.Now().Before(a.Expires) {
			shown = append(shown, x.show(a))
		}
	}
	return shown
}

func (x *list[T]) get(ctx context.Context, s *Server, _ json.RawMessage) (shown any, err error) {
	err = s.do(ctx, func(b Backend) error { shown = x.all(b); return nil })
	return shown, err
}

func (x *list[T]) entries(ctx context.Context, s *Server, items []T) (entries []port.Access, err error) {
	for _, item := range items {
		found, err := x.read(ctx, s, item)
		if err != nil {
			return nil, err
		}
		entries = append(entries, found...)
	}
	return entries, nil
}

func (x *list[T]) add(b Backend, entries []port.Access) error {
	for _, a := range entries {
		if err := x.of(b).Put(a); err != nil {
			return err
		}
		x.put(b, a)
	}
	return nil
}

func (x *list[T]) remove(b Backend, ids []string) error {
	for _, id := range ids {
		if _, ok := x.of(b).Get(id); !ok {
			continue
		}
		if err := x.of(b).Remove(id); err != nil {
			return err
		}
		x.taken(b, id)
	}
	return nil
}

func (x *list[T]) join(ctx context.Context, s *Server, items []T) (shown any, err error) {
	entries, err := x.entries(ctx, s, items)
	if err != nil {
		return nil, err
	}
	err = s.do(ctx, func(b Backend) error {
		err := x.add(b, entries)
		shown = x.all(b)
		return err
	})
	return shown, err
}

func (x *list[T]) set(ctx context.Context, s *Server, items []T) (shown any, err error) {
	entries, err := x.entries(ctx, s, items)
	if err != nil {
		return nil, err
	}
	err = s.do(ctx, func(b Backend) error {
		var gone []string
		for _, a := range x.of(b).All() {
			if !slices.ContainsFunc(entries, func(e port.Access) bool { return e.ID == a.ID }) {
				gone = append(gone, a.ID)
			}
		}
		err := x.add(b, entries)
		if err == nil {
			err = x.remove(b, gone)
		}
		shown = x.all(b)
		return err
	})
	return shown, err
}

func (x *list[T]) clear(ctx context.Context, s *Server, _ json.RawMessage) (any, error) {
	return x.set(ctx, s, nil)
}

func (x *list[T]) drop(ctx context.Context, s *Server, ids []string) (shown any, err error) {
	err = s.do(ctx, func(b Backend) error {
		err := x.remove(b, ids)
		shown = x.all(b)
		return err
	})
	return shown, err
}

func (x *list[T]) dropPlayers(ctx context.Context, s *Server, players []player) (any, error) {
	var ids []string
	for _, p := range players {
		var id string
		err := s.do(ctx, func(b Backend) error {
			id = canonicalID(p.ID)
			for _, a := range x.of(b).All() { // no need to ask anybody about the name
				if id == "" && p.Name != "" && strings.EqualFold(a.Name, p.Name) {
					id = a.ID
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return x.drop(ctx, s, ids)
}

// find asks who a player is. It returns false for somebody whom nobody knows.
func (s *Server) find(ctx context.Context, p player) (id, name string, err error) {
	id = canonicalID(p.ID)
	who := cmp.Or(id, p.Name)
	if who == "" {
		return "", "", wrong("a player has neither an id nor a name")
	}
	type answer struct {
		profile port.Profile
		ok      bool
	}
	found := make(chan answer, 1)
	if err := s.do(ctx, func(b Backend) error {
		b.Find(who, func(p port.Profile, ok bool) { found <- answer{p, ok} })
		return nil
	}); err != nil {
		return "", "", err
	}
	select {
	case x := <-found:
		if x.ok {
			return entity.UUID(x.profile.ID).String(), x.profile.Name, nil
		}
		return id, p.Name, nil
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
}

// entry begins an entry for a player, or for none when nobody knows it.
func (s *Server) entry(ctx context.Context, p player) ([]port.Access, error) {
	id, name, err := s.find(ctx, p)
	if err != nil || id == "" {
		return nil, err
	}
	return []port.Access{{ID: id, Name: name}}, nil
}

func parseID(s string) (id [16]byte, ok bool) {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	return [16]byte(append(b, make([]byte, 16)...)[:16]), err == nil && len(b) == 16
}

func canonicalID(s string) string {
	if id, ok := parseID(s); ok {
		return entity.UUID(id).String()
	}
	return ""
}

func profile(p port.Profile) player { return player{entity.UUID(p.ID).String(), p.Name} }

func expiry(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return t, wrong("%q is no time such as 2026-01-31T12:00:00Z", s)
	}
	return t, nil
}

func instant(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func translated(name string, with ...string) text.Text {
	c := nbt.NewCompound().Put("translate", name)
	if len(with) > 0 {
		args := nbt.NewList(nbt.String)
		for _, w := range with {
			args.Append(w)
		}
		c.Put("with", args)
	}
	return text.Text{Value: c}
}

func (m *message) text() (text.Text, bool) {
	switch {
	case m == nil:
	case m.Translatable != "":
		return translated(m.Translatable, m.Params...), true
	case m.Literal != nil:
		return text.Plain(*m.Literal), true
	}
	return text.Text{}, false
}

var allowlist = list[player]{
	of:    Backend.Allowed,
	show:  func(a port.Access) player { return player{a.ID, a.Name} },
	read:  func(ctx context.Context, s *Server, p player) ([]port.Access, error) { return s.entry(ctx, p) },
	put:   func(Backend, port.Access) {},
	taken: func(b Backend, _ string) { b.KickUnlisted() },
}

var operators = list[operator]{
	of:   Backend.Ops,
	show: func(a port.Access) operator { return operator{player{a.ID, a.Name}, &a.Level, &a.Bypasses} },
	read: func(ctx context.Context, s *Server, o operator) ([]port.Access, error) {
		list, err := s.entry(ctx, o.Player)
		if err != nil || len(list) == 0 {
			return nil, err
		}
		a := &list[0]
		if o.Bypass != nil {
			a.Bypasses = *o.Bypass
		}
		if o.Level != nil {
			if a.Level = *o.Level; a.Level < 0 || a.Level > 4 {
				return nil, wrong("the level %d is not from 0 to 4", a.Level)
			}
			return list, nil
		}
		return list, s.do(ctx, func(b Backend) error { a.Level = b.Properties().OpLevel; return nil })
	},
	put:   func(b Backend, a port.Access) { promoted(b, a.ID) },
	taken: func(b Backend, id string) { promoted(b, id); b.KickUnlisted() },
}

func promoted(b Backend, id string) {
	if id, ok := parseID(id); ok {
		b.Promoted(id)
	}
}

var bans = list[ban]{
	of:   Backend.Bans,
	show: func(a port.Access) ban { return ban{player{a.ID, a.Name}, a.Reason, a.Source, instant(a.Expires)} },
	read: func(ctx context.Context, s *Server, x ban) ([]port.Access, error) {
		until, err := expiry(x.Expires)
		if err != nil {
			return nil, err
		}
		list, err := s.entry(ctx, x.Player)
		for i := range list {
			list[i].Reason, list[i].Source, list[i].Created, list[i].Expires = x.Reason, cmp.Or(x.Source, usualSource), time.Now(), until
		}
		return list, err
	},
	put: func(b Backend, a port.Access) {
		if id, ok := parseID(a.ID); ok {
			b.Kick(id, translated("multiplayer.disconnect.banned"))
		}
	},
	taken: func(Backend, string) {},
}

var addressBans = list[addressBan]{
	of: Backend.BannedAddresses,
	show: func(a port.Access) addressBan {
		return addressBan{IP: a.ID, Reason: a.Reason, Source: a.Source, Expires: instant(a.Expires)}
	},
	read: func(ctx context.Context, s *Server, x addressBan) ([]port.Access, error) {
		until, err := expiry(x.Expires)
		if err != nil {
			return nil, err
		}
		addr, err := netip.ParseAddr(x.IP)
		if err != nil && x.Player != nil {
			err = s.do(ctx, func(b Backend) error {
				for _, p := range b.Online() {
					if entity.UUID(p.ID).String() == canonicalID(x.Player.ID) || x.Player.ID == "" && strings.EqualFold(p.Name, x.Player.Name) {
						addr = b.AddrOf(p.ID)
					}
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		if !addr.IsValid() {
			return nil, wrong("a ban has neither an address nor a player who is online")
		}
		return []port.Access{{ID: addr.Unmap().String(), Reason: x.Reason, Source: cmp.Or(x.Source, usualSource), Created: time.Now(), Expires: until}}, nil
	},
	put: func(b Backend, a port.Access) {
		for _, p := range b.Online() {
			if b.AddrOf(p.ID).Unmap().String() == a.ID {
				b.Kick(p.ID, translated("multiplayer.disconnect.ip_banned"))
			}
		}
	},
	taken: func(Backend, string) {},
}

func addList[T any](x *list[T], path, title, result, item, set, takes, putting string, remove func(context.Context, *Server, json.RawMessage) (any, error), removing, removed string) {
	many := item + "[]"
	add(path, "Get "+title, "", "", result, many, x.get)
	add(path+"/set", "Replace "+title, set, takes+"[]", result, many, taking(x.set))
	add(path+"/add", "Add to "+title, "add", putting+"[]", result, many, taking(x.join))
	add(path+"/remove", "Remove from "+title, removing, removed, result, many, remove)
	add(path+"/clear", "Empty "+title, "", "", result, many, x.clear)
}

func online(b Backend) []player {
	list := []player{}
	for _, p := range b.Online() {
		list = append(list, profile(p))
	}
	return list
}

// among finds those of some players who are online.
func among(b Backend, wanted []player) (list []port.Profile) {
	for _, p := range b.Online() {
		if slices.ContainsFunc(wanted, func(w player) bool {
			if id := canonicalID(w.ID); id != "" {
				return id == entity.UUID(p.ID).String()
			}
			return w.Name != "" && strings.EqualFold(w.Name, p.Name)
		}) {
			list = append(list, p)
		}
	}
	return list
}

func (s *Server) state(b Backend) state { return state{online(b), true, s.Version} }

func kickPlayers(ctx context.Context, s *Server, kicks []kick) (any, error) {
	kicked := []player{}
	err := s.do(ctx, func(b Backend) error {
		for _, k := range kicks {
			why, ok := k.Message.text()
			if !ok {
				why = translated("multiplayer.disconnect.kicked")
			}
			for _, p := range among(b, []player{k.Player}) {
				b.Kick(p.ID, why)
				kicked = append(kicked, profile(p))
			}
		}
		return nil
	})
	return kicked, err
}

func say(ctx context.Context, s *Server, m systemMessage) (any, error) {
	what, ok := m.Message.text()
	if !ok {
		return false, nil
	}
	sent := false
	err := s.do(ctx, func(b Backend) error {
		var to [][16]byte
		if m.Receivers != nil {
			for _, p := range among(b, m.Receivers) {
				to = append(to, p.ID)
			}
			if len(to) == 0 {
				return nil
			}
		}
		b.Say(what, m.Overlay, to)
		sent = true
		return nil
	})
	return sent, err
}

func (r Rule) shown() rule {
	if r.Switch {
		return rule{string(r.Name), "boolean", r.Value != 0}
	}
	return rule{string(r.Name), "integer", r.Value}
}

func updateRule(ctx context.Context, s *Server, u newRule) (shown any, err error) {
	name := u.Key
	if !strings.Contains(name, ":") {
		name = space + name
	}
	err = s.do(ctx, func(b Backend) error {
		i := slices.IndexFunc(b.Rules(), func(r Rule) bool { return string(r.Name) == name })
		if i < 0 {
			return wrong("there is no game rule %s", u.Key)
		}
		r := b.Rules()[i]
		n, ok := r.parse(u.Value)
		if !ok {
			return wrong("%v is no value for the game rule %s", u.Value, u.Key)
		}
		b.SetRule(r.Name, n)
		r.Value = n
		shown = r.shown()
		return nil
	})
	return shown, err
}

func (r Rule) parse(v any) (int32, bool) {
	switch v := v.(type) {
	case bool:
		if v {
			return 1, r.Switch
		}
		return 0, r.Switch
	case float64:
		return int32(min(max(v, math.MinInt32), math.MaxInt32)), !r.Switch && v == math.Trunc(v) && v >= float64(r.Min) && v <= float64(r.Max)
	case string:
		n, err := strconv.ParseInt(v, 10, 32)
		return int32(n), err == nil && !r.Switch && n >= int64(r.Min) && n <= int64(r.Max)
	}
	return 0, false
}

var (
	difficulties = []string{"peaceful", "easy", "normal", "hard"}
	modes        = registry.GameModes[:]
)

// setting adds the two methods for a setting. shown and written are the names of the value in both directions.
func setting[T bool | int | string](path, about, written, shown, schema string, get func(*Properties) T, set func(context.Context, *Server, T) error) {
	read := func(ctx context.Context, s *Server) (v T, err error) {
		err = s.do(ctx, func(b Backend) error { p := b.Properties(); v = get(&p); return nil })
		return v, err
	}
	path = "serversettings/" + path
	add(path, "Get "+about, "", "", shown, schema, func(ctx context.Context, s *Server, _ json.RawMessage) (any, error) { return read(ctx, s) })
	add(path+"/set", "Change "+about, written, schema, shown, schema, taking(func(ctx context.Context, s *Server, v T) (any, error) {
		if err := set(ctx, s, v); err != nil {
			return nil, err
		}
		return read(ctx, s)
	}))
}

func property[T bool | int | string](name string) func(context.Context, *Server, T) error {
	return func(ctx context.Context, s *Server, v T) error {
		word := ""
		switch v := any(v).(type) {
		case bool:
			word = strconv.FormatBool(v)
		case int:
			word = strconv.Itoa(v)
		case string:
			word = v
		}
		return s.Backend.SetProperty(ctx, name, word)
	}
}

func atOnce[T any](set func(Backend, T)) func(context.Context, *Server, T) error {
	return func(ctx context.Context, s *Server, v T) error {
		return s.do(ctx, func(b Backend) error { set(b, v); return nil })
	}
}

func init() {
	addList(&allowlist, "allowlist", "the allowlist", "allowlist", "player", "players", "player", "player", taking(allowlist.dropPlayers), "remove", "player[]")
	addList(&bans, "bans", "the ban list", "banlist", "user_ban", "bans", "user_ban", "user_ban", taking(bans.dropPlayers), "remove", "player[]")
	addList(&addressBans, "ip_bans", "the list of banned addresses", "banlist", "ip_ban", "banlist", "ip_ban", "incoming_ip_ban", taking(func(ctx context.Context, s *Server, ids []string) (any, error) {
		for i, id := range ids {
			if a, err := netip.ParseAddr(id); err == nil {
				ids[i] = a.Unmap().String()
			}
		}
		return addressBans.drop(ctx, s, ids)
	}), "ip", "string[]")
	add("players", "Get the players who are online", "", "", "players", "player[]", func(ctx context.Context, s *Server, _ json.RawMessage) (list any, err error) {
		err = s.do(ctx, func(b Backend) error { list = online(b); return nil })
		return list, err
	})
	add("players/kick", "Kick players", "kick", "kick_player[]", "kicked", "player[]", taking(kickPlayers))
	addList(&operators, "operators", "the operators", "operators", "operator", "operators", "operator", "operator", taking(operators.dropPlayers), "remove", "player[]")

	add("server/status", "Get what the server does", "", "", "status", "server_state", func(ctx context.Context, s *Server, _ json.RawMessage) (now any, err error) {
		err = s.do(ctx, func(b Backend) error { now = s.state(b); return nil })
		return now, err
	})
	add("server/save", "Save everything", "flush", "boolean", "saving", "boolean", taking(func(ctx context.Context, s *Server, flush bool) (any, error) {
		return true, s.do(ctx, func(b Backend) error { b.Save(flush, func(error) {}); return nil })
	}))
	add("server/stop", "Stop the server", "", "", "stopping", "boolean", func(ctx context.Context, s *Server, _ json.RawMessage) (any, error) {
		return true, s.do(ctx, func(b Backend) error { b.Stop(); return nil })
	})
	add("server/system_message", "Write something to players", "message", "system_message", "sent", "boolean", taking(say))

	setting("autosave", "whether the world is saved by itself", "enable", "enabled", "boolean", func(p *Properties) bool { return p.Autosave }, atOnce(Backend.SetAutosave))
	setting("difficulty", "the difficulty", "difficulty", "difficulty", "difficulty", func(p *Properties) string { return difficulties[p.Difficulty&3] },
		func(ctx context.Context, s *Server, name string) error {
			i := slices.Index(difficulties, name)
			if i < 0 {
				return wrong("%q is no difficulty", name)
			}
			return atOnce(Backend.SetDifficulty)(ctx, s, uint8(i))
		})
	setting("enforce_allowlist", "whether players have to go when they are taken from the allowlist", "enforce", "enforced", "boolean", func(p *Properties) bool { return p.EnforceAllowlist },
		atOnce(func(b Backend, on bool) { b.SetAllowlist(b.Properties().UseAllowlist, on) }))
	setting("use_allowlist", "whether only players on the allowlist can join", "use", "used", "boolean", func(p *Properties) bool { return p.UseAllowlist },
		atOnce(func(b Backend, on bool) { b.SetAllowlist(on, b.Properties().EnforceAllowlist) }))
	setting("max_players", "how many players can join", "max", "max", "integer", func(p *Properties) int { return p.MaxPlayers }, property[int]("max-players"))
	setting("pause_when_empty_seconds", "after how many seconds without players the worlds stand still", "seconds", "seconds", "integer", func(p *Properties) int { return p.PauseWhenEmpty }, property[int]("pause-when-empty-seconds"))
	setting("player_idle_timeout", "after how many seconds idle players have to go", "seconds", "seconds", "integer", func(p *Properties) int { return p.IdleMinutes * 60 },
		atOnce(func(b Backend, seconds int) { b.SetIdleTimeout((min(max(seconds, 0), math.MaxInt32-60) + 59) / 60) }))
	setting("allow_flight", "whether players may fly in survival mode", "allow", "allowed", "boolean", func(p *Properties) bool { return p.AllowFlight }, property[bool]("allow-flight"))
	setting("motd", "the message in the server list", "message", "message", "string", func(p *Properties) string { return p.MOTD }, property[string]("motd"))
	setting("spawn_protection_radius", "how many blocks around the spawn point only operators can change", "radius", "radius", "integer", func(p *Properties) int { return p.SpawnProtection }, property[int]("spawn-protection"))
	setting("force_game_mode", "whether players begin in the usual game mode each time", "force", "forced", "boolean", func(p *Properties) bool { return p.ForceMode }, property[bool]("force-gamemode"))
	setting("game_mode", "the usual game mode", "mode", "mode", "game_type", func(p *Properties) string { return modes[p.Mode&3] }, func(ctx context.Context, s *Server, name string) error {
		if !slices.Contains(modes, name) {
			return wrong("%q is no game mode", name)
		}
		return s.Backend.SetProperty(ctx, "gamemode", name)
	})
	setting("view_distance", "how many chunks players see", "distance", "distance", "integer", func(p *Properties) int { return p.View }, property[int]("view-distance"))
	setting("simulation_distance", "how many chunks around players are alive", "distance", "distance", "integer", func(p *Properties) int { return p.Simulation }, property[int]("simulation-distance"))
	setting("accept_transfers", "whether players may come from other servers by a transfer", "accept", "accepted", "boolean", func(p *Properties) bool { return p.Transfers }, property[bool]("accepts-transfers"))
	setting("status_heartbeat_interval", "how many seconds are between two heartbeats, 0 for none", "seconds", "seconds", "integer", func(p *Properties) int { return p.HeartbeatSeconds }, property[int]("status-heartbeat-interval"))
	setting("operator_user_permission_level", "the level of new operators", "level", "level", "integer", func(p *Properties) int { return p.OpLevel }, property[int]("op-permission-level"))
	setting("hide_online_players", "whether the server list shows no names", "hide", "hidden", "boolean", func(p *Properties) bool { return p.HidePlayers }, property[bool]("hide-online-players"))
	setting("status_replies", "whether the server is in the server list", "enable", "enabled", "boolean", func(p *Properties) bool { return p.Status }, property[bool]("enable-status"))
	setting("entity_broadcast_range", "how far entities are seen, in percent", "percentage_points", "percentage_points", "integer", func(p *Properties) int { return p.EntityRange }, property[int]("entity-broadcast-range-percentage"))

	add("gamerules", "Get the game rules", "", "", "gamerules", "typed_game_rule[]", func(ctx context.Context, s *Server, _ json.RawMessage) (any, error) {
		list := []rule{}
		err := s.do(ctx, func(b Backend) error {
			for _, r := range b.Rules() {
				list = append(list, r.shown())
			}
			return nil
		})
		return list, err
	})
	add("gamerules/update", "Change a game rule in all worlds", "gamerule", "untyped_game_rule", "gamerule", "typed_game_rule", taking(updateRule))
}
