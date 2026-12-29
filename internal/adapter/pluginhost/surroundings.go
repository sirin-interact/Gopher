package pluginhost

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/platform/mem"
)

const (
	javaTemporary = "/tmp" // of every Java on Linux, whatever TMPDIR says
	systemLocales = "/usr/lib/locale"

	// Windows heeds priorities, and by itself the compiler has a higher one than all other threads of the host and the server.
	compilerPriority = "-XX:CompilerThreadPriority=0"
)

// surroundings makes up for what small systems, services and containers lack. The flags must come before those of the operator.
func surroundings(environment []string, dir string) (env, flags []string, err error) {
	switch runtime.GOOS {
	case "linux":
	case "windows":
		return environment, []string{compilerPriority}, nil
	default:
		return environment, nil, nil
	}
	if !readsAllNames(environment, systemLocales) {
		environment = slices.DeleteFunc(slices.Clone(environment), func(entry string) bool { return strings.HasPrefix(entry, "LC_ALL=") })
		environment = append(environment, "LC_ALL=C.UTF-8")
	}
	environment, native := mem.Native(environment)
	flags, err = temporaryFolder(javaTemporary, dir)
	return environment, append(flags, native...), err
}

// temporaryFolder names one below dir when nobody can write to the usual one. Plugins unpack their libraries there.
func temporaryFolder(usual, dir string) ([]string, error) {
	if f, err := os.CreateTemp(usual, "gopher-"); err == nil {
		_, err = f.Write([]byte{0}) // a full disk still has room for names
		_ = f.Close()
		_ = os.Remove(f.Name())
		if err == nil {
			return nil, nil
		}
	}
	own := filepath.Join(dir, "tmp")
	return []string{"-Djava.io.tmpdir=" + own}, os.MkdirAll(own, 0o700)
}

// readsAllNames reports whether Java finds files with any name. Without an installed UTF-8 locale it knows only ASCII.
func readsAllNames(environment []string, locales string) bool {
	var name string
	for _, variable := range []string{"LANG=", "LC_CTYPE=", "LC_ALL="} {
		for _, entry := range environment {
			if value, ok := strings.CutPrefix(entry, variable); ok && value != "" {
				name = value
			}
		}
	}
	language, charset, _ := strings.Cut(name, ".")
	if charset = strings.ToLower(strings.ReplaceAll(charset, "-", "")); charset != "utf8" {
		return false
	}
	if _, err := os.Stat(locales); err != nil {
		return true // a system without glibc
	}
	for _, spelling := range []string{name, language + ".utf8"} {
		if _, err := os.Stat(filepath.Join(locales, spelling, "LC_CTYPE")); err == nil {
			return true
		}
	}
	return slices.Contains(archivedLocales(filepath.Join(locales, "locale-archive")), language+".utf8")
}

// archivedLocales reads the names in the archive of glibc, which can be larger than 200 MB.
func archivedLocales(path string) (names []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var head struct{ Magic, Serial, HashOffset, HashUsed, HashSize, Offset, Used, Size uint32 }
	if binary.Read(f, binary.NativeEndian, &head) != nil || head.Magic != 0xde020109 || head.Used > 1<<20 {
		return nil
	}
	text := make([]byte, head.Used)
	if _, err := f.ReadAt(text, int64(head.Offset)); err != nil && err != io.EOF {
		return nil
	}
	for name := range bytes.SplitSeq(text, []byte{0}) {
		names = append(names, string(name))
	}
	return names
}
