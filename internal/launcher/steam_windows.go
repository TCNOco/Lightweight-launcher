//go:build windows

package launcher

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const steamDiscoveryTimeout = 5 * time.Second

var steamRootLocator = locateSteamRoot

func ListSteamAppCandidates() []AppEntry {
	return collectSteamAppCandidates(0, nil)
}

func StreamSteamAppCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	return collectSteamAppCandidates(batchSize, emit)
}

func collectSteamAppCandidates(batchSize int, emit func([]AppEntry)) []AppEntry {
	root := normalizePath(steamRootLocator())
	if root == "" {
		return nil
	}

	entries := steamEntriesFromRoot(root)
	sortAppEntries(entries)
	emitAppEntryBatches(entries, batchSize, emit)
	return entries
}

func steamEntriesFromRoot(root string) []AppEntry {
	libraries := steamLibraryRoots(root)
	if len(libraries) == 0 {
		return nil
	}

	entries := make([]AppEntry, 0)
	seen := make(map[string]struct{})
	for _, library := range libraries {
		manifests, err := os.ReadDir(filepath.Join(library, "steamapps"))
		if err != nil {
			continue
		}
		for _, manifest := range manifests {
			if manifest.IsDir() || !strings.HasPrefix(strings.ToLower(manifest.Name()), "appmanifest_") || !strings.HasSuffix(strings.ToLower(manifest.Name()), ".acf") {
				continue
			}
			app, ok := steamEntryFromManifest(root, library, filepath.Join(library, "steamapps", manifest.Name()))
			if !ok {
				continue
			}
			key := appIdentityKey(app)
			if key == "" {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			entries = append(entries, app)
		}
	}
	return entries
}

func steamLibraryRoots(root string) []string {
	root = normalizePath(root)
	if root == "" {
		return nil
	}

	roots := []string{}
	add := func(path string) {
		path = normalizePath(path)
		if path == "" {
			return
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return
		}
		if !slices.ContainsFunc(roots, func(existing string) bool { return samePath(existing, path) }) {
			roots = append(roots, path)
		}
	}

	add(root)
	data, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return roots
	}
	for _, path := range parseSteamLibraryFolders(data) {
		add(path)
	}
	return roots
}

func steamEntryFromManifest(steamRoot, libraryRoot, manifestPath string) (AppEntry, bool) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return AppEntry{}, false
	}

	fields := parseSteamKeyValue(data)
	if !isInstalledSteamManifest(fields) {
		return AppEntry{}, false
	}

	appID := normalizeSteamAppID(steamManifestField(fields, "appid"))
	name := strings.TrimSpace(steamManifestField(fields, "name"))
	installDirName := strings.TrimSpace(steamManifestField(fields, "installdir"))
	if appID == "" || name == "" || installDirName == "" || shouldSkipSteamApp(name, installDirName) {
		return AppEntry{}, false
	}

	installDir := normalizePath(filepath.Join(libraryRoot, "steamapps", "common", installDirName))
	if installDir == "" {
		return AppEntry{}, false
	}

	entry := AppEntry{
		Name:       name,
		Kind:       LaunchKindSteam,
		ID:         appID,
		Path:       SteamLaunchURI(appID),
		InstallDir: installDir,
		StartIn:    installDir,
		IconType:   IconTypeImage,
		Source:     "Steam",
	}
	if iconPath := steamIconPath(steamRoot, appID); iconPath != "" {
		entry.IconSource = iconPath
	}
	return entry, true
}

func parseSteamLibraryFolders(data []byte) []string {
	fields := parseSteamKeyValue(data)
	roots := make([]string, 0)
	for key, value := range fields {
		if value == "" {
			continue
		}
		if strings.HasPrefix(key, "libraryfolders/") && strings.HasSuffix(key, "/path") {
			roots = append(roots, value)
			continue
		}
		if strings.HasPrefix(key, "libraryfolders/") {
			parts := strings.Split(key, "/")
			if len(parts) == 2 && isSteamNumericKey(parts[1]) {
				roots = append(roots, value)
			}
		}
	}
	return roots
}

func steamManifestField(fields map[string]string, key string) string {
	if value := strings.TrimSpace(fields[key]); value != "" {
		return value
	}
	return strings.TrimSpace(fields["AppState/"+key])
}

