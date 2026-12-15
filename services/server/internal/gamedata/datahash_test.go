package gamedata

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const hashVectorsFile = "../../../../packages/game-data/testdata/datahash-vectors.json"

// TestHashVectors runs the shared cases of packages/game-data/datahash.mjs:
// the same file, the same hex on both sides.
func TestHashVectors(t *testing.T) {
	raw, err := os.ReadFile(hashVectorsFile)
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		ManifestHeader string   `json:"manifestHeader"`
		Files          []string `json:"files"`
		Cases          []struct {
			Name  string            `json:"name"`
			Files map[string]string `json:"files"`
			Want  string            `json:"want"`
			Error bool              `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if vectors.ManifestHeader != hashManifestHeader {
		t.Errorf("manifest header %q, vectors have %q", hashManifestHeader, vectors.ManifestHeader)
	}
	if strings.Join(vectors.Files, ",") != strings.Join(DataFiles, ",") {
		t.Errorf("DataFiles %v, vectors have %v", DataFiles, vectors.Files)
	}
	if len(vectors.Cases) < 5 {
		t.Fatalf("only %d cases", len(vectors.Cases))
	}
	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			files := map[string][]byte{}
			for name, b64 := range c.Files {
				b, err := base64.StdEncoding.DecodeString(b64)
				if err != nil {
					t.Fatal(err)
				}
				files[name] = b
			}
			got, err := HashFiles(files)
			if c.Error {
				if err == nil {
					t.Fatalf("hash %s, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.Want {
				t.Errorf("hash %s, want %s", got, c.Want)
			}
		})
	}
}

// copyRealData copies the five real data files into a new directory.
func copyRealData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range DataFiles {
		raw, err := os.ReadFile(filepath.Join(realDataDir, f+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hashOfDir(t *testing.T, dir string) string {
	t.Helper()
	files := map[string][]byte{}
	for _, f := range DataFiles {
		raw, err := os.ReadFile(filepath.Join(dir, f+".json"))
		if err != nil {
			t.Fatal(err)
		}
		files[f] = raw
	}
	h, err := HashFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLoadHashesTheBytesItParsed(t *testing.T) {
	dir := copyRealData(t)
	data, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidHash(data.Hash) {
		t.Fatalf("hash %q is not 64 lowercase hex characters", data.Hash)
	}
	if want := hashOfDir(t, dir); data.Hash != want {
		t.Errorf("Load hash %s, hash of the files %s", data.Hash, want)
	}
	if data.Fixtures != nil {
		t.Errorf("fixtures %v on the real data, want nil", data.Fixtures)
	}
	real, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	if real.Hash != data.Hash {
		t.Errorf("same bytes, hashes %s and %s", real.Hash, data.Hash)
	}

	// A change that parses the same (one more trailing space) is a new hash.
	path := filepath.Join(dir, "progression.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, ' '), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Hash == data.Hash {
		t.Error("a byte more in progression.json left the hash as it was")
	}
}

// TestHashAgreesWithNode hashes the real data with the JavaScript function
// the client build uses. Skipped without node.
func TestHashAgreesWithNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	module, err := filepath.Abs("../../../../packages/game-data/datahash.mjs")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	script := `const { hashDataDir } = await import(process.argv[1]); console.log(hashDataDir(process.argv[2]));`
	out, err := exec.Command(node, "--input-type=module", "-e", script, "file://"+filepath.ToSlash(module), dir).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != data.Hash {
		t.Errorf("node hash %s, Go hash %s", got, data.Hash)
	}
}

func TestFixtureMarker(t *testing.T) {
	good := []struct {
		raw  string
		want string
	}{
		{`{"fixtures":["snakehead-lake","ten-minute-day"]}`, "snakehead-lake,ten-minute-day"},
		{"{\n  \"fixtures\": [\"short-day\"]\n}\n", "short-day"},
	}
	for _, c := range good {
		got, err := ParseFixtureMarker([]byte(c.raw))
		if err != nil {
			t.Errorf("%s: %v", c.raw, err)
			continue
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%s: %v, want %s", c.raw, got, c.want)
		}
	}
	bad := []string{
		``,
		`[]`,
		`null`,
		`{}`,
		`{"fixtures":[]}`,
		`{"fixtures":null}`,
		`{"fixtures":"short-day"}`,
		`{"fixtures":[1]}`,
		`{"fixtures":["Short-Day"]}`,
		`{"fixtures":[""]}`,
		`{"fixtures":["short day"]}`,
		`{"Fixtures":["short-day"]}`,
		`{"fixtures":["short-day"],"note":"x"}`,
		`{"fixtures":["short-day"]} {}`,
	}
	for _, raw := range bad {
		if got, err := ParseFixtureMarker([]byte(raw)); err == nil {
			t.Errorf("%q parsed as %v, want an error", raw, got)
		}
	}
}

func TestLoadReadsTheFixtureMarker(t *testing.T) {
	dir := copyRealData(t)
	marker := filepath.Join(dir, FixtureMarkerFile)
	if err := os.WriteFile(marker, []byte(`{"fixtures":["short-day"]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(data.Fixtures, ",") != "short-day" {
		t.Errorf("fixtures %v, want [short-day]", data.Fixtures)
	}
	// The marker is not part of the hash.
	if want := hashOfDir(t, dir); data.Hash != want {
		t.Errorf("hash %s with a marker, %s without", data.Hash, want)
	}

	if err := os.WriteFile(marker, []byte(`{"fixtures":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "fixture.json") {
		t.Errorf("Load with an empty marker: %v, want an error naming fixture.json", err)
	}
}
