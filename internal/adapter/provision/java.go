package provision

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	minJava          = 25
	testedJava       = 25
	javaProbeTimeout = 20 * time.Second
	javaDownloads    = "https://adoptium.net/temurin/releases/?version=25"
)

// Java is an installed Java runtime.
type Java struct {
	Path    string // the real executable, never a launcher that would start it as a second process
	Version string
	Major   int
	Source  string // where it was found: "--java", "JAVA_HOME", "PATH" or "installed"
}

// FindJava returns explicit, or the first suitable runtime of JAVA_HOME, PATH and the usual install locations.
func FindJava(ctx context.Context, explicit string) (Java, error) {
	return javaSearch{explicit: explicit, javaHome: os.Getenv("JAVA_HOME"), onPath: javasOnPath(os.Getenv("PATH")), homes: installedJavas()}.run(ctx)
}

type javaSearch struct {
	explicit string
	javaHome string
	onPath   []string
	homes    []string
}

type rejectedJava struct{ path, source, reason string }

type javaMissingError struct{ rejected []rejectedJava }

func (e *javaMissingError) Error() string {
	var text strings.Builder
	fmt.Fprintf(&text, "Java %d or newer is needed, but none was found.\n", minJava)
	for _, r := range e.rejected {
		fmt.Fprintf(&text, "  %s (%s): %s\n", r.path, r.source, r.reason)
	}
	fmt.Fprintf(&text, "Install Java %d, for example from %s, or name one with --java <path>.", minJava, javaDownloads)
	return text.String()
}

func (s javaSearch) run(ctx context.Context) (Java, error) {
	missing := &javaMissingError{}
	try := func(path, source string) (Java, bool) {
		java, err := probeJava(ctx, path)
		java.Source = source
		switch {
		case err != nil:
			missing.rejected = append(missing.rejected, rejectedJava{path, source, err.Error()})
		case java.Major < minJava:
			missing.rejected = append(missing.rejected, rejectedJava{java.Path, source, "Java " + java.Version})
		default:
			return java, true
		}
		return Java{}, false
	}
	if s.explicit != "" {
		if java, ok := try(executableOf(s.explicit), "--java"); ok {
			return java, nil
		}
		return Java{}, cmp.Or(ctx.Err(), error(missing))
	}
	if s.javaHome != "" {
		if java, ok := try(executableOf(s.javaHome), "JAVA_HOME"); ok {
			return java, nil
		}
	}
	for _, path := range s.onPath {
		if java, ok := try(path, "PATH"); ok {
			return java, nil
		}
	}
	var found []Java
	for _, home := range s.homes {
		path := executableOf(home)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if java, ok := try(path, "installed"); ok {
			found = append(found, java)
		}
	}
	if len(found) == 0 {
		return Java{}, cmp.Or(ctx.Err(), error(missing))
	}
	return slices.MinFunc(found, func(a, b Java) int {
		return cmp.Or(cmp.Compare(a.Major, b.Major), -compareJavaVersions(a.Version, b.Version))
	}), nil
}

// executableOf accepts an executable or a Java home.
func executableOf(path string) string {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return filepath.Join(path, "bin", javaExecutable)
	}
	return path
}

// followLinks returns path itself when it leads through a Windows junction, which Go does not resolve.
func followLinks(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	return path
}

// probeJava reads the release file next to the executable. Only launchers without one are started and asked.
func probeJava(ctx context.Context, path string) (Java, error) {
	if _, err := os.Stat(path); err != nil {
		return Java{}, errors.New("not found")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return Java{}, err
	}
	resolved := followLinks(path)
	home := filepath.Dir(filepath.Dir(resolved))
	if version := releaseVersion(filepath.Join(home, "release")); version != "" {
		return newJava(home, version)
	}
	ctx, cancel := context.WithTimeout(ctx, javaProbeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, resolved, "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-XshowSettings:properties", "-version")
	command.Env = javaEnvironment(os.Environ())
	command.WaitDelay = time.Second
	hideWindow(command)
	output, err := command.CombinedOutput()
	if err != nil {
		return Java{}, fmt.Errorf("does not run: %w", err)
	}
	properties := javaProperties(output)
	if properties["java.home"] == "" {
		return Java{}, errors.New("does not tell where it is installed")
	}
	return newJava(properties["java.home"], properties["java.version"])
}

