package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const sprayRecSize = 30

// SprayRec is one 30-byte binary record in a Heaps meshSpray content.dat file.
type SprayRec struct {
	SrcIdx           uint8 // 1-based index into meshSpray sources
	X, Y, Z          float32
	Scale            float32
	RotX, RotY, RotZ float32
	Sep              uint8 // 0x0A
}

// BBox is a 2D inclusive XY filter box.
type BBox struct {
	MinX, MinY, MaxX, MaxY float32
}

// ReadSpray parses a binary 30-byte-per-record meshSpray content.dat file.
func ReadSpray(path string) ([]SprayRec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b)%sprayRecSize != 0 {
		return nil, fmt.Errorf("%s: size %d is not a multiple of %d", path, len(b), sprayRecSize)
	}
	n := len(b) / sprayRecSize
	recs := make([]SprayRec, n)
	for i := 0; i < n; i++ {
		o := i * sprayRecSize
		recs[i] = SprayRec{
			SrcIdx: b[o],
			X:      math.Float32frombits(binary.LittleEndian.Uint32(b[o+1 : o+5])),
			Y:      math.Float32frombits(binary.LittleEndian.Uint32(b[o+5 : o+9])),
			Z:      math.Float32frombits(binary.LittleEndian.Uint32(b[o+9 : o+13])),
			Scale:  math.Float32frombits(binary.LittleEndian.Uint32(b[o+13 : o+17])),
			RotX:   math.Float32frombits(binary.LittleEndian.Uint32(b[o+17 : o+21])),
			RotY:   math.Float32frombits(binary.LittleEndian.Uint32(b[o+21 : o+25])),
			RotZ:   math.Float32frombits(binary.LittleEndian.Uint32(b[o+25 : o+29])),
			Sep:    b[o+29],
		}
	}
	return recs, nil
}

// WriteSpray serializes records to a 30-byte-per-record meshSpray content.dat file.
func WriteSpray(path string, recs []SprayRec) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	b := make([]byte, len(recs)*sprayRecSize)
	for i, r := range recs {
		o := i * sprayRecSize
		b[o] = r.SrcIdx
		binary.LittleEndian.PutUint32(b[o+1:o+5], math.Float32bits(r.X))
		binary.LittleEndian.PutUint32(b[o+5:o+9], math.Float32bits(r.Y))
		binary.LittleEndian.PutUint32(b[o+9:o+13], math.Float32bits(r.Z))
		binary.LittleEndian.PutUint32(b[o+13:o+17], math.Float32bits(r.Scale))
		binary.LittleEndian.PutUint32(b[o+17:o+21], math.Float32bits(r.RotX))
		binary.LittleEndian.PutUint32(b[o+21:o+25], math.Float32bits(r.RotY))
		binary.LittleEndian.PutUint32(b[o+25:o+29], math.Float32bits(r.RotZ))
		sep := r.Sep
		if sep == 0 {
			sep = 0x0A
		}
		b[o+29] = sep
	}
	return os.WriteFile(path, b, 0o644)
}

// SplitID matches hrt.prefab.l3d.MeshSpray.makeObject@11078 (HashLink SMod).
func SplitID(x, y float32, split float64) int64 {
	if split <= 0 {
		return 0
	}
	ix := int32(math.Floor(float64(x) / split))
	iy := int32(math.Floor(float64(y) / split))
	return int64((ix*39119 + iy) % 2147483647)
}

// SprayBatches returns sorted unique <sprayName>_<modelStem>_<splitID> batch names present in recs.
func SprayBatches(recs []SprayRec, split float64, sprayName string, modelStems []string) []string {
	seen := make(map[string]struct{})
	for _, r := range recs {
		idx := int(r.SrcIdx) - 1
		if idx < 0 || idx >= len(modelStems) {
			continue
		}
		name := fmt.Sprintf("%s_%s_%d", sprayName, modelStems[idx], SplitID(r.X, r.Y, split))
		seen[name] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// CloneSpray copies recs with optional XY bbox filtering and even 1..numSources SrcIdx remapping.
func CloneSpray(recs []SprayRec, numSources int, filter *BBox) []SprayRec {
	out := make([]SprayRec, 0, len(recs))
	for _, r := range recs {
		if filter != nil && (r.X < filter.MinX || r.X > filter.MaxX || r.Y < filter.MinY || r.Y > filter.MaxY) {
			continue
		}
		if numSources > 0 {
			r.SrcIdx = uint8((len(out) % numSources) + 1)
		}
		r.Sep = 0x0A
		out = append(out, r)
	}
	return out
}
