package provision

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision/remap"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

//go:generate go run ./compile ../../../bridge/extractor/src/main/java gen

const (
	extractorClass   = "gopher.extractor.Main"
	extractorTimeout = 10 * time.Minute
	extractorMemory  = "-Xmx384m"
	logTailLines     = 12
	// bundlerRevision changes when writeDatapack starts to produce other bytes from the same input. Packs without version.json
	// are still good, because only a command asks for it.
	bundlerRevision = 1
)

//go:embed gen/classes
var generated embed.FS

func extractorClasses() (fs.FS, error) { return fs.Sub(generated, "gen/classes") }

// extractorID names the code that builds packs. Packs of another id are never used.
func extractorID(classes fs.FS) (string, error) {
	sum := sha256.New()
	fmt.Fprintf(sum, "%d %d\n", bundlerRevision, remap.Revision)
	err := fs.WalkDir(classes, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(classes, path)
		fmt.Fprintf(sum, "%s %d\n", path, len(content))
		sum.Write(content)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("embedded extractor: %w", err)
	}
	return hex.EncodeToString(sum.Sum(nil)[:4]), nil
}

// extract gives the JVM a working directory of its own, because the server's logging creates files there.
func extract(ctx context.Context, java Java, classes fs.FS, id string, classPath []string, out, scratch, logPath string) error {
	classDir, runDir := filepath.Join(scratch, "classes"), filepath.Join(scratch, "run")
	if err := os.CopyFS(classDir, classes); err != nil {
		return err
	}
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return err
	}
	log, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer log.Close()

	ctx, cancel := context.WithTimeout(ctx, extractorTimeout)
	defer cancel()
	arguments, err := extractorArguments(java, runDir, append([]string{classDir}, classPath...), out, id)
	if err != nil {
		return err
	}
	command := exec.CommandContext(ctx, java.Path, arguments...)
	command.Dir = runDir
	command.Env = proc.JavaEnvironment(os.Environ())
	command.Stdout, command.Stderr = log, log
	command.WaitDelay = 5 * time.Second
	if err := runJava(command); err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return fmt.Errorf("%s %s: %w\n%s", java.Path, extractorClass, err, logTail(logPath))
	}
	return nil
}

// checkFolder refuses folders that Java's class loaders cannot open files in.
func checkFolder(path string) error {
	culprit := ""
	if strings.Contains(filepath.ToSlash(path)+"/", "!/") {
		culprit = "!"
	}
	for _, r := range path {
		if r > 0xffff {
			culprit = string(r)
		}
	}
	if culprit != "" {
		return fmt.Errorf("the path %s contains %q, which Java cannot handle; please rename the folder", path, culprit)
	}
	return nil
}

// extractorArguments uses relative paths: Windows limits the length, and the JVM cannot decode every character of absolute ones.
func extractorArguments(java Java, dir string, classPath []string, out, id string) ([]string, error) {
	relative := func(path string) string {
		if short, err := filepath.Rel(dir, path); err == nil {
			return short
		}
		return path
	}
	entries := make([]string, len(classPath))
	for i, path := range classPath {
		entries[i] = relative(path)
		if strings.ContainsRune(entries[i], os.PathListSeparator) {
			return nil, fmt.Errorf("the path %s contains %q, which Java cannot handle", path, os.PathListSeparator)
		}
	}
	arguments := []string{extractorMemory, "-XX:+UseSerialGC"}
	if java.Major >= 26 {
		arguments = append(arguments, "--enable-final-field-mutation=ALL-UNNAMED")
	}
	return append(arguments, "-cp", strings.Join(entries, string(os.PathListSeparator)), extractorClass, relative(out), id), nil
}

func logTail(path string) string {
	text, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	return strings.Join(lines[max(0, len(lines)-logTailLines):], "\n")
}

// checkExtracted refuses a pack that is incomplete or belongs to another version.
func checkExtracted(pack *packFile, version string) error {
	if warnings := pack.column("warning", "text"); len(warnings) > 0 {
		return fmt.Errorf("the extractor does not understand Minecraft %s completely:\n  %s", version, strings.Join(warnings, "\n  "))
	}
	meta := pack.pairs("meta", "key", "value")
	if meta["id"] != version {
		return fmt.Errorf("the pack is for Minecraft %q instead of %s", meta["id"], version)
	}
	if len(pack.column("layout", "hash")) == 0 {
		return errors.New("the pack has no packet layouts")
	}
	return nil
}
