//go:build unix

package native

import (
	"errors"
	"net"
	"os"
	"os/user"
	"strings"

	"golang.org/x/sys/unix"
)

const bootLibraries = "lib"

func libraryPath() string { return "/usr/lib" }

// systemProperties adds what depends on the system, and returns the language and the country of the user.
func systemProperties(l map[int]string) (lang, country string) {
	l[propUserHome], l[propUserName] = "?", "?"
	if u, err := user.Current(); err == nil {
		l[propUserHome], l[propUserName] = u.HomeDir, u.Username
	} else if h, err := os.UserHomeDir(); err == nil {
		l[propUserHome] = h
	}
	l[propTmpdir], l[propLineSeparator], l[propNativeEncoding], l[propJnuEncoding], l[propOS] = "/tmp", "\n", "UTF-8", "UTF-8", "Linux"
	var u unix.Utsname
	if unix.Uname(&u) == nil {
		l[propOSVersion] = unix.ByteSliceToString(u.Release[:])
	}
	adjust(l)
	lang = "en"
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v, _, _ = strings.Cut(v, ".")
			if a, b, ok := strings.Cut(v, "_"); ok && len(a) == 2 && len(b) >= 2 {
				lang, country = a, b[:2]
			}
			break
		}
	}
	return lang, country
}

// zone is the name of the time zone of the system, such as Europe/Berlin.
func zone(string) string {
	if z := strings.TrimPrefix(os.Getenv("TZ"), ":"); z != "" {
		return z
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if z := strings.TrimSpace(string(b)); z != "" {
			return z
		}
	}
	if p, err := os.Readlink("/etc/localtime"); err == nil {
		if _, z, ok := strings.Cut(p, "zoneinfo/"); ok {
			return z
		}
	}
	return ""
}

// unknownHost is what the library says about a name without an address.
func unknownHost(name string, err error) string {
	if d, _ := errors.AsType[*net.DNSError](err); d != nil && (d.IsTemporary || d.IsTimeout) {
		return name + ": Temporary failure in name resolution"
	}
	return name + ": Name or service not known"
}
