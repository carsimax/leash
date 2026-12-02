package filemerge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// legacyThemeDigests are the SHA-256 digests of the theme files the retired
// theme component wrote; only files matching them are deleted.
var legacyThemeDigests = map[string]string{
	"gentleman.json":      "d4053c31da27ea340a48dde843b9ad8914acea557b13ff375ecbd8fc09c1f5fc",
	"gentleman-cute.json": "88b8ed78227fa1541a3cd48b121116a08bee4a5e5bbe78d321b65846d57de0e9",
}

// RemoveLegacyClaudeTheme removes the leftovers of the retired theme
// components: the exact `"theme": "gentleman"` settings member and the
// managed theme files under themesDir. Anything else (other theme values,
// edited theme files, commented members) is kept. It returns the files it
// changed.
func RemoveLegacyClaudeTheme(settingsPath, themesDir string) ([]string, error) {
	var changed []string
	if raw, err := os.ReadFile(settingsPath); err == nil {
		bom, body := splitJSONBOM(raw)
		// Decoding failures leave the file alone: unparsable settings are the user's.
		if root, err := unmarshalJSONObject(raw); err == nil && root["theme"] == "gentleman" {
			if updated, ok := removeJSONCMember(string(body), "theme"); ok {
				mode := ExistingFileMode(settingsPath, 0o644)
				if _, err := WriteFileAtomic(settingsPath, append(bytes.Clone(bom), updated...), mode); err != nil {
					return changed, err
				}
				changed = append(changed, settingsPath)
			}
		}
	} else if !os.IsNotExist(err) {
		return changed, err
	}

	for _, name := range []string{"gentleman.json", "gentleman-cute.json"} {
		path := filepath.Join(themesDir, name)
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return changed, err
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != legacyThemeDigests[name] {
			continue
		}
		if err := os.Remove(path); err != nil {
			return changed, err
		}
		changed = append(changed, path)
	}
	// Drop the themes directory only if removing the files emptied it.
	if len(changed) > 0 {
		_ = os.Remove(themesDir)
	}
	return changed, nil
}
