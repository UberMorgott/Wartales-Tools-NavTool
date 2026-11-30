package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"unicode/utf8"
)

var hbsonMagic = []byte("HBSON\x00")

// DecodePrefab decodes a Heaps HBSON binary prefab or plain JSON prefab.
func DecodePrefab(data []byte) (any, error) {
	if bytes.HasPrefix(data, hbsonMagic) {
		r := &hbsonReader{data: data, pos: len(hbsonMagic)}
		v, err := r.value(0)
		if err != nil {
			return nil, err
		}
		if r.pos != len(r.data) {
			return nil, fmt.Errorf("trailing HBSON data at byte %d", r.pos)
		}
		return v, nil
	}
	var v any
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), &v); err != nil {
		return nil, err
	}
	return v, nil
}

type hbsonReader struct {
	data    []byte
	pos     int
	strings []string
}

func (r *hbsonReader) take(n int) ([]byte, error) {
	if n < 0 || n > len(r.data)-r.pos {
		return nil, fmt.Errorf("truncated HBSON at byte %d", r.pos)
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *hbsonReader) u8() (byte, error) {
	b, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (r *hbsonReader) u32() (uint32, error) {
	b, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (r *hbsonReader) str() (string, error) {
	start := r.pos
	word, err := r.u32()
	if err != nil {
		return "", err
	}
	flags := word & 0xc0000000
	if flags != 0 {
		b, err := r.take(int(word & 0x3fffffff))
		if err != nil {
			return "", err
		}
		if !utf8.Valid(b) {
			return "", fmt.Errorf("invalid HBSON UTF-8 at byte %d", start)
		}
		s := string(b)
		if flags&0x40000000 != 0 {
			r.strings = append(r.strings, s)
		}
		return s, nil
	}
	if int(word) >= len(r.strings) {
		return "", fmt.Errorf("invalid HBSON string ref %d at byte %d", word, start)
	}
	return r.strings[word], nil
}

func (r *hbsonReader) value(depth int) (any, error) {
	if depth > 200 {
		return nil, fmt.Errorf("HBSON nesting exceeds 200 levels")
	}
	code, err := r.u8()
	if err != nil {
		return nil, err
	}
	switch code {
	case 0:
		return 0, nil
	case 1:
		v, err := r.u8()
		return int(v), err
	case 2:
		v, err := r.u32()
		return int(int32(v)), err
	case 3:
		b, err := r.take(8)
		if err != nil {
			return nil, err
		}
		f := math.Float64frombits(binary.LittleEndian.Uint64(b))
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0.0, nil
		}
		return f, nil
	case 4:
		return true, nil
	case 5:
		return false, nil
	case 6:
		return nil, nil
	case 7:
		return map[string]any{}, nil
	case 10:
		return r.str()
	case 11:
		return []any{}, nil
	case 8, 9, 12, 13:
		var count int
		if code == 8 || code == 12 {
			v, err := r.u8()
			if err != nil {
				return nil, err
			}
			count = int(v)
		} else {
			v, err := r.u32()
			if err != nil {
				return nil, err
			}
			count = int(int32(v))
		}
		minBytes := 1
		if code == 8 || code == 9 {
			minBytes = 5
		}
		if count < 0 || count > (len(r.data)-r.pos)/minBytes {
			return nil, fmt.Errorf("invalid HBSON container length %d", count)
		}
		if code == 12 || code == 13 {
			arr := make([]any, count)
			for i := range arr {
				arr[i], err = r.value(depth + 1)
				if err != nil {
					return nil, err
				}
			}
			return arr, nil
		}
		obj := make(map[string]any, count)
		for i := 0; i < count; i++ {
			k, err := r.str()
			if err != nil {
				return nil, err
			}
			if _, dup := obj[k]; dup {
				return nil, fmt.Errorf("duplicate HBSON object key %q", k)
			}
			obj[k], err = r.value(depth + 1)
			if err != nil {
				return nil, err
			}
		}
		return obj, nil
	default:
		return nil, fmt.Errorf("unknown HBSON code %d at byte %d", code, r.pos-1)
	}
}
