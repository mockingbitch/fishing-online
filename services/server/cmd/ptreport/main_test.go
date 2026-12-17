package main

import (
	"context"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/report.golden.md")

// fakeLookup is the database: two of the three logins of the marks exist.
func fakeLookup(t *testing.T) lookupFunc {
	return func(_ context.Context, logins []string) (map[string]string, error) {
		known := map[string]string{
			"tester01": "7e000000-0000-0000-0000-000000000001",
			"tester02": "7e000000-0000-0000-0000-000000000002",
		}
		out := map[string]string{}
		for _, l := range logins {
			if id, ok := known[l]; ok {
				out[l] = id
			}
		}
		if !slices.Contains(logins, "ghost01") {
			t.Errorf("logins asked: %v", logins)
		}
		return out, nil
	}
}

// TestReport: two server files (a restart in the middle of P1's part A,
// the first cut off mid-line), the facilitator's marks, an account nobody
// marked and a login the database does not know, against the expected
// markdown. Regenerate after an intended change of the report with
//
//	go test ./cmd/ptreport -run TestReport -update
func TestReport(t *testing.T) {
	o := defaultOptions()
	o.loc = time.UTC
	got, err := run(context.Background(), "testdata", fakeLookup(t), o)
	if err != nil {
		t.Fatal(err)
	}
	const golden = "testdata/report.golden.md"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gl) || i < len(wl); i++ {
			var a, b string
			if i < len(gl) {
				a = gl[i]
			}
			if i < len(wl) {
				b = wl[i]
			}
			if a != b {
				t.Fatalf("report differs from %s at line %d:\n got  %s\n want %s", golden, i+1, a, b)
			}
		}
	}
	// Players by code only: no account id, no login.
	for _, secret := range []string{"7e000000", "tester01", "tester02", "ghost01"} {
		if strings.Contains(got, secret) {
			t.Errorf("the report prints %q", secret)
		}
	}
}
