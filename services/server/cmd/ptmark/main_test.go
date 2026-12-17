package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/playtest"
)

func TestMarker(t *testing.T) {
	var out, echo bytes.Buffer
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	m := &marker{
		out: &out, echo: &echo,
		now: func() time.Time { now = now.Add(time.Second); return now },
		species: func() ([]string, error) {
			return []string{"tilapia", "common_carp", "crucian", "grass_carp", "snakehead"}, nil
		},
	}
	in := strings.Join([]string{
		"g tilapia",           // no current player: refused
		"p P1 tester01 A K1",  // P1 current
		"g ti",                // prefix
		"G c",                 // ambiguous: refused
		"G gr",                // grass_carp
		"G gr #3",             // grass_carp, cast 3
		"G gr 3",              // cast without #: refused
		"G gr B1-C#2",         // grass_carp, cast 2 of part B1-C
		"G gr B1 C#2",         // part name with a space: refused
		"G gr #0",             // no cast 0: refused
		"@N9 f",               // N9 has no part: refused
		"g ?",                 // does not know
		"g pike",              // unknown: refused
		"@P2 p P2 tester02 C", // P2 starts, P1 stays current
		"@P2 f",
		"f",
		"o  không thấy gì ",
		"x",
		"e",
	}, "\n")
	if err := m.run(strings.NewReader(in)); err != nil {
		t.Fatal(err)
	}
	var got []playtest.Mark
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var mk playtest.Mark
		if err := json.Unmarshal([]byte(line), &mk); err != nil {
			t.Fatal(err)
		}
		got = append(got, mk)
	}
	want := []string{"P1 part tester01 A K1", "P1 guess_signal tilapia", "P1 guess_fight grass_carp", "P1 guess_fight grass_carp", "P1 guess_fight B1-C grass_carp", "P1 guess_signal ?",
		"P2 part tester02 C", "P2 fish_said", "P1 fish_said", "P1 remark không thấy gì", "P1 end"}
	if len(got) != len(want) {
		t.Fatalf("%d marks, want %d:\n%s\necho:\n%s", len(got), len(want), out.String(), echo.String())
	}
	for i, mk := range got {
		s := strings.Join(strings.Fields(strings.Join([]string{mk.Who, mk.Kind, mk.Login, mk.Part, mk.Config, mk.Species, mk.Text}, " ")), " ")
		if s != want[i] || mk.Ev != "mark" || mk.TMs == 0 {
			t.Errorf("mark %d: %q (%+v), want %q", i, s, mk, want[i])
		}
	}
	if got[2].Cast != 0 || got[3].Cast != 3 || got[3].Part != "" || got[4].Cast != 2 || got[4].Part != "B1-C" {
		t.Errorf("cast refs %d %q, %d %q, %d %q; want 0, 3, B1-C#2", got[2].Cast, got[2].Part, got[3].Cast, got[3].Part, got[4].Cast, got[4].Part)
	}
	if strings.Count(echo.String(), "the cast is its number in the part") != 3 || !strings.Contains(echo.String(), "(cast #2 of part B1-C)") ||
		!strings.Contains(echo.String(), "(cast #3 of the part running now)") {
		t.Errorf("echo:\n%s", echo.String())
	}
	for _, refusal := range []string{"no current player", "type more letters", "no species \"pike\"", "unknown command \"x\"",
		"N9 has no part yet"} {
		if !strings.Contains(echo.String(), refusal) {
			t.Errorf("echo lacks %q:\n%s", refusal, echo.String())
		}
	}
	if !strings.Contains(echo.String(), "  P1  part A starts (account tester01), config K1") {
		t.Errorf("echo:\n%s", echo.String())
	}
}

func TestMarkerWithoutServerFile(t *testing.T) {
	var out, echo bytes.Buffer
	m := &marker{out: &out, echo: &echo, now: time.Now, who: "P1", known: map[string]bool{"P1": true},
		species: func() ([]string, error) { return nil, errors.New("no server file") }}
	if err := m.run(strings.NewReader("g tilapia\ng ?\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(echo.String(), "no server file") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("out %q echo %q", out.String(), echo.String())
	}
}

// TestRestartKeepsPlayers: after a restart ptmark reads the players and the
// current one (the last p) back from marks.jsonl, so "g" and "@P1" keep
// working without a new p.
func TestRestartKeepsPlayers(t *testing.T) {
	path := filepath.Join(t.TempDir(), playtest.MarksFile)
	known, current, err := readPlayers(path)
	if err != nil || len(known) != 0 || current != "" {
		t.Fatalf("missing file: %v %v %q", err, known, current)
	}
	var echo bytes.Buffer
	first := &marker{echo: &echo, now: time.Now, species: func() ([]string, error) { return []string{"tilapia"}, nil }}
	var out bytes.Buffer
	first.out = &out
	if err := first.run(strings.NewReader("p P1 tester01 A K1\n@P2 p P2 tester02 C\np P3 tester03 B K2\n@P1 e\n")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	known, current, err = readPlayers(path)
	if err != nil || !known["P1"] || !known["P2"] || !known["P3"] || len(known) != 3 || current != "P3" {
		t.Fatalf("after restart: %v %v %q", err, known, current)
	}
	out.Reset()
	again := &marker{out: &out, echo: &echo, now: time.Now, known: known, who: current,
		species: func() ([]string, error) { return []string{"tilapia"}, nil }}
	if err := again.run(strings.NewReader("g ti\n@P1 f\n@N9 f\n")); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != 2 || !strings.Contains(lines[0], `"who":"P3"`) || !strings.Contains(lines[1], `"who":"P1"`) {
		t.Fatalf("marks after restart:\n%s", out.String())
	}
}
