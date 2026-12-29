package client_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

var testGames = func() map[int32]func() (*client.Game, error) {
	games := map[int32]func() (*client.Game, error){}
	for _, protocol := range layout.Protocols() {
		games[protocol] = sync.OnceValues(func() (*client.Game, error) { return client.NewGame(mini.Data(protocol)) })
	}
	return games
}()

func gameOf(t testing.TB, protocol int32) *client.Game {
	t.Helper()
	g, err := testGames[protocol]()
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// eachVersion runs a test with servers and clients of every version.
func eachVersion(t *testing.T, test func(*testing.T, mini.Options)) {
	for _, protocol := range layout.Protocols() {
		d := mini.Data(protocol)
		t.Run(d.Version.Name, func(t *testing.T) { test(t, mini.Options{Data: d, Threshold: 256}) })
	}
}

const patience = 20 * time.Second

// listen starts a server and returns its address.
func listen(t testing.TB, o mini.Options) string {
	t.Helper()
	if o.Data == nil {
		o.Data = mini.Data(mini.Newest)
	}
	if o.Auth == nil {
		o.Auth = auth.Offline{}
	}
	s, err := mini.New(o)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		s.Serve(ctx, l)
	}()
	t.Cleanup(func() {
		l.Close()
		cancel()
		<-served
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return l.Addr().String()
}

// dial connects to a server of its own.
func dial(t testing.TB, o mini.Options) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", listen(t, o))
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// serve starts a server and returns a function that joins it.
func serve(t testing.TB, o mini.Options) (join func(client.Options) (*client.Bot, error)) {
	t.Helper()
	if o.Data == nil {
		o.Data = mini.Data(mini.Newest)
	}
	game, address := gameOf(t, o.Data.Version.Protocol), listen(t, o)
	return func(o client.Options) (*client.Bot, error) {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		if o.Host == "" {
			o.Host = "localhost:25565"
		}
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		b, err := game.Join(ctx, conn, o)
		if b != nil {
			t.Cleanup(b.Close)
		}
		return b, err
	}
}

func mustJoin(t testing.TB, join func(client.Options) (*client.Bot, error), name string) *client.Bot {
	t.Helper()
	b, err := join(client.Options{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func soon(t testing.TB) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	t.Cleanup(cancel)
	return ctx
}

func TestJoinOffline(t *testing.T) { eachVersion(t, testJoinOffline) }

func testJoinOffline(t *testing.T, o mini.Options) {
	for _, threshold := range []int{-1, 0, 256} {
		o.Threshold = threshold
		b := mustJoin(t, serve(t, o), "Steve")
		if at := b.Position(); at != (geom.Vec3{X: 0.5, Y: mini.Ground, Z: 0.5}) {
			t.Errorf("threshold %d: stands at %v", threshold, at)
		}
		const all = (2*mini.View + 1) * (2*mini.View + 1)
		if !eventually(func() bool { return b.Stats().Chunks == all }) {
			t.Errorf("threshold %d: %d of %d chunks, %v", threshold, b.Stats().Chunks, all, b.Err())
		}
	}
}

func eventually(ready func() bool) bool {
	for deadline := time.Now().Add(patience); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ready() {
			return true
		}
	}
	return false
}

// recorder keeps the names of the packets that a bot sends.
type recorder struct {
	packets map[string][]string
	mu      sync.Mutex
	sent    []string
}

func (r *recorder) record(state string, clientbound bool, packet []byte) {
	if clientbound || state == "handshake" {
		return
	}
	id := wire.NewReader(packet).VarInt()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, state+" "+r.packets[state+".serverbound"][id])
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.sent)
}

func TestJoinOnline(t *testing.T) { eachVersion(t, testJoinOnline) }

func testJoinOnline(t *testing.T, o mini.Options) {
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	mojang := auth.NewMojang()
	mojang.Client = service.Client()
	want := []string{"login hello", "login key", "login options_applied", "login login_acknowledged", "configuration custom_payload",
		"configuration custom_payload", "configuration client_information", "configuration select_known_packs",
		"configuration finish_configuration", "play chat_session_update"}
	if o.Data.Version.Protocol != mini.Newest {
		want = slices.Delete(slices.Delete(want, 5, 6), 2, 3)
	}
	for _, threshold := range []int{-1, 0, 256} {
		o.Auth, o.Online, o.Threshold = mojang, true, threshold
		join := serve(t, o)
		r := recorder{packets: o.Data.Packets}
		b, err := join(client.Options{Name: "Steve", Account: service.Account("Steve"), Record: r.record})
		if err != nil {
			t.Fatal(err)
		}
		if got := r.names(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
			t.Errorf("sent %q", got)
		}
		if err := b.Chat("signed hello"); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Hear(soon(t), func(m client.Message) bool { return m.From == "Steve" && m.Text == "signed hello" }); err != nil {
			t.Error(err)
		}
		if _, err := join(client.Options{Name: "Alex"}); err == nil {
			t.Error("joined without an account")
		}
		if _, err := join(client.Options{Name: "Alex", Account: &client.Account{Join: func(context.Context, string) error { return nil }}}); !errors.As(err, new(*client.Kicked)) {
			t.Errorf("a login that the session service does not know ended with %v", err)
		}
	}
}
