package provision

import (
	"strings"
	"testing"
)

func TestIndexPathsStayInside(t *testing.T) {
	hash := strings.Repeat("0", 64)
	if files, err := parseIndex(hash + "\tid\torg/a/b-1.jar\r\n\n"); err != nil || len(files) != 1 || files[0].path != "org/a/b-1.jar" {
		t.Errorf("read %v, %v", files, err)
	}
	for _, path := range []string{"", "..", "../a.jar", "a/../../b.jar", "/a.jar", `..\a.jar`, `a\b.jar`, `C:\a.jar`, "a.jar\tb"} {
		if files, err := parseIndex(hash + "\tid\t" + path + "\n"); err == nil {
			t.Errorf("path %q accepted as %v", path, files)
		}
	}
	for _, text := range []string{"", "\n", hash[1:] + "\tid\ta.jar\n", hash + "\ta.jar\n"} {
		if files, err := parseIndex(text); err == nil {
			t.Errorf("list %q accepted as %v", text, files)
		}
	}
}
