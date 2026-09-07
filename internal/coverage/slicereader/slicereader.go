// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package slicereader

import (
	"encoding/binary"
	"fmt"
	"io"
	"unsafe"
)

// This file contains the helper "SliceReader", a utility for
// reading values from a byte slice that may or may not be backed
// by a read-only mmap'd region.
//
// Coverage data files are frequently read from shared or CI-managed
// directories, so a Reader treats its input as untrusted. Every read
// is bounds-checked. Rather than returning an error from each accessor,
// which would obscure the decoding logic in this package's callers, a
// Reader records the first failure and reports it from [Reader.Err];
// reads after a failure return zero values without advancing. Callers
// must consult Err before trusting decoded results.

type Reader struct {
	b        []byte
	readonly bool
	off      int64
	err      error
}

func NewReader(b []byte, readonly bool) *Reader {
	r := Reader{
		b:        b,
		readonly: readonly,
	}
	return &r
}

// Err returns the first error encountered by the reader, if any.
// Once set it is sticky: all subsequent reads fail without advancing.
func (r *Reader) Err() error {
	return r.err
}

// Remaining returns the number of unread bytes.
func (r *Reader) Remaining() int64 {
	if r.off > int64(len(r.b)) {
		return 0
	}
	return int64(len(r.b)) - r.off
}

// fail records err as the reader's first error and reports false so
// that accessors can return a zero value.
func (r *Reader) fail(err error) bool {
	if r.err == nil {
		r.err = err
	}
	return false
}

// want reports whether n more bytes are available to read.
func (r *Reader) want(n int64) bool {
	if r.err != nil {
		return false
	}
	if n < 0 {
		return r.fail(fmt.Errorf("negative read length %d", n))
	}
	if n > r.Remaining() {
		return r.fail(fmt.Errorf("read of %d bytes at offset %d exceeds %d-byte buffer", n, r.off, len(r.b)))
	}
	return true
}

// Read implements io.Reader. Unlike the other accessors it reports
// errors directly, because binary.Read and io.ReadFull rely on io.EOF
// to terminate; returning a nil error at end of input makes io.ReadFull
// loop forever.
func (r *Reader) Read(b []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if len(b) == 0 {
		return 0, nil
	}
	if r.Remaining() == 0 {
		return 0, io.EOF
	}
	amt := int64(len(b))
	if rem := r.Remaining(); rem < amt {
		amt = rem
	}
	copy(b, r.b[r.off:r.off+amt])
	r.off += amt
	return int(amt), nil
}

func (r *Reader) Seek(offset int64, whence int) (ret int64, err error) {
	if r.err != nil {
		return 0, r.err
	}
	switch whence {
	case io.SeekStart:
		if offset < 0 || offset > int64(len(r.b)) {
			return 0, fmt.Errorf("invalid seek: new offset %d (out of range [0 %d]", offset, len(r.b))
		}
		r.off = offset
		return offset, nil
	case io.SeekCurrent:
		newoff := r.off + offset
		if newoff < 0 || newoff > int64(len(r.b)) {
			return 0, fmt.Errorf("invalid seek: new offset %d (out of range [0 %d]", newoff, len(r.b))
		}
		r.off = newoff
		return r.off, nil
	case io.SeekEnd:
		newoff := int64(len(r.b)) + offset
		if newoff < 0 || newoff > int64(len(r.b)) {
			return 0, fmt.Errorf("invalid seek: new offset %d (out of range [0 %d]", newoff, len(r.b))
		}
		r.off = newoff
		return r.off, nil
	}
	// other modes are not supported
	return 0, fmt.Errorf("unsupported seek mode %d", whence)
}

func (r *Reader) Offset() int64 {
	return r.off
}

func (r *Reader) ReadUint8() uint8 {
	if !r.want(1) {
		return 0
	}
	rv := uint8(r.b[int(r.off)])
	r.off += 1
	return rv
}

func (r *Reader) ReadUint32() uint32 {
	if !r.want(4) {
		return 0
	}
	end := int(r.off) + 4
	rv := binary.LittleEndian.Uint32(r.b[int(r.off):end:end])
	r.off += 4
	return rv
}

func (r *Reader) ReadUint64() uint64 {
	if !r.want(8) {
		return 0
	}
	end := int(r.off) + 8
	rv := binary.LittleEndian.Uint64(r.b[int(r.off):end:end])
	r.off += 8
	return rv
}

// maxULEB128Bytes is the largest number of bytes a uint64 can occupy in
// the uleb128 encoding: nine 7-bit groups plus a final one-bit group.
const maxULEB128Bytes = 10

func (r *Reader) ReadULEB128() (value uint64) {
	if r.err != nil {
		return 0
	}
	var shift uint
	for n := 0; ; n++ {
		if n >= maxULEB128Bytes {
			r.fail(fmt.Errorf("malformed uleb128 at offset %d: more than %d bytes", r.off, maxULEB128Bytes))
			return 0
		}
		if !r.want(1) {
			return 0
		}
		b := r.b[r.off]
		r.off++
		// The tenth byte contributes bits 63..69, so only its low bit
		// can be represented; anything more overflows a uint64.
		if n == maxULEB128Bytes-1 && b > 1 {
			r.fail(fmt.Errorf("malformed uleb128 at offset %d: value overflows uint64", r.off-1))
			return 0
		}
		value |= (uint64(b&0x7F) << shift)
		if b&0x80 == 0 {
			break
		}
		shift += 7
	}
	return
}

func (r *Reader) ReadString(len int64) string {
	if !r.want(len) {
		return ""
	}
	b := r.b[r.off : r.off+len]
	r.off += len
	if r.readonly {
		return toString(b) // backed by RO memory, ok to make unsafe string
	}
	return string(b)
}

func toString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(&b[0], len(b))
}
