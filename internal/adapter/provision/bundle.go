package provision

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	indexName     = "files.sha256"
	serverJarName = "server.jar"
	libraryDir    = "libraries"
)

// indexedFile is one line of a sha256 list: hash, identifier and slash-separated path.
type indexedFile struct{ sha256, id, path string }

func parseIndex(text string) ([]indexedFile, error) {
	var files []indexedFile
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 || len(parts[0]) != 64 || !filepath.IsLocal(filepath.FromSlash(parts[2])) || strings.Contains(parts[2], `\`) {
			return nil, fmt.Errorf("bad line %q", line)
		}
		files = append(files, indexedFile{parts[0], parts[1], parts[2]})
	}
	if len(files) == 0 {
		return nil, errors.New("empty list")
	}
	return files, nil
}

func formatIndex(files []indexedFile) string {
	var text strings.Builder
	for _, f := range files {
		fmt.Fprintf(&text, "%s\t%s\t%s\n", f.sha256, f.id, f.path)
	}
	return text.String()
}

// unbundle extracts the server and its libraries from a verified download into dir, checking every file on the way.
func unbundle(bundlePath, inner, dir string) ([]indexedFile, error) {
	bundle, err := zip.OpenReader(bundlePath)
	if err != nil {
		return nil, fmt.Errorf("open server bundle: %w", err)
	}
	defer bundle.Close()
	servers, err := bundleList(bundle, "versions")
	if err != nil {
		return nil, err
	}
	if len(servers) != 1 || servers[0].sha256 != inner {
		return nil, errors.New("server bundle holds an unknown server")
	}
	libraries, err := bundleList(bundle, "libraries")
	if err != nil {
		return nil, err
	}
	if err := extractVerified(bundle, "META-INF/versions/"+servers[0].path, filepath.Join(dir, serverJarName), servers[0].sha256); err != nil {
		return nil, err
	}
	files := []indexedFile{{servers[0].sha256, servers[0].id, serverJarName}}
	for _, l := range libraries {
		to := libraryDir + "/" + l.path
		if err := extractVerified(bundle, "META-INF/libraries/"+l.path, filepath.Join(dir, filepath.FromSlash(to)), l.sha256); err != nil {
			return nil, err
		}
		files = append(files, indexedFile{l.sha256, l.id, to})
	}
	return files, nil
}

func bundleList(bundle *zip.ReadCloser, kind string) ([]indexedFile, error) {
	name := "META-INF/" + kind + ".list"
	f, err := bundle.Open(name)
	if err != nil {
		return nil, fmt.Errorf("server bundle: %w", err)
	}
	defer f.Close()
	text, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("server bundle: %s: %w", name, err)
	}
	files, err := parseIndex(string(text))
	if err != nil {
		return nil, fmt.Errorf("server bundle: %s: %w", name, err)
	}
	return files, nil
}

func extractVerified(bundle *zip.ReadCloser, name, to, sha256 string) error {
	f, err := bundle.Open(name)
	if err != nil {
		return fmt.Errorf("server bundle: %w", err)
	}
	defer f.Close()
	if err := writeFile(to, f); err != nil {
		return fmt.Errorf("server bundle: %s: %w", name, err)
	}
	return digest{sha256: sha256}.checkFile(to)
}

func openServer(dir string) ([]string, error) {
	text, err := os.ReadFile(filepath.Join(dir, indexName))
	if err != nil {
		return nil, err
	}
	files, err := parseIndex(string(text))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, indexName), err)
	}
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = filepath.Join(dir, filepath.FromSlash(f.path))
		if err := (digest{sha256: f.sha256}).checkFile(paths[i]); err != nil {
			return nil, err
		}
	}
	return paths, nil
}
