// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package decodecounter

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"unsafe"

	"github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/slicereader"
	"github.com/tmc/covutil/internal/coverage/stringtab"
)

// This file contains helpers for reading counter data files created
// during the executions of a coverage-instrumented binary.

type CounterDataReader struct {
	stab     *stringtab.Reader
	args     map[string]string
	osargs   []string
	goarch   string // GOARCH setting from run that produced counter data
	goos     string // GOOS setting from run that produced counter data
	mr       io.ReadSeeker
	hdr      coverage.CounterFileHeader
	ftr      coverage.CounterFileFooter
	shdr     coverage.CounterSegmentHeader
	u32b     []byte
	u8b      []byte
	fcnCount uint32
	segCount uint32
	debug    bool
}

func NewCounterDataReader(fn string, rs io.ReadSeeker) (*CounterDataReader, error) {
	cdr := &CounterDataReader{
		mr:   rs,
		u32b: make([]byte, 4),
		u8b:  make([]byte, 1),
	}
	// Read header
	if err := binary.Read(rs, binary.LittleEndian, &cdr.hdr); err != nil {
		return nil, err
	}
	if cdr.debug {
		fmt.Fprintf(os.Stderr, "=-= counter file header: %+v\n", cdr.hdr)
	}
	if !checkMagic(cdr.hdr.Magic) {
		return nil, fmt.Errorf("invalid magic string: not a counter data file")
	}
	if cdr.hdr.Version > coverage.CounterFileVersion {
		return nil, fmt.Errorf("version data incompatibility: reader is %d data is %d", coverage.CounterFileVersion, cdr.hdr.Version)
	}
	// NextFunc panics on an unknown flavor, so reject it here.
	if cdr.hdr.CFlavor != coverage.CtrRaw && cdr.hdr.CFlavor != coverage.CtrULeb128 {
		return nil, fmt.Errorf("unknown counter flavor %d", cdr.hdr.CFlavor)
	}

	// Read footer.
	if err := cdr.readFooter(); err != nil {
		return nil, err
	}
	// Seek back to just past the file header.
	hsz := int64(unsafe.Sizeof(cdr.hdr))
	if _, err := cdr.mr.Seek(hsz, io.SeekStart); err != nil {
		return nil, err
	}
	// Read preamble for first segment. The reader is now positioned on
	// segment 0, so count it: otherwise BeginNextSegment would try to
	// re-enter it and read past the end of the file.
	if err := cdr.readSegmentPreamble(); err != nil {
		return nil, err
	}
	cdr.segCount = 1
	return cdr, nil
}

func checkMagic(v [4]byte) bool {
	g := coverage.CovCounterMagic
	return v[0] == g[0] && v[1] == g[1] && v[2] == g[2] && v[3] == g[3]
}

func (cdr *CounterDataReader) readFooter() error {
	ftrSize := int64(unsafe.Sizeof(cdr.ftr))
	if _, err := cdr.mr.Seek(-ftrSize, io.SeekEnd); err != nil {
		return err
	}
	if err := binary.Read(cdr.mr, binary.LittleEndian, &cdr.ftr); err != nil {
		return err
	}
	if !checkMagic(cdr.ftr.Magic) {
		return fmt.Errorf("invalid magic string (not a counter data file)")
	}
	if cdr.ftr.NumSegments == 0 {
		return fmt.Errorf("invalid counter data file (no segments)")
	}
	// Callers preallocate per segment, so bound the count by what the
	// file could hold: every segment costs at least a segment header and
	// a footer.
	size, err := cdr.mr.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	minSegment := int64(unsafe.Sizeof(cdr.shdr)) + ftrSize
	if int64(cdr.ftr.NumSegments) > size/minSegment {
		return fmt.Errorf("counter data file declares %d segments but is only %d bytes", cdr.ftr.NumSegments, size)
	}
	return nil
}

