package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func parse(t *testing.T, line string) Line {
	t.Helper()
	l, err := Parse(strings.Fields(line))
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return l
}

func TestOptions(t *testing.T) {
	yes, no := true, false
	props := func(key, value string) Line { return Line{Properties: map[string]string{key: value}} }
	with := func(set func(*Line)) Line {
		l := Line{Properties: map[string]string{}}
		set(&l)
		return l
	}
	for line, want := range map[string]Line{
		"":                             with(func(*Line) {}),
		"nogui":                        with(func(*Line) {}),
		"--nogui":                      with(func(*Line) {}),
		"-nogui":                       with(func(*Line) {}),
		"help":                         with(func(l *Line) { l.Action = Help }),
		"--help":                       with(func(l *Line) { l.Action = Help }),
		"-?":                           with(func(l *Line) { l.Action = Help }),
		"version":                      with(func(l *Line) { l.Action = Version }),
		"--version":                    with(func(l *Line) { l.Action = Version }),
		"-v":                           with(func(l *Line) { l.Action = Version }),
		"provision":                    with(func(l *Line) { l.Action = Provision }),
		"provision 26.3 --offline":     with(func(l *Line) { l.Action, l.Versions, l.Offline = Provision, []string{"26.3"}, true }),
		"--port 25566":                 props("server-port", "25566"),
		"--server-port=25566":          props("server-port", "25566"),
		"-p 25566":                     props("server-port", "25566"),
		"-p25566":                      props("server-port", "25566"),
		"-p=25566":                     props("server-port", "25566"),
		"-port 25566":                  props("server-port", "25566"),
		"-port=25566":                  props("server-port", "25566"),
		"--host 0.0.0.0":               props("server-ip", "0.0.0.0"),
		"--server-ip ::1":              props("server-ip", "::1"),
		"-h localhost":                 props("server-ip", "localhost"),
		"--host=":                      props("server-ip", ""),
		"--max-players 5":              props("max-players", "5"),
		"--size 5":                     props("max-players", "5"),
		"-s 5":                         props("max-players", "5"),
		"--online-mode false":          props("online-mode", "false"),
		"-o TRUE":                      props("online-mode", "TRUE"),
		"--world lobby":                props("level-name", "lobby"),
		"--level-name lobby":           props("level-name", "lobby"),
		"-w lobby":                     props("level-name", "lobby"),
		"--minecraft 1.21.11":          with(func(l *Line) { l.Minecraft = "1.21.11" }),
		"update":                       with(func(l *Line) { l.Action = Update }),
		"update v0.2.0":                with(func(l *Line) { l.Action, l.Release = Update, "v0.2.0" }),
		"provision --minecraft=26.2":   with(func(l *Line) { l.Action, l.Minecraft = Provision, "26.2" }),
		"--universe w":                 with(func(l *Line) { l.WorldContainer = "w" }),
		"--world-container w":          with(func(l *Line) { l.WorldContainer = "w" }),
		"--world-dir w":                with(func(l *Line) { l.WorldContainer = "w" }),
		"-W w":                         with(func(l *Line) { l.WorldContainer = "w" }),
		"--plugins p":                  with(func(l *Line) { l.Plugins = "p" }),
		"-P p":                         with(func(l *Line) { l.Plugins = "p" }),
		"--add-plugin a.jar":           with(func(l *Line) { l.ExtraPlugins = []string{"a.jar"} }),
		"--add-extra-plugin-jar a":     with(func(l *Line) { l.ExtraPlugins = []string{"a"} }),
		"--add-plugin-dir=a":           with(func(l *Line) { l.ExtraPluginDirs = []string{"a"} }),
		"--add-extra-plugin-dir a":     with(func(l *Line) { l.ExtraPluginDirs = []string{"a"} }),
		"--config c":                   with(func(l *Line) { l.PropertiesFile = "c" }),
		"-c c":                         with(func(l *Line) { l.PropertiesFile = "c" }),
		"--bukkit-settings b":          with(func(l *Line) { l.BukkitFile = "b" }),
		"-b b":                         with(func(l *Line) { l.BukkitFile = "b" }),
		"--spigot-settings s":          with(func(l *Line) { l.SpigotFile = "s" }),
		"-S s":                         with(func(l *Line) { l.SpigotFile = "s" }),
		"--commands-settings c":        with(func(l *Line) { l.CommandsFile = "c" }),
		"-C c":                         with(func(l *Line) { l.CommandsFile = "c" }),
		"--paper p":                    with(func(l *Line) { l.PaperFile = "p" }),
		"--paper-settings p":           with(func(l *Line) { l.PaperFile = "p" }),
		"--paper-dir d":                with(func(l *Line) { l.PaperDir = "d" }),
		"--paper-settings-directory d": with(func(l *Line) { l.PaperDir = "d" }),
		"--initSettings":               with(func(l *Line) { l.InitSettings = true }),
		"--pidFile f":                  with(func(l *Line) { l.PIDFile = "f" }),
		"--noconsole":                  with(func(l *Line) { l.NoConsole = true }),
		"--nojline":                    with(func(l *Line) { l.NoEditor = true }),
		"-Dterminal.jline=false":       with(func(l *Line) { l.NoEditor = true }),
		"-Dterminal.ansi=true":         with(func(l *Line) { l.Colour = &yes }),
		"-Dterminal.ansi=false":        with(func(l *Line) { l.Colour = &no }),
		"--java /opt/jdk":              with(func(l *Line) { l.Java = "/opt/jdk" }),
		"--keep-heap":                  with(func(l *Line) { l.KeepHeap = true }),
		"--no-plugins":                 with(func(l *Line) { l.NoPlugins = true }),
		"--safeMode":                   with(func(l *Line) { l.SafeMode = true }),
		"--forceUpgrade":               with(func(l *Line) { l.ConvertAll = true }),
		"--eraseCache":                 with(func(l *Line) { l.EraseCache = true }),
		"--recreateRegionFiles":        with(func(l *Line) { l.Rewrite = true }),
		"--bonusChest":                 with(func(l *Line) { l.BonusChest = true }),
		"--no-backup":                  with(func(l *Line) { l.NoBackup = true }),
	} {
		if got := parse(t, line); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %+v, want %+v", line, got, want)
		}
	}
}

