// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decodemeta

// This package contains APIs and helpers for decoding a single package's
// meta data "blob" emitted by the compiler when coverage instrumentation
// is turned on.

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/slicereader"
	"github.com/tmc/covutil/internal/coverage/stringtab"
)

// See comments in the encodecovmeta package for details on the format.

type CoverageMetaDataDecoder struct {
	r        *slicereader.Reader
	hdr      coverage.MetaSymbolHeader
	strtab   *stringtab.Reader
	tmp      []byte
	payload  []byte
	readonly bool
	rangeErr error
	debug    bool
}

func NewCoverageMetaDataDecoder(b []byte, readonly bool) (*CoverageMetaDataDecoder, error) {
	slr := slicereader.NewReader(b, readonly)
	x := &CoverageMetaDataDecoder{
		r:        slr,
		tmp:      make([]byte, 0, 256),
		payload:  b,
		readonly: readonly,
	}
	if err := x.readHeader(); err != nil {
		return nil, err
	}
	if err := x.readStringTable(); err != nil {
		return nil, err
	}
	return x, nil
}

func (d *CoverageMetaDataDecoder) readHeader() error {
	if err := binary.Read(d.r, binary.LittleEndian, &d.hdr); err != nil {
		return err
	}
	if d.debug {
		fmt.Fprintf(os.Stderr, "=-= after readHeader: %+v\n", d.hdr)
	}
	return nil
}

func (d *CoverageMetaDataDecoder) readStringTable() error {
	// The func offsets table holds one uint32 per function and follows
	// the header, so a function count larger than the remaining payload
	// can hold is impossible. Check it before the multiply below, which
	// would otherwise wrap in uint32: NumFuncs of 1<<30 wraps 4*NumFuncs
	// to zero, aiming the string table at the header itself.
	if avail := d.r.Remaining(); int64(d.hdr.NumFuncs) > avail/4 {
		return fmt.Errorf("package meta-data declares %d functions but only %d bytes remain", d.hdr.NumFuncs, avail)
	}
	if int64(d.hdr.Length) > int64(len(d.payload)) || d.hdr.Length < coverage.CovMetaHeaderSize {
		return fmt.Errorf("package meta-data declares length %d, payload is %d bytes", d.hdr.Length, len(d.payload))
	}

	// Bound the reader by the declared payload length. Bytes past it
	// belong to no package and must not satisfy a later bounds check.
	d.payload = d.payload[:d.hdr.Length]
	d.r = slicereader.NewReader(d.payload, d.readonly)

	// Seek to the correct location to read the string table.
	stringTableLocation := int64(coverage.CovMetaHeaderSize) + 4*int64(d.hdr.NumFuncs)
	if stringTableLocation >= int64(d.hdr.Length) {
		return fmt.Errorf("package meta-data string table offset %d beyond declared length %d", stringTableLocation, d.hdr.Length)
	}
	if _, err := d.r.Seek(stringTableLocation, io.SeekStart); err != nil {
		return err
	}

	// Read the table itself.
	d.strtab = stringtab.NewReader(d.r)
	if err := d.strtab.Read(); err != nil {
		return fmt.Errorf("package meta-data string table: %w", err)
	}
	// Validate the header's string references once here, so that the
	// PackagePath, PackageName and ModulePath accessors cannot observe
	// an out-of-range index.
	entries := uint32(d.strtab.Entries())
	for _, ref := range []struct {
		name string
		idx  uint32
	}{
		{"package path", d.hdr.PkgPath},
		{"package name", d.hdr.PkgName},
		{"module path", d.hdr.ModulePath},
	} {
		if ref.idx >= entries {
			return fmt.Errorf("package meta-data %s index %d out of range (%d entries)", ref.name, ref.idx, entries)
		}
	}
	return nil
}

func (d *CoverageMetaDataDecoder) PackagePath() string {
	return d.strtab.Get(d.hdr.PkgPath)
}

func (d *CoverageMetaDataDecoder) PackageName() string {
	return d.strtab.Get(d.hdr.PkgName)
}

func (d *CoverageMetaDataDecoder) ModulePath() string {
	return d.strtab.Get(d.hdr.ModulePath)
}

