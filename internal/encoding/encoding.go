// Package encoding provides utilities for encoding and decoding various Go
// types into byte slices suitable for use as keys or values in the B+tree
// index. All integer encodings use big-endian format with sign-flip for correct
// lexicographic sorting of signed types.
package encoding

import (
	"encoding/binary"
	"errors"
	"math"
)

// Errors.
var (
	ErrBufferTooSmall = errors.New("encoding: buffer too small")
	ErrInvalidFormat  = errors.New("encoding: invalid format")
)

// PutUint16 encodes a uint16 as 2 big-endian bytes.
func PutUint16(buf []byte, v uint16) error {
	if len(buf) < 2 {
		return ErrBufferTooSmall
	}
	binary.BigEndian.PutUint16(buf, v)
	return nil
}

// GetUint16 decodes a uint16 from 2 big-endian bytes.
func GetUint16(buf []byte) (uint16, error) {
	if len(buf) < 2 {
		return 0, ErrBufferTooSmall
	}
	return binary.BigEndian.Uint16(buf), nil
}

// PutUint32 encodes a uint32 as 4 big-endian bytes.
func PutUint32(buf []byte, v uint32) error {
	if len(buf) < 4 {
		return ErrBufferTooSmall
	}
	binary.BigEndian.PutUint32(buf, v)
	return nil
}

// GetUint32 decodes a uint32 from 4 big-endian bytes.
func GetUint32(buf []byte) (uint32, error) {
	if len(buf) < 4 {
		return 0, ErrBufferTooSmall
	}
	return binary.BigEndian.Uint32(buf), nil
}

// PutUint64 encodes a uint64 as 8 big-endian bytes.
func PutUint64(buf []byte, v uint64) error {
	if len(buf) < 8 {
		return ErrBufferTooSmall
	}
	binary.BigEndian.PutUint64(buf, v)
	return nil
}

// GetUint64 decodes a uint64 from 8 big-endian bytes.
func GetUint64(buf []byte) (uint64, error) {
	if len(buf) < 8 {
		return 0, ErrBufferTooSmall
	}
	return binary.BigEndian.Uint64(buf), nil
}

// PutInt32Sortable encodes an int32 with sign-flip for correct byte ordering.
func PutInt32Sortable(buf []byte, v int32) error {
	if len(buf) < 4 {
		return ErrBufferTooSmall
	}
	u := uint32(v) ^ (1 << 31)
	binary.BigEndian.PutUint32(buf, u)
	return nil
}

// GetInt32Sortable decodes a sign-flipped int32.
func GetInt32Sortable(buf []byte) (int32, error) {
	if len(buf) < 4 {
		return 0, ErrBufferTooSmall
	}
	u := binary.BigEndian.Uint32(buf)
	return int32(u ^ (1 << 31)), nil
}

// PutInt64Sortable encodes an int64 with sign-flip for correct byte ordering.
func PutInt64Sortable(buf []byte, v int64) error {
	if len(buf) < 8 {
		return ErrBufferTooSmall
	}
	u := uint64(v) ^ (1 << 63)
	binary.BigEndian.PutUint64(buf, u)
	return nil
}

// GetInt64Sortable decodes a sign-flipped int64.
func GetInt64Sortable(buf []byte) (int64, error) {
	if len(buf) < 8 {
		return 0, ErrBufferTooSmall
	}
	u := binary.BigEndian.Uint64(buf)
	return int64(u ^ (1 << 63)), nil
}

// PutFloat64Sortable encodes a float64 into 8 bytes that sort correctly. NaN
// values are mapped to a fixed position (after positive infinity).
func PutFloat64Sortable(buf []byte, v float64) error {
	if len(buf) < 8 {
		return ErrBufferTooSmall
	}
	bits := math.Float64bits(v)
	if bits&(1<<63) != 0 {
		// Negative: flip all bits.
		bits = ^bits
	} else {
		// Positive: flip only sign bit.
		bits ^= (1 << 63)
	}
	binary.BigEndian.PutUint64(buf, bits)
	return nil
}

// GetFloat64Sortable decodes a sortable-encoded float64.
func GetFloat64Sortable(buf []byte) (float64, error) {
	if len(buf) < 8 {
		return 0, ErrBufferTooSmall
	}
	bits := binary.BigEndian.Uint64(buf)
	if bits&(1<<63) != 0 {
		// Was positive: flip sign bit back.
		bits ^= (1 << 63)
	} else {
		// Was negative: flip all bits back.
		bits = ^bits
	}
	return math.Float64frombits(bits), nil
}

// EncodeVarUint encodes a uint64 as a variable-length byte sequence (1-9 bytes).
// Smaller values use fewer bytes. The encoding is NOT sortable but is compact.
func EncodeVarUint(v uint64) []byte {
	var buf [10]byte
	n := binary.PutUvarint(buf[:], v)
	out := make([]byte, n)
	copy(out, buf[:n])
	return out
}

// DecodeVarUint decodes a variable-length uint64. Returns the value and the
// number of bytes consumed.
func DecodeVarUint(data []byte) (uint64, int, error) {
	v, n := binary.Uvarint(data)
	if n <= 0 {
		return 0, 0, ErrInvalidFormat
	}
	return v, n, nil
}

// EncodeVarInt encodes an int64 as a variable-length byte sequence using
// zigzag encoding for compactness with negative values.
func EncodeVarInt(v int64) []byte {
	var buf [10]byte
	n := binary.PutVarint(buf[:], v)
	out := make([]byte, n)
	copy(out, buf[:n])
	return out
}

// DecodeVarInt decodes a variable-length int64. Returns the value and bytes
// consumed.
func DecodeVarInt(data []byte) (int64, int, error) {
	v, n := binary.Varint(data)
	if n <= 0 {
		return 0, 0, ErrInvalidFormat
	}
	return v, n, nil
}

// AppendLengthPrefixed appends a length-prefixed byte slice to dst.
func AppendLengthPrefixed(dst, data []byte) []byte {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data)))
	dst = append(dst, lenBuf[:]...)
	dst = append(dst, data...)
	return dst
}

// ReadLengthPrefixed reads a length-prefixed slice from data at the given
// offset. Returns the slice, new offset, and any error.
func ReadLengthPrefixed(data []byte, off int) ([]byte, int, error) {
	if off+4 > len(data) {
		return nil, off, ErrBufferTooSmall
	}
	ln := int(binary.BigEndian.Uint32(data[off : off+4]))
	off += 4
	if off+ln > len(data) {
		return nil, off, ErrBufferTooSmall
	}
	out := make([]byte, ln)
	copy(out, data[off:off+ln])
	return out, off + ln, nil
}
