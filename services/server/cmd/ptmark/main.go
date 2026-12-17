// Command ptmark records the facilitator's marks of a playtest next to the
// server's playtest record (PLAYTEST_RECORD_DIR), so cmd/ptreport can cut
// the record into parts and score the players' species guesses.
//
//	go run ./cmd/ptmark -dir=$PT/record
//
// It reads one command per line from stdin, appends a mark to
// <dir>/marks.jsonl with the time it was typed, and echoes it:
//
//	p P1 login A K1   part A starts for player P1 (configuration K1, signed
//	                  in as account "login"); P1 becomes the current player
//	e                 the current player's part ends
//	g <species> [[part]#n]
//	                  species guessed right after the signal (id or unique
//	                  prefix, "?" = does not know); B1-C#n names cast n of
//	                  the player's part B1-C (column # of the report), even
//	                  after that part ended; #n alone counts in the part
//	                  running now. For when the report cannot tell which
//	                  bite the guess is about.
//	G <species> [[part]#n]
//	                  species guessed after the fight
//	f                 the player said "fish" (day-night part C)
//	o <text>          a remark of the player, word for word
//	h <text>          a hint the facilitator gave
//	n <text>          a facilitator note
//	@P2 <command>     the command is about P2, the current player stays
//
// Only players that have a p mark can be named; after a restart ptmark
// reads them, and the current player (the one of the last p), from
// marks.jsonl. Species ids come from the header of the newest server file
// in the directory. ptmark talks to no server and no database.
//
// Marks carry the clock of the machine ptmark runs on: run it over SSH on
// the server's machine, or on a machine whose clock is synchronised. Never
// on the player's machine during the blind parts: the echo names species.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ufj/server/internal/playtest"
)

func main() {
	dir := flag.String("dir", "", "the playtest record directory (PLAYTEST_RECORD_DIR of the server)")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "ptmark: -dir is required")
		os.Exit(2)
	}
	if err := os.MkdirAll(*dir, playtest.DirMode); err != nil {
		fmt.Fprintln(os.Stderr, "ptmark:", err)
		os.Exit(1)
	}
	path := filepath.Join(*dir, playtest.MarksFile)
	known, current, err := readPlayers(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ptmark:", err)
		os.Exit(1)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, playtest.FileMode)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ptmark:", err)
		os.Exit(1)
	}
	defer f.Close()
	m := &marker{
		out:   f,
		now:   time.Now,
		echo:  os.Stdout,
		known: known,
		who:   current,
		species: func() ([]string, error) {
			files, err := playtest.ServerFiles(*dir)
			if err != nil {
				return nil, err
			}
			if len(files) == 0 {
				return nil, errors.New("no server file in the directory yet (start the server with PLAYTEST_RECORD_DIR first)")
			}
			h, err := playtest.ReadHeader(files[len(files)-1])
			if err != nil {
				return nil, err
			}
			return h.Species, nil
		},
	}
	fmt.Printf("ptmark: writing to %s. Commands: p <who> <login> <part> [config], e, g/G <species|?> [<part>#<cast>], f, o/h/n <text>, @<who> <command>\n", path)
	if current != "" {
		fmt.Printf("ptmark: current player %s (from the last p in the file)\n", current)
	}
	if err := m.run(os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "ptmark:", err)
		os.Exit(1)
	}
}

var (
	whoPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,12}$`)
	loginPattern = regexp.MustCompile(`^[a-z0-9_]{1,20}$`)
	partPattern  = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,24}$`)
)

// marker turns command lines into marks.
type marker struct {
	out     io.Writer
	echo    io.Writer
	now     func() time.Time
	species func() ([]string, error)
	// who is the current player.
	who string
	// known are the players with a p mark.
	known map[string]bool
}

// readPlayers reads the players of the p marks already in the marks file,
// and the player of the last one. A missing file has none.
func readPlayers(path string) (map[string]bool, string, error) {
	known := map[string]bool{}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return known, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	current := ""
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var mk playtest.Mark
		if err := json.Unmarshal(sc.Bytes(), &mk); err != nil {
			return nil, "", fmt.Errorf("%s line %d: %w", path, n, err)
		}
		if mk.Kind == playtest.MarkPart {
			known[mk.Who], current = true, mk.Who
		}
	}
	return known, current, sc.Err()
}

func (m *marker) run(in io.Reader) error {
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		mark, err := m.parse(line)
		if err != nil {
			fmt.Fprintln(m.echo, "  ! "+err.Error())
			continue
		}
		raw, err := json.Marshal(mark)
		if err != nil {
			return err
		}
		if _, err := m.out.Write(append(raw, '\n')); err != nil {
			return err
		}
		fmt.Fprintln(m.echo, describe(mark))
	}
	return sc.Err()
}

