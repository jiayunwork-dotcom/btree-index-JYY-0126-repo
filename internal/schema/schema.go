// Package schema provides composite key encoding utilities for multi-column
// indexes. It defines a schema (ordered list of typed columns) and encodes
// tuples of column values into a single sortable byte key that preserves the
// column ordering (lexicographic on each column in schema order).
//
// Supported column types:
//   - Int32: 4-byte big-endian with sign flip for correct unsigned comparison.
//   - Int64: 8-byte big-endian with sign flip.
//   - Bytes: length-prefixed byte string with a trailing separator for prefix
//     ordering.
//   - String: same as Bytes (UTF-8 encoded).
//   - Bool: single byte, 0 or 1.
package schema

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ColType identifies the type of a schema column.
type ColType int

const (
	ColInt32  ColType = iota // 4-byte signed integer
	ColInt64                 // 8-byte signed integer
	ColBytes                 // variable-length byte string
	ColString                // variable-length UTF-8 string
	ColBool                  // single byte boolean
)

// String returns the name of the column type.
func (c ColType) String() string {
	switch c {
	case ColInt32:
		return "int32"
	case ColInt64:
		return "int64"
	case ColBytes:
		return "bytes"
	case ColString:
		return "string"
	case ColBool:
		return "bool"
	default:
		return "unknown"
	}
}

// Column defines a single column in a schema.
type Column struct {
	Name string
	Type ColType
}

// Schema is an ordered list of typed columns used to encode composite keys.
type Schema struct {
	Columns []Column
}

// New creates a schema with the given columns.
func New(cols ...Column) *Schema {
	return &Schema{Columns: cols}
}

// NumCols returns the number of columns in the schema.
func (s *Schema) NumCols() int { return len(s.Columns) }

// ColName returns the name of column at index i.
func (s *Schema) ColName(i int) string {
	if i < 0 || i >= len(s.Columns) {
		return ""
	}
	return s.Columns[i].Name
}

// ColType returns the type of column at index i.
func (s *Schema) ColType(i int) ColType {
	if i < 0 || i >= len(s.Columns) {
		return -1
	}
	return s.Columns[i].Type
}

// Errors returned by encode/decode operations.
var (
	ErrColumnCount = errors.New("schema: wrong number of values")
	ErrTypeMismatch = errors.New("schema: type mismatch")
	ErrTruncated   = errors.New("schema: key is truncated")
)

// Encode encodes a tuple of values into a single sortable byte key. The length
// of vals must equal the number of columns. Each value must match the column
// type:
//   - ColInt32: int32
//   - ColInt64: int64
//   - ColBytes: []byte
//   - ColString: string
//   - ColBool: bool
func (s *Schema) Encode(vals ...interface{}) ([]byte, error) {
	if len(vals) != len(s.Columns) {
		return nil, ErrColumnCount
	}
	var buf []byte
	for i, col := range s.Columns {
		encoded, err := encodeValue(col.Type, vals[i])
		if err != nil {
			return nil, fmt.Errorf("column %d (%s): %w", i, col.Name, err)
		}
		buf = append(buf, encoded...)
	}
	return buf, nil
}

// Decode decodes a composite key back into its constituent column values.
func (s *Schema) Decode(key []byte) ([]interface{}, error) {
	vals := make([]interface{}, 0, len(s.Columns))
	off := 0
	for i, col := range s.Columns {
		v, n, err := decodeValue(col.Type, key[off:])
		if err != nil {
			return nil, fmt.Errorf("column %d (%s): %w", i, col.Name, err)
		}
		vals = append(vals, v)
		off += n
	}
	return vals, nil
}

// PrefixEncode encodes only the first n columns, producing a prefix key that
// can be used for prefix scanning.
func (s *Schema) PrefixEncode(n int, vals ...interface{}) ([]byte, error) {
	if n > len(s.Columns) || n > len(vals) {
		return nil, ErrColumnCount
	}
	var buf []byte
	for i := 0; i < n; i++ {
		encoded, err := encodeValue(s.Columns[i].Type, vals[i])
		if err != nil {
			return nil, fmt.Errorf("column %d (%s): %w", i, s.Columns[i].Name, err)
		}
		buf = append(buf, encoded...)
	}
	return buf, nil
}

