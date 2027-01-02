package provision

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// temurinVersion is the Java that is fetched when the machine has none that fits.
const temurinVersion = "25.0.5.1+2"

const temurinDownloads = "https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/"

// temurin is a runtime from Adoptium, pinned by content.
type temurin struct {
	url  string
	want digest
}

var temurins = map[string]temurin{
	"linux/amd64":   {temurinDownloads + "OpenJDK25U-jre_x64_linux_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "2edef9e4f81ec5ee426d023336d4cfbd7b4644e99884e7a73a6a867b70b17acf", size: 61751939}},
	"linux/arm64":   {temurinDownloads + "OpenJDK25U-jre_aarch64_linux_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "c6161dcfb365024fbfbcda265343d562d6f821c78dd8e7aeaeaf294893f6ff8b", size: 60526698}},
	"alpine/amd64":  {temurinDownloads + "OpenJDK25U-jre_x64_alpine-linux_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "b3d29ef8453da5e29c86b1ae08d8ed2a02597782b4ab5637e87f87b6bcc4cba9", size: 60946552}},
	"alpine/arm64":  {temurinDownloads + "OpenJDK25U-jre_aarch64_alpine-linux_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "2d50e05c4120fb1f35ced1a3cc53aa83040e5732c4e5955461cf2749db69cc2f", size: 59761040}},
	"windows/amd64": {temurinDownloads + "OpenJDK25U-jre_x64_windows_hotspot_25.0.5.1_2.zip", digest{sha256: "3260a1b9899f30ac80d737daafc053042c525249f52d066101fbf81d78d73f25", size: 58599439}},
	"darwin/arm64":  {temurinDownloads + "OpenJDK25U-jre_aarch64_mac_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "70adbb3ce5cf924c8b60dd84272fdd5fba6d021014aa0c1f5cf66a198bd270c5", size: 56303568}},
	"darwin/amd64":  {temurinDownloads + "OpenJDK25U-jre_x64_mac_hotspot_25.0.5.1_2.tar.gz", digest{sha256: "fac7e81bba96b45cfc3381dbc8bbca6ffd129e3e30aed70493245b61dde7d639", size: 42215950}},
}

func thisSystem() string {
	system := runtime.GOOS
	if _, err := os.Stat("/etc/alpine-release"); err == nil && system == "linux" {
		system = "alpine" // has another C library
	}
	return system + "/" + runtime.GOARCH
}

func (p *Provisioner) javaDir() string { return filepath.Join(p.options.CacheDir, "java") }

// Java returns a runtime of the machine that fits, or one that this server has fetched for itself.
func (p *Provisioner) Java(ctx context.Context) (Java, error) {
	java, err := p.presentJava(ctx)
	if p.mayFetchJava(err) {
		err = p.locked(ctx, func(scratch string) error {
			java, err = p.fetchedJava(ctx, scratch)
			return err
		})
	}
	return p.chosen(java, err)
}

// chosen replaces a Java by Roma when the operator wants that.
func (p *Provisioner) chosen(java Java, err error) (Java, error) {
	if err != nil || !p.options.Roma {
		return java, err
	}
	return p.roma(java)
}

// java is Java for a caller that holds the lock.
func (p *Provisioner) java(ctx context.Context, scratch string) (Java, error) {
	return p.chosen(p.fetchedJava(ctx, scratch))
}

func (p *Provisioner) fetchedJava(ctx context.Context, scratch string) (Java, error) {
	java, err := p.presentJava(ctx)
	if !p.mayFetchJava(err) {
		return java, err
	}
	home := filepath.Join(p.javaDir(), temurinVersion)
	if fetchErr := p.fetchJava(ctx, home, scratch); fetchErr != nil {
		if old, ok := p.earlierJava(ctx); ok {
			p.options.Log.Warn("Going on with an older Java", "version", old.Version, "error", fetchErr)
			return old, nil
		}
		return Java{}, fmt.Errorf("%w\n%w", err, fetchErr)
	}
	p.removeOldJavas(home)
	return ownJava(ctx, home)
}

func (p *Provisioner) presentJava(ctx context.Context) (Java, error) {
	java, err := p.findJava(ctx)
	if p.mayFetchJava(err) {
		if own, ownErr := ownJava(ctx, filepath.Join(p.javaDir(), temurinVersion)); ownErr == nil {
			return own, nil
		}
	}
	return java, err
}

// mayFetchJava is false for a Java that the operator has named, because that is a mistake to tell about.
func (p *Provisioner) mayFetchJava(err error) bool {
	return p.options.JavaPath == "" && errors.As(err, new(*javaMissingError))
}

func ownJava(ctx context.Context, home string) (Java, error) {
	java, err := probeJava(ctx, executableOf(home))
	java.Source = "downloaded"
	return java, err
}

func (p *Provisioner) fetchJava(ctx context.Context, home, scratch string) error {
	if p.options.Offline {
		return fmt.Errorf("%w: Gopher does not download one either", ErrOffline)
	}
	build, ok := p.temurins[p.system]
	if !ok {
		return fmt.Errorf("there is none to download for %s", p.system)
	}
	p.options.Log.Info(fmt.Sprintf("This machine has no Java %d. Downloading one from Adoptium into %s (%d MB)", minJava, p.javaDir(), build.want.size>>20))
	archive, stage := filepath.Join(scratch, "java.archive"), filepath.Join(scratch, "java")
	if err := p.fetcher.download(ctx, build.url, archive, build.want); err != nil {
		return err
	}
	if err := unpackJava(archive, strings.HasSuffix(build.url, ".zip"), stage); err != nil {
		return fmt.Errorf("unpack Java: %w", err)
	}
	if err := tryJava(ctx, executableOf(stage)); err != nil {
		return err
	}
	return place(stage, home, func() error {
		_, err := ownJava(ctx, home)
		return err
	})
}

// tryJava finds out whether the runtime fits the libraries of this system.
func tryJava(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, javaProbeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, path, "-version")
	command.Env = proc.JavaEnvironment(os.Environ())
	hideWindow(command)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("the downloaded Java does not run on this system: %w\n%s", err, output)
	}
	return nil
}

func (p *Provisioner) earlierJava(ctx context.Context) (Java, bool) {
	homes, _ := filepath.Glob(filepath.Join(p.javaDir(), "*"))
	for _, home := range homes {
		if java, err := ownJava(ctx, home); err == nil && java.Major >= minJava {
			return java, true
		}
	}
	return Java{}, false
}

func (p *Provisioner) removeOldJavas(keep string) {
	homes, _ := filepath.Glob(filepath.Join(p.javaDir(), "*"))
	for _, home := range homes {
		if home == keep {
			continue
		}
		if err := os.RemoveAll(home); err != nil {
			p.options.Log.Warn("Cannot remove an old Java", "error", err)
		}
	}
}

// unpackJava writes the home of the runtime in a verified archive to dir.
func unpackJava(archive string, zipped bool, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if zipped {
		return unzipJava(archive, root)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	unpacked, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for files := tar.NewReader(unpacked); ; {
		header, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		// The only links lead to licenses that the archive has as files too.
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if err := putJava(root, header.Name, header.FileInfo().Mode(), files); err != nil {
			return err
		}
	}
}

func unzipJava(archive string, root *os.Root) error {
	files, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer files.Close()
	for _, f := range files.File {
		if f.FileInfo().IsDir() {
			continue
		}
		content, err := f.Open()
		if err != nil {
			return err
		}
		err = putJava(root, f.Name, f.Mode(), content)
		_ = content.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// putJava leaves out the folder around the home, which on macOS is three deep.
func putJava(root *os.Root, name string, mode os.FileMode, content io.Reader) error {
	_, name, _ = strings.Cut(name, "/")
	if inside, ok := strings.CutPrefix(name, "Contents/Home/"); ok {
		name = inside
	} else if strings.HasPrefix(name, "Contents/") {
		return nil
	}
	path := filepath.FromSlash(name)
	if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	permission := os.FileMode(0o644)
	if mode&0o100 != 0 || strings.HasPrefix(name, "bin/") {
		permission = 0o755
	}
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, permission)
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, content); err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
