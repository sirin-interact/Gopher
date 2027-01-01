package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

func keep(t *testing.T, c *Config, name, value string) {
	t.Helper()
	var job func()
	c.Keeper(func(f func()) { job = f }, func(err error) { t.Error(err) }).Keep(name, value)
	job()
}

func TestKeptSettingsLeaveTheRestAlone(t *testing.T) {
	for name, x := range map[string]struct{ before, after string }{
		"in place":        {"#Mine\nmotd = Hi \\\n  there\nwhite-list=false\n\nzz=\\u00e9\n", "#Mine\nmotd = Hi \\\n  there\nwhite-list=true\n\nzz=\\u00e9\n"},
		"windows":         {"#Mine\r\nwhite-list : false\r\nmotd=x\r\n", "#Mine\r\nwhite-list=true\r\nmotd=x\r\n"},
		"over two lines":  {"white-\\\n  list=fal\\\nse\nmotd=x\n", "white-list=true\nmotd=x\n"},
		"the last counts": {"white-list=false\nwhite-list=false", "white-list=false\nwhite-list=true"},
		"a comment":       {"#white-list=false\\\n!white-list=false\nmotd=x", "#white-list=false\\\n!white-list=false\nmotd=x\nwhite-list=true\n"},
		"an open end":     {"motd=x\\", "motd=x\\\n\nwhite-list=true\n"},
		"old line ends":   {"motd=x\rwhite-list=false\rzz=1", "motd=x\rwhite-list=true\nzz=1"},
		"nothing":         {"", "white-list=true\n"},
	} {
		dir := folder(t, files{"server.properties": x.before})
		c, _ := complete(t, dir, newest)
		if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(x.before), 0o644); err != nil {
			t.Fatal(err)
		}
		keep(t, c, "white-list", "true")
		if got := contents(t, dir)["server.properties"]; got != x.after {
			t.Errorf("%s:\n%q\nwant\n%q", name, got, x.after)
		}
		if again, _ := complete(t, dir, newest); !again.Whitelist {
			t.Errorf("%s: the next start does not know", name)
		}
	}
}

func TestKeeperWritesTheLastValueAndTriesAgain(t *testing.T) {
	dir := folder(t, files{"server.properties": "white-list=false\n"})
	c, _ := complete(t, dir, newest)
	var jobs []func()
	var failures []error
	k := c.Keeper(func(f func()) { jobs = append(jobs, f) }, func(err error) { failures = append(failures, err) })
	k.Keep("white-list", "true")
	k.Keep("white-list", "false")
	k.Keep("white-list", "true")
	k.Keep("player-idle-timeout", "5")
	if len(jobs) != 1 || k.Changes() != 4 {
		t.Fatalf("%d jobs for %d changes", len(jobs), k.Changes())
	}
	jobs[0]()
	if again, _ := complete(t, dir, newest); !again.Whitelist || again.IdleTimeout.Minutes() != 5 {
		t.Fatalf("whitelist %v, timeout %v", again.Whitelist, again.IdleTimeout)
	}

	path := filepath.Join(dir, "server.properties")
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	k.Keep("white-list", "false")
	jobs[1]()
	if len(failures) != 1 || k.Settle() == nil {
		t.Fatalf("%v", failures)
	}
	if err := errors.Join(os.Remove(path), os.Rename(path+".away", path)); err != nil {
		t.Fatal(err)
	}
	if err := k.Settle(); err != nil {
		t.Fatal(err)
	}
	if again, _ := complete(t, dir, newest); again.Whitelist {
		t.Error("the change is not written when the file is there again")
	}
	k.Keep("enforce-whitelist", "true")
	jobs[2]()
	if again, _ := complete(t, dir, newest); again.Whitelist || !again.EnforceWhitelist {
		t.Fatalf("whitelist %v, enforced %v", again.Whitelist, again.EnforceWhitelist)
	}
}

func TestKeptSettingsLeaveTheRightsOfTheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such rights")
	}
	for _, rights := range []fs.FileMode{0o600, 0o664} { // passwords are in it, or a group may edit it
		dir := folder(t, files{"server.properties": "white-list=false\nrcon.password=secret\n"})
		path := filepath.Join(dir, "server.properties")
		if err := os.Chmod(path, rights); err != nil {
			t.Fatal(err)
		}
		c, _ := complete(t, dir, newest)
		keep(t, c, "white-list", "true")
		if about, err := os.Stat(path); err != nil || about.Mode().Perm() != rights {
			t.Errorf("%v instead of %v, %v", about.Mode(), rights, err)
		}
	}
}