// readSegmentPreamble reads and consumes the segment header, segment string
// table, and segment args table.
func (cdr *CounterDataReader) readSegmentPreamble() error {
	// Read segment header.
	if err := binary.Read(cdr.mr, binary.LittleEndian, &cdr.shdr); err != nil {
		return err
	}
	if cdr.debug {
		fmt.Fprintf(os.Stderr, "=-= read counter segment header: %+v", cdr.shdr)
		fmt.Fprintf(os.Stderr, " FcnEntries=0x%x StrTabLen=0x%x ArgsLen=0x%x\n",
			cdr.shdr.FcnEntries, cdr.shdr.StrTabLen, cdr.shdr.ArgsLen)
	}

	// Each live function costs at least three encoded values (counter
	// count, package index, function index): twelve bytes raw, three
	// uleb128. An entry count larger than the rest of the file can hold
	// is impossible. NumFunctionsInSegment is public and callers size
	// slices from it, so bound it here.
	cur, err := cdr.mr.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	end, err := cdr.mr.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := cdr.mr.Seek(cur, io.SeekStart); err != nil {
		return err
	}
	perFunc := int64(3)
	if cdr.hdr.CFlavor == coverage.CtrRaw {
		perFunc = 12
	}
	if cdr.shdr.FcnEntries > uint64((end-cur)/perFunc) {
		return fmt.Errorf("segment declares %d functions but only %d bytes remain", cdr.shdr.FcnEntries, end-cur)
	}

	// Read string table and args.
	if err := cdr.readStringTable(); err != nil {
		return err
	}
	if err := cdr.readArgs(); err != nil {
		return err
	}
	// Seek past any padding to bring us up to a 4-byte boundary.
	if of, err := cdr.mr.Seek(0, io.SeekCurrent); err != nil {
		return err
	} else {
		rem := of % 4
		if rem != 0 {
			pad := 4 - rem
			if _, err := cdr.mr.Seek(pad, io.SeekCurrent); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkSectionLen reports an error if a length taken from a segment
// header exceeds the bytes remaining in the file. Counter data files are
// read from shared directories, so a corrupt header must not be able to
// drive a multi-gigabyte allocation.
func (cdr *CounterDataReader) checkSectionLen(what string, n uint32) error {
	cur, err := cdr.mr.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	end, err := cdr.mr.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := cdr.mr.Seek(cur, io.SeekStart); err != nil {
		return err
	}
	if int64(n) > end-cur {
		return fmt.Errorf("%s length %d exceeds %d bytes remaining in file", what, n, end-cur)
	}
	return nil
}

func (cdr *CounterDataReader) readStringTable() error {
	if err := cdr.checkSectionLen("string table", cdr.shdr.StrTabLen); err != nil {
		return err
	}
	b := make([]byte, cdr.shdr.StrTabLen)
	if _, err := io.ReadFull(cdr.mr, b); err != nil {
		return fmt.Errorf("reading string table: %w", err)
	}
	slr := slicereader.NewReader(b, false /* not readonly */)
	cdr.stab = stringtab.NewReader(slr)
	if err := cdr.stab.Read(); err != nil {
		return fmt.Errorf("counter data string table: %w", err)
	}
	return nil
}

func (cdr *CounterDataReader) readArgs() error {
	if err := cdr.checkSectionLen("args table", cdr.shdr.ArgsLen); err != nil {
		return err
	}
	b := make([]byte, cdr.shdr.ArgsLen)
	if _, err := io.ReadFull(cdr.mr, b); err != nil {
		return fmt.Errorf("reading args table: %w", err)
	}
	slr := slicereader.NewReader(b, false /* not readonly */)
	sget := func() (string, error) {
		kidx := slr.ReadULEB128()
		if err := slr.Err(); err != nil {
			return "", fmt.Errorf("args table string ref: %w", err)
		}
		if kidx >= uint64(cdr.stab.Entries()) {
			return "", fmt.Errorf("malformed string table ref %d (%d entries)", kidx, cdr.stab.Entries())
		}
		return cdr.stab.Get(uint32(kidx)), nil
	}
	nents := slr.ReadULEB128()
	if err := slr.Err(); err != nil {
		return fmt.Errorf("args table entry count: %w", err)
	}
	// Each entry costs at least two bytes, one uleb128 per key and value,
	// so a count larger than the remaining bytes cannot be satisfied.
	if rem := slr.Remaining(); nents > uint64(rem)/2 {
		return fmt.Errorf("args table declares %d entries but only %d bytes remain", nents, rem)
	}
	cdr.args = make(map[string]string, int(nents))
	for i := uint64(0); i < nents; i++ {
		k, errk := sget()
		if errk != nil {
			return errk
		}
		v, errv := sget()
		if errv != nil {
			return errv
		}
		if _, ok := cdr.args[k]; ok {
			return fmt.Errorf("malformed args table")
		}
		cdr.args[k] = v
	}
	if argcs, ok := cdr.args["argc"]; ok {
		argc, err := strconv.Atoi(argcs)
		if err != nil {
			return fmt.Errorf("malformed argc in counter data file args section")
		}
		if argc < 0 || argc > len(cdr.args) {
			return fmt.Errorf("malformed argc %d in counter data file args section (%d args present)", argc, len(cdr.args))
		}
		cdr.osargs = make([]string, 0, argc)
		for i := 0; i < argc; i++ {
			arg := cdr.args[fmt.Sprintf("argv%d", i)]
			cdr.osargs = append(cdr.osargs, arg)
		}
	}
	if goos, ok := cdr.args["GOOS"]; ok {
		cdr.goos = goos
	}
	if goarch, ok := cdr.args["GOARCH"]; ok {
		cdr.goarch = goarch
	}
	return nil
}

// OsArgs returns the program arguments (saved from os.Args during
// the run of the instrumented binary) read from the counter
// data file. Not all coverage data files will have os.Args values;
// for example, if a data file is produced by merging coverage
// data from two distinct runs, no os args will be available (an
// empty list is returned).
func (cdr *CounterDataReader) OsArgs() []string {
	return cdr.osargs
}

// MetaHash returns the hash of the meta-data file that the counter data
// in this file was produced against. Callers pair the two by this value.
func (cdr *CounterDataReader) MetaHash() [16]byte {
	return cdr.hdr.MetaHash
}

// Args returns the annotations recorded for the current segment,
// including any the writer supplied beyond GOOS, GOARCH and the program
// arguments. The result is a copy; the caller may modify it.
func (cdr *CounterDataReader) Args() map[string]string {
	args := make(map[string]string, len(cdr.args))
	for k, v := range cdr.args {
		args[k] = v
	}
	return args
}

// Goos returns the GOOS setting in effect for the "-cover" binary
// that produced this counter data file. The GOOS value may be
// empty in the case where the counter data file was produced
// from a merge in which more than one GOOS value was present.
func (cdr *CounterDataReader) Goos() string {
	return cdr.goos
}

// Goarch returns the GOARCH setting in effect for the "-cover" binary
// that produced this counter data file. The GOARCH value may be
// empty in the case where the counter data file was produced
// from a merge in which more than one GOARCH value was present.
func (cdr *CounterDataReader) Goarch() string {
	return cdr.goarch
}

// FuncPayload encapsulates the counter data payload for a single
// function as read from a counter data file.
type FuncPayload struct {
	PkgIdx   uint32
	FuncIdx  uint32
	Counters []uint32
}

// NumSegments returns the number of execution segments in the file.
func (cdr *CounterDataReader) NumSegments() uint32 {
	return cdr.ftr.NumSegments
}

// BeginNextSegment sets up the reader to read the next segment,
// returning TRUE if we do have another segment to read, or FALSE
// if we're done with all the segments (also an error if
// something went wrong). NewCounterDataReader leaves the reader
// positioned on segment 0, so callers read that segment directly and
// use BeginNextSegment only to advance to the segments after it.
func (cdr *CounterDataReader) BeginNextSegment() (bool, error) {
	if cdr.segCount >= cdr.ftr.NumSegments {
		return false, nil
	}
	cdr.segCount++
	cdr.fcnCount = 0
	// Seek past footer from last segment.
	ftrSize := int64(unsafe.Sizeof(cdr.ftr))
	if _, err := cdr.mr.Seek(ftrSize, io.SeekCurrent); err != nil {
		return false, err
	}
	// Read preamble for this segment.
	if err := cdr.readSegmentPreamble(); err != nil {
		return false, err
	}
	return true, nil
}

// NumFunctionsInSegment returns the number of live functions
// in the currently selected segment.
func (cdr *CounterDataReader) NumFunctionsInSegment() uint32 {
	return uint32(cdr.shdr.FcnEntries)
}

const supportDeadFunctionsInCounterData = false

// NextFunc reads data for the next function in this current segment
// into "p", returning TRUE if the read was successful or FALSE
// if we've read all the functions already (also an error if
// something went wrong with the read or we hit a premature
// EOF).
func (cdr *CounterDataReader) NextFunc(p *FuncPayload) (bool, error) {
	if cdr.fcnCount >= uint32(cdr.shdr.FcnEntries) {
		return false, nil
	}
	cdr.fcnCount++
	var rdu32 func() (uint32, error)
	if cdr.hdr.CFlavor == coverage.CtrULeb128 {
		rdu32 = func() (uint32, error) {
			var shift uint
			var value uint64
			for n := 0; ; n++ {
				// A uint32 needs at most five uleb128 bytes; more
				// means the value is corrupt or does not fit.
				if n >= 5 {
					return 0, fmt.Errorf("malformed uleb128 counter value")
				}
				if _, err := io.ReadFull(cdr.mr, cdr.u8b); err != nil {
					return 0, err
				}
				b := cdr.u8b[0]
				value |= (uint64(b&0x7F) << shift)
				if value > math.MaxUint32 {
					return 0, fmt.Errorf("uleb128 counter value overflows uint32")
				}
				if b&0x80 == 0 {
					break
				}
				shift += 7
			}
			return uint32(value), nil
		}
	} else if cdr.hdr.CFlavor == coverage.CtrRaw {
		if cdr.hdr.BigEndian {
			rdu32 = func() (uint32, error) {
				n, err := cdr.mr.Read(cdr.u32b)
				if err != nil {
					return 0, err
				}
				if n != 4 {
					return 0, io.EOF
				}
				return binary.BigEndian.Uint32(cdr.u32b), nil
			}
		} else {
			rdu32 = func() (uint32, error) {
				n, err := cdr.mr.Read(cdr.u32b)
				if err != nil {
					return 0, err
				}
				if n != 4 {
					return 0, io.EOF
				}
				return binary.LittleEndian.Uint32(cdr.u32b), nil
			}
		}
	} else {
		panic("internal error: unknown counter flavor")
	}

	// Alternative/experimental path: one way we could handling writing
	// out counter data would be to just memcpy the counter segment
	// out to a file, meaning that a region in the counter memory
	// corresponding to a dead (never-executed) function would just be
	// zeroes. The code path below handles this case.
	var nc uint32
	var err error
	if supportDeadFunctionsInCounterData {
		for {
			nc, err = rdu32()
			if err == io.EOF {
				return false, io.EOF
			} else if err != nil {
				break
			}
			if nc != 0 {
				break
			}
		}
	} else {
		nc, err = rdu32()
	}
	if err != nil {
		return false, err
	}

	// Read package and func indices.
	p.PkgIdx, err = rdu32()
	if err != nil {
		return false, err
	}
	p.FuncIdx, err = rdu32()
	if err != nil {
		return false, err
	}
	if cap(p.Counters) < 1024 {
		p.Counters = make([]uint32, 0, 1024)
	}
	p.Counters = p.Counters[:0]
	for i := uint32(0); i < nc; i++ {
		v, err := rdu32()
		if err != nil {
			return false, err
		}
		p.Counters = append(p.Counters, v)
	}
	return true, nil
}
