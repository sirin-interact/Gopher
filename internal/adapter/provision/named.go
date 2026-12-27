package provision

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/adapter/provision/remap"
)

// rename replaces the obfuscated server in stage by a copy with official names and returns the hash of the copy.
func (p *Provisioner) rename(ctx context.Context, rel release, stage, scratch string) (string, error) {
	mappings, err := p.obtain(ctx, rel, "server_mappings", "mojang_"+rel.version+"_mappings.txt", *rel.mappings, scratch)
	if err != nil {
		return "", err
	}
	server, named := filepath.Join(stage, serverJarName), filepath.Join(scratch, "named.jar")
	if err := remap.Jar(ctx, server, mappings, named); err != nil {
		return "", fmt.Errorf("apply official names: %w", err)
	}
	if err := place(named, server, nil); err != nil {
		return "", err
	}
	return hashFile(server)
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