// A full disk must not cost the owner the settings.
func TestSettingsThatCannotBeKeptLeaveTheFileAlone(t *testing.T) {
	const before = "motd=Hi\nwhite-list=false\n"
	dir := folder(t, files{"server.properties": before})
	c, _ := complete(t, dir, newest)
	path := filepath.Join(dir, "server.properties")
	if err := errors.Join(os.WriteFile(path, []byte(before), 0o644), os.Mkdir(path+".tmp", 0o755), os.WriteFile(filepath.Join(path+".tmp", "x"), nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	var job func()
	var failure error
	c.Keeper(func(f func()) { job = f }, func(err error) { failure = err }).Keep("white-list", "true")
	job()
	if got, err := os.ReadFile(path); failure == nil || err != nil || string(got) != before {
		t.Errorf("the file has %q, %v, the failure is %v", got, err, failure)
	}
}

func TestSettingsAreAddedCompletelyOrNotAtAll(t *testing.T) {
	const before = "motd=Hi\n"
	dir := folder(t, files{"server.properties": before})
	c, err := Load(Options{Dir: dir, Version: newest, Log: &messages{}})
	path := filepath.Join(dir, "server.properties")
	if err := errors.Join(err, os.MkdirAll(filepath.Join(path+".tmp", "x"), 0o755)); err != nil {
		t.Fatal(err)
	}
	failure := c.WriteMissing()
	if got, err := os.ReadFile(path); failure == nil || err != nil || string(got) != before {
		t.Errorf("the file has %q, %v, the failure is %v", got, err, failure)
	}
}

func TestReadOnlySettingsStayAsTheyAre(t *testing.T) {
	dir := folder(t, nil)
	c, _ := complete(t, dir, newest)
	path := filepath.Join(dir, "server.properties")
	before := contents(t, dir)["server.properties"]
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if err := c.setProperties(map[string]string{"motd": "Bye"}); err == nil && os.Getuid() != 0 {
		t.Error("no error for a file that cannot be written")
	}
	if contents(t, dir)["server.properties"] != before && os.Getuid() != 0 {
		t.Error("the file has changed")
	}
}

func TestSettingsInAFileThatCannotBeReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.properties")
	if err := os.WriteFile(path, []byte("white-list=false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"a=1\n", "white-list=true\na=1\n"} {
		if err := overwrite(path, content); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != content {
			t.Errorf("%q, %v", got, err)
		}
	}
}

// FuzzKeep changes a setting in a file that somebody has written by hand. The others keep their values.
func FuzzKeep(f *testing.F) {
	f.Add("#Mine\nmotd = Hi \\\n  there\nwhite-list=false\n\nzz=\\u00e9\n", "white-list", "true")
	f.Add("motd=x\\", "white-list", "a\\\nb=c")
	f.Add("a=b\r\nc\\\r\n=d", "c", "")
	f.Add("c \r0", "c", "")
	f.Add("\\\n#a\\\nc=d\nc\\", "c", "e")
	f.Add("motd=\xe9\n", "level-name", "\u00e9")
	f.Add("motd=\u00e9\nlevel-name=\xe9\n", "level-name", "world")
	f.Fuzz(func(t *testing.T, file, name, value string) {
		if name == "" || strings.ContainsAny(name, " \t\r\n\f\\:=#!\ufeff") || !utf8.ValidString(name) || !utf8.ValidString(value) || strings.Trim(value, " \t\f") != value {
			return
		}
		before, after := parseProperties([]byte(file)), parseProperties([]byte(withProperty(file, name, value)))
		if v := child(after, name); v == nil || v.Value != value {
			t.Errorf("%q in %q: %s is not kept, but %+v", withProperty(file, name, value), file, name, v)
		}
		entries(before, func(other string, want *yaml.Node) {
			if v := child(after, other); other != name && (v == nil || v.Value != child(before, other).Value) {
				t.Errorf("%q became %q: %s was %q and is %+v", file, withProperty(file, name, value), other, want.Value, v)
			}
		})
	})
}