func parseSteamKeyValue(data []byte) map[string]string {
	type frame struct {
		key string
	}

	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	frames := make([]frame, 0)
	pendingKey := ""
	out := make(map[string]string)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if line == "{" {
			if pendingKey != "" {
				frames = append(frames, frame{key: pendingKey})
				pendingKey = ""
			}
			continue
		}
		if line == "}" {
			if len(frames) > 0 {
				frames = frames[:len(frames)-1]
			}
			pendingKey = ""
			continue
		}

		parts := steamQuotedParts(line)
		if len(parts) == 0 {
			continue
		}
		if len(parts) == 1 {
			pendingKey = parts[0]
			continue
		}

		keyParts := make([]string, 0, len(frames)+1)
		for _, frame := range frames {
			if frame.key != "" {
				keyParts = append(keyParts, frame.key)
			}
		}
		keyParts = append(keyParts, parts[0])
		out[strings.Join(keyParts, "/")] = parts[1]
		pendingKey = ""
	}

	return out
}

func steamQuotedParts(line string) []string {
	parts := make([]string, 0, 2)
	for {
		start := strings.IndexByte(line, '"')
		if start < 0 {
			return parts
		}
		line = line[start+1:]

		end := -1
		escaped := false
		for i := 0; i < len(line); i++ {
			if line[i] == '\\' && !escaped {
				escaped = true
				continue
			}
			if line[i] == '"' && !escaped {
				end = i
				break
			}
			escaped = false
		}
		if end < 0 {
			return parts
		}

		value := strings.ReplaceAll(line[:end], `\\`, `\`)
		parts = append(parts, value)
		line = line[end+1:]
	}
}

func isSteamNumericKey(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func steamIconPath(root, appID string) string {
	root = normalizePath(root)
	if root == "" || appID == "" {
		return ""
	}

	candidates := []string{
		filepath.Join(root, "appcache", "librarycache", appID, "library_600x900.jpg"),
		filepath.Join(root, "appcache", "librarycache", appID, "library_600x900.png"),
		filepath.Join(root, "appcache", "librarycache", appID, "header.jpg"),
		filepath.Join(root, "appcache", "librarycache", appID, "header.png"),
		filepath.Join(root, "appcache", "librarycache", appID+"_library_600x900.jpg"),
		filepath.Join(root, "appcache", "librarycache", appID+"_library_600x900.png"),
		filepath.Join(root, "appcache", "librarycache", appID+"_header.jpg"),
		filepath.Join(root, "appcache", "librarycache", appID+"_header.png"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return filepath.Clean(candidate)
		}
	}
	return ""
}

func locateSteamRoot() string {
	ctx, cancel := context.WithTimeout(context.Background(), steamDiscoveryTimeout)
	defer cancel()

	for _, spec := range []struct {
		key  string
		name string
	}{
		{key: `HKCU\Software\Valve\Steam`, name: "SteamPath"},
		{key: `HKCU\Software\Valve\Steam`, name: "SteamExe"},
		{key: `HKLM\SOFTWARE\WOW6432Node\Valve\Steam`, name: "InstallPath"},
		{key: `HKLM\SOFTWARE\Valve\Steam`, name: "InstallPath"},
	} {
		value, err := registryStringValue(ctx, spec.key, spec.name)
		if err != nil {
			continue
		}
		if strings.EqualFold(filepath.Ext(value), ".exe") {
			value = filepath.Dir(value)
		}
		if info, err := os.Stat(value); err == nil && info.IsDir() {
			return filepath.Clean(value)
		}
	}
	return ""
}

func registryStringValue(ctx context.Context, key, name string) (string, error) {
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$path = Get-ItemPropertyValue -Path 'Registry::%s' -Name '%s'
[PSCustomObject]@{ Value = [string]$path } | ConvertTo-Json -Compress
`, strings.ReplaceAll(key, `'`, `''`), strings.ReplaceAll(name, `'`, `''`))

	out, err := powershellOutput(ctx, script)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}

	var payload struct {
		Value string `json:"Value"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return "", fmt.Errorf("parse registry value: %w", err)
	}
	return strings.TrimSpace(payload.Value), nil
}
