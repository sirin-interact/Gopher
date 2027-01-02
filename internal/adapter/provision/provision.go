// Package provision turns an official server jar into the data files Gopher runs on, and finds the Java that does it.
package provision

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision/remap"
)

// ErrEULA means that something must be fetched from Mojang, which needs an accepted EULA.
var ErrEULA = errors.New("the Minecraft EULA is not accepted")

// ErrOffline means that something is missing and offline mode forbids fetching it.
var ErrOffline = errors.New("offline mode")

const (
	eulaURL = "https://aka.ms/MinecraftEULA"
	// packLifetime is how long an unused pack stays, because another build of Gopher may share the cache.
	packLifetime = 30 * 24 * time.Hour
	sumSuffix    = ".sha256"
)

// Options say where to work and what is allowed.
type Options struct {
	ServerDir    string // its cache and libraries folders are searched for files that Paper has downloaded
	CacheDir     string // default: .gopher/cache in ServerDir
	JavaPath     string // Java executable or home named by the operator; empty: search
	Roma         bool   // run Java programs with the virtual machine inside of Gopher
	EULAAccepted bool   // the operator has accepted the Minecraft EULA; nothing is fetched from Mojang otherwise
	Offline      bool   // never use the network
	Log          *slog.Logger
	Client       *http.Client // default: http.DefaultClient, which honours the proxy variables
	ManifestURL  string       // default: Mojang's version manifest
}

// Pack names the two files of a prepared version.
type Pack struct {
	Static   string // GVPK: static tables
	Datapack string // GVPD: datapack and language files
}

// Provisioner prepares versions in one cache directory, which several processes may share.
type Provisioner struct {
	options  Options
	fetcher  fetcher
	releases []release
	classes  fs.FS
	findJava func(context.Context) (Java, error)
	temurins map[string]temurin
	system   string // key of temurins
}

// New applies the defaults of the options.
func New(options Options) (*Provisioner, error) {
	if options.CacheDir == "" {
		options.CacheDir = filepath.Join(options.ServerDir, ".gopher", "cache")
	}
	cache, err := filepath.Abs(options.CacheDir)
	if err != nil {
		return nil, fmt.Errorf("cache directory: %w", err)
	}
	options.CacheDir = cache
	if options.Log == nil {
		options.Log = slog.New(slog.DiscardHandler)
	}
	if options.Client == nil {
		options.Client = http.DefaultClient
	}
	if options.ManifestURL == "" {
		options.ManifestURL = mojangManifest
	}
	classes, err := extractorClasses()
	if err != nil {
		return nil, err
	}
	return &Provisioner{
		options: options,
		fetcher: fetcher{
			client: options.Client, log: options.Log, retryDelay: time.Second, stallTimeout: stallTimeout, patience: patience,
			places: newPlaces(filepath.Join(options.CacheDir, RefusedFile)),
		},
		releases: releases,
		classes:  classes,
		findJava: func(ctx context.Context) (Java, error) { return FindJava(ctx, options.JavaPath) },
		temurins: temurins,
		system:   thisSystem(),
	}, nil
}

// Pack returns the pack of a version and builds it first when the cache does not have it.
func (p *Provisioner) Pack(ctx context.Context, version string) (Pack, error) {
	rel, err := findRelease(p.releases, version)
	if err != nil {
		return Pack{}, err
	}
	id, err := extractorID(p.classes)
	if err != nil {
		return Pack{}, err
	}
	base := filepath.Join(p.options.CacheDir, "packs", fmt.Sprintf("%s-%.12s-%s", version, rel.inner, id))
	pack := Pack{Static: base + ".gvp", Datapack: base + ".gvpd"}
	if pack.check() == nil {
		pack.touch()
		return pack, nil
	}
	err = p.locked(ctx, func(scratch string) error {
		if pack.check() == nil {
			return nil
		}
		return p.build(ctx, rel, id, pack, scratch)
	})
	if err != nil {
		return Pack{}, fmt.Errorf("prepare Minecraft %s: %w", version, err)
	}
	return pack, nil
}