func TestUnusedOptionsAreNamed(t *testing.T) {
	line := "--server-name a --serverId=b " +
		"--jfrProfile --demo --export-config-docs e"
	l := parse(t, line)
	if len(l.Notes) != 5 {
		t.Fatalf("got %d notes: %q", len(l.Notes), l.Notes)
	}
	for i, word := range slices.DeleteFunc(strings.Fields(line), func(w string) bool { return !strings.HasPrefix(w, "--") }) {
		name, _, _ := strings.Cut(word, "=")
		if !strings.HasPrefix(l.Notes[i], name+" ") {
			t.Errorf("note %d is %q, want it to name %s", i, l.Notes[i], name)
		}
	}
}

func TestPastedStartLines(t *testing.T) {
	aikar := "-Xms10G -Xmx10G -XX:+UseG1GC -XX:MaxGCPauseMillis=200 -XX:+AlwaysPreTouch -Dusing.aikars.flags=https://mcflags.emc.gs -Daikars.new.flags=true"
	for _, c := range []struct {
		name, line string
		jvm        string
		dropped    string
	}{
		{"documentation", "java " + aikar + " -jar paper.jar --nogui", aikar, "java -jar paper.jar"},
		{"pterodactyl", "java -Xms128M -XX:MaxRAMPercentage=95.0 -Dterminal.jline=false -Dterminal.ansi=true -jar server.jar",
			"-Xms128M -XX:MaxRAMPercentage=95.0", "java -jar server.jar"},
		{"multicraft", "/usr/lib/jvm/java-21/bin/java -Xmx1024M -Xms1024M -Djline.terminal=jline.UnsupportedTerminal -jar craftbukkit.jar nogui",
			"-Xmx1024M -Xms1024M -Djline.terminal=jline.UnsupportedTerminal", "/usr/lib/jvm/java-21/bin/java -jar craftbukkit.jar"},
		{"windows", `C:\Java\jdk-25\bin\java.exe -Xmx4G -jar paper.jar nogui`, "-Xmx4G", `C:\Java\jdk-25\bin\java.exe -jar paper.jar`},
		{"without java", "-Xmx4G nogui", "-Xmx4G", ""},
		{"modules", "java --add-opens java.base/java.lang=ALL-UNNAMED --add-modules=jdk.incubator.vector --enable-preview -ea -cp a:b -jar p.jar",
			"--add-opens java.base/java.lang=ALL-UNNAMED --add-modules=jdk.incubator.vector --enable-preview -ea", "java -cp a:b -jar p.jar"},
		{"agents", "javaw -javaagent:a.jar=x -agentlib:jdwp=server=y -verbose:gc -server --sun-misc-unsafe-memory-access=allow --illegal-native-access=allow -jar p.jar",
			"-javaagent:a.jar=x -agentlib:jdwp=server=y -verbose:gc -server --sun-misc-unsafe-memory-access=allow --illegal-native-access=allow", "javaw -jar p.jar"},
	} {
		l := parse(t, c.line)
		if got := strings.Join(l.JVM, " "); got != c.jvm {
			t.Errorf("%s: options for the JVM\n got %s\nwant %s", c.name, got, c.jvm)
		}
		if c.dropped == "" {
			if len(l.Notes) != 0 {
				t.Errorf("%s: unexpected notes %q", c.name, l.Notes)
			}
		} else if len(l.Notes) != 1 || !strings.Contains(strings.ReplaceAll(l.Notes[0], `\\`, `\`), c.dropped) {
			t.Errorf("%s: notes %q do not name %s", c.name, l.Notes, c.dropped)
		}
		if l.Action != Start || len(l.Properties) != 0 {
			t.Errorf("%s: got %+v", c.name, l)
		}
	}
}

func TestServerOptionsInAPastedLine(t *testing.T) {
	l := parse(t, "java -Xmx2G -jar paper.jar --port 25570 -W worlds -Dcom.mojang.eula.agree=false nogui")
	if l.Properties["server-port"] != "25570" || l.WorldContainer != "worlds" || l.EULA {
		t.Errorf("got %+v", l)
	}
}

func TestPropertiesOfTheOperator(t *testing.T) {
	l := parse(t, "--nojline -Dterminal.jline=true -Dcom.mojang.eula.agree=TRUE")
	if !l.NoEditor || !l.EULA {
		t.Errorf("got %+v", l)
	}
}

func TestEmptyArgumentsOfPanelsAreSkipped(t *testing.T) {
	if l, err := Parse([]string{"", "-Xmx1G", ""}); err != nil || len(l.JVM) != 1 {
		t.Errorf("got %+v, %v", l, err)
	}
}

func TestMistakes(t *testing.T) {
	for line, want := range map[string]string{
		"--wrld lobby":       "--wrld",
		"-x":                 "-x",
		"lobby":              `"lobby"`,
		"--port":             "--port needs a value",
		"--port abc":         "abc",
		"--port 65536":       "65535",
		"--max-players=-1":   "-1",
		"--online-mode yes":  "neither true nor false",
		"--world=":           "empty",
		"--nogui=true":       "takes no value",
		"-jar":               "-jar needs a value",
		"--add-opens":        "--add-opens needs a value",
		"@flags.txt":         "flags.txt",
		"provision --bogus":  "--bogus",
		"java -Xmx1G Server": `"Server"`,
	} {
		_, err := Parse(strings.Fields(line))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error with %q", line, err, want)
		}
	}
}

func TestAccounts(t *testing.T) {
	l := parse(t, "java -Dminecraft.api.env=custom -Dminecraft.api.session.host=https://s -Dminecraft.api.services.host=https://v "+
		"-Dminecraft.api.profiles.host=https://p -Dminecraft.api.discovery.host=https://d -javaagent:libs/other.jar=x -jar paper.jar")
	if want := (Accounts{Session: "https://s", Services: "https://v", Profiles: "https://p", Discovery: "https://d"}); l.Accounts != want || len(l.JVM) != 6 {
		t.Errorf("got %+v, %q", l.Accounts, l.JVM)
	}
	l = parse(t, "java -javaagent:libs/authlib-injector-1.2.5.jar=https://skins.example/api/yggdrasil -jar paper.jar")
	if want := (Accounts{Agent: "https://skins.example/api/yggdrasil"}); l.Accounts != want || len(l.JVM) != 1 {
		t.Errorf("got %+v, %q", l.Accounts, l.JVM)
	}
}

func TestArgumentFiles(t *testing.T) {
	name := filepath.Join(t.TempDir(), "user_jvm_args.txt")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("# memory\r\n-Xms1G -Xmx4G # as much\r\n\"-Dpath=C:\\\\Program Files\" -Dplain=C:\\dir\n'-Dlong=a\\\n   b'\n-jar paper.jar\n--port")
	want := []string{"-Xms1G", "-Xmx4G", `-Dpath=C:\Program Files`, `-Dplain=C:\dir`, "-Dlong=ab"}
	if l := parse(t, "java @"+name+" 25570 --nogui"); !slices.Equal(l.JVM, want) || l.Properties["server-port"] != "25570" {
		t.Errorf("got %q and %v", l.JVM, l.Properties)
	}
	for content, want := range map[string]string{"'open": "no end", "@other.txt": "cannot name another one", "--bogus": "--bogus"} {
		write(content)
		if _, err := Parse([]string{"@" + name}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v", content, err)
		}
	}
}

func TestUsageNamesEveryWorkingOption(t *testing.T) {
	usage := Usage()
	for _, o := range options {
		if name := strings.Fields(o.names)[0]; strings.Contains(usage, name+",") || strings.Contains(usage, name+" ") || strings.Contains(usage, name+"\n") {
			if o.unused != "" && name != "--paper" {
				t.Errorf("%s has no effect but is offered", name)
			}
		} else if o.unused == "" {
			t.Errorf("%s is missing", name)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("java -Xmx1G -jar paper.jar --port=1 -p2 nogui")
	f.Add("--add-opens")
	f.Add("-=")
	f.Fuzz(func(t *testing.T, line string) {
		_, _ = Parse(strings.Split(line, " "))
	})
}
