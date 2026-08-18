package encoding

import (
	"bytes"
	"math"
	"testing"
)

func TestUint16RoundTrip(t *testing.T) {
	buf := make([]byte, 2)
	vals := []uint16{0, 1, 255, 256, 65535}
	for _, v := range vals {
		if err := PutUint16(buf, v); err != nil {
			t.Fatalf("put %d: %v", v, err)
		}
		got, err := GetUint16(buf)
		if err != nil {
			t.Fatalf("get %d: %v", v, err)
		}
		if got != v {
			t.Fatalf("got %d, want %d", got, v)
		}
	}
}

func TestInt32SortableOrder(t *testing.T) {
	values := []int32{math.MinInt32, -1000, -1, 0, 1, 1000, math.MaxInt32}
	encoded := make([][]byte, len(values))
	for i, v := range values {
		b := make([]byte, 4)
		if err := PutInt32Sortable(b, v); err != nil {
			t.Fatalf("put %d: %v", v, err)
		}
		encoded[i] = b
	}
	for i := 1; i < len(encoded); i++ {
		if bytes.Compare(encoded[i-1], encoded[i]) >= 0 {
			t.Fatalf("%d should sort before %d", values[i-1], values[i])
		}
	}
	// Decode check.
	for i, v := range values {
		got, err := GetInt32Sortable(encoded[i])
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got != v {
			t.Fatalf("decode %d: got %d", v, got)
		}
	}
}

func TestInt64SortableOrder(t *testing.T) {
	values := []int64{math.MinInt64, -999999, -1, 0, 1, 999999, math.MaxInt64}
	encoded := make([][]byte, len(values))
	for i, v := range values {
		b := make([]byte, 8)
		if err := PutInt64Sortable(b, v); err != nil {
			t.Fatalf("put %d: %v", v, err)
		}
		encoded[i] = b
	}
	for i := 1; i < len(encoded); i++ {
		if bytes.Compare(encoded[i-1], encoded[i]) >= 0 {
			t.Fatalf("%d should sort before %d", values[i-1], values[i])
		}
	}
}

func TestFloat64SortableOrder(t *testing.T) {
	values := []float64{math.Inf(-1), -1e308, -1.0, -0.0001, 0, 0.0001, 1.0, 1e308, math.Inf(1)}
	encoded := make([][]byte, len(values))
	for i, v := range values {
		b := make([]byte, 8)
		if err := PutFloat64Sortable(b, v); err != nil {
			t.Fatalf("put %f: %v", v, err)
		}
		encoded[i] = b
	}
	for i := 1; i < len(encoded); i++ {
		if bytes.Compare(encoded[i-1], encoded[i]) >= 0 {
			t.Fatalf("%f should sort before %f", values[i-1], values[i])
		}
	}
	// Decode check.
	for i, v := range values {
		got, err := GetFloat64Sortable(encoded[i])
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got != v {
			t.Fatalf("decode %f: got %f", v, got)
		}
	}
}

func TestVarUintRoundTrip(t *testing.T) {
	values := []uint64{0, 1, 127, 128, 16383, 16384, 1<<32 - 1, 1<<63 - 1}
	for _, v := range values {
		enc := EncodeVarUint(v)
		got, n, err := DecodeVarUint(enc)
		if err != nil {
			t.Fatalf("decode %d: %v", v, err)
		}
		if n != len(enc) {
			t.Fatalf("consumed %d bytes, want %d", n, len(enc))
		}
		if got != v {
			t.Fatalf("got %d, want %d", got, v)
		}
	}
}

func TestVarIntRoundTrip(t *testing.T) {
	values := []int64{0, -1, 1, -64, 63, -12345, 12345, math.MinInt64, math.MaxInt64}
	for _, v := range values {
		enc := EncodeVarInt(v)
		got, n, err := DecodeVarInt(enc)
		if err != nil {
			t.Fatalf("decode %d: %v", v, err)
		}
		if n != len(enc) {
			t.Fatalf("consumed %d bytes, want %d", n, len(enc))
		}
		if got != v {
			t.Fatalf("got %d, want %d", got, v)
		}
	}
}

func TestLengthPrefixed(t *testing.T) {
	var dst []byte
	dst = AppendLengthPrefixed(dst, []byte("hello"))
	dst = AppendLengthPrefixed(dst, []byte("world"))

	s1, off, err := ReadLengthPrefixed(dst, 0)
	if err != nil {
		t.Fatalf("read1: %v", err)
	}
	if string(s1) != "hello" {
		t.Fatalf("s1 = %q", s1)
	}
	s2, _, err := ReadLengthPrefixed(dst, off)
	if err != nil {
		t.Fatalf("read2: %v", err)
	}
	if string(s2) != "world" {
		t.Fatalf("s2 = %q", s2)
	}
}

func TestBufferTooSmall(t *testing.T) {
	small := make([]byte, 1)
	if err := PutUint32(small, 42); err != ErrBufferTooSmall {
		t.Fatalf("expected ErrBufferTooSmall, got %v", err)
	}
	if _, err := GetUint64(small); err != ErrBufferTooSmall {
		t.Fatalf("expected ErrBufferTooSmall, got %v", err)
	}
}
