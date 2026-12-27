package remap

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Revision changes when Jar starts to write other bytes for the same input, which makes older copies obsolete.
const Revision = 1

const manifest = "Manifest-Version: 1.0\r\nMain-Class: net.minecraft.server.Main\r\n\r\n"

type packedClass struct {
	name string
	data []byte
	size int
	crc  uint32
}

// Jar writes a copy of an obfuscated jar with the names of the mapping file. Equal input gives equal output.
func Jar(ctx context.Context, jarPath, mappingPath, outPath string) error {
	text, err := os.ReadFile(mappingPath)
	if err != nil {
		return err
	}
	names, err := parseMapping(text)
	if err != nil {
		return err
	}
	in, err := zip.OpenReader(jarPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", jarPath, err)
	}
	defer in.Close()

	var classes, others []*zip.File
	for _, f := range in.File {
		switch {
		case strings.HasSuffix(f.Name, "/") || isSignature(f.Name):
		case strings.HasSuffix(f.Name, ".class"):
			classes = append(classes, f)
		default:
			others = append(others, f)
		}
	}
	h := &hierarchy{names: names, classes: make(map[string]*classFile, len(classes))}
	parsed := make([]*classFile, len(classes))
	err = parallel(ctx, len(classes), func(i int) error {
		raw, err := readEntry(classes[i])
		if err == nil {
			parsed[i], err = parseClass(raw)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", classes[i].Name, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, c := range parsed {
		h.classes[c.name] = c
	}
	packed := make([]packedClass, len(parsed))
	err = parallel(ctx, len(parsed), func(i int) error {
		raw, err := h.rewrite(parsed[i])
		if err != nil {
			return fmt.Errorf("%s: %w", parsed[i].name, err)
		}
		packed[i], err = pack(names.class(parsed[i].name)+".class", raw)
		return err
	})
	if err != nil {
		return err
	}
	slices.SortFunc(packed, func(a, b packedClass) int { return strings.Compare(a.name, b.name) })
	return writeJar(outPath, packed, others)
}

func isSignature(name string) bool {
	name = strings.ToUpper(name)
	return strings.HasPrefix(name, "META-INF/") && (strings.HasSuffix(name, "/MANIFEST.MF") || slices.Contains([]string{".SF", ".RSA", ".DSA", ".EC"}, path.Ext(name)))
}

func readEntry(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func pack(name string, raw []byte) (packedClass, error) {
	var out bytes.Buffer
	w, err := flate.NewWriter(&out, flate.BestSpeed)
	if err != nil {
		return packedClass{}, err
	}
	if _, err := w.Write(raw); err != nil {
		return packedClass{}, err
	}
	if err := w.Close(); err != nil {
		return packedClass{}, err
	}
	return packedClass{name, out.Bytes(), len(raw), crc32.ChecksumIEEE(raw)}, nil
}

func writeJar(outPath string, classes []packedClass, others []*zip.File) (err error) {
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
	}()
	z := zip.NewWriter(out)
	w, err := z.Create("META-INF/MANIFEST.MF")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, manifest); err != nil {
		return err
	}
	for i, c := range classes {
		if i > 0 && classes[i-1].name == c.name {
			return fmt.Errorf("two classes are called %s", c.name)
		}
		w, err := z.CreateRaw(&zip.FileHeader{
			Name: c.name, Method: zip.Deflate, CRC32: c.crc,
			CompressedSize64: uint64(len(c.data)), UncompressedSize64: uint64(c.size),
		})
		if err != nil {
			return err
		}
		if _, err := w.Write(c.data); err != nil {
			return err
		}
	}
	for _, f := range others {
		if err := z.Copy(f); err != nil {
			return fmt.Errorf("copy %s: %w", f.Name, err)
		}
	}
	return z.Close()
}

func parallel(ctx context.Context, n int, work func(i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var next atomic.Int64
	var group sync.WaitGroup
	for range min(n, runtime.GOMAXPROCS(0)) {
		group.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				if err := work(i); err != nil {
					cancel(err)
				}
			}
		})
	}
	group.Wait()
	return context.Cause(ctx)
}
