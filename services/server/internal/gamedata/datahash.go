package gamedata

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// DataFiles are the game data files the server reads, without .json, in the
// order of the version hash. Same order as HASH_FILES in
// packages/game-data/datahash.mjs and DATA_FILES in fixtures.mjs.
var DataFiles = []string{"species", "gear", "zones", "fishing", "progression"}

// hashManifestHeader is the first line of the hash manifest; a change of the
// formula changes it.
const hashManifestHeader = "ufj-game-data/1\n"

// FixtureMarkerFile marks a directory of fixture data (written by
// packages/game-data/make-fixture.mjs and gamedatatest). The server refuses to
// start on marked data unless GAME_DATA_ALLOW_FIXTURE is set.
const FixtureMarkerFile = "fixture.json"

var (
	hashPattern        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fixtureNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// HashFiles returns the version hash of the game data
// (docs/design/phase-7-game-data-version.md section 2): the sha256 of a
// manifest listing the sha256 of each file's raw bytes, in DataFiles order,
//
//	"ufj-game-data/1\n" + for each f: f + ".json " + hex(sha256(raw[f])) + "\n"
//
// as lowercase hex. raw is keyed by name without .json; other keys are
// ignored. A missing file is an error. The bytes are not normalised, so a
// change to a documentation field changes the hash too.
func HashFiles(raw map[string][]byte) (string, error) {
	var manifest bytes.Buffer
	manifest.WriteString(hashManifestHeader)
	for _, name := range DataFiles {
		b, ok := raw[name]
		if !ok {
			return "", fmt.Errorf("game data hash: %s.json is missing", name)
		}
		sum := sha256.Sum256(b)
		fmt.Fprintf(&manifest, "%s.json %s\n", name, hex.EncodeToString(sum[:]))
	}
	sum := sha256.Sum256(manifest.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

// ValidHash reports whether s has the form of a game data hash: 64
// characters of lowercase hex.
func ValidHash(s string) bool {
	return hashPattern.MatchString(s)
}

// ReadFixtureMarker reads dir/fixture.json. It returns nil, nil when the file
// does not exist, and the fixture names when it is well formed: an object
// with exactly the key "fixtures", whose value is a non-empty list of
// kebab-case names. Anything else is an error, so a damaged marker never
// makes fixture data look real.
func ReadFixtureMarker(dir string) ([]string, error) {
	path := filepath.Join(dir, FixtureMarkerFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read game data: %w", err)
	}
	names, err := ParseFixtureMarker(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return names, nil
}

// ParseFixtureMarker parses the content of fixture.json strictly; see
// ReadFixtureMarker.
func ParseFixtureMarker(raw []byte) ([]string, error) {
	// Unmarshal refuses trailing data; keys compare exactly here, unlike
	// struct decoding.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return nil, fmt.Errorf("fixture marker: %w", err)
	}
	value, ok := keys["fixtures"]
	if !ok || len(keys) != 1 {
		return nil, errors.New(`fixture marker: must be an object with exactly the key "fixtures"`)
	}
	var names []string
	if err := json.Unmarshal(value, &names); err != nil {
		return nil, fmt.Errorf("fixture marker: fixtures must be a list of names: %w", err)
	}
	if len(names) == 0 {
		return nil, errors.New("fixture marker: fixtures must not be empty")
	}
	for i, name := range names {
		if !fixtureNamePattern.MatchString(name) {
			return nil, fmt.Errorf("fixture marker: fixtures[%d] %q is not a kebab-case name", i, name)
		}
	}
	return names, nil
}
