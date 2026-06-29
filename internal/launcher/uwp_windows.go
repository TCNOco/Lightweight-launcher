//go:build windows

package launcher

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const uwpAppsFolderPrefix = `shell:AppsFolder\`

type uwpStartApp struct {
	Name  string `json:"Name"`
	AppID string `json:"AppID"`
}

type uwpPackage struct {
	Name              string `json:"Name"`
	PackageFamilyName string `json:"PackageFamilyName"`
	InstallLocation   string `json:"InstallLocation"`
}

type uwpDiscoveryResult struct {
	StartApps []uwpStartApp `json:"StartApps"`
	Packages  []uwpPackage  `json:"Packages"`
}

type uwpManifestApplication struct {
	ID    string
	Logos []string
}

func ListUWPCandidates() []AppEntry {
	return collectUWPCandidates(0, nil)
}

func StreamUWPCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	return collectUWPCandidates(batchSize, emit)
}

func collectUWPCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	entries, err := discoverUWPApps()
	if err != nil {
		return nil
	}
	sortAppEntries(entries)
	emitAppEntryBatches(entries, batchSize, emit)
	return entries
}

func discoverUWPApps() ([]AppEntry, error) {
	result, err := queryUWPDiscovery()
	if err != nil {
		return nil, err
	}
	return buildUWPEntries(result.StartApps, result.Packages), nil
}

func queryUWPDiscovery() (uwpDiscoveryResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	script := `
$ErrorActionPreference = 'Stop'
$startApps = @(Get-StartApps | Where-Object { $_.AppID -and $_.AppID.Contains('!') } | Select-Object Name, AppID)
$packages = @(Get-AppxPackage | Where-Object { $_.PackageFamilyName -and $_.InstallLocation } | Select-Object Name, PackageFamilyName, InstallLocation)
[PSCustomObject]@{
  StartApps = $startApps
  Packages = $packages
} | ConvertTo-Json -Compress -Depth 6
`

	out, err := powershellOutput(ctx, script)
	if ctx.Err() != nil {
		return uwpDiscoveryResult{}, ctx.Err()
	}
	if err != nil {
		return uwpDiscoveryResult{}, fmt.Errorf("discover UWP apps: %w: %s", err, trimOutput(out))
	}
	if len(out) == 0 {
		return uwpDiscoveryResult{}, nil
	}

	var result uwpDiscoveryResult
	if err := json.Unmarshal(out, &result); err != nil {
		return uwpDiscoveryResult{}, fmt.Errorf("parse UWP discovery: %w", err)
	}
	return result, nil
}

func buildUWPEntries(startApps []uwpStartApp, packages []uwpPackage) []AppEntry {
	packagesByFamily := make(map[string]uwpPackage, len(packages))
	for _, pkg := range packages {
		family := strings.TrimSpace(pkg.PackageFamilyName)
		if family == "" {
			continue
		}
		pkg.InstallLocation = normalizePath(pkg.InstallLocation)
		packagesByFamily[strings.ToLower(family)] = pkg
	}

	entries := make([]AppEntry, 0, len(startApps))
	seen := make(map[string]struct{}, len(startApps))
	for _, app := range startApps {
		aumid := strings.TrimSpace(app.AppID)
		if aumid == "" || !strings.Contains(aumid, "!") {
			continue
		}
		key := strings.ToLower(aumid)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		path := uwpShellPath(aumid)
		entry := AppEntry{
			Name:       firstNonEmpty(strings.TrimSpace(app.Name), uwpApplicationIDFromAUMID(aumid), aumid),
			Kind:       LaunchKindUWP,
			ID:         aumid,
			Path:       path,
			TargetPath: path,
			Source:     "UWP",
		}

		if family := uwpPackageFamilyFromAppID(aumid); family != "" {
			if pkg, ok := packagesByFamily[strings.ToLower(family)]; ok {
				entry.InstallDir = pkg.InstallLocation
				if logoPath := resolveAppxLogoPath(pkg.InstallLocation, uwpApplicationIDFromAUMID(aumid)); logoPath != "" {
					entry.IconSource = logoPath
					entry.IconType = IconTypeImage
				}
			}
		}

		entries = append(entries, entry)
	}
	return entries
}

func uwpShellPath(appID string) string {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return ""
	}
	return uwpAppsFolderPrefix + appID
}

func isUWPShellPath(path string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(path)), strings.ToLower(uwpAppsFolderPrefix))
}

func uwpAppIDFromShellPath(path string) string {
	if !isUWPShellPath(path) {
		return ""
	}
	return strings.TrimSpace(path[len(uwpAppsFolderPrefix):])
}

func uwpPackageFamilyFromAppID(appID string) string {
	appID = strings.TrimSpace(appID)
	prefix, _, ok := strings.Cut(appID, "!")
	if !ok {
		return ""
	}
	return prefix
}

func uwpApplicationIDFromAUMID(appID string) string {
	appID = strings.TrimSpace(appID)
	_, suffix, ok := strings.Cut(appID, "!")
	if !ok {
		return ""
	}
	return suffix
}

func resolveAppxLogoPath(installDir, applicationID string) string {
	manifestPath := filepath.Join(installDir, "AppxManifest.xml")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return ""
	}

	logos, err := parseAppxManifestLogos(data, applicationID)
	if err != nil {
		return ""
	}
	for _, logo := range logos {
		if path := resolveManifestAssetPath(installDir, logo); path != "" {
			return path
		}
	}
	return ""
}

func parseAppxManifestLogos(data []byte, applicationID string) ([]string, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(data)))

	var (
		inProperties    bool
		inLogo          bool
		currentApp      *uwpManifestApplication
		applications    []uwpManifestApplication
		propertiesLogos []string
	)

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "Application":
				currentApp = &uwpManifestApplication{ID: xmlAttr(value.Attr, "Id")}
			case "VisualElements", "DefaultTile", "SplashScreen":
				if currentApp == nil {
					continue
				}
				for _, attrName := range []string{"Square44x44Logo", "Square30x30Logo", "Square71x71Logo", "Square150x150Logo", "Square310x310Logo", "Wide310x150Logo", "Logo", "Image"} {
					if asset := xmlAttr(value.Attr, attrName); asset != "" {
						currentApp.Logos = append(currentApp.Logos, asset)
					}
				}
			case "Properties":
				inProperties = true
			case "Logo":
				if inProperties {
					inLogo = true
				}
			}
		case xml.EndElement:
			switch value.Name.Local {
			case "Application":
				if currentApp != nil {
					applications = append(applications, *currentApp)
					currentApp = nil
				}
			case "Properties":
				inProperties = false
			case "Logo":
				inLogo = false
			}
		case xml.CharData:
			if inLogo {
				if asset := strings.TrimSpace(string(value)); asset != "" {
					propertiesLogos = append(propertiesLogos, asset)
				}
			}
		}
	}

	if applicationID != "" {
		for _, app := range applications {
			if strings.EqualFold(strings.TrimSpace(app.ID), strings.TrimSpace(applicationID)) {
				return uniqueStrings(append(app.Logos, propertiesLogos...)), nil
			}
		}
	}

	logos := append([]string(nil), propertiesLogos...)
	for _, app := range applications {
		logos = append(logos, app.Logos...)
	}
	return uniqueStrings(logos), nil
}

func xmlAttr(attrs []xml.Attr, name string) string {
	for _, attr := range attrs {
		if attr.Name.Local == name {
			return strings.TrimSpace(attr.Value)
		}
	}
	return ""
}

func resolveManifestAssetPath(installDir, asset string) string {
	asset = strings.TrimSpace(strings.ReplaceAll(asset, "/", `\`))
	if asset == "" {
		return ""
	}

	basePath := filepath.Join(installDir, asset)
	candidates := manifestAssetCandidates(basePath)
	sort.SliceStable(candidates, func(i, j int) bool {
		return manifestAssetScore(filepath.Base(candidates[i])) < manifestAssetScore(filepath.Base(candidates[j]))
	})
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return normalizePath(candidate)
		}
	}
	return ""
}

func manifestAssetCandidates(basePath string) []string {
	candidates := []string{basePath}
	dir := filepath.Dir(basePath)
	ext := filepath.Ext(basePath)
	baseName := strings.TrimSuffix(filepath.Base(basePath), ext)
	if ext == "" {
		return uniqueStrings(candidates)
	}

	matches, err := filepath.Glob(filepath.Join(dir, baseName+".*"+ext))
	if err == nil {
		candidates = append(candidates, matches...)
	}
	return uniqueStrings(candidates)
}

func manifestAssetScore(name string) int {
	score := 100
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "targetsize-32"):
		score = 0
	case strings.Contains(lower, "targetsize-44"):
		score = 5
	case !strings.Contains(lower, "scale-") && !strings.Contains(lower, "targetsize-"):
		score = 10
	case strings.Contains(lower, "scale-100"):
		score = 20
	case strings.Contains(lower, "scale-125"):
		score = 25
	case strings.Contains(lower, "scale-150"):
		score = 30
	case strings.Contains(lower, "scale-200"):
		score = 35
	case strings.Contains(lower, "scale-400"):
		score = 40
	}
	if strings.Contains(lower, "contrast-") {
		score += 50
	}
	if strings.Contains(lower, "language-") {
		score += 25
	}
	if strings.Contains(lower, "theme-") {
		score += 25
	}
	return score
}
