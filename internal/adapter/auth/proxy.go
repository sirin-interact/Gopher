package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	velocityVersion = 4 // the newest layout: no chat session key
	maxProperties   = 64
)

// Velocity reads the signed player data of Velocity's modern forwarding.
type Velocity struct{ Secret []byte }

func (v Velocity) Query() (key.Key, []byte) { return "velocity:player_info", []byte{velocityVersion} }

func (v Velocity) Identify(_ string, data []byte) (port.Profile, netip.Addr, error) {
	if data == nil {
		return port.Profile{}, netip.Addr{}, denied(throughProxy, "velocity: no forwarding data")
	}
	profile, addr, err := v.parse(data)
	if err != nil {
		err = denied(badDetails, "velocity: %w", err)
	}
	return profile, addr, err
}

var (
	throughProxy = text.Plain("Please join through the proxy of this server. Its operator must enable player information forwarding.")
	badDetails   = text.Plain("The proxy sent player details that this server could not verify.")

	errSignature = errors.New("wrong signature, check the forwarding secret")
	errVersion   = errors.New("unknown forwarding version")
	errData      = errors.New("malformed forwarding data")
)

func (v Velocity) parse(data []byte) (p port.Profile, addr netip.Addr, err error) {
	if len(data) < sha256.Size {
		return p, addr, errSignature
	}
	mac := hmac.New(sha256.New, v.Secret)
	mac.Write(data[sha256.Size:])
	if len(v.Secret) == 0 || !hmac.Equal(mac.Sum(nil), data[:sha256.Size]) {
		return p, addr, errSignature
	}
	r := reader{data: data[sha256.Size:]}
	if version := r.number(); version < 1 || version > velocityVersion {
		return p, addr, errVersion
	}
	host := r.text()
	copy(p.ID[:], r.take(len(p.ID)))
	p.Name = r.text()
	n := r.number()
	if n > maxProperties {
		return p, addr, errData
	}
	for range n {
		prop := out.Property{Name: r.text(), Value: r.text()}
		if b := r.take(1); len(b) == 1 && b[0] != 0 {
			prop.Signature = r.text()
		}
		p.Properties = append(p.Properties, prop)
	}
	if r.bad || p.Name == "" {
		return p, addr, errData
	}
	addr, err = netip.ParseAddr(host)
	return p, addr.Unmap(), err
}

// reader decodes the protocol types that Velocity uses. After a failure every read is empty.
type reader struct {
	data []byte
	bad  bool
}

func (r *reader) take(n int) []byte {
	if r.bad || n < 0 || n > len(r.data) {
		r.bad = true
		return nil
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b
}

func (r *reader) number() int {
	v, n := binary.Uvarint(r.data)
	if n <= 0 || v > 1<<31-1 {
		r.bad = true
		return 0
	}
	r.take(n)
	return int(v)
}

func (r *reader) text() string { return string(r.take(r.number())) }

// Bungee reads the player data that BungeeCord appends to the host of the handshake. Anyone who can reach the port can forge it.
type Bungee struct{}

func (Bungee) Query() (key.Key, []byte) { return "", nil }

func (Bungee) Identify(name string, host []byte) (port.Profile, netip.Addr, error) {
	parts := strings.Split(string(host), "\x00")
	if len(parts) != 3 && len(parts) != 4 {
		return port.Profile{}, netip.Addr{}, denied(throughProxy, "bungeecord: no forwarding data")
	}
	p := port.Profile{Name: name}
	addr, err := netip.ParseAddr(parts[1])
	if err == nil {
		p.ID, err = parseID(parts[2])
	}
	if err == nil && len(parts) == 4 {
		if err = json.Unmarshal([]byte(parts[3]), &p.Properties); err == nil && len(p.Properties) > maxProperties {
			err = errData
		}
	}
	if err != nil {
		return port.Profile{}, netip.Addr{}, denied(badDetails, "bungeecord: %w", err)
	}
	return p, addr.Unmap(), nil
}
