package config

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPropertiesFormat(t *testing.T) {
	for source, want := range map[string]string{
		"a=b":                   "a|b",
		"\ufeffa=b":             "a|b",
		"a:b":                   "a|b",
		"a b":                   "a|b",
		"  a  =  b c  ":         "a|b c  ",
		"a==b":                  "a|=b",
		"a":                     "a|",
		"a=":                    "a|",
		"=b":                    "|b",
		"#a=b\n!c=d\n\n e=f":    "e|f",
		"a=1\r\nb=2\rc=3":       "a|1 b|2 c|3",
		"a=1\\\n  2\\\r\n\t3":   "a|123",
		"a=1\\\\\nb=2":          `a|1\ b|2`,
		"# note \\\na=1":        "a|1",
		`a\:b\=c\ d=e`:          "a:b=c d|e",
		`a=C\:\\x\ty`:           "a|C:\\x\ty",
		`a=\uD55C\uD83D\uDE00`:  "a|한😀",
		`a=\u12`:                "a|u12",
		"a=1\na=2":              "a|2",
		"a=caf\xe9":             "a|café",
		"rcon.password=x=y:z#!": "rcon.password|x=y:z#!",
	} {
		root := parseProperties([]byte(source))
		seen := map[string]bool{}
		var got []string
		for i := 0; i < len(root.Content); i += 2 {
			if key := root.Content[i].Value; !seen[key] {
				seen[key] = true
				got = append(got, key+"|"+child(root, key).Value)
			}
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%q: got %q, want %q", source, s, want)
		}
	}
}

func FuzzProperties(f *testing.F) {
	f.Add("a=b\\\n c\n#d", "motd", "§a\\ x\n:=#!")
	f.Add("\\u00", "x", "")
	f.Fuzz(func(t *testing.T, file, key, value string) {
		parseProperties([]byte(file))
		if key == "" || strings.ContainsAny(key, " \t\r\n\f\\:=#!\ufeff") || !utf8.ValidString(key) || !utf8.ValidString(value) || strings.Trim(value, " \t\f") != value {
			return
		}
		root := parseProperties(append(appendProperty(nil, key, value), '\n'))
		if v := child(root, key); v == nil || v.Value != value {
			t.Fatalf("%q=%q came back as %+v", key, value, v)
		}
	})
}

func TestSettingsOfLaterVersions(t *testing.T) {
	folder := files{"server.properties": "white-list=false\nallowed-connection-ids=front, back\nenable-legacy-status=false\nstatus-contact-details=me\n"}
	for version, known := range map[string]bool{"1.21.11": false, "26.1.2": false, "26.2": false, "26.3": false, "26.4": true, "26.4.1": true} {
		log := &messages{}
		c, err := load(Options{Version: version, Log: log}, folder.read)
		if err != nil {
			t.Fatal(err)
		}
		if works := slices.Equal(c.Doors, []string{"front", "back"}) && !c.OldStatus && c.Contact == "me"; works != known || !known && (len(c.Doors) > 0 || !c.OldStatus || c.Contact != "") {
			t.Errorf("%s: %q, %v, %q", version, c.Doors, c.OldStatus, c.Contact)
		}
		const names = ": allowed-connection-ids, enable-legacy-status, status-contact-details in server.properties"
		if named := slices.ContainsFunc(log.warn, func(line string) bool { return strings.HasSuffix(line, names) }); named == known {
			t.Errorf("%s: %q", version, log.warn)
		}
	}
}
