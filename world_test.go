package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func encodeHBSONStr(buf *bytes.Buffer, flags uint32, s string) {
	_ = binary.Write(buf, binary.LittleEndian, flags|uint32(len(s)))
	buf.WriteString(s)
}

func TestDecodePrefabHBSONAndJSON(t *testing.T) {
	// Build a synthetic HBSON covering opcodes 0..13, interned string reuse, and NaN->0.
	var buf bytes.Buffer
	buf.WriteString("HBSON\x00")
	buf.WriteByte(8) // object with uint8 count
	buf.WriteByte(9) // 9 keys

	// 1. "z": opcode 0 (zero)
	encodeHBSONStr(&buf, 0x40000000, "z") // table[0] = "z"
	buf.WriteByte(0)

	// 2. "u8": opcode 1
	encodeHBSONStr(&buf, 0x80000000, "u8") // non-interned
	buf.WriteByte(1)
	buf.WriteByte(42)

	// 3. "i32": opcode 2
	encodeHBSONStr(&buf, 0x80000000, "i32")
	buf.WriteByte(2)
	_ = binary.Write(&buf, binary.LittleEndian, int32(-123456))

	// 4. "f64": opcode 3
	encodeHBSONStr(&buf, 0x80000000, "f64")
	buf.WriteByte(3)
	_ = binary.Write(&buf, binary.LittleEndian, 3.5)

	// 5. "nan": opcode 3 with NaN -> 0.0
	encodeHBSONStr(&buf, 0x80000000, "nan")
	buf.WriteByte(3)
	_ = binary.Write(&buf, binary.LittleEndian, math.NaN())

	// 6. "bools": opcode 12 (array u8) with true, false, null, empty obj, empty arr
	encodeHBSONStr(&buf, 0x80000000, "bools")
	buf.WriteByte(12)
	buf.WriteByte(5)
	buf.WriteByte(4)  // true
	buf.WriteByte(5)  // false
	buf.WriteByte(6)  // null
	buf.WriteByte(7)  // {}
	buf.WriteByte(11) // []

	// 7. "ref": opcode 10 referencing table[0] ("z")
	encodeHBSONStr(&buf, 0x80000000, "ref")
	buf.WriteByte(10)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))

	// 8. "bigArr": opcode 13 (array i32)
	encodeHBSONStr(&buf, 0x80000000, "bigArr")
	buf.WriteByte(13)
	_ = binary.Write(&buf, binary.LittleEndian, int32(1))
	buf.WriteByte(1)
	buf.WriteByte(7)

	// 9. "bigObj": opcode 9 (object i32)
	encodeHBSONStr(&buf, 0x80000000, "bigObj")
	buf.WriteByte(9)
	_ = binary.Write(&buf, binary.LittleEndian, int32(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // key = table[0] ("z")
	buf.WriteByte(4)

	v, err := DecodePrefab(buf.Bytes())
	if err != nil {
		t.Fatalf("DecodePrefab HBSON: %v", err)
	}
	obj := v.(map[string]any)
	if obj["z"] != 0 || obj["u8"] != 42 || obj["i32"] != -123456 || obj["f64"] != 3.5 || obj["nan"] != 0.0 || obj["ref"] != "z" {
		t.Fatalf("unexpected decoded fields: %#v", obj)
	}
	if _, err := json.Marshal(v); err != nil {
		t.Fatalf("json.Marshal failed (NaN not sanitized?): %v", err)
	}

	// Plain JSON fallback (with UTF-8 BOM)
	jv, err := DecodePrefab([]byte("\xef\xbb\xbf{\"ok\":true}"))
	if err != nil || jv.(map[string]any)["ok"] != true {
		t.Fatalf("plain JSON decode failed: %v %#v", err, jv)
	}
}

func TestDecodeRealGameRegionGosenberg1(t *testing.T) {
	pakPath := `D:\Steam\steamapps\common\Wartales\res.pak`
	if _, err := os.Stat(pakPath); err != nil {
		t.Skip("game res.pak not present")
	}
	out := filepath.Join(t.TempDir(), "RegionGosenberg1.prefab")
	if err := ExtractPakFile(pakPath, "content/regions/Gosenberg_1/POI/RegionGosenberg1.prefab", out); err != nil {
		t.Fatalf("ExtractPakFile: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read extracted: %v", err)
	}
	if !bytes.HasPrefix(raw, hbsonMagic) {
		t.Fatalf("expected HBSON magic in RegionGosenberg1.prefab")
	}
	doc, err := DecodePrefab(raw)
	if err != nil {
		t.Fatalf("DecodePrefab real HBSON: %v", err)
	}
	if sm := findSettingManager(doc); sm == nil {
		t.Fatalf("SettingManager not found in decoded RegionGosenberg1.prefab")
	}
}

func TestPakBuildAndExtractRoundTrip(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "src")
	files := map[string][]byte{
		"a.txt":            []byte("hello heaps"),
		"sub/nested/b.bin": {0, 1, 2, 3, 255, 10},
		"sub/empty.dat":    {},
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pakPath := filepath.Join(dir, "test.pak")
	if err := BuildPak(pakPath, root); err != nil {
		t.Fatalf("BuildPak: %v", err)
	}

	for rel, want := range files {
		out := filepath.Join(dir, "out", filepath.FromSlash(rel))
		if err := ExtractPakFile(pakPath, rel, out); err != nil {
			t.Fatalf("ExtractPakFile(%s): %v", rel, err)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s mismatch: got %x want %x", rel, got, want)
		}
	}

	// Corrupt one byte of payload and verify CRC failure.
	pakBytes, err := os.ReadFile(pakPath)
	if err != nil {
		t.Fatal(err)
	}
	pakBytes[len(pakBytes)-1] ^= 0xFF
	badPak := filepath.Join(dir, "bad.pak")
	if err := os.WriteFile(badPak, pakBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	err = ExtractPakFile(badPak, "sub/nested/b.bin", filepath.Join(dir, "bad.out"))
	if err == nil || !strings.Contains(err.Error(), "CRC") {
		t.Fatalf("expected CRC error, got %v", err)
	}
}

func TestSprayRoundTripAndBatches(t *testing.T) {
	recs := []SprayRec{
		{SrcIdx: 1, X: 130.5, Y: 65.25, Z: 10.0, Scale: 1.1, RotX: 0, RotY: 0, RotZ: 45, Sep: 0x0A},
		{SrcIdx: 2, X: 131.0, Y: 66.0, Z: 10.5, Scale: 0.9, RotX: 1, RotY: 2, RotZ: 90, Sep: 0x0A},
		{SrcIdx: 1, X: -3.13, Y: -15.12, Z: 0.0, Scale: 0.9, RotX: 0, RotY: 0, RotZ: -62, Sep: 0x0A},
	}
	p := filepath.Join(t.TempDir(), "content.dat")
	if err := WriteSpray(p, recs); err != nil {
		t.Fatalf("WriteSpray: %v", err)
	}
	info, err := os.Stat(p)
	if err != nil || info.Size() != int64(len(recs)*30) {
		t.Fatalf("expected %d bytes, got %v %v", len(recs)*30, info.Size(), err)
	}
	got, err := ReadSpray(p)
	if err != nil {
		t.Fatalf("ReadSpray: %v", err)
	}
	if len(got) != len(recs) || got[0] != recs[0] || got[1] != recs[1] || got[2] != recs[2] {
		t.Fatalf("round-trip mismatch:\ngot  %+v\nwant %+v", got, recs)
	}

	// Verify SplitID against MeshSpray.makeObject@11078
	if id := SplitID(130.5, 65.25, 64); id != 2*39119+1 {
		t.Fatalf("SplitID positive: got %d want %d", id, 2*39119+1)
	}
	if id := SplitID(-3.13, -15.12, 64); id != -39120 {
		t.Fatalf("SplitID negative: got %d want -39120", id)
	}

	batches := SprayBatches(got, 64, "vines", []string{"vines02", "vines03"})
	wantBatches := []string{"vines_vines02_-39120", "vines_vines02_78239", "vines_vines03_78239"}
	if strings.Join(batches, ",") != strings.Join(wantBatches, ",") {
		t.Fatalf("batches got %v want %v", batches, wantBatches)
	}

	cloned := CloneSpray(got, 3, &BBox{MinX: 0, MinY: 0, MaxX: 200, MaxY: 200})
	if len(cloned) != 2 || cloned[0].SrcIdx != 1 || cloned[1].SrcIdx != 2 {
		t.Fatalf("CloneSpray unexpected: %+v", cloned)
	}
}

func TestApplyWorldSpec(t *testing.T) {
	dir := t.TempDir()
	inPrefab := filepath.Join(dir, "in.prefab")
	base := map[string]any{
		"type": "prefab",
		"children": []any{
			map[string]any{
				"type": "npc",
				"name": "SettingManager",
				"props": map[string]any{
					"script": "function onInit(){\n\tvar x = 1;\n}\n",
				},
			},
		},
	}
	if err := writeJSONFile(inPrefab, base); err != nil {
		t.Fatal(err)
	}

	srcDat := filepath.Join(dir, "src.dat")
	if err := WriteSpray(srcDat, []SprayRec{
		{SrcIdx: 1, X: 128, Y: 64, Z: 5, Scale: 1, Sep: 0x0A},
		{SrcIdx: 2, X: 129, Y: 65, Z: 5, Scale: 1, Sep: 0x0A},
	}); err != nil {
		t.Fatal(err)
	}

	specPath := filepath.Join(dir, "world.spec")
	spec := strings.Join([]string{
		"# test world edits",
		"field 100 200 5 60 45 vines",
		"ship TradeLoop merchant 4.5 1.2 10 20 30 40 50 60",
		"spray-clone lush_vines " + srcDat + " 64 assets/a.FBX,assets/b.FBX,assets/c.FBX globals.restored && !vars.burnt",
		"hide-spray dead_vines 64 " + srcDat + " dv01,dv02",
	}, "\n")
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}

	outPrefab := filepath.Join(dir, "out.prefab")
	datDir := filepath.Join(dir, "worldmap.dat")
	lines, err := ApplyWorldSpec(inPrefab, specPath, outPrefab, datDir)
	if err != nil {
		t.Fatalf("ApplyWorldSpec: %v", err)
	}
	if len(lines) != 4 {
		t.Fatalf("expected 4 log lines, got %d: %v", len(lines), lines)
	}

	// Verify cloned content.dat
	clonedRecs, err := ReadSpray(filepath.Join(datDir, "lush_vines", "content.dat"))
	if err != nil || len(clonedRecs) != 2 || clonedRecs[0].SrcIdx != 1 || clonedRecs[1].SrcIdx != 2 {
		t.Fatalf("cloned content.dat bad: %v %+v", err, clonedRecs)
	}

	// Verify output prefab JSON
	outRaw, err := os.ReadFile(outPrefab)
	if err != nil {
		t.Fatal(err)
	}
	docAny, err := DecodePrefab(outRaw)
	if err != nil {
		t.Fatal(err)
	}
	root := docAny.(map[string]any)
	kids := root["children"].([]any)
	if len(kids) != 4 { // SettingManager + field + ship + spray-clone
		t.Fatalf("expected 4 root children, got %d", len(kids))
	}

	// Check field decal
	decal := kids[1].(map[string]any)
	if decal["type"] != "advancedDecal" || decal["normalMap"] != "assets/worldmap/props/Field/field_harvest_green_Normal.png" {
		t.Fatalf("bad field decal: %#v", decal)
	}

	// Check ship looping FX node
	mover := kids[2].(map[string]any)
	fxRoot := mover["children"].([]any)[0].(map[string]any)
	shipObj := fxRoot["children"].([]any)[0].(map[string]any)
	if mover["type"] != "fx" || mover["loop"] != true || fxRoot["name"] != "FXRoot" || shipObj["name"] != "ship_merchant_worldmap" {
		t.Fatalf("bad ship fx: %#v", mover)
	}

	// Check meshSpray
	spray := kids[3].(map[string]any)
	if spray["type"] != "meshSpray" || spray["binaryStorage"] != true || len(spray["sources"].([]any)) != 3 {
		t.Fatalf("bad meshSpray: %#v", spray)
	}

	// Check SettingManager script injection (no \u0026 escaping, strict Bool coercion, exact order)
	sm := findSettingManager(root)
	script := sm["props"].(map[string]any)["script"].(string)
	for _, want := range []string{
		`setObjectVisible("lush_vines", (globals.restored && !vars.burnt) == true);`,
		`setObjectVisible("dead_vines_dv01_78239", false);`,
		`setObjectVisible("dead_vines_dv02_78239", false);`,
		`var x = 1;`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %q in script:\n%s", want, script)
		}
	}
	if strings.Contains(string(outRaw), `\u0026`) {
		t.Fatalf("expected unescaped && in JSON output")
	}
}