// parse makes the mark of one command line, stamped now.
func (m *marker) parse(line string) (playtest.Mark, error) {
	t := m.now()
	who := m.who
	targeted := strings.HasPrefix(line, "@")
	if targeted {
		target, rest, _ := strings.Cut(line[1:], " ")
		if !whoPattern.MatchString(target) {
			return playtest.Mark{}, fmt.Errorf("player code %q: letters, digits, _ or - only", target)
		}
		who, line = target, strings.TrimSpace(rest)
		if line == "" {
			return playtest.Mark{}, errors.New("@" + target + " needs a command after it")
		}
	}
	cmd, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	mark := playtest.Mark{Ev: "mark", TMs: t.UnixMilli(), Who: who}
	if cmd != "p" && who == "" {
		return playtest.Mark{}, errors.New("no current player: start with p <who> <login> <part> [config]")
	}
	if cmd != "p" && !m.known[who] {
		return playtest.Mark{}, fmt.Errorf("%s has no part yet: start it with p %s <login> <part> [config]", who, who)
	}
	switch cmd {
	case "p":
		f := strings.Fields(rest)
		if len(f) < 3 || len(f) > 4 {
			return playtest.Mark{}, errors.New("usage: p <who> <login> <part> [config]")
		}
		if !whoPattern.MatchString(f[0]) || !loginPattern.MatchString(f[1]) || !partPattern.MatchString(f[2]) ||
			(len(f) == 4 && !partPattern.MatchString(f[3])) {
			return playtest.Mark{}, errors.New("p <who> <login> <part> [config]: who A-Z0-9_-, login a-z0-9_, part and config A-Z0-9_./-")
		}
		mark.Who, mark.Kind, mark.Login, mark.Part = f[0], playtest.MarkPart, f[1], f[2]
		if len(f) == 4 {
			mark.Config = f[3]
		}
		// The player is in the command; it becomes the current one unless
		// the line was aimed with @ (or there is none yet).
		if !targeted || m.who == "" {
			m.who = f[0]
		}
		if m.known == nil {
			m.known = map[string]bool{}
		}
		m.known[f[0]] = true
	case "e":
		mark.Kind = playtest.MarkEnd
	case "f":
		mark.Kind = playtest.MarkFishSaid
	case "g", "G":
		mark.Kind = playtest.MarkGuessSignal
		if cmd == "G" {
			mark.Kind = playtest.MarkGuessFight
		}
		guess, castRef, _ := strings.Cut(rest, " ")
		if castRef = strings.TrimSpace(castRef); castRef != "" {
			bad := fmt.Errorf("%s <species> [<part>#<cast>]: the cast is its number in the part, e.g. B1-C#3, or #3 for the part running now", cmd)
			partName, num, ok := strings.Cut(castRef, "#")
			n, err := strconv.Atoi(num)
			if !ok || err != nil || n < 1 || n > 9999 || (partName != "" && !partPattern.MatchString(partName)) {
				return playtest.Mark{}, bad
			}
			mark.Part, mark.Cast = partName, n
		}
		sp, err := m.resolve(guess)
		if err != nil {
			return playtest.Mark{}, err
		}
		mark.Species = sp
	case "o", "h", "n":
		if rest == "" {
			return playtest.Mark{}, fmt.Errorf("%s needs a text", cmd)
		}
		mark.Kind = map[string]string{"o": playtest.MarkRemark, "h": playtest.MarkHint, "n": playtest.MarkNote}[cmd]
		mark.Text = rest
	default:
		return playtest.Mark{}, fmt.Errorf("unknown command %q (p, e, g, G, f, o, h, n, @who)", cmd)
	}
	return mark, nil
}

// resolve maps a guess to a species id: "?", an id, or a prefix of exactly
// one id of the newest server header.
func (m *marker) resolve(guess string) (string, error) {
	if guess == playtest.GuessUnknown {
		return guess, nil
	}
	if guess == "" {
		return "", errors.New("give a species (id or prefix) or ? for \"does not know\"")
	}
	species, err := m.species()
	if err != nil {
		return "", err
	}
	var hits []string
	for _, id := range species {
		if id == guess {
			return id, nil
		}
		if strings.HasPrefix(id, guess) {
			hits = append(hits, id)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return "", fmt.Errorf("no species %q (known: %s)", guess, strings.Join(species, ", "))
	default:
		return "", fmt.Errorf("%q fits %s: type more letters", guess, strings.Join(hits, ", "))
	}
}

// describe is the echo of a mark.
func describe(m playtest.Mark) string {
	at := time.UnixMilli(m.TMs).Format("15:04:05")
	switch m.Kind {
	case playtest.MarkPart:
		s := fmt.Sprintf("%s  %s  part %s starts (account %s)", at, m.Who, m.Part, m.Login)
		if m.Config != "" {
			s += ", config " + m.Config
		}
		return s
	case playtest.MarkEnd:
		return fmt.Sprintf("%s  %s  part ends", at, m.Who)
	case playtest.MarkGuessSignal, playtest.MarkGuessFight:
		s := fmt.Sprintf("%s  %s  guess after the signal: %s", at, m.Who, m.Species)
		if m.Kind == playtest.MarkGuessFight {
			s = fmt.Sprintf("%s  %s  guess after the fight: %s", at, m.Who, m.Species)
		}
		if m.Cast > 0 && m.Part != "" {
			s += fmt.Sprintf(" (cast #%d of part %s)", m.Cast, m.Part)
		} else if m.Cast > 0 {
			s += fmt.Sprintf(" (cast #%d of the part running now)", m.Cast)
		}
		return s
	case playtest.MarkFishSaid:
		return fmt.Sprintf("%s  %s  said \"fish\"", at, m.Who)
	default:
		return fmt.Sprintf("%s  %s  %s: %s", at, m.Who, m.Kind, m.Text)
	}
}
