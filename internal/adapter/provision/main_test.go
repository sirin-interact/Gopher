package provision

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

const (
	envRole     = "GOPHER_TEST_ROLE"
	envRuns     = "GOPHER_TEST_RUNS"
	envFault    = "GOPHER_TEST_FAULT"
	envHome     = "GOPHER_TEST_JAVA_HOME"
	envServer   = "GOPHER_TEST_SERVER"
	envCache    = "GOPHER_TEST_CACHE"
	fakeVersion = "9.9"
)

// TestMain lets the test binary stand in for Java and for a second server process.
func TestMain(m *testing.M) {
	switch os.Getenv(envRole) {
	case "java":
		os.Exit(fakeJava(os.Args[1:]))
	case "server":
		os.Exit(secondServer())
	case "launcher":
		java := exec.Command(executableOf(os.Getenv(envHome)), os.Args[1:]...)
		java.Stdout, java.Stderr = os.Stdout, os.Stderr
		if java.Run() != nil {
			os.Exit(1)
		}
		os.Exit(0)
	case "waiter":
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	default:
		os.Exit(m.Run())
	}
}

func fakeJava(arguments []string) int {
	if slices.Contains(arguments, "-version") {
		fmt.Fprintf(os.Stderr, "Property settings:\n    java.home = %s\n    java.version = 25.0.3\n", os.Getenv(envHome))
		return 0
	}
	runs, err := os.OpenFile(os.Getenv(envRuns), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = runs.WriteString("run\n")
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	time.Sleep(50 * time.Millisecond)
	tables := testTables{
		"meta":     {"key": {"id"}, "value": {fakeVersion}},
		"layout":   {"hash": {"00"}},
		"document": {"path": {"data/minecraft/trade_set/a.json"}, "json": {`{"amount":2}`}},
	}
	switch os.Getenv(envFault) {
	case "crash":
		fmt.Println("java.lang.IllegalStateException: something broke")
		return 1
	case "warning":
		tables["warning"] = map[string][]string{"text": {"blocks: missing method getFoo"}}
	}
	out := arguments[len(arguments)-2]
	if filepath.IsAbs(out) || !slices.Contains(arguments, extractorClass) {
		fmt.Println("unexpected arguments", arguments)
		return 1
	}
	if err := os.WriteFile(out, encodeTestPack(tables), 0o644); err != nil {
		fmt.Println(err)
		return 1
	}
	return 0
}

type testTables map[string]map[string][]string

func encodeTestPack(tables testTables) []byte {
	le := binary.LittleEndian
	index, texts := map[string]uint32{}, []string{}
	body := make([]byte, packHeader)
	directory := le.AppendUint32(nil, uint32(len(tables)))
	name := func(s string) { directory = append(append(directory, byte(len(s))), s...) }
	for table, columns := range tables {
		name(table)
		rows := 0
		for _, values := range columns {
			rows = len(values)
		}
		directory = le.AppendUint32(directory, uint32(rows))
		directory = le.AppendUint32(directory, uint32(len(columns)))
		for column, values := range columns {
			name(column)
			directory = append(directory, packStringType)
			directory = le.AppendUint64(directory, 0)
			directory = le.AppendUint64(directory, uint64(len(body)))
			directory = le.AppendUint32(directory, uint32(len(values)))
			for _, v := range values {
				if _, ok := index[v]; !ok {
					index[v] = uint32(len(texts))
					texts = append(texts, v)
				}
				body = le.AppendUint32(body, index[v])
			}
		}
	}
	stringsAt := len(body)
	body = le.AppendUint32(body, uint32(len(texts)))
	end := uint32(0)
	for _, s := range texts {
		body = le.AppendUint32(body, end)
		end += uint32(len(s))
	}
	body = le.AppendUint32(body, end)
	body = append(body, strings.Join(texts, "")...)
	directoryAt := len(body)
	body = append(body, directory...)
	copy(body, packMagic)
	le.PutUint32(body[4:], packFormat)
	le.PutUint32(body[8:], uint32(stringsAt))
	le.PutUint32(body[12:], uint32(directoryAt))
	le.PutUint32(body[16:], uint32(len(body)))
	le.PutUint32(body[20:], crc32.ChecksumIEEE(body[packHeader:]))
	return body
}

func zipOf(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func sha256Of(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func sha1Of(b []byte) string   { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }

func digestOf(b []byte) digest { return digest{sha1Of(b), sha256Of(b), int64(len(b))} }

// fakeBundle builds a server bundle in Mojang's format around a tiny server.
func fakeBundle(t testing.TB) (bundle []byte, rel release) {
	t.Helper()
	server := zipOf(t, map[string]string{
		"data/minecraft/recipe/bread.json": "{\n  \"result\": \"bread\"\n}\n",
		"assets/minecraft/lang/en_us.json": "{ \"a\": \"b\" }",
		"data/minecraft/structure/hut.nbt": "\x0a\x00\x00",
		"net/minecraft/server/Main.class":  "not needed",
		"version.json":                     "{ \"id\": \"9.9\" }",
	})
	library := "a library"
	bundle = zipOf(t, map[string]string{
		"META-INF/versions.list":                fmt.Sprintf("%s\t%s\t%s/server.jar", sha256Of(server), fakeVersion, fakeVersion),
		"META-INF/libraries.list":               fmt.Sprintf("%s\torg.a:b:1\torg/a/b/1/b-1.jar\n", sha256Of([]byte(library))),
		"META-INF/versions/9.9/server.jar":      string(server),
		"META-INF/libraries/org/a/b/1/b-1.jar":  library,
		"net/minecraft/bundler/Main.class":      "launcher",
		"META-INF/classpath-joined":             "unused",
		"version.json":                          "{}",
		"META-INF/MANIFEST.MF":                  "Manifest-Version: 1.0\n",
		"META-INF/unexpected/../../outside.txt": "ignored",
	})
	return bundle, release{version: fakeVersion, bundle: digestOf(bundle), inner: sha256Of(server)}
}

// mojang serves a manifest, version metadata and files, and counts requests for files.
type mojang struct {
	*httptest.Server
	files     map[string][]byte
	down      bool // files are listed, but cannot be fetched
	downloads atomic.Int32
	requests  atomic.Int32
}

func newMojang(t testing.TB, version string, files map[string][]byte) *mojang {
	t.Helper()
	m := &mojang{files: files}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		switch r.URL.Path {
		case "/manifest.json":
			_, _ = fmt.Fprintf(w, `{"versions":[{"id":"0.1","url":"x","sha1":"y"},{"id":%q,"url":%q,"sha1":%q}]}`, version, m.URL+"/version.json", sha1Of(m.metadata()))
		case "/version.json":
			_, _ = w.Write(m.metadata())
		default:
			body, ok := m.files[strings.TrimPrefix(r.URL.Path, "/")]
			if !ok || m.down {
				http.NotFound(w, r)
				return
			}
			m.downloads.Add(1)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		}
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *mojang) metadata() []byte {
	downloads := map[string]map[string]string{}
	for kind, body := range m.files {
		downloads[kind] = map[string]string{"url": m.URL + "/" + kind, "sha1": sha1Of(body)}
	}
	out, _ := json.Marshal(map[string]any{"downloads": downloads})
	return out
}

func selfAsJava(t testing.TB) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func newFake(t testing.TB, options Options, rel release) *Provisioner {
	t.Helper()
	p, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	useFakes(p, rel, selfAsJava(t))
	return p
}

func useFakes(p *Provisioner, rel release, java string) {
	p.releases = []release{rel}
	p.classes = fstest.MapFS{"gopher/extractor/Main.class": {Data: []byte("class")}}
	p.fetcher.retryDelay, p.fetcher.patience = time.Millisecond, 200*time.Millisecond
	p.findJava = func(context.Context) (Java, error) { return Java{Path: java, Major: 25}, nil }
}

func secondServer() int {
	bundle, err := os.ReadFile(os.Getenv(envServer))
	if err != nil {
		fmt.Println(err)
		return 1
	}
	inner := os.Args[2]
	p, err := New(Options{CacheDir: os.Getenv(envCache), EULAAccepted: true, ManifestURL: os.Args[1], Log: slog.New(slog.NewTextHandler(os.Stdout, nil))})
	if err != nil {
		fmt.Println(err)
		return 1
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	useFakes(p, release{version: fakeVersion, bundle: digestOf(bundle), inner: inner}, self)
	if err := os.Setenv(envRole, "java"); err != nil {
		return 1
	}
	pack, err := p.Pack(context.Background(), fakeVersion)
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if err := pack.check(); err != nil {
		fmt.Println(err)
		return 1
	}
	return 0
}
