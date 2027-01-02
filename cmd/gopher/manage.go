package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"math/big"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/console/manage"
	"github.com/sirin-interact/gopher/internal/adapter/network"
	"github.com/sirin-interact/gopher/internal/app/game"
)

// managed is the server for programs that speak the management protocol.
type managed struct {
	manage.Server
	stop  context.CancelFunc
	done  chan struct{}
	over  chan struct{} // closed behind the last save
	saved bool          // by then
}

const (
	keystorePassword = "MINECRAFT_MANAGEMENT_TLS_KEYSTORE_PASSWORD"
	keystoreFlag     = "-Dmanagement.tls.keystore.password="
	secretLength     = 40
	letters          = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

var goodSecret = regexp.MustCompile(`^[A-Za-z0-9]{40}$`)

func newSecret() string {
	b := make([]byte, secretLength)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters)))) // never fails
		b[i] = letters[n.Int64()]
	}
	return string(b)
}

// listenManager opens the port, or returns nil. Trouble with it does not end the server. Clients come before the worlds are there.
func (s *site) listenManager() *managed {
	o := s.settings.Management
	if !o.Enabled {
		return nil
	}
	off := func(format string, args ...any) *managed {
		s.log.Warnf("management-server-enabled is true, but the management server stays off: "+format, args...)
		return nil
	}
	secret := o.Secret
	if secret == "" {
		if secret = newSecret(); s.settings.Set("management-server-secret", secret) != nil {
			return off("its new secret cannot be written into server.properties")
		}
		s.log.Infof("The management server has a new secret, management-server-secret in server.properties")
	}
	if !goodSecret.MatchString(secret) {
		return off("management-server-secret needs %d letters and digits", secretLength)
	}
	m := &managed{Server: manage.Server{
		Secret: secret, Origins: o.Origins, Warnf: s.log.Warnf, Version: manage.Version{Name: s.data.Version.Name, Protocol: s.data.Version.Protocol},
		Heartbeat: o.Heartbeat,
	}}
	if o.TLS {
		if o.Keystore == "" {
			return off("management-server-tls-keystore names no file. Without TLS, management-server-tls-enabled is false")
		}
		password := cmp.Or(os.Getenv(keystorePassword), s.jvmFlag(keystoreFlag), o.Password)
		var err error
		if m.TLS, err = manage.Keystore(o.Keystore, password); err != nil {
			return off("%v", err)
		}
	}
	l, err := net.Listen("tcp", net.JoinHostPort(o.Host, strconv.Itoa(int(o.Port))))
	if err != nil {
		return off("%v", err)
	}
	scheme := "wss"
	if !o.TLS {
		scheme = "ws"
	}
	s.log.Infof("The management server listens on %s://%s", scheme, l.Addr())
	ctx, stop := context.WithCancel(context.Background())
	m.stop, m.done, m.over = stop, make(chan struct{}), make(chan struct{})
	m.Final = func() bool { <-m.over; return m.saved }
	go func() {
		defer close(m.done)
		if err := m.Serve(ctx, l); err != nil {
			s.log.Errorf("The management server ended: %v", err)
		}
	}()
	return m
}

func (s *site) jvmFlag(name string) string {
	for _, flag := range slices.Backward(jvmFlags(s.line)) { // the last one counts
		if v, ok := strings.CutPrefix(flag, name); ok {
			return v
		}
	}
	return ""
}

// end tells the clients whether the world is saved, and waits until they know.
func (m *managed) end(saved bool) {
	if m != nil {
		m.saved = saved
		close(m.over)
		m.stop()
		<-m.done
	}
}

// office lets clients of the management server read and change what belongs to the game and to the settings.
type office struct {
	game.Office
	site    *site
	players *network.Network
}

func (o office) Do(ctx context.Context, f func()) error { return o.site.server.Engine().Ask(ctx, f) }

func (o office) Visits() uint64 { return o.players.Visits() }

func (o office) SetProperty(ctx context.Context, name, value string) error {
	if err := o.site.settings.Set(name, value); err != nil {
		return err
	}
	done := make(chan error, 1)
	o.site.reload(func(err error) { done <- err })
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (o office) Properties() manage.Properties {
	c := o.site.current.Load()
	use, enforced := o.Allowlist()
	motd, _ := c.MOTD.Value.(string)
	return manage.Properties{
		Autosave: o.Autosave(), Difficulty: o.Difficulty(), UseAllowlist: use, EnforceAllowlist: enforced, IdleMinutes: o.IdleMinutes(),
		AllowFlight: c.AllowFlight, ForceMode: c.ForceGamemode, Mode: c.Gamemode, Transfers: c.AcceptsTransfers, HidePlayers: c.HideOnlinePlayers, Status: c.Status,
		MaxPlayers: c.MaxPlayers, PauseWhenEmpty: c.PauseWhenEmpty, SpawnProtection: c.SpawnProtection, View: c.ViewDistance, Simulation: c.SimulationDistance,
		OpLevel: c.OpLevel, EntityRange: c.EntityRange, HeartbeatSeconds: c.Management.Heartbeat, MOTD: motd,
	}
}

func (o office) Rules() []manage.Rule {
	list, values := o.Office.Rules()
	rules := make([]manage.Rule, len(list))
	for i, r := range list {
		rules[i] = manage.Rule{Name: r.Name, Switch: r.Switch, Min: r.Min, Max: r.Max, Value: values[i]}
	}
	return rules
}
