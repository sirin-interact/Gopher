package anvil

import (
	"encoding/binary"
	"fmt"
	"os"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// Tidy writes a region file anew without the gaps that chunks leave when they grow. Nobody may have it open. It returns how many bytes that saves,
// and leaves a file alone in which something is wrong.
func Tidy(name string) (saved int64, err error) {
	content, err := filesys.Read(name)
	if err != nil {
		return 0, err
	}
	tidied, err := tidied(content)
	if err != nil {
		return 0, fmt.Errorf("%s stays as it is: %w", name, err)
	}
	if len(tidied) >= len(content) {
		return 0, nil
	}
	if err := (osDisk{}).replace(name, tidied, true); err != nil {
		return 0, err
	}
	return int64(len(content) - len(tidied)), nil
}

func tidied(content []byte) ([]byte, error) {
	if len(content) < tables*sector {
		return nil, damaged("%d bytes are too few", len(content))
	}
	out := make([]byte, tables*sector, len(content))
	copy(out[sector:], content[sector:tables*sector]) // the times
	for i := range perRegion {
		at, n := split(binary.BigEndian.Uint32(content[4*i:]))
		if at == 0 && n == 0 {
			continue
		}
		if at < tables || n == 0 || at*sector+recordHead > len(content) {
			return nil, damaged("the table refers to %d sectors at %d", n, at)
		}
		size := 4 + int64(binary.BigEndian.Uint32(content[at*sector:]))
		if size < recordHead || size > int64(n)*sector || int64(at)*sector+size > int64(len(content)) {
			return nil, damaged("%d bytes in %d sectors", size, n)
		}
		place := uint32(len(out)/sector)<<8 | uint32((size+sector-1)/sector)
		binary.BigEndian.PutUint32(out[4*i:], place)
		out = append(out, content[at*sector:int64(at)*sector+size]...)
		out = append(out, make([]byte, (sector-len(out)%sector)%sector)...)
	}
	return out, nil
}

// RegionFiles returns those in a folder of a dimension, by the coordinates of the region.
func RegionFiles(folder string) (map[[2]int32]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	found := map[[2]int32]string{}
	for _, e := range entries {
		var x, z int32
		if _, err := fmt.Sscanf(e.Name(), "r.%d.%d.mca", &x, &z); err == nil && e.Name() == fmt.Sprintf("r.%d.%d.mca", x, z) {
			found[[2]int32{x, z}] = e.Name()
		}
	}
	return found, nil
}