func newJava(home, version string) (Java, error) {
	java := Java{Path: filepath.Join(home, "bin", javaExecutable), Version: version}
	parts := javaVersionNumbers(version)
	java.Major = parts[0]
	if java.Major == 1 && len(parts) > 1 {
		java.Major = parts[1]
	}
	if java.Major == 0 {
		return Java{}, fmt.Errorf("unknown version %q", version)
	}
	if _, err := os.Stat(java.Path); err != nil {
		return Java{}, fmt.Errorf("has no %s", java.Path)
	}
	return java, nil
}

func releaseVersion(path string) string {
	text, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(text)) {
		if value, ok := strings.CutPrefix(line, "JAVA_VERSION="); ok {
			return strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return ""
}

func javaProperties(output []byte) map[string]string {
	properties := map[string]string{}
	for lines := bufio.NewScanner(bytes.NewReader(output)); lines.Scan(); {
		if key, value, ok := strings.Cut(lines.Text(), " = "); ok {
			properties[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return properties
}

// javaVersionNumbers reads the numeric part of versions such as "25.0.2", "1.8.0_451" and "26-ea".
func javaVersionNumbers(version string) []int {
	version, _, _ = strings.Cut(version, "-")
	version, _, _ = strings.Cut(version, "+")
	var numbers []int
	for part := range strings.SplitSeq(strings.ReplaceAll(version, "_", "."), ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			n = 0
		}
		numbers = append(numbers, n)
	}
	return numbers
}

func compareJavaVersions(a, b string) int {
	return slices.Compare(javaVersionNumbers(a), javaVersionNumbers(b))
}

// javaEnvironment drops variables that change the options of every JVM on the machine.
// Without a UTF-8 locale, which services and containers often lack, Java on Linux finds no file below a folder like "größe".
func javaEnvironment(environment []string) []string {
	kept := slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "CLASSPATH", "LC_ALL"}, strings.ToUpper(name))
	})
	return append(kept, "LC_ALL=C.UTF-8")
}

// javasOnPath lists all of them, because an old Java often hides a newer one.
func javasOnPath(path string) []string {
	var found, targets []string
	for _, dir := range filepath.SplitList(path) {
		java := filepath.Join(dir, javaExecutable)
		if info, err := os.Stat(java); err != nil || info.IsDir() || !filepath.IsAbs(java) {
			continue
		}
		if target := followLinks(java); !slices.Contains(targets, target) {
			found, targets = append(found, java), append(targets, target)
		}
	}
	return found
}

func installedJavas() []string {
	user, err := os.UserHomeDir()
	if err != nil {
		user = ""
	}
	patterns := []string{
		filepath.Join(user, ".sdkman", "candidates", "java", "*"),
		filepath.Join(user, ".jdks", "*"),
		filepath.Join(user, ".local", "share", "mise", "installs", "java", "*"),
		filepath.Join(user, ".asdf", "installs", "java", "*"),
	}
	switch runtime.GOOS {
	case "windows":
		vendors := []string{"Java", "Eclipse Adoptium", "Microsoft", "Zulu", "Amazon Corretto", "BellSoft", "GraalVM", "SapMachine", "Semeru"}
		for _, root := range []string{os.Getenv("ProgramFiles"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
			for _, vendor := range vendors {
				patterns = append(patterns, filepath.Join(root, vendor, "*"))
			}
		}
	case "darwin":
		patterns = append(patterns,
			"/Library/Java/JavaVirtualMachines/*/Contents/Home",
			filepath.Join(user, "Library/Java/JavaVirtualMachines/*/Contents/Home"),
			"/opt/homebrew/opt/openjdk*/libexec/openjdk.jdk/Contents/Home",
			"/usr/local/opt/openjdk*/libexec/openjdk.jdk/Contents/Home")
	default:
		patterns = append(patterns, "/opt/java/openjdk", "/usr/lib/jvm/*", "/usr/java/*", "/opt/java/*", "/opt/jdk*", "/usr/local/openjdk-*")
	}
	var homes []string
	for _, pattern := range patterns {
		if !filepath.IsAbs(pattern) {
			continue
		}
		matches, err := filepath.Glob(pattern)
		if err == nil {
			homes = append(homes, matches...)
		}
	}
	return homes
}
