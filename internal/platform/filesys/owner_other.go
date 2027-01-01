//go:build !unix

package filesys

import "io/fs"

func handOver(string, fs.FileInfo) {}
