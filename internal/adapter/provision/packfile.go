package provision

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"os"
)

const (
	packMagic      = "GVPK"
	packFormat     = 1
	packHeader     = 32
	packStringType = 8
)

var errPackDamaged = errors.New("damaged pack")

// packFile reads the few text tables of a pack that provisioning itself needs.
type packFile struct {
	raw     []byte
	strings []string
	tables  map[string]map[string][]string
}

func openPack(path string) (*packFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := parsePack(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

func parsePack(raw []byte) (*packFile, error) {
	le := binary.LittleEndian
	if len(raw) < packHeader || string(raw[:4]) != packMagic {
		return nil, fmt.Errorf("%w: no pack header", errPackDamaged)
	}
	if format := le.Uint32(raw[4:]); format != packFormat {
		return nil, fmt.Errorf("pack format %d is unknown", format)
	}
	if size := le.Uint32(raw[16:]); uint64(size) != uint64(len(raw)) {
		return nil, fmt.Errorf("%w: %d bytes instead of %d", errPackDamaged, len(raw), size)
	}
	if crc32.ChecksumIEEE(raw[packHeader:]) != le.Uint32(raw[20:]) {
		return nil, fmt.Errorf("%w: wrong checksum", errPackDamaged)
	}
	p := &packFile{raw: raw, tables: map[string]map[string][]string{}}
	if err := p.readStrings(uint64(le.Uint32(raw[8:]))); err != nil {
		return nil, err
	}
	return p, p.readDirectory(uint64(le.Uint32(raw[12:])))
}

func (p *packFile) numbers(offset, count uint64) ([]uint32, error) {
	if count > math.MaxUint32 || offset > uint64(len(p.raw)) || count*4 > uint64(len(p.raw))-offset {
		return nil, fmt.Errorf("%w: offset out of range", errPackDamaged)
	}
	out := make([]uint32, count)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(p.raw[offset+4*uint64(i):])
	}
	return out, nil
}

func (p *packFile) readStrings(offset uint64) error {
	count, err := p.numbers(offset, 1)
	if err != nil {
		return err
	}
	ends, err := p.numbers(offset+4, uint64(count[0])+1)
	if err != nil {
		return err
	}
	text := p.raw[offset+4+4*uint64(len(ends)):]
	p.strings = make([]string, count[0])
	for i := range p.strings {
		from, to := ends[i], ends[i+1]
		if from > to || uint64(to) > uint64(len(text)) {
			return fmt.Errorf("%w: string %d out of range", errPackDamaged, i)
		}
		p.strings[i] = string(text[from:to])
	}
	return nil
}

func (p *packFile) readDirectory(offset uint64) error {
	if offset > uint64(len(p.raw)) {
		return fmt.Errorf("%w: offset out of range", errPackDamaged)
	}
	d := directoryReader{rest: p.raw[offset:]}
	for tables := d.number(4); tables > 0 && !d.short; tables-- {
		name := d.name()
		d.number(4)
		columns := map[string][]string{}
		for n := d.number(4); n > 0 && !d.short; n-- {
			column, kind := d.name(), d.number(1)
			d.number(8)
			data, count := d.number(8), d.number(4)
			if kind != packStringType {
				continue
			}
			indexes, err := p.numbers(data, count)
			if err != nil {
				return err
			}
			texts := make([]string, len(indexes))
			for i, index := range indexes {
				if uint64(index) >= uint64(len(p.strings)) {
					return fmt.Errorf("%w: string %d does not exist", errPackDamaged, index)
				}
				texts[i] = p.strings[index]
			}
			columns[column] = texts
		}
		p.tables[name] = columns
	}
	if d.short {
		return fmt.Errorf("%w: directory ends early", errPackDamaged)
	}
	return nil
}

func (p *packFile) column(table, name string) []string { return p.tables[table][name] }

func (p *packFile) pairs(table, key, value string) map[string]string {
	keys, values := p.column(table, key), p.column(table, value)
	out := make(map[string]string, len(keys))
	for i, k := range keys {
		if i < len(values) {
			out[k] = values[i]
		}
	}
	return out
}

type directoryReader struct {
	rest  []byte
	short bool
}

func (d *directoryReader) take(n int) []byte {
	if n > len(d.rest) {
		d.short = true
		return make([]byte, n)
	}
	out := d.rest[:n]
	d.rest = d.rest[n:]
	return out
}

func (d *directoryReader) number(size int) uint64 {
	var out uint64
	for i, b := range d.take(size) {
		out |= uint64(b) << (8 * i)
	}
	return out
}

func (d *directoryReader) name() string { return string(d.take(int(d.number(1)))) }
