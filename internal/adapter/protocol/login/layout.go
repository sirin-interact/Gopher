package login

import "fmt"

// layout lists what differs between versions besides packet ids.
type layout struct {
	sessionID    bool     // login_finished names the server session
	acknowledged bool     // X25519 key exchange, and formats change after the client's acknowledgement
	packs        []string // releases whose vanilla data is the same; a client knows only its own. The default is Data.Version.Name
}

var layouts = map[int32]layout{
	774: {},
	775: {packs: []string{"26.1", "26.1.1", "26.1.2"}},
	776: {sessionID: true},
	777: {sessionID: true},
	779: {sessionID: true, acknowledged: true},
}

// These ids are used before the version of the client is known. They are the same in every version.
const (
	intentionPacket = 0
	statusRequest   = 0
	pingRequest     = 1
	statusResponse  = 0
	pongResponse    = 1
	loginDisconnect = 0
)

type packetIDs struct {
	login struct {
		out struct{ key, query, cookie, compression, options, finished int32 }
		in  struct{ hello, key, query, cookie, options, acknowledged int32 }
	}
	config struct {
		out struct{ payload, disconnect, finish, alive, registry, pack, features, tags, known, clearChat, dialog, conduct int32 }
		in  struct{ settings, cookie, payload, finish, alive, pong, pack, known, click, agreed int32 }
	}
}

type packetName struct {
	id   *int32
	name string
}

func (l layout) packets(find func(state, direction, name string) (int32, bool)) (ids packetIDs, err error) {
	resolve := func(state, direction string, names ...packetName) {
		for _, n := range names {
			id, ok := find(state, direction, n.name)
			if !ok && err == nil {
				err = fmt.Errorf("no id for the %s packet %s in state %s", direction, n.name, state)
			}
			*n.id = id
		}
	}
	out, in := &ids.login.out, &ids.login.in
	resolve("login", "clientbound", packetName{&out.query, "custom_query"},
		packetName{&out.cookie, "cookie_request"}, packetName{&out.finished, "login_finished"})
	resolve("login", "serverbound", packetName{&in.hello, "hello"}, packetName{&in.key, "key"},
		packetName{&in.query, "custom_query_answer"}, packetName{&in.cookie, "cookie_response"},
		packetName{&in.acknowledged, "login_acknowledged"})
	if l.acknowledged {
		resolve("login", "clientbound", packetName{&out.key, "key"}, packetName{&out.compression, "setup_compression"},
			packetName{&out.options, "apply_options"})
		resolve("login", "serverbound", packetName{&in.options, "options_applied"})
	} else {
		resolve("login", "clientbound", packetName{&out.key, "hello"}, packetName{&out.compression, "login_compression"})
	}
	send, receive := &ids.config.out, &ids.config.in
	resolve("configuration", "clientbound", packetName{&send.payload, "custom_payload"},
		packetName{&send.disconnect, "disconnect"}, packetName{&send.finish, "finish_configuration"},
		packetName{&send.alive, "keep_alive"}, packetName{&send.registry, "registry_data"},
		packetName{&send.pack, "resource_pack_push"}, packetName{&send.features, "update_enabled_features"},
		packetName{&send.tags, "update_tags"}, packetName{&send.known, "select_known_packs"},
		packetName{&send.clearChat, "reset_chat"}, packetName{&send.dialog, "show_dialog"}, packetName{&send.conduct, "code_of_conduct"})
	resolve("configuration", "serverbound", packetName{&receive.settings, "client_information"},
		packetName{&receive.cookie, "cookie_response"}, packetName{&receive.payload, "custom_payload"},
		packetName{&receive.finish, "finish_configuration"}, packetName{&receive.alive, "keep_alive"},
		packetName{&receive.pong, "pong"}, packetName{&receive.pack, "resource_pack"},
		packetName{&receive.known, "select_known_packs"}, packetName{&receive.click, "custom_click_action"},
		packetName{&receive.agreed, "accept_code_of_conduct"})
	return ids, err
}