// ServerJars returns the class path of the official server with official names, for programs that run parts of it.
func (p *Provisioner) ServerJars(ctx context.Context, version string) ([]string, error) {
	rel, err := findRelease(p.releases, version)
	if err != nil {
		return nil, err
	}
	dir := p.serverDir(rel)
	if jars, err := openServer(dir); err == nil && checkFolder(dir) == nil {
		return jars, nil
	}
	var jars []string
	err = p.locked(ctx, func(scratch string) error {
		jars, err = p.server(ctx, rel, scratch)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("prepare the server of Minecraft %s: %w", version, err)
	}
	return jars, nil
}

func (k Pack) files() []string { return []string{k.Static, k.Datapack, k.Datapack + sumSuffix} }

func (k Pack) check() error {
	if _, err := openPack(k.Static); err != nil {
		return err
	}
	return k.checkDatapack()
}

func (k Pack) checkDatapack() error {
	sum, err := os.ReadFile(k.Datapack + sumSuffix)
	if err != nil {
		return err
	}
	if len(sum) != 64 {
		return fmt.Errorf("%s%s: not a checksum", k.Datapack, sumSuffix)
	}
	return digest{sha256: string(sum)}.checkFile(k.Datapack)
}

// touch marks the pack as used. That fails in a read-only cache, where nobody removes packs either.
func (k Pack) touch() {
	now := time.Now()
	for _, path := range k.files() {
		_ = os.Chtimes(path, now, now)
	}
}

func (p *Provisioner) locked(ctx context.Context, work func(scratch string) error) error {
	release, held, err := lock(ctx, filepath.Join(p.options.CacheDir, "lock"), func() {
		p.options.Log.Info("Waiting for another server that prepares the same cache", "cache", p.options.CacheDir)
	})
	if err != nil {
		return err
	}
	defer release()
	scratchRoot := filepath.Join(p.options.CacheDir, "tmp")
	if held {
		// Only a killed process can have left something here while we hold the lock. Its Java may still keep files open.
		if err := os.RemoveAll(scratchRoot); err != nil {
			p.options.Log.Warn("Cannot remove temporary files", "error", err)
		}
	}
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return fmt.Errorf("create cache: %w", err)
	}
	scratch, err := os.MkdirTemp(scratchRoot, "")
	if err != nil {
		return fmt.Errorf("create cache: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(scratch); err != nil {
			p.options.Log.Warn("Cannot remove temporary files", "error", err)
		}
	}()
	return work(scratch)
}

func (p *Provisioner) build(ctx context.Context, rel release, id string, pack Pack, scratch string) error {
	jars, err := p.server(ctx, rel, scratch)
	if err != nil {
		return err
	}
	java, err := p.java(ctx, scratch)
	if err != nil {
		return err
	}
	if java.Major > testedJava {
		p.options.Log.Warn("This Java is newer than the ones Gopher was tested with", "version", java.Version)
	}
	p.options.Log.Info("Reading game data, this happens once per version", "version", rel.version, "java", java.Path)
	static, datapack := filepath.Join(scratch, "static"), filepath.Join(scratch, "datapack")
	logPath := filepath.Join(p.options.CacheDir, "extractor-"+rel.version+".log")
	if err := extract(ctx, java, p.classes, id, jars, static, scratch, logPath); err != nil {
		return err
	}
	extracted, err := openPack(static)
	if err != nil {
		return err
	}
	if err := checkExtracted(extracted, rel.version); err != nil {
		return err
	}
	if err := writeDatapack(jars[0], extracted.pairs("document", "path", "json"), datapack); err != nil {
		return err
	}
	sum, err := hashFile(datapack)
	if err != nil {
		return err
	}
	if err := writeFile(datapack+sumSuffix, strings.NewReader(sum)); err != nil {
		return err
	}
	same := digest{sha256: sum}
	if err := place(datapack, pack.Datapack, func() error { return same.checkFile(pack.Datapack) }); err != nil {
		return err
	}
	if err := place(datapack+sumSuffix, pack.Datapack+sumSuffix, pack.checkDatapack); err != nil {
		return err
	}
	if err := place(static, pack.Static, pack.check); err != nil {
		return err
	}
	p.removeOldPacks(rel.version, pack)
	return nil
}

