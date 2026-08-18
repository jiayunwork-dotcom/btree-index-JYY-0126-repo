package schema

import (
	"bytes"
	"testing"
)

func TestEncodeDecodeInt32(t *testing.T) {
	s := New(Column{Name: "id", Type: ColInt32})
	key, err := s.Encode(int32(42))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	vals, err := s.Decode(key)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if vals[0].(int32) != 42 {
		t.Fatalf("got %v, want 42", vals[0])
	}
}

func TestEncodeDecodeComposite(t *testing.T) {
	s := New(
		Column{Name: "tenant", Type: ColString},
		Column{Name: "ts", Type: ColInt64},
		Column{Name: "active", Type: ColBool},
	)
	key, err := s.Encode("acme", int64(1234567890), true)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	vals, err := s.Decode(key)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if vals[0].(string) != "acme" {
		t.Fatalf("col0 = %v", vals[0])
	}
	if vals[1].(int64) != 1234567890 {
		t.Fatalf("col1 = %v", vals[1])
	}
	if vals[2].(bool) != true {
		t.Fatalf("col2 = %v", vals[2])
	}
}

func TestInt32SortOrder(t *testing.T) {
	s := New(Column{Name: "x", Type: ColInt32})
	k1, _ := s.Encode(int32(-100))
	k2, _ := s.Encode(int32(0))
	k3, _ := s.Encode(int32(100))

	if bytes.Compare(k1, k2) >= 0 {
		t.Fatal("-100 should sort before 0")
	}
	if bytes.Compare(k2, k3) >= 0 {
		t.Fatal("0 should sort before 100")
	}
}

func TestInt64SortOrder(t *testing.T) {
	s := New(Column{Name: "x", Type: ColInt64})
	k1, _ := s.Encode(int64(-999))
	k2, _ := s.Encode(int64(0))
	k3, _ := s.Encode(int64(999))

	if bytes.Compare(k1, k2) >= 0 {
		t.Fatal("-999 should sort before 0")
	}
	if bytes.Compare(k2, k3) >= 0 {
		t.Fatal("0 should sort before 999")
	}
}

func TestBytesSortOrder(t *testing.T) {
	s := New(Column{Name: "b", Type: ColBytes})
	k1, _ := s.Encode([]byte("aaa"))
	k2, _ := s.Encode([]byte("bbb"))
	k3, _ := s.Encode([]byte("ccc"))

	if bytes.Compare(k1, k2) >= 0 {
		t.Fatal("aaa should sort before bbb")
	}
	if bytes.Compare(k2, k3) >= 0 {
		t.Fatal("bbb should sort before ccc")
	}
}

func TestPrefixEncode(t *testing.T) {
	s := New(
		Column{Name: "ns", Type: ColString},
		Column{Name: "id", Type: ColInt32},
	)
	full, _ := s.Encode("ns1", int32(10))
	prefix, err := s.PrefixEncode(1, "ns1")
	if err != nil {
		t.Fatalf("prefix encode: %v", err)
	}
	// The full key should start with the prefix.
	if !bytes.HasPrefix(full, prefix) {
		t.Fatal("full key should start with prefix")
	}
}

func TestColumnCountMismatch(t *testing.T) {
	s := New(Column{Name: "a", Type: ColInt32}, Column{Name: "b", Type: ColString})
	_, err := s.Encode(int32(1))
	if err != ErrColumnCount {
		t.Fatalf("expected ErrColumnCount, got %v", err)
	}
}

func TestTypeMismatch(t *testing.T) {
	s := New(Column{Name: "a", Type: ColInt32})
	_, err := s.Encode("not an int")
	if err == nil {
		t.Fatal("expected type mismatch error")
	}
}
