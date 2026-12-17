package playtest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// MarksFile is the file cmd/ptmark appends the facilitator's marks to, in
// the record directory.
const MarksFile = "marks.jsonl"

// Mark kinds, one per cmd/ptmark command.
const (
	MarkPart        = "part"         // p: a part starts for a player
	MarkEnd         = "end"          // e: the player's part ends
	MarkGuessSignal = "guess_signal" // g: species guessed right after the signal
	MarkGuessFight  = "guess_fight"  // G: species guessed after the fight
	MarkFishSaid    = "fish_said"    // f: the player said "fish" (day-night part C)
	MarkRemark      = "remark"       // o: something the player said
	MarkHint        = "hint"         // h: a hint the facilitator gave
	MarkNote        = "note"         // n: a facilitator note
)

// GuessUnknown is the species of a guess the player could not make.
const GuessUnknown = "?"

// Mark is one line of marks.jsonl. Who is the player code of the script
// (P1, N2); Login is the account the player signs in with, given with the
// part mark only so the report can find the account id (the report never
// prints it).
type Mark struct {
	Ev      string `json:"ev"`
	TMs     int64  `json:"t_ms"`
	Who     string `json:"who"`
	Kind    string `json:"kind"`
	Login   string `json:"login,omitempty"`
	Part    string `json:"part,omitempty"`
	Config  string `json:"config,omitempty"`
	Species string `json:"species,omitempty"`
	// Part is the part a p mark starts; on a guess with a cast number it
	// names the part the number counts in (empty: the part running when
	// the guess was typed).
	// Cast names the cast a guess is about, by its number in that part as
	// the report counts them (1 = the first accepted cast of the part); 0
	// lets the report find it by time.
	Cast int    `json:"cast,omitempty"`
	Text string `json:"text,omitempty"`
}

// ServerFiles lists the server record files of dir, oldest first (their
// names start with the UTC start time).
func ServerFiles(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "server-*.jsonl"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return files, nil
}

// ReadHeader reads the header line of a server record file.
func ReadHeader(path string) (Header, error) {
	f, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return Header{}, fmt.Errorf("%s: %w", path, err)
		}
		return Header{}, fmt.Errorf("%s: empty file", path)
	}
	var line struct {
		Ev string `json:"ev"`
		D  Header `json:"d"`
	}
	if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
		return Header{}, fmt.Errorf("%s: header: %w", path, err)
	}
	if line.Ev != EvHeader {
		return Header{}, fmt.Errorf("%s: first line is %q, not a header", path, line.Ev)
	}
	return line.D, nil
}
