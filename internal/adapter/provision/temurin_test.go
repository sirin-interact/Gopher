package provision

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// javaArchive packs this test program as a runtime, the way Adoptium does for a system.
func javaArchive(t *testing.T, around, version string) (tarball, zipped []byte) {
	t.Helper()
	files := map[string]string{
		around + "/release":               "JAVA_VERSION=\"" + version + "\"\n",
		around + "/bin/" + javaExecutable: string(readTestFile(t, selfAsJava(t))),
		around + "/lib/modules":           "classes",
	}
	if around != "jre" {
		files["jre/Contents/Info.plist"] = "not needed"
	}
	var out bytes.Buffer
	z, err := gzip.NewWriterLevel(&out, gzip.NoCompression) // this program is large
	if err != nil {
		t.Fatal(err)
	}
	w := tar.NewWriter(z)
	for name, content := range files {
		mode := int64(0o644)
		if strings.Contains(name, "/bin/") {
			mode = 0o755
		}
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.WriteHeader(&tar.Header{Name: around + "/legal/a/LICENSE", Linkname: "../b/LICENSE", Typeflag: tar.TypeSymlink}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	var stored bytes.Buffer
	packed := zip.NewWriter(&stored)
	for name, content := range files {
		w, err := packed.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err == nil {
			_, err = io.WriteString(w, content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := packed.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), stored.Bytes()
}

func TestJavaIsFetchedWhenNoneFits(t *testing.T) {
	tarball, zipped := javaArchive(t, "jre", "25.0.9")
	ofMac, _ := javaArchive(t, "jre/Contents/Home", "25.0.9")
	server := newMojang(t, "", map[string][]byte{"java.tar.gz": tarball, "java.zip": zipped, "mac.tar.gz": ofMac})
	none := func(context.Context) (Java, error) { return Java{}, &javaMissingError{} }
	provide := func(t *testing.T, o Options, name string, content []byte) (*Provisioner, *bytes.Buffer) {
		log := &bytes.Buffer{}
		o.Log = slog.New(slog.NewTextHandler(log, nil))
		if o.CacheDir == "" {
			o.CacheDir = t.TempDir()
		}
		p := newFake(t, o, release{})
		p.findJava, p.system = none, "here"
		p.temurins = map[string]temurin{"here": {server.URL + "/" + name, digest{sha256: sha256Of(content), size: int64(len(content))}}}
		return p, log
	}
	t.Setenv(envRole, "java")
	for name, content := range map[string][]byte{"java.tar.gz": tarball, "java.zip": zipped, "mac.tar.gz": ofMac} {
		t.Run(name, func(t *testing.T) {
			p, log := provide(t, Options{}, name, content)
			if err := writeFile(filepath.Join(p.javaDir(), "25.0.1", "release"), strings.NewReader("old")); err != nil {
				t.Fatal(err)
			}
			before := server.downloads.Load()
			for range 2 {
				java, err := p.Java(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if home := filepath.Join(p.javaDir(), temurinVersion); java.Version != "25.0.9" || java.Major != 25 || filepath.Dir(filepath.Dir(java.Path)) != followLinks(home) {
					t.Errorf("got %+v, want the one in %s", java, home)
				}
			}
			if n := server.downloads.Load() - before; n != 1 || strings.Count(log.String(), "from Adoptium") != 1 {
				t.Errorf("%d downloads, log %s", n, log)
			}
			if left, err := os.ReadDir(p.javaDir()); err != nil || len(left) != 1 {
				t.Errorf("%d folders of Java are left, %v", len(left), err)
			}
		})
	}
	t.Run("not when it is forbidden or useless", func(t *testing.T) {
		before := server.requests.Load()
		for _, c := range []struct {
			o      Options
			system string
			want   string
		}{
			{Options{Offline: true}, "here", "offline mode"},
			{Options{JavaPath: "somewhere"}, "here", "Java 25 or newer is needed"},
			{Options{}, "plan9/mips", "none to download for plan9/mips"},
		} {
			p, _ := provide(t, c.o, "java.zip", zipped)
			p.system = c.system
			if _, err := p.Java(t.Context()); err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "--java") {
				t.Errorf("got %v, want %q", err, c.want)
			}
		}
		if n := server.requests.Load() - before; n != 0 {
			t.Errorf("%d requests", n)
		}
	})
	t.Run("another content", func(t *testing.T) {
		p, _ := provide(t, Options{}, "java.zip", tarball)
		if _, err := p.Java(t.Context()); !errors.Is(err, errContent) {
			t.Errorf("got %v", err)
		}
		if _, err := os.Stat(p.javaDir()); !os.IsNotExist(err) {
			t.Errorf("something is left: %v", err)
		}
	})
	t.Run("an older one is better than none", func(t *testing.T) {
		home := fakeHome(t, "25.0.1", "25.0.1")
		p, log := provide(t, Options{CacheDir: filepath.Join(filepath.Dir(home), "cache")}, "gone.zip", zipped)
		if err := os.MkdirAll(p.javaDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(home, filepath.Join(p.javaDir(), "25.0.1")); err != nil {
			t.Fatal(err)
		}
		if java, err := p.Java(t.Context()); err != nil || java.Version != "25.0.1" || !strings.Contains(log.String(), "Going on with an older Java") {
			t.Errorf("got %+v, %v, log %s", java, err, log)
		}
	})
}

// TestRealTemurin fetches the runtime for this system from Adoptium.
func TestRealTemurin(t *testing.T) {
	if os.Getenv("GOPHER_NETWORK") == "" {
		t.Skip("GOPHER_NETWORK is not set")
	}
	p, err := New(Options{CacheDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(t.Output(), nil))})
	if err != nil {
		t.Fatal(err)
	}
	p.findJava = func(context.Context) (Java, error) { return Java{}, &javaMissingError{} }
	java, err := p.Java(t.Context())
	if err != nil || java.Version+"+2" != temurinVersion {
		t.Fatalf("got %+v, %v", java, err)
	}
	if asked, err := (javaSearch{explicit: java.Path}).run(t.Context()); err != nil || asked.Version != java.Version {
		t.Errorf("got %+v, %v", asked, err)
	}
}
