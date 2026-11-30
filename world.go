package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type fieldTextures struct {
	albedo, normal, pbr string
}

var fieldVariants = map[string]fieldTextures{
	"wheat":  {"assets/worldmap/props/Field/field_harvest_AlbedoAlpha.png", "assets/worldmap/props/Field/field_harvest_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
	"wheat2": {"assets/worldmap/props/Field/field_harvest_AlbedoAlpha02.png", "assets/worldmap/props/Field/field_harvest_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
	"green":  {"assets/worldmap/props/Field/field_harvest_green_AlbedoAlpha.png", "assets/worldmap/props/Field/field_harvest_green_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
	"green2": {"assets/worldmap/props/Field/field_harvest_green02_AlbedoAlpha.png", "assets/worldmap/props/Field/field_harvest_green_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
	// Verified in vanilla content/worldmap.l3d and assets.pak: vines_field decals reuse field_harvest_green_Normal and field_harvest_MetallicGlossAO.
	"vines":  {"assets/worldmap/props/Field/vines_field_AlbedoAlpha.png", "assets/worldmap/props/Field/field_harvest_green_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
	"vines2": {"assets/worldmap/props/Field/vines_field02_AlbedoAlpha.png", "assets/worldmap/props/Field/field_harvest_green_Normal.png", "assets/worldmap/props/Field/field_harvest_MetallicGlossAO.png"},
}

type shipModelPart struct {
	name, source string
	rotX, z      float64
}

type shipPreset struct {
	objName            string
	parts              []shipModelPart
	hullTarget, mastTarget string
}

// Inline worldmap ship presets verified from content.pak prefabs/props/boat/worldmap/*.prefab.
// Each model gets levelProps kind:0 so WorldMesh.makePrefab@12707 keeps it parented to
// SplineMoverObject instead of reparenting bare "model" nodes into the static QuadTree.
var shipPresets = map[string]shipPreset{
	"merchant": {
		objName: "ship_merchant_worldmap",
		parts: []shipModelPart{
			{name: "ship_merchant_Belerion", source: "assets/outdoor/belerion/boat/worldmap/merchant/ship_merchant_hull.fbx"},
			{name: "ship_pirate_square_mast", source: "assets/outdoor/belerion/boat/worldmap/player/sails_ship/square_sails/ship_player_square_mast.fbx", rotX: -90},
			{name: "ship_merchant_square_sails", source: "assets/outdoor/belerion/boat/worldmap/player/sails_ship/square_sails/ship_merchant_square_sails.fbx"},
		},
		mastTarget: "ship_merchant_square_sails.JNT_Square_ROOT",
	},
	"irhien": {
		objName: "ship_irhien_worldmap",
		parts: []shipModelPart{
			{name: "ship_irhien_Belerion", source: "assets/outdoor/belerion/boat/worldmap/irhien/ship_irhien_hull.fbx", rotX: -90, z: -0.1},
			{name: "ship_irhien_triangular_mast", source: "assets/outdoor/belerion/boat/worldmap/irhien/sails_irhien/triangular_sails/ship_irhien_triangular_mast.fbx", rotX: -90},
			{name: "ship_irhien_triangular_sails", source: "assets/outdoor/belerion/boat/worldmap/irhien/sails_irhien/triangular_sails/ship_irhien_triangular_sails.fbx"},
		},
		hullTarget: "ship_irhien_triangular_sails.JNT_Irhien_ROOT",
		mastTarget: "ship_irhien_triangular_sails.JNT_Irhien_ROOT",
	},
	"pirate": {
		objName: "ship_pirate_worldmap",
		parts: []shipModelPart{
			{name: "ship_pirate_Belerion", source: "assets/outdoor/belerion/boat/worldmap/pirate/ship_pirate_hull.fbx", rotX: -90},
			{name: "ship_pirate_square_mast", source: "assets/outdoor/belerion/boat/worldmap/pirate/sails_pirate/square_sails/ship_pirate_square_mast.fbx", rotX: -90},
			{name: "ship_pirate_square_sails", source: "assets/outdoor/belerion/boat/worldmap/player/sails_ship/square_sails/ship_pirate_square_sails.fbx"},
		},
		hullTarget: "ship_pirate_square_sails.JNT_Square_ROOT",
		mastTarget: "ship_pirate_square_sails.JNT_Square_ROOT",
	},
	"legion": {
		objName: "ship_legion_worldmap",
		parts: []shipModelPart{
			{name: "ship_merchant_Belerion", source: "assets/outdoor/belerion/boat/worldmap/merchant/ship_merchant_hull.fbx"},
			{name: "ship_pirate_square_mast", source: "assets/outdoor/belerion/boat/worldmap/player/sails_ship/square_sails/ship_player_square_mast.fbx", rotX: -90},
			{name: "ship_legion_square_sails", source: "assets/outdoor/belerion/boat/worldmap/player/sails_ship/square_sails/ship_legion_square_sails.fbx"},
		},
		mastTarget: "ship_legion_square_sails.JNT_Square_ROOT",
	},
}

func makeShipNode(src string, extraKids []any) (string, map[string]any, error) {
	if strings.Contains(src, "/") {
		refName := strings.TrimSuffix(path.Base(src), path.Ext(src))
		node := map[string]any{"type": "reference", "name": refName, "source": src}
		if len(extraKids) > 0 {
			node["children"] = extraKids
		}
		return refName, node, nil
	}
	p, ok := shipPresets[src]
	if !ok {
		return "", nil, fmt.Errorf("unknown ship model %q", src)
	}
	kids := make([]any, 0, len(p.parts)+2+len(extraKids))
	for _, m := range p.parts {
		node := map[string]any{
			"type":   "model",
			"name":   m.name,
			"source": m.source,
			"props":  map[string]any{"$cdbtype": "levelProps", "kind": 0},
		}
		if m.rotX != 0 {
			node["rotationX"] = m.rotX
		}
		if m.z != 0 {
			node["z"] = m.z
		}
		kids = append(kids, node)
	}
	if p.hullTarget != "" {
		kids = append(kids, map[string]any{"type": "constraint", "name": "constraint_hull", "object": p.parts[0].name, "target": p.hullTarget})
	}
	if p.mastTarget != "" {
		kids = append(kids, map[string]any{"type": "constraint", "name": "constraint_mast", "object": p.parts[1].name, "target": p.mastTarget})
	}
	kids = append(kids, extraKids...)
	return p.objName, map[string]any{"type": "object", "name": p.objName, "children": kids}, nil
}

// buildShipFX creates a looping hrt.prefab.fx.FX ("type":"fx") node that smoothly sails a ship
// around the closed Catmull-Rom loop through pts (x1,y1,x2,y2,...) at speed world units/sec.
// Used instead of SplineMover because prefab.Spline.moveAlongSpline@7060 clamps t at 1.0 without looping.
func buildShipFX(name, model string, speed, z float64, pts []float64) (string, map[string]any, error) {
	if speed <= 0 {
		return "", nil, fmt.Errorf("ship speed must be > 0, got %g", speed)
	}
	n := len(pts) / 2
	const sub = 8
	m := n * sub
	sx, sy := make([]float64, m+1), make([]float64, m+1)
	catmull := func(p0, p1, p2, p3, u float64) float64 {
		u2, u3 := u*u, u*u*u
		return 0.5 * ((2 * p1) + (-p0+p2)*u + (2*p0-5*p1+4*p2-p3)*u2 + (-p0+3*p1-3*p2+p3)*u3)
	}
	for i := 0; i < n; i++ {
		i0, i1, i2, i3 := (i+n-1)%n, i, (i+1)%n, (i+2)%n
		for s := 0; s < sub; s++ {
			u := float64(s) / float64(sub)
			k := i*sub + s
			sx[k] = catmull(pts[2*i0], pts[2*i1], pts[2*i2], pts[2*i3], u)
			sy[k] = catmull(pts[2*i0+1], pts[2*i1+1], pts[2*i2+1], pts[2*i3+1], u)
		}
	}
	sx[m], sy[m] = sx[0], sy[0]

	cx, cy := 0.0, 0.0
	for k := 0; k < m; k++ {
		cx += sx[k]
		cy += sy[k]
	}
	cx /= float64(m)
	cy /= float64(m)

	ts := make([]float64, m+1)
	maxR := 0.0
	for k := 0; k < m; k++ {
		if r := math.Hypot(sx[k]-cx, sy[k]-cy); r > maxR {
			maxR = r
		}
		ts[k+1] = ts[k] + math.Hypot(sx[k+1]-sx[k], sy[k+1]-sy[k])/speed
	}
	dur := ts[m]
	if dur <= 0 {
		return "", nil, fmt.Errorf("ship %q waypoints have zero perimeter", name)
	}

	rx, ry, rdeg := make([]float64, m+1), make([]float64, m+1), make([]float64, m+1)
	for k := 0; k <= m; k++ {
		rx[k], ry[k] = sx[k]-cx, sy[k]-cy
		prev, next := (k+m-1)%m, (k+1)%m
		deg := math.Atan2(sy[next]-sy[prev], sx[next]-sx[prev]) * 180 / math.Pi
		if k > 0 {
			for deg-rdeg[k-1] > 180 {
				deg -= 360
			}
			for deg-rdeg[k-1] < -180 {
				deg += 360
			}
		}
		rdeg[k] = deg
	}

	makeCurve := func(cname string, vals []float64) map[string]any {
		keys := make([]any, len(ts))
		for k := range ts {
			key := map[string]any{"time": ts[k], "value": vals[k], "mode": 0}
			if k > 0 {
				key["prevHandle"] = map[string]any{"dt": -(ts[k] - ts[k-1]) / 3, "dv": -(vals[k] - vals[k-1]) / 3}
			}
			if k+1 < len(ts) {
				key["nextHandle"] = map[string]any{"dt": (ts[k+1] - ts[k]) / 3, "dv": (vals[k+1] - vals[k]) / 3}
			}
			keys[k] = key
		}
		return map[string]any{"type": "curve", "name": cname, "loop": true, "keys": keys}
	}

	curves := []any{
		makeCurve("position.x", rx),
		makeCurve("position.y", ry),
		makeCurve("rotation.z", rdeg),
	}
	refName, shipNode, err := makeShipNode(model, curves)
	if err != nil {
		return "", nil, err
	}
	fxNode := map[string]any{
		"type":          "fx",
		"name":          name,
		"x":             cx,
		"y":             cy,
		"z":             z,
		"duration":      dur,
		"loop":          true,
		"cullingRadius": maxR + 50,
		"children": []any{
			map[string]any{
				"type":     "object",
				"name":     "FXRoot",
				"children": []any{shipNode},
			},
		},
	}
	return refName, fxNode, nil
}

var onInitOpenRe = regexp.MustCompile(`\bfunction\s+onInit\s*\(\s*\)\s*\{`)

// ApplyWorldSpec applies field/ship/spray-clone/hide-spray commands from specPath to inPrefabPath.
func ApplyWorldSpec(inPrefabPath, specPath, outPrefabPath, datDir string) ([]string, error) {
	raw, err := os.ReadFile(inPrefabPath)
	if err != nil {
		return nil, err
	}
	docAny, err := DecodePrefab(raw)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", inPrefabPath, err)
	}
	root, ok := docAny.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: root prefab is not a JSON object", inPrefabPath)
	}
	children, _ := root["children"].([]any)

	f, err := os.Open(specPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var logLines []string
	var injectStmts []string
	sc := bufio.NewScanner(f)
	for ln := 1; sc.Scan(); ln++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		w := strings.Fields(line)
		if len(w) == 0 {
			continue
		}
		switch w[0] {
		case "field":
			if len(w) != 6 && len(w) != 7 {
				return nil, fmt.Errorf("%s:%d: expected \"field x y z size rotZ [variant]\"", specPath, ln)
			}
			v, err := nums(w[1:6])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			variant := "wheat"
			if len(w) == 7 {
				variant = w[6]
			}
			tex, ok := fieldVariants[variant]
			if !ok {
				return nil, fmt.Errorf("%s:%d: unknown field variant %q", specPath, ln, variant)
			}
			children = append(children, map[string]any{
				"type":       "advancedDecal",
				"name":       "advancedDecal",
				"renderMode": "Terrain",
				"albedoMap":  tex.albedo,
				"normalMap":  tex.normal,
				"pbrMap":     tex.pbr,
				"x":          v[0],
				"y":          v[1],
				"z":          v[2],
				"scaleX":     v[3],
				"scaleY":     v[3],
				"scaleZ":     50.0,
				"rotationZ":  v[4],
			})
			logLines = append(logLines, fmt.Sprintf("line %d: field %s at (%.1f, %.1f, %.1f) size=%.1f rotZ=%.1f", ln, variant, v[0], v[1], v[2], v[3], v[4]))

		case "ship":
			if len(w) < 9 || (len(w)-5)%2 != 0 {
				return nil, fmt.Errorf("%s:%d: expected \"ship name model speed z x1 y1 x2 y2 [...]\"", specPath, ln)
			}
			name := w[1]
			v, err := nums(w[3:])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			speed, z := v[0], v[1]
			pts := v[2:]
			refName, fxNode, err := buildShipFX(name, w[2], speed, z, pts)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			children = append(children, fxNode)
			logLines = append(logLines, fmt.Sprintf("line %d: ship %s (%s) speed=%.2f waypoints=%d duration=%.1fs", ln, name, refName, speed, len(pts)/2, fxNode["duration"].(float64)))

		case "spray-clone":
			if len(w) < 5 {
				return nil, fmt.Errorf("%s:%d: expected \"spray-clone name srcContentDat splitSize model1,model2,... [visExpr]\"", specPath, ln)
			}
			if datDir == "" {
				return nil, fmt.Errorf("%s:%d: spray-clone requires out-dat-dir", specPath, ln)
			}
			name, srcDat := w[1], w[2]
			spNums, err := nums(w[3:4])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			splitSize := spNums[0]
			models := splitCSV(w[4])
			if len(models) == 0 {
				return nil, fmt.Errorf("%s:%d: spray-clone requires at least one model", specPath, ln)
			}
			recs, err := ReadSpray(srcDat)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			cloned := CloneSpray(recs, len(models), nil)
			dstDat := filepath.Join(datDir, name, "content.dat")
			if err := WriteSpray(dstDat, cloned); err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			sources := make([]any, len(models))
			for i, m := range models {
				sources[i] = map[string]any{"path": m, "isRef": false}
			}
			var splitVal any = splitSize
			if splitSize == math.Trunc(splitSize) {
				splitVal = int(splitSize)
			}
			children = append(children, map[string]any{
				"type":          "meshSpray",
				"name":          name,
				"binaryStorage": true,
				"locked":        true,
				"split":         splitVal,
				"sources":       sources,
				"defaultConfig": map[string]any{
					"deleteRadius":   5,
					"density":        1,
					"densityOffset":  0,
					"dontRepeatItem": true,
					"enableBrush":    true,
					"orientTerrain":  0,
					"radius":         0,
					"rotation":       0,
					"rotationOffset": 360,
					"scale":          1,
					"scaleOffset":    0,
					"step":           0,
					"tiltAmount":     0,
					"zOffset":        0,
				},
				"props": map[string]any{
					"$cdbtype": "levelProps",
					"kind":     0,
					"props": map[string]any{
						"dynamic":       true,
						"dynamicObject": true,
					},
				},
				"children": []any{
					map[string]any{
						"type":   "shader",
						"name":   "OffsetShadowBiasShader",
						"source": "shaders/OffsetShadowBiasShader.hx",
						"props": map[string]any{
							"biasOffset":   0.01,
							"mainLightDir": []any{0, 0, -1},
						},
					},
				},
			})
			visExpr := ""
			if len(w) > 5 {
				visExpr = strings.Join(w[5:], " ")
				injectStmts = append(injectStmts, fmt.Sprintf("setObjectVisible(%q, %s);", name, hscriptBool(visExpr)))
			}
			logLines = append(logLines, fmt.Sprintf("line %d: spray-clone %s (%d recs, %d models -> %s)", ln, name, len(cloned), len(models), dstDat))

		case "hide-spray":
			if len(w) < 5 {
				return nil, fmt.Errorf("%s:%d: expected \"hide-spray sprayName splitSize srcContentDat modelStemsCsv [visExpr]\"", specPath, ln)
			}
			sprayName := w[1]
			spNums, err := nums(w[2:3])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			splitSize := spNums[0]
			srcDat := w[3]
			stems := splitCSV(w[4])
			if len(stems) == 0 {
				return nil, fmt.Errorf("%s:%d: hide-spray requires at least one model stem", specPath, ln)
			}
			visExpr := "false"
			if len(w) > 5 {
				visExpr = strings.Join(w[5:], " ")
			}
			recs, err := ReadSpray(srcDat)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", specPath, ln, err)
			}
			batches := SprayBatches(recs, splitSize, sprayName, stems)
			visBool := hscriptBool(visExpr)
			for _, bname := range batches {
				injectStmts = append(injectStmts, fmt.Sprintf("setObjectVisible(%q, %s);", bname, visBool))
			}
			logLines = append(logLines, fmt.Sprintf("line %d: hide-spray %s (%d batches -> %s)", ln, sprayName, len(batches), visBool))

		default:
			return nil, fmt.Errorf("%s:%d: unknown world command %q", specPath, ln, w[0])
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	root["children"] = children
	if len(injectStmts) > 0 {
		if err := injectSettingManagerOnInit(root, injectStmts); err != nil {
			return nil, err
		}
	}
	return logLines, writeJSONFile(outPrefabPath, root)
}

// hscriptBool coerces non-literal expressions to strict Bool because
// setObjectVisible__impl@14569 defaults null (unset globals) to true.
func hscriptBool(expr string) string {
	expr = strings.TrimSpace(expr)
	if expr == "true" || expr == "false" {
		return expr
	}
	return "(" + expr + ") == true"
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func injectSettingManagerOnInit(node any, stmts []string) error {
	sm := findSettingManager(node)
	if sm == nil {
		return fmt.Errorf("SettingManager node with onInit() script not found")
	}
	props := sm["props"].(map[string]any)
	script := props["script"].(string)
	loc := onInitOpenRe.FindStringIndex(script)
	if loc == nil {
		return fmt.Errorf("SettingManager script has no function onInit()")
	}
	var ins strings.Builder
	for _, st := range stmts {
		ins.WriteString("\n\t")
		ins.WriteString(st)
	}
	props["script"] = script[:loc[1]] + ins.String() + script[loc[1]:]
	return nil
}

func findSettingManager(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		if name, _ := x["name"].(string); name == "SettingManager" {
			if props, ok := x["props"].(map[string]any); ok {
				if script, ok := props["script"].(string); ok && onInitOpenRe.MatchString(script) {
					return x
				}
			}
		}
		if ch, ok := x["children"].([]any); ok {
			for _, c := range ch {
				if found := findSettingManager(c); found != nil {
					return found
				}
			}
		}
	case []any:
		for _, c := range x {
			if found := findSettingManager(c); found != nil {
				return found
			}
		}
	}
	return nil
}

func writeJSONFile(outPath string, v any) error {
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(outPath, buf.Bytes(), 0o644)
}
