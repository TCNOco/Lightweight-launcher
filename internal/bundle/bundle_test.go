package bundle

import (
	"encoding/binary"
	"encoding/json"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestManifestInstallAssets(t *testing.T) {
	root := repoRoot(t)
	manifestPath := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	var manifest struct {
		Name         string `json:"Name"`
		Category     string `json:"Category"`
		CategoryIcon string `json:"CategoryIcon"`
		Icon         string `json:"Icon"`
		Actions      []struct {
			Icon   string `json:"Icon"`
			States []struct {
				Image string `json:"Image"`
			} `json:"States"`
		} `json:"Actions"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	if manifest.Category != manifest.Name {
		t.Fatalf("category = %q, name = %q", manifest.Category, manifest.Name)
	}
	if manifest.CategoryIcon == "" {
		t.Fatal("manifest is missing CategoryIcon")
	}
	if len(manifest.Actions) != 1 || len(manifest.Actions[0].States) != 1 {
		t.Fatalf("unexpected action/state count: %#v", manifest.Actions)
	}

	assertPNGSize(t, root, manifest.Icon, 256, 256)
	assertPNGSize(t, root, manifest.Icon+"@2x", 512, 512)
	assertSVGSize(t, root, manifest.CategoryIcon, 28, 28)
	assertSVGSize(t, root, manifest.CategoryIcon+"@2x", 56, 56)
	assertSVGSize(t, root, manifest.Actions[0].Icon, 20, 20)
	assertSVGSize(t, root, manifest.Actions[0].Icon+"@2x", 40, 40)
	assertPNGSize(t, root, manifest.Actions[0].States[0].Image, 72, 72)
	assertPNGSize(t, root, manifest.Actions[0].States[0].Image+"@2x", 144, 144)
	assertPNGTransparentCorner(t, root, manifest.Actions[0].States[0].Image)
}

func TestWindowsExecutableResourceScriptIncludesMetadata(t *testing.T) {
	root := repoRoot(t)
	manifestPath := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}

	var manifest struct {
		Author      string `json:"Author"`
		Description string `json:"Description"`
		Name        string `json:"Name"`
		Version     string `json:"Version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	rcPath := filepath.Join(root, "cmd", "lightweight-launcher", "lightweight-launcher.rc")
	rcData, err := os.ReadFile(rcPath)
	if err != nil {
		t.Fatalf("read executable resource script: %v", err)
	}
	text := string(rcData)
	for _, want := range []string{
		`1 ICON "lightweight-launcher.ico"`,
		"1 VERSIONINFO",
		`VALUE "Comments", "` + manifest.Description + `\0"`,
		`VALUE "CompanyName", "` + manifest.Author + `\0"`,
		`VALUE "FileDescription", "` + manifest.Description + `\0"`,
		`VALUE "FileVersion", "` + manifest.Version + `\0"`,
		`VALUE "InternalName", "lightweight-launcher\0"`,
		`VALUE "LegalCopyright", "Copyright (c) 2026 ` + manifest.Author + `\0"`,
		`VALUE "OriginalFilename", "lightweight-launcher.exe\0"`,
		`VALUE "ProductName", "` + manifest.Name + `\0"`,
		`VALUE "ProductVersion", "` + manifest.Version + `\0"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("%s missing %q", rcPath, want)
		}
	}
}

func TestLauncherIcoUsesDIBBackedEntries(t *testing.T) {
	root := repoRoot(t)
	icoPath := filepath.Join(root, "cmd", "lightweight-launcher", "lightweight-launcher.ico")
	data, err := os.ReadFile(icoPath)
	if err != nil {
		t.Fatalf("read executable icon: %v", err)
	}
	if len(data) < 6 {
		t.Fatalf("%s is too small to be an ico file", icoPath)
	}
	if binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		t.Fatalf("%s has an invalid ico header", icoPath)
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count == 0 {
		t.Fatalf("%s has no icon entries", icoPath)
	}

	for i := 0; i < count; i++ {
		entryOffset := 6 + (i * 16)
		if entryOffset+16 > len(data) {
			t.Fatalf("%s icon entry %d is truncated", icoPath, i)
		}
		size := int(binary.LittleEndian.Uint32(data[entryOffset+8 : entryOffset+12]))
		imageOffset := int(binary.LittleEndian.Uint32(data[entryOffset+12 : entryOffset+16]))
		if imageOffset+size > len(data) {
			t.Fatalf("%s icon entry %d points outside the file", icoPath, i)
		}
		entry := data[imageOffset : imageOffset+size]
		if len(entry) >= 8 && string(entry[:8]) == "\x89PNG\r\n\x1a\n" {
			t.Fatalf("%s icon entry %d is PNG-backed; use DIB for Windows process icon compatibility", icoPath, i)
		}
		if len(entry) < 4 || binary.LittleEndian.Uint32(entry[:4]) != 40 {
			t.Fatalf("%s icon entry %d does not start with a BITMAPINFOHEADER", icoPath, i)
		}
	}
}

func assertPNGSize(t *testing.T, root, manifestPath string, wantWidth, wantHeight int) {
	t.Helper()
	path := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", manifestPath+".png")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if config.Width != wantWidth || config.Height != wantHeight {
		t.Fatalf("%s size = %dx%d, want %dx%d", path, config.Width, config.Height, wantWidth, wantHeight)
	}
}

func assertPNGTransparentCorner(t *testing.T, root, manifestPath string) {
	t.Helper()
	path := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", manifestPath+".png")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	_, _, _, alpha := img.At(0, 0).RGBA()
	if alpha != 0 {
		t.Fatalf("%s corner alpha = %d, want 0", path, alpha)
	}
}

func assertSVGSize(t *testing.T, root, manifestPath string, wantWidth, wantHeight int) {
	t.Helper()
	path := filepath.Join(root, "co.tcno.streamdeck.lightweightlauncher.sdPlugin", manifestPath+".svg")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	text := string(data)
	if strings.Contains(text, "<rect") {
		t.Fatalf("%s should not contain a background rectangle", path)
	}
	if strings.Contains(text, "<text") {
		t.Fatalf("%s should use path geometry instead of SVG text", path)
	}
	if !strings.Contains(text, "<path") {
		t.Fatalf("%s should contain a path for the LL mark", path)
	}
	assertSVGLogoGeometry(t, path, text)
	width, ok := svgAttributeInt(text, "width")
	if !ok {
		t.Fatalf("%s missing width", path)
	}
	height, ok := svgAttributeInt(text, "height")
	if !ok {
		t.Fatalf("%s missing height", path)
	}
	if width != wantWidth || height != wantHeight {
		t.Fatalf("%s size = %dx%d, want %dx%d", path, width, height, wantWidth, wantHeight)
	}
}

func assertSVGLogoGeometry(t *testing.T, path, text string) {
	t.Helper()
	if !strings.Contains(text, `r="34"`) {
		t.Fatalf("%s should use the same circle radius as the generated PNG mark", path)
	}
	if strings.Contains(text, "M30 28") {
		t.Fatalf("%s still contains the old oversized LL path", path)
	}
	pathData, ok := svgPathData(text)
	if !ok {
		t.Fatalf("%s missing LL path data", path)
	}
	values := svgPathNumbers(pathData)
	if len(values) < 4 || len(values)%2 != 0 {
		t.Fatalf("%s has invalid LL path coordinates: %q", path, pathData)
	}

	minX, maxX := values[0], values[0]
	minY, maxY := values[1], values[1]
	for i := 0; i < len(values); i += 2 {
		x, y := values[i], values[i+1]
		minX = math.Min(minX, x)
		maxX = math.Max(maxX, x)
		minY = math.Min(minY, y)
		maxY = math.Max(maxY, y)
	}
	centerX := (minX + maxX) / 2
	centerY := (minY + maxY) / 2
	if math.Abs(centerX-50) > 1.5 || math.Abs(centerY-50) > 1.5 {
		t.Fatalf("%s LL path center = %.2f,%.2f, want near 50,50", path, centerX, centerY)
	}
	if width := maxX - minX; width < 30 || width > 36 {
		t.Fatalf("%s LL path width = %.2f, want PNG-like glyph width", path, width)
	}
	if height := maxY - minY; height < 22 || height > 26 {
		t.Fatalf("%s LL path height = %.2f, want PNG-like glyph height", path, height)
	}
}

func svgPathData(text string) (string, bool) {
	pathStart := strings.Index(text, "<path")
	if pathStart < 0 {
		return "", false
	}
	attrStart := strings.Index(text[pathStart:], `d="`)
	if attrStart < 0 {
		return "", false
	}
	attrStart = pathStart + attrStart + len(`d="`)
	attrEnd := strings.Index(text[attrStart:], `"`)
	if attrEnd < 0 {
		return "", false
	}
	return text[attrStart : attrStart+attrEnd], true
}

func svgPathNumbers(pathData string) []float64 {
	fields := strings.FieldsFunc(pathData, func(r rune) bool {
		return (r < '0' || r > '9') && r != '.' && r != '-'
	})
	values := make([]float64, 0, len(fields))
	for _, field := range fields {
		if field == "" || field == "-" || field == "." {
			continue
		}
		value, err := strconv.ParseFloat(field, 64)
		if err != nil {
			continue
		}
		values = append(values, value)
	}
	return values
}

func svgAttributeInt(text, name string) (int, bool) {
	prefix := name + `="`
	start := strings.Index(text, prefix)
	if start < 0 {
		return 0, false
	}
	start += len(prefix)
	end := strings.Index(text[start:], `"`)
	if end < 0 {
		return 0, false
	}
	value, err := strconv.Atoi(text[start : start+end])
	if err != nil {
		return 0, false
	}
	return value, true
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}
