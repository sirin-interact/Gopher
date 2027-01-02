package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestModelEngine uses a local copy of the plugin alongside the registry injector.
func TestModelEngine(t *testing.T) {
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3"} {
		t.Run(version, func(t *testing.T) { testModelEngine(t, version) })
	}
}

func testModelEngine(t *testing.T, version string) {
	k, folder := gateFolder(t, version)
	model := filepath.Join(folder, "modelengine.jar")
	inlay := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "inlay.jar")
	for _, f := range []string{model, inlay} {
		if _, err := os.Stat(f); err != nil {
			t.Skipf("missing %s", f)
		}
	}
	dir := k.pluginFolder(t, "", model, inlay)
	// The offline bot has no skin URL.
	cfg := filepath.Join(dir, "plugins", "ModelEngine")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "config.yml"), []byte("Model-Engine:\n  User-Limb:\n    Eager-Generate-Skins: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	if !strings.Contains(r.output(), "[ModelEngine] Enabling ModelEngine") {
		t.Fatal("ModelEngine did not enable")
	}
	if !strings.Contains(r.output(), "Resource pack zipped.") {
		r.says("Resource pack zipped.")
	}
	checkModelPack(t, cfg)
	// ModelEngine may hide the base entity before the client has ever seen it.
	alice := r.join(client.Options{Name: "Alice", Lenient: true})
	r.says("CHECK block=inlay:pillar[axis=z] wand=true")
	alice.seesBlock(geom.BlockPos{Y: 100}, "minecraft:stone")
	alice.until("custom wand", func() bool { return alice.carries("minecraft:paper") == 2 })
	r.command("op Alice")
	r.says("Made Alice a server operator")
	r.command("fill -6 99 -6 6 99 6 minecraft:stone")
	r.command("tp Alice 0.5 100 2.5 180 0")
	alice.until("on the platform", func() bool { return alice.feet() == (geom.BlockPos{Y: 100, Z: 2}) })
	alice.runs("meg summon internal_fire pig")
	checkTrackedModel(r, alice)

	// Clicking the client-only hitbox must reach the server's pig.
	hitbox := alice.sees("minecraft:interaction")
	alice.must("use the hitbox", alice.Meet(hitbox.ID))
	alice.must("hit the model", alice.Attack(hitbox.ID))
	alice.runs("data get entity @e[type=pig,limit=1] Health")
	alice.hears("9.0f")
	r.stop()

	// Restore the saved pig without another summon. The plugin sets its
	// movement attributes again before it starts tracking the model.
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice", Lenient: true})
	r.says("CHECK block=inlay:pillar[axis=z] wand=true")
	checkTrackedModel(r, alice)

	// The chunk stays in the core. The new JVM must hear about its saved
	// entities even though the chunk is never read from disk again.
	replaceInlayHost(t, r)
	alice = r.join(client.Options{Name: "Alice", Lenient: true})
	r.says("CHECK block=inlay:pillar[axis=z] wand=true")
	alice.runs("data get entity @e[type=pig,limit=1] Health")
	alice.hears("9.0f")
	checkTrackedModel(r, alice)
	stopAfterReplacement(r)
}

func checkModelPack(t *testing.T, cfg string) {
	t.Helper()
	pack, err := zip.OpenReader(filepath.Join(cfg, "resource pack.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer pack.Close()
	if !slices.ContainsFunc(pack.File, func(f *zip.File) bool {
		return strings.HasPrefix(f.Name, "assets/") && strings.HasSuffix(f.Name, ".json")
	}) {
		t.Fatal("ModelEngine produced no assets")
	}
}

func checkTrackedModel(r *running, alice bot) {
	r.Helper()
	alice.until("ModelEngine display", func() bool {
		return slices.ContainsFunc(alice.Entities(), func(e client.Entity) bool { return e.Type == "minecraft:item_display" })
	})
	r.command("meg health")
	r.says("Model Updaters:")
	r.expect(regexp.MustCompile(`data_tracker_[0-9]+: [1-9]`), patience)
}