// removeOldPacks deletes packs of the same version that nobody has used for a long time.
func (p *Provisioner) removeOldPacks(version string, keep Pack) {
	dir := filepath.Dir(keep.Static)
	entries, err := os.ReadDir(dir)
	if err != nil {
		p.options.Log.Warn("Cannot look for old packs", "error", err)
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if !strings.HasPrefix(entry.Name(), version+"-") || slices.Contains(keep.files(), path) {
			continue
		}
		info, err := entry.Info()
		if err == nil && time.Since(info.ModTime()) > packLifetime {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			p.options.Log.Warn("Cannot remove an old pack", "error", err)
		}
	}
}

func (p *Provisioner) serverDir(rel release) string {
	name := rel.version
	if rel.mappings != nil {
		name = fmt.Sprintf("%s-named%d", name, remap.Revision)
	}
	return filepath.Join(p.options.CacheDir, "server", name)
}

// server unpacks the server when needed. The caller holds the lock.
func (p *Provisioner) server(ctx context.Context, rel release, scratch string) ([]string, error) {
	dir := p.serverDir(rel)
	if err := checkFolder(dir); err != nil {
		return nil, err
	}
	jars, err := openServer(dir)
	if err == nil {
		return jars, nil
	}
	if _, statErr := os.Stat(dir); statErr == nil {
		p.options.Log.Warn("The prepared server is damaged and will be replaced", "error", err)
		if err := place(dir, filepath.Join(scratch, "damaged"), nil); err != nil {
			return nil, err
		}
	}
	bundle, err := p.obtain(ctx, rel, "server", "mojang_"+rel.version+".jar", rel.bundle, scratch)
	if err != nil {
		return nil, err
	}
	stage := filepath.Join(scratch, "server")
	files, err := unbundle(bundle, rel.inner, stage)
	if err != nil {
		return nil, err
	}
	if rel.mappings != nil {
		if files[0].sha256, err = p.rename(ctx, rel, stage, scratch); err != nil {
			return nil, err
		}
	}
	if err := writeFile(filepath.Join(stage, indexName), strings.NewReader(formatIndex(files))); err != nil {
		return nil, err
	}
	good := func() error {
		_, err := openServer(dir)
		return err
	}
	if err := place(stage, dir, good); err != nil {
		return nil, err
	}
	return openServer(dir)
}

func (p *Provisioner) obtain(ctx context.Context, rel release, kind, name string, want digest, scratch string) (string, error) {
	local := filepath.Join(p.options.ServerDir, "cache", name)
	path := filepath.Join(scratch, name)
	err := copyVerified(local, path, want)
	if err == nil {
		p.options.Log.Info("Using a file that is already here", "file", local)
		return path, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		p.options.Log.Warn("Not using a file from the server folder", "error", err)
	}
	if p.options.Offline {
		return "", fmt.Errorf("%w: Mojang's %s file for Minecraft %s is missing; copy it to %s (sha1 %s)", ErrOffline, kind, rel.version, local, want.sha1)
	}
	if !p.options.EULAAccepted {
		return "", fmt.Errorf("%w: read %s and set eula=true in eula.txt to agree, then Gopher can download the server from Mojang", ErrEULA, eulaURL)
	}
	p.options.Log.Info(fmt.Sprintf("Downloading Minecraft %s from Mojang (%s, %d MB)", rel.version, kind, want.size>>20))
	url, err := p.fetcher.locate(ctx, p.options.ManifestURL, rel.version, kind, want)
	if err == nil {
		err = p.fetcher.download(ctx, url, path, want)
	}
	if err != nil {
		return "", fmt.Errorf("%w\nWithout internet access, copy the file to %s (sha1 %s)", err, local, want.sha1)
	}
	return path, nil
}
