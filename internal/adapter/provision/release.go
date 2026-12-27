package provision

import (
	"fmt"
	"slices"
	"strings"
)

// digest pins the content of a file. Empty fields are not checked.
type digest struct {
	sha1   string
	sha256 string
	size   int64
}

// release pins what Mojang published for one version, so that a file is trusted for its content and not for its origin.
type release struct {
	version  string
	bundle   digest  // server.jar as downloaded: a launcher with the server and its libraries inside
	inner    string  // sha256 of the server inside the bundle
	mappings *digest // official names, for versions with obfuscated class files
}

var releases = []release{
	{
		version:  "1.21.11",
		bundle:   digest{"64bb6d763bed0a9f1d632ec347938594144943ed", "f83b8e093865806f931c7e34aae41b177d4c076335263dd124c75d6d65dd1726", 56327581},
		inner:    "ec47239a8de246335e1d54f6ac319bd35641778eb4b6a6da06372840d02fcebc",
		mappings: &digest{"5621e9253f05fd57872bbe7f8ddf5f9a7d525955", "7ffd98f77f403043748d56467aac287a58f8187a27d5d6b7ebcac70042b02b1c", 8678606},
	},
	{
		version: "26.1.2",
		bundle:  digest{"97ccd4c0ed3f81bbb7bfacddd1090b0c56f9bc51", "cd47e7c38328f64768fd17af8fcd8b22496b40b63d4ffee81e71ae059fedcb42", 60417480},
		inner:   "4723380bd2a0a0206719b50f2e390383afdaf82b0a76a0d573baf788e6aa3e86",
	},
	{
		version: "26.2",
		bundle:  digest{"823e2250d24b3ddac457a60c92a6a941943fcd6a", "cdacdfb25898de5e4b4b0e5ddcc2722f77067e46605709c2d886c000ebb63ec5", 60894273},
		inner:   "183c0499c5f855570ee487dd38e141a53f0121f83a0b07a3bac2d8b6698823e8",
	},
	{
		version: "26.3",
		bundle:  digest{"33680f5f2ac32864d6d7cf5e56a705fdb3e05f4c", "d052f14d7a173734fba553711e5b570162e2f2a313267ee31a21b975a679be64", 62294556},
		inner:   "a362163eec5d1612d520772bc16e5b39c09e3b234fdc045f56bf544284ee8ae6",
	},
	{
		version: "26.4.1",
		bundle:  digest{"20079a472e74225dc17f924ae69eb7710b372f58", "ca9ff6a1b27e603d4abb3660eb00884019675471f8cfe99a4f4659d2c79ffa96", 64187408},
		inner:   "806f583879ef42ce53b9f2bc27d4af5334168e1d1a6ce39112cfa5c9421aca5f",
	},
}

// Versions lists the Minecraft versions this build can prepare, oldest first.
func Versions() []string {
	out := make([]string, len(releases))
	for i, r := range releases {
		out[i] = r.version
	}
	return out
}

func findRelease(known []release, version string) (release, error) {
	if i := slices.IndexFunc(known, func(r release) bool { return r.version == version }); i >= 0 {
		return known[i], nil
	}
	names := make([]string, len(known))
	for i, r := range known {
		names[i] = r.version
	}
	return release{}, fmt.Errorf("minecraft %s is not supported; supported versions: %s", version, strings.Join(names, ", "))
}
