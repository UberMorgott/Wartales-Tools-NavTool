package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type pakEntry struct {
	name     string
	flags    byte
	pos      int64
	size     int32
	crc      uint32
	srcPath  string
	children []*pakEntry
}

type pakIndex struct {
	headerSize int64
	dataSize   uint32
	files      map[string]*pakEntry
}

func readPakIndex(f *os.File) (*pakIndex, error) {
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return nil, err
	}
	if string(head[:3]) != "PAK" {
		return nil, fmt.Errorf("not a Heaps PAK (magic %q)", head[:4])
	}
	hsize := int32(binary.LittleEndian.Uint32(head[4:8]))
	dsize := binary.LittleEndian.Uint32(head[8:12])
	if hsize < 16 {
		return nil, fmt.Errorf("invalid PAK header size %d", hsize)
	}
	hdr := make([]byte, int(hsize)-12)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return nil, err
	}
	p := 0
	files := make(map[string]*pakEntry)
	var parse func(prefix string) error
	parse = func(prefix string) error {
		if p >= len(hdr) {
			return fmt.Errorf("truncated PAK header at %d", p)
		}
		n := int(hdr[p])
		p++
		if p+n+1 > len(hdr) {
			return fmt.Errorf("truncated PAK entry name at %d", p)
		}
		name := string(hdr[p : p+n])
		p += n
		fl := hdr[p]
		p++
		full := prefix
		if name != "" {
			if prefix == "" {
				full = name
			} else {
				full = prefix + "/" + name
			}
		}
		if fl&1 != 0 {
			if p+4 > len(hdr) {
				return fmt.Errorf("truncated PAK dir count at %d", p)
			}
			cnt := int(int32(binary.LittleEndian.Uint32(hdr[p : p+4])))
			p += 4
			if cnt < 0 {
				return fmt.Errorf("negative PAK dir count %d", cnt)
			}
			for i := 0; i < cnt; i++ {
				if err := parse(full); err != nil {
					return err
				}
			}
			return nil
		}
		var pos int64
		if fl&2 != 0 {
			if p+8 > len(hdr) {
				return fmt.Errorf("truncated PAK f64 pos at %d", p)
			}
			pos = int64(math.Float64frombits(binary.LittleEndian.Uint64(hdr[p : p+8])))
			p += 8
		} else {
			if p+4 > len(hdr) {
				return fmt.Errorf("truncated PAK i32 pos at %d", p)
			}
			pos = int64(int32(binary.LittleEndian.Uint32(hdr[p : p+4])))
			p += 4
		}
		if p+8 > len(hdr) {
			return fmt.Errorf("truncated PAK size/crc at %d", p)
		}
		size := int32(binary.LittleEndian.Uint32(hdr[p : p+4]))
		crc := binary.LittleEndian.Uint32(hdr[p+4 : p+8])
		p += 8
		if size < 0 || pos < 0 {
			return fmt.Errorf("invalid PAK entry %q (pos=%d size=%d)", full, pos, size)
		}
		files[full] = &pakEntry{name: name, flags: fl, pos: pos, size: size, crc: crc}
		return nil
	}
	if err := parse(""); err != nil {
		return nil, err
	}
	if p+4 > len(hdr) || string(hdr[p:p+4]) != "DATA" {
		return nil, fmt.Errorf("PAK DATA marker not found at %d", p)
	}
	return &pakIndex{headerSize: int64(hsize), dataSize: dsize, files: files}, nil
}

func normPakPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(path.Clean("/"+p), "/")
	return p
}

