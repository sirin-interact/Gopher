package provision

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// fakeHome creates a Java home; without a version it has no release file.
func fakeHome(t *testing.T, name, version string) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), name)
	if err := writeFile(filepath.Join(home, "bin", javaExecutable), strings.NewReader("not started")); err != nil {
		t.Fatal(err)
	}
	if version != "" {
		text := fmt.Sprintf("IMPLEMENTOR=\"X\"\nJAVA_VERSION=\"%s\"\nJAVA_VERSION_DATE=\"2026-01-20\"\n", version)
		if err := os.WriteFile(filepath.Join(home, "release"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestJavaSearchOrder(t *testing.T) {
	j8, j17 := fakeHome(t, "jre8", "1.8.0_451"), fakeHome(t, "jdk17", "17.0.19")
	old25, new25, j26 := fakeHome(t, "jdk25a", "25.0.2"), fakeHome(t, "jdk25b", "25.0.10"), fakeHome(t, "jdk26", "26-ea")
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		search javaSearch
		home   string
		source string
	}{
		{"JAVA_HOME wins", javaSearch{javaHome: old25, onPath: []string{executableOf(new25)}}, old25, "JAVA_HOME"},
		{"old JAVA_HOME, then PATH", javaSearch{javaHome: j17, onPath: []string{executableOf(j26)}}, j26, "PATH"},
		{"old one hides a newer one on PATH", javaSearch{onPath: []string{executableOf(j8), executableOf(old25), executableOf(new25)}}, old25, "PATH"},
		{"old JAVA_HOME and PATH, then installed", javaSearch{javaHome: j17, onPath: []string{executableOf(j8)}, homes: []string{j26, old25, empty, new25, j17}}, new25, "installed"},
		{"missing JAVA_HOME", javaSearch{javaHome: filepath.Join(empty, "gone"), homes: []string{j26}}, j26, "installed"},
		{"named home", javaSearch{explicit: j26, javaHome: old25}, j26, "--java"},
		{"named executable", javaSearch{explicit: executableOf(j26), javaHome: old25}, j26, "--java"},
		{"named one is too old", javaSearch{explicit: j17, javaHome: old25}, "", ""},
		{"nothing", javaSearch{javaHome: j17, onPath: []string{executableOf(j8)}}, "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			java, err := test.search.run(t.Context())
			if test.home == "" {
				if err == nil {
					t.Fatalf("found %+v", java)
				}
				for _, want := range []string{"Java 25 or newer is needed", "Java 17.0.19", "--java", "https://"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("message lacks %q:\n%v", want, err)
					}
				}
				return
			}
			want, linkErr := filepath.EvalSymlinks(executableOf(test.home))
			if err != nil || linkErr != nil || java.Path != want || java.Source != test.source {
				t.Errorf("got %+v, %v; want %s from %s", java, err, want, test.source)
			}
		})
	}
}

func TestJavasOnPath(t *testing.T) {
	first, second := executableOf(fakeHome(t, "a", "17.0.19")), executableOf(fakeHome(t, "b", "25.0.2"))
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, javaExecutable), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Dir(second))
	dirs := []string{filepath.Dir(first), "", ".", t.TempDir(), folder, filepath.Dir(second), filepath.Dir(first)}
	if got := javasOnPath(strings.Join(dirs, string(os.PathListSeparator))); !slices.Equal(got, []string{first, second}) {
		t.Errorf("got %q, want %q and %q", got, first, second)
	}
}

func TestJavaNamedByARelativePath(t *testing.T) {
	home := fakeHome(t, "jdk25", "25.0.2")
	t.Chdir(filepath.Dir(home))
	java, err := javaSearch{explicit: "jdk25"}.run(t.Context())
	if err != nil || !filepath.IsAbs(java.Path) {
		t.Errorf("got %+v, %v; a JVM in another directory needs an absolute path", java, err)
	}
}

func TestJavaSearchStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	t.Setenv(envRole, "java")
	for _, s := range []javaSearch{{explicit: selfAsJava(t)}, {javaHome: selfAsJava(t)}} {
		if _, err := s.run(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	}
}

func TestJavaBehindALauncher(t *testing.T) {
	home := fakeHome(t, "real", "")
	t.Setenv(envRole, "java")
	t.Setenv(envHome, home)
	java, err := javaSearch{onPath: []string{selfAsJava(t)}}.run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if java.Path != executableOf(home) || java.Version != "25.0.3" || java.Major != 25 {
		t.Errorf("got %+v, want the executable in %s", java, home)
	}
}

func TestInstalledJavaIsTheRealOne(t *testing.T) {
	java, err := FindJava(t.Context(), "")
	if err != nil {
		t.Skip(err)
	}
	output, err := exec.Command(java.Path, "-XshowSettings:properties", "-version").CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", java.Path, err, output)
	}
	want, err := filepath.EvalSymlinks(executableOf(javaProperties(output)["java.home"]))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := filepath.EvalSymlinks(java.Path); err != nil || got != want {
		t.Errorf("found %s, but the JVM runs from %s (%v)", got, want, err)
	}
	t.Logf("%+v", java)
}

func TestJavaVersions(t *testing.T) {
	ordered := []string{"1.8.0_451", "17.0.6", "17.0.19", "25", "25.0.2", "25.0.5.1", "25.0.10", "26-ea", "26.0.1+7"}
	for i := 1; i < len(ordered); i++ {
		if compareJavaVersions(ordered[i-1], ordered[i]) >= 0 {
			t.Errorf("%s is not older than %s", ordered[i-1], ordered[i])
		}
	}
}

func TestJavaOptionsOfOthersAreDropped(t *testing.T) {
	in := []string{"PATH=/bin", "JAVA_TOOL_OPTIONS=-javaagent:x.jar", "_JAVA_OPTIONS=-Xmx64m", "JDK_JAVA_OPTIONS=-Xint", "ClassPath=x", "LC_ALL=C", "JAVA_HOME=/opt/java"}
	if got := proc.JavaEnvironment(in); !slices.Equal(got, []string{"PATH=/bin", "JAVA_HOME=/opt/java", "LC_ALL=C.UTF-8"}) || len(in) != 7 {
		t.Errorf("got %v", got)
	}
}