// encodeValue encodes a single column value into its sortable byte form.
func encodeValue(ct ColType, v interface{}) ([]byte, error) {
	switch ct {
	case ColInt32:
		n, ok := toInt32(v)
		if !ok {
			return nil, ErrTypeMismatch
		}
		return encodeInt32(n), nil
	case ColInt64:
		n, ok := toInt64(v)
		if !ok {
			return nil, ErrTypeMismatch
		}
		return encodeInt64(n), nil
	case ColBytes:
		b, ok := v.([]byte)
		if !ok {
			return nil, ErrTypeMismatch
		}
		return encodeBytes(b), nil
	case ColString:
		s, ok := v.(string)
		if !ok {
			return nil, ErrTypeMismatch
		}
		return encodeBytes([]byte(s)), nil
	case ColBool:
		b, ok := v.(bool)
		if !ok {
			return nil, ErrTypeMismatch
		}
		return encodeBool(b), nil
	default:
		return nil, ErrTypeMismatch
	}
}

// decodeValue decodes a single column value from a byte slice and returns
// the decoded value, the number of bytes consumed, and any error.
func decodeValue(ct ColType, data []byte) (interface{}, int, error) {
	switch ct {
	case ColInt32:
		if len(data) < 4 {
			return nil, 0, ErrTruncated
		}
		return decodeInt32(data[:4]), 4, nil
	case ColInt64:
		if len(data) < 8 {
			return nil, 0, ErrTruncated
		}
		return decodeInt64(data[:8]), 8, nil
	case ColBytes, ColString:
		if len(data) < 4 {
			return nil, 0, ErrTruncated
		}
		ln := int(binary.BigEndian.Uint32(data[:4]))
		if len(data) < 4+ln+1 {
			return nil, 0, ErrTruncated
		}
		b := make([]byte, ln)
		copy(b, data[4:4+ln])
		if ct == ColString {
			return string(b), 4 + ln + 1, nil
		}
		return b, 4 + ln + 1, nil
	case ColBool:
		if len(data) < 1 {
			return nil, 0, ErrTruncated
		}
		return data[0] == 1, 1, nil
	default:
		return nil, 0, ErrTypeMismatch
	}
}

// encodeInt32 encodes an int32 into 4 bytes with a sign flip for correct
// unsigned sorting of negative numbers.
func encodeInt32(n int32) []byte {
	v := uint32(n) ^ (1 << 31)
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, v)
	return buf
}

// decodeInt32 reverses encodeInt32.
func decodeInt32(data []byte) int32 {
	v := binary.BigEndian.Uint32(data)
	return int32(v ^ (1 << 31))
}

// encodeInt64 encodes an int64 into 8 bytes with a sign flip.
func encodeInt64(n int64) []byte {
	v := uint64(n) ^ (1 << 63)
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, v)
	return buf
}

// decodeInt64 reverses encodeInt64.
func decodeInt64(data []byte) int64 {
	v := binary.BigEndian.Uint64(data)
	return int64(v ^ (1 << 63))
}

// encodeBytes encodes a variable-length byte slice as: 4-byte length prefix
// (big-endian) + raw bytes + 0x00 separator.
func encodeBytes(b []byte) []byte {
	buf := make([]byte, 4+len(b)+1)
	binary.BigEndian.PutUint32(buf[:4], uint32(len(b)))
	copy(buf[4:], b)
	buf[4+len(b)] = 0x00 // separator
	return buf
}

// encodeBool encodes a boolean as a single byte.
func encodeBool(b bool) []byte {
	if b {
		return []byte{1}
	}
	return []byte{0}
}

// toInt32 coerces a value to int32, accepting int32 and int.
func toInt32(v interface{}) (int32, bool) {
	switch n := v.(type) {
	case int32:
		return n, true
	case int:
		return int32(n), true
	default:
		return 0, false
	}
}

// toInt64 coerces a value to int64, accepting int64 and int.
func toInt64(v interface{}) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}
