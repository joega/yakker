package tool

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// GenerateReleasePin verifies both built archives before selecting a release.
// Publish this pin on main only after the corresponding GitHub assets exist.
func GenerateReleasePin(root, archives, commit string) ([]byte, error) {
	if !commitPattern.MatchString(commit) {
		return nil, errors.New("a full release commit is required")
	}
	var manifest struct{ Version string }
	raw, err := readRegular(filepath.Join(root, "manifest.json"), 16384)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	pin := ReleasePin{SchemaVersion: 1, Tag: "v" + manifest.Version, SourceCommit: commit, Archives: map[string]UpdateArchive{}}
	contents := map[string][]byte{}
	for _, arch := range []string{"amd64", "arm64"} {
		raw, err = readRegular(filepath.Join(archives, archiveName(pin.Tag, arch)), maxUpdateArchive)
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(raw)
		pin.Archives[arch] = UpdateArchive{hex.EncodeToString(hash[:]), int64(len(raw))}
		contents[arch] = raw
	}
	if err = pin.validate(); err != nil {
		return nil, err
	}
	for arch, raw := range contents {
		stage, err := os.MkdirTemp("", "yakker-pin-")
		if err != nil {
			return nil, err
		}
		err = extractUpdate(raw, stage)
		if err == nil {
			err = verifyUpdateBundle(filepath.Join(stage, "yakker"), pin, arch)
		}
		_ = os.RemoveAll(stage)
		if err != nil {
			return nil, err
		}
	}
	raw, err = json.MarshalIndent(pin, "", "  ")
	return append(raw, '\n'), err
}
