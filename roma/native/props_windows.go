package native

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const bootLibraries = "bin"

func libraryPath() string {
	system, _ := windows.GetSystemDirectory()
	root, _ := windows.GetWindowsDirectory()
	program, _ := os.Executable()
	return strings.Join([]string{filepath.Dir(program), root + `\Sun\Java\bin`, system, root, os.Getenv("PATH"), "."}, ";")
}

// systemProperties adds what depends on the system, and returns the language and the country of the user.
func systemProperties(l map[int]string) (lang, country string) {
	l[propUserHome], l[propUserName] = os.Getenv("USERPROFILE"), "?"
	var name [257]uint16
	size := uint32(len(name))
	if r, _, _ := advapi32.NewProc("GetUserNameW").Call(uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&size))); r != 0 {
		l[propUserName] = windows.UTF16ToString(name[:])
	}
	tmp := os.TempDir()
	if !strings.HasSuffix(tmp, `\`) {
		tmp += `\`
	}
	l[propTmpdir], l[propLineSeparator], l[propISAList], l[propPatchLevel] = tmp, "\r\n", l[propArch], ""
	v := windows.RtlGetVersion()
	l[propOS], l[propOSVersion] = edition(v), fmt.Sprintf("%d.%d", v.MajorVersion, v.MinorVersion)

	page := codePage(windows.GetACP())
	l[propNativeEncoding], l[propJnuEncoding] = page, page
	for place, h := range map[int]uint32{propStdinEncoding: windows.STD_INPUT_HANDLE, propStdoutEncoding: windows.STD_OUTPUT_HANDLE, propStderrEncoding: windows.STD_ERROR_HANDLE} {
		l[place] = page
		var mode uint32
		if f, err := windows.GetStdHandle(h); err == nil && windows.GetConsoleMode(f, &mode) == nil {
			if n, err := windows.GetConsoleOutputCP(); err == nil {
				l[place] = codePage(n)
			}
		}
	}

	var locale [85]uint16
	lang = "en"
	if r, _, _ := kernel32.NewProc("GetUserDefaultLocaleName").Call(uintptr(unsafe.Pointer(&locale)), uintptr(len(locale))); r != 0 {
		p := strings.Split(windows.UTF16ToString(locale[:]), "-") // ko-KR, or zh-Hans-CN
		if lang = p[0]; len(p) > 1 && len(p[len(p)-1]) == 2 {
			country = p[len(p)-1]
		}
	}
	return lang, country
}

// codePage is the name that Java has for a code page.
func codePage(n uint32) string {
	switch n {
	case 65001:
		return "UTF-8"
	case 874, 932, 936, 949, 950:
		return map[uint32]string{874: "MS874", 932: "MS932", 936: "GBK", 949: "MS949", 950: "MS950"}[n]
	}
	return fmt.Sprintf("Cp%d", n)
}

// edition is the name of Windows as Java shows it.
func edition(v *windows.OsVersionInfoEx) string {
	if v.ProductType == 1 {
		if v.BuildNumber >= 22000 {
			return "Windows 11"
		}
		return fmt.Sprintf("Windows %d", v.MajorVersion)
	}
	for _, x := range []struct {
		build uint32
		name  string
	}{{26100, "2025"}, {20348, "2022"}, {17763, "2019"}} {
		if v.BuildNumber >= x.build {
			return "Windows Server " + x.name
		}
	}
	return "Windows Server 2016"
}

// zone is the name of the time zone of the system, such as Europe/Berlin. The library has a table with the names that Windows uses.
func zone(home string) string {
	if z := os.Getenv("TZ"); z != "" {
		return z
	}
	var d struct {
		bias                     int32
		standard, daylight       [84]byte
		key                      [128]uint16
		daylightDisabled, unused uint8
	}
	kernel32.NewProc("GetDynamicTimeZoneInformation").Call(uintptr(unsafe.Pointer(&d)))
	key := windows.UTF16ToString(d.key[:])
	b, err := os.ReadFile(filepath.Join(home, "lib", "tzmappings"))
	if key == "" || err != nil {
		return ""
	}
	found := ""
	_, country := systemProperties(map[int]string{})
	for _, l := range strings.Split(string(b), "\n") {
		if p := strings.Split(strings.TrimSpace(l), ":"); len(p) >= 3 && p[0] == key && (p[1] == country || p[1] == "001" && found == "") {
			found = p[2]
		}
	}
	return found
}
