package provision

import (
	"context"
	"fmt"
)

const mojangManifest = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

type versionManifest struct {
	Versions []struct {
		ID   string `json:"id"`
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
	} `json:"versions"`
}

type versionDownloads struct {
	Downloads map[string]struct {
		URL  string `json:"url"`
		SHA1 string `json:"sha1"`
	} `json:"downloads"`
}

// locate asks Mojang where a file of a version is, and refuses a file that this build does not know.
func (f *fetcher) locate(ctx context.Context, manifest, version, kind string, want digest) (string, error) {
	var list versionManifest
	if err := f.document(ctx, manifest, digest{}, &list); err != nil {
		return "", err
	}
	for _, v := range list.Versions {
		if v.ID != version {
			continue
		}
		var details versionDownloads
		if err := f.document(ctx, v.URL, digest{sha1: v.SHA1}, &details); err != nil {
			return "", err
		}
		file, ok := details.Downloads[kind]
		if !ok {
			return "", fmt.Errorf("mojang lists no %s for Minecraft %s", kind, version)
		}
		if file.SHA1 != want.sha1 {
			return "", fmt.Errorf("mojang now publishes another %s for Minecraft %s (sha1 %s) than this build of Gopher was made for (%s)", kind, version, file.SHA1, want.sha1)
		}
		return file.URL, nil
	}
	return "", fmt.Errorf("mojang does not list Minecraft %s", version)
}