// ExtractPakFile extracts one file from a Heaps PAK without loading the archive into RAM.
func ExtractPakFile(pakPath, internalPath, outPath string) error {
	f, err := os.Open(pakPath)
	if err != nil {
		return err
	}
	defer f.Close()
	idx, err := readPakIndex(f)
	if err != nil {
		return err
	}
	key := normPakPath(internalPath)
	e, ok := idx.files[key]
	if !ok {
		return fmt.Errorf("%q not found in %s", key, pakPath)
	}
	if _, err := f.Seek(idx.headerSize+e.pos, io.SeekStart); err != nil {
		return err
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	h := adler32.New()
	_, copyErr := io.Copy(out, io.TeeReader(io.LimitReader(f, int64(e.size)), h))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if e.crc != 0 && h.Sum32() != e.crc {
		_ = os.Remove(outPath)
		return fmt.Errorf("CRC mismatch for %q: got 0x%08x want 0x%08x", key, h.Sum32(), e.crc)
	}
	return nil
}

// BuildPak builds a Heaps PAK v0 archive from rootDir with deterministic sorted entries.
func BuildPak(outPath, rootDir string) error {
	var pos int64
	var ordered []*pakEntry
	var walk func(dir, name string) (*pakEntry, error)
	walk = func(dir, name string) (*pakEntry, error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		node := &pakEntry{name: name, flags: 1}
		for _, de := range entries {
			if len(de.Name()) > 255 {
				return nil, fmt.Errorf("PAK entry name exceeds 255 bytes: %q", de.Name())
			}
			full := filepath.Join(dir, de.Name())
			if de.IsDir() {
				child, err := walk(full, de.Name())
				if err != nil {
					return nil, err
				}
				node.children = append(node.children, child)
				continue
			}
			info, err := de.Info()
			if err != nil {
				return nil, err
			}
			if info.Size() > math.MaxInt32 {
				return nil, fmt.Errorf("file %q exceeds 2GB PAK entry limit", full)
			}
			crc, err := fileAdler32(full)
			if err != nil {
				return nil, err
			}
			var fl byte
			if pos > math.MaxInt32 {
				fl = 2
			}
			fe := &pakEntry{
				name:    de.Name(),
				flags:   fl,
				pos:     pos,
				size:    int32(info.Size()),
				crc:     crc,
				srcPath: full,
			}
			pos += info.Size()
			node.children = append(node.children, fe)
			ordered = append(ordered, fe)
		}
		return node, nil
	}
	root, err := walk(rootDir, "")
	if err != nil {
		return err
	}

	var hdr bytes.Buffer
	hdr.Write([]byte{'P', 'A', 'K', 0})
	hdr.Write(make([]byte, 8)) // headerSize + dataSize placeholder
	var emit func(e *pakEntry)
	emit = func(e *pakEntry) {
		hdr.WriteByte(byte(len(e.name)))
		hdr.WriteString(e.name)
		hdr.WriteByte(e.flags)
		if e.flags&1 != 0 {
			_ = binary.Write(&hdr, binary.LittleEndian, int32(len(e.children)))
			for _, c := range e.children {
				emit(c)
			}
			return
		}
		if e.flags&2 != 0 {
			_ = binary.Write(&hdr, binary.LittleEndian, float64(e.pos))
		} else {
			_ = binary.Write(&hdr, binary.LittleEndian, int32(e.pos))
		}
		_ = binary.Write(&hdr, binary.LittleEndian, e.size)
		_ = binary.Write(&hdr, binary.LittleEndian, e.crc)
	}
	emit(root)
	hdr.WriteString("DATA")
	hb := hdr.Bytes()
	binary.LittleEndian.PutUint32(hb[4:8], uint32(len(hb)))
	binary.LittleEndian.PutUint32(hb[8:12], uint32(pos))

	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	if _, err := out.Write(hb); err != nil {
		_ = out.Close()
		return err
	}
	for _, fe := range ordered {
		in, err := os.Open(fe.srcPath)
		if err != nil {
			_ = out.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		_ = in.Close()
		if copyErr != nil {
			_ = out.Close()
			return copyErr
		}
	}
	return out.Close()
}

func fileAdler32(p string) (uint32, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	h := adler32.New()
	if _, err := io.Copy(h, f); err != nil {
		return 0, err
	}
	return h.Sum32(), nil
}