func (d *CoverageMetaDataDecoder) NumFuncs() uint32 {
	return d.hdr.NumFuncs
}

// ReadFunc reads the coverage meta-data for the function with index
// 'findex', filling it into the FuncDesc pointed to by 'f'.
func (d *CoverageMetaDataDecoder) ReadFunc(fidx uint32, f *coverage.FuncDesc) error {
	if fidx >= d.hdr.NumFuncs {
		return fmt.Errorf("illegal function index")
	}

	// Seek to the correct location to read the function offset and read it.
	funcOffsetLocation := int64(coverage.CovMetaHeaderSize) + 4*int64(fidx)
	if _, err := d.r.Seek(funcOffsetLocation, io.SeekStart); err != nil {
		return err
	}
	foff := d.r.ReadUint32()

	// Check assumptions
	if foff < uint32(funcOffsetLocation) || foff > d.hdr.Length {
		return fmt.Errorf("malformed func offset %d", foff)
	}

	// Seek to the correct location to read the function.
	floc := int64(foff)
	if _, err := d.r.Seek(floc, io.SeekStart); err != nil {
		return err
	}

	// Preamble containing number of units, file, and function. Keep the
	// values at their decoded width: narrowing to uint32 first would let
	// an out-of-range 1<<32+n truncate into a valid-looking index.
	numUnits64 := d.r.ReadULEB128()
	fnameidx64 := d.r.ReadULEB128()
	fileidx64 := d.r.ReadULEB128()
	if err := d.r.Err(); err != nil {
		return fmt.Errorf("function %d preamble: %w", fidx, err)
	}

	entries := uint64(d.strtab.Entries())
	if fnameidx64 >= entries || fileidx64 >= entries {
		return fmt.Errorf("function %d: string index out of range (name %d, file %d, %d entries)", fidx, fnameidx64, fileidx64, entries)
	}
	fnameidx, fileidx := uint32(fnameidx64), uint32(fileidx64)
	f.Srcfile = d.strtab.Get(fileidx)
	f.Funcname = d.strtab.Get(fnameidx)

	// Each unit costs at least five bytes, one per uleb128 field, so a
	// unit count larger than the remaining payload cannot be satisfied.
	// This bounds the allocation below by the size of the input.
	if numUnits64 > math.MaxUint32 {
		return fmt.Errorf("function %d declares %d units, more than a uint32 can hold", fidx, numUnits64)
	}
	rem := d.r.Remaining()
	if numUnits64 > uint64(rem/5) {
		return fmt.Errorf("function %d declares %d units but only %d bytes remain", fidx, numUnits64, rem)
	}
	numUnits := uint32(numUnits64)

	// Now the units
	f.Units = f.Units[:0]
	if cap(f.Units) < int(numUnits) {
		f.Units = make([]coverage.CoverableUnit, 0, numUnits)
	}
	d.rangeErr = nil
	for k := uint32(0); k < numUnits; k++ {
		f.Units = append(f.Units,
			coverage.CoverableUnit{
				StLine:  d.readUint32("StLine"),
				StCol:   d.readUint32("StCol"),
				EnLine:  d.readUint32("EnLine"),
				EnCol:   d.readUint32("EnCol"),
				NxStmts: d.readUint32("NxStmts"),
			})
	}
	lit := d.r.ReadULEB128()
	if err := d.r.Err(); err != nil {
		return fmt.Errorf("function %d units: %w", fidx, err)
	}
	if d.rangeErr != nil {
		return fmt.Errorf("function %d units: %w", fidx, d.rangeErr)
	}
	if lit > 1 {
		return fmt.Errorf("function %d: malformed literal flag %d", fidx, lit)
	}
	f.Lit = lit != 0
	return nil
}

// readUint32 reads a uleb128 value that must fit in a uint32, recording a
// range error if it does not. Casting instead would turn an out-of-range
// value such as 1<<32 into a valid-looking 0.
func (d *CoverageMetaDataDecoder) readUint32(what string) uint32 {
	v := d.r.ReadULEB128()
	if v > math.MaxUint32 {
		if d.rangeErr == nil {
			d.rangeErr = fmt.Errorf("%s value %d exceeds uint32", what, v)
		}
		return 0
	}
	return uint32(v)
}
