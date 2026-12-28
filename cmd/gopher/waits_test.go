package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

// TestNobodyWaits has land that takes ten seconds, a session service that takes as long, and a plugin that wants chunks at once.
func TestNobodyWaits(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) {
			k, _ := gateFolder(t, version)
			testNobodyWaits(t, k)
		})
	}
}

// slowName is a file in the folder of the server with which all new land takes long.
const slowName = "slow"

var lateTick = regexp.MustCompile(`A tick took (\S+), most of it for (.+)`)

func testNobodyWaits(t *testing.T, k *kit) {
	patient := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "patient.jar")
	if _, err := os.Stat(patient); err != nil {
		t.Skip("the plugin that wants chunks is not built")
	}
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	to, err := url.Parse(service.URL())
	if err != nil {
		t.Fatal(err)
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Query().Get("username") == "Bob" {
			time.Sleep(6 * time.Second)
		}
		httputil.NewSingleHostReverseProxy(to).ServeHTTP(w, q)
	}))
	defer slow.Close()

	dir := k.landFolder(t, "online-mode=true\n", patient)
	// The plugin waits for longer than any may take for itself.
	r := k.startLand(t, dir, "GOPHER_SESSION_SERVICE="+slow.URL, "GOPHER_WATCHDOG=15s")
	r.command("gamerule spawn_mobs false")
	alice := r.join(client.Options{Name: "Alice", Account: service.Account("Alice")})
	alice.looksAround()
	at := alice.feet()
	portal := geom.BlockPos{X: at.X + 3, Y: 200, Z: at.Z}
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d obsidian", portal.X-1, portal.Y-1, portal.Z-1, portal.X+1, portal.Y, portal.Z+1))
	r.command(fmt.Sprintf("setblock %d %d %d end_portal", portal.X, portal.Y, portal.Z))
	alice.seesBlock(portal, "minecraft:end_portal")
	if err := os.WriteFile(filepath.Join(dir, slowName), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	before := len(r.output())
	r.command("gamemode survival Alice")
	r.command(fmt.Sprintf("tp Alice %d %d %d", portal.X, portal.Y, portal.Z))
	alice.hears("multiplayer.downloadingTerrain")
	bob := r.join(client.Options{Name: "Bob", Account: service.Account("Bob")})
	for _, late := range lateTick.FindAllStringSubmatch(r.output()[before:], -1) {
		if took, err := time.ParseDuration(late[1]); err != nil || took > 4*time.Second {
			t.Errorf("a tick took %s for %s", late[1], late[2])
		}
	}

	// The next one stands still, but the server answers, and nobody loses the connection.
	r.command("fetch 2000 2 Bob")
	r.says("The server stands still and has waited for chunk 2000 0 of minecraft:overworld")
	begin := time.Now()
	if s := r.status(); s.Version.Protocol == 0 || time.Since(begin) > 5*time.Second {
		t.Errorf("the list of servers shows %+v after %v", s, time.Since(begin))
	}
	r.says("Fetched 2 chunks")
	bob.until("the place far away", func() bool { return bob.feet().X>>4 == 2000 })
	alice.goes("the end", func(at geom.BlockPos) bool { return at.Y == 49 })
	if err := os.Remove(filepath.Join(dir, slowName)); err != nil {
		t.Fatal(err)
	}
	if said := r.output(); strings.Contains(said, "Ending the plugin host") || strings.Contains(said, "lost connection") {
		t.Error("somebody was given up")
	}
	r.stop()
}
