// Command compile builds Java sources into class files that a package embeds: compile <sources> <target>.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	stamp    = "sources.sha256"
	javaLine = "25"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: compile <sources> <target>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintf(os.Stderr, "compile %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

// run compiles only when a source changed, because other releases of javac may write slightly different class files.
func run(sources, target string) error {
	files, sum, err := readSources(sources)
	if err != nil {
		return err
	}
	if known, err := os.ReadFile(filepath.Join(target, stamp)); err == nil && strings.TrimSpace(string(known)) == sum {
		return nil
	}
	javac, err := findCompiler()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	arguments := []string{"--release", javaLine, "-encoding", "UTF-8", "-g:source,lines", "-proc:none", "-nowarn", "-d", filepath.Join(target, "classes")}
	if output, err := exec.Command(javac, append(arguments, files...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, output)
	}
	return os.WriteFile(filepath.Join(target, stamp), []byte(sum+"\n"), 0o644)
}

func readSources(sources string) (files []string, sum string, err error) {
	hash := sha256.New()
	err = filepath.WalkDir(sources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".java" {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files = append(files, path)
		text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
		fmt.Fprintf(hash, "%s %d\n", entry.Name(), len(text))
		hash.Write(text)
		return nil
	})
	return files, hex.EncodeToString(hash.Sum(nil)), err
}

func findCompiler() (string, error) {
	candidates := []string{"javac"}
	if home := os.Getenv("JAVA_HOME"); home != "" {
		candidates = append([]string{filepath.Join(home, "bin", "javac")}, candidates...)
	}
	for _, javac := range candidates {
		if version, err := exec.Command(javac, "-version").Output(); err == nil && strings.HasPrefix(string(version), "javac "+javaLine) {
			return javac, nil
		}
	}
	return "", fmt.Errorf("no javac %s in JAVA_HOME or PATH", javaLine)
}
