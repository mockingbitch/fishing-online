package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ufj/server/internal/playtest"
)

// event is one line of a server file, its payload decoded.
type event struct {
	Ev   string          `json:"ev"`
	TMs  int64           `json:"t_ms"`
	Tick uint64          `json:"tick"`
	Zone string          `json:"zone"`
	Sess string          `json:"sess"`
	PID  uint32          `json:"pid"`
	UID  string          `json:"uid"`
	Cast uint32          `json:"cast"`
	Raw  json.RawMessage `json:"d"`

	file int
	d    any
}

// serverFile is one run of the server.
type serverFile struct {
	name    string
	header  playtest.Header
	headerT int64
	lastT   int64
	events  []*event
	dropped uint64
	// unknown counts lines of kinds this version does not know.
	unknown int
	// truncated: the last line was cut off (the server was killed while
	// writing it) and is left out.
	truncated bool
}

// input is everything in a record directory.
type input struct {
	files []*serverFile
	marks []playtest.Mark
	// noMarks: marks.jsonl is missing.
	noMarks bool
}

func load(dir string) (*input, error) {
	names, err := playtest.ServerFiles(dir)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no server-*.jsonl in %s", dir)
	}
	in := &input{}
	for i, name := range names {
		f, err := loadServerFile(name, i)
		if err != nil {
			return nil, err
		}
		in.files = append(in.files, f)
	}
	in.marks, err = loadMarks(filepath.Join(dir, playtest.MarksFile))
	if errors.Is(err, fs.ErrNotExist) {
		in.noMarks = true
	} else if err != nil {
		return nil, err
	}
	return in, nil
}

func loadServerFile(path string, index int) (*serverFile, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	f := &serverFile{name: filepath.Base(path)}
	sc := bufio.NewScanner(fh)
	sc.Buffer(nil, 1<<20)
	n := 0
	var bad error
	for sc.Scan() {
		n++
		if bad != nil {
			return nil, bad
		}
		var ev event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			// A server killed mid-write leaves half a line at the end; a
			// bad line anywhere else is an error.
			bad = fmt.Errorf("%s line %d: %w", f.name, n, err)
			continue
		}
		ev.file = index
		if n == 1 {
			if ev.Ev != playtest.EvHeader {
				return nil, fmt.Errorf("%s: first line is %q, not a header", f.name, ev.Ev)
			}
			if err := json.Unmarshal(ev.Raw, &f.header); err != nil {
				return nil, fmt.Errorf("%s: header: %w", f.name, err)
			}
			if f.header.V != playtest.FormatVersion {
				return nil, fmt.Errorf("%s: format version %d, this report reads %d", f.name, f.header.V, playtest.FormatVersion)
			}
			f.headerT = ev.TMs
			f.lastT = ev.TMs
			continue
		}
		if err := decode(&ev); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", f.name, n, err)
		}
		f.lastT = max(f.lastT, ev.TMs)
		switch d := ev.d.(type) {
		case nil:
			f.unknown++
			continue
		case playtest.DroppedData:
			f.dropped += d.N
		}
		f.events = append(f.events, &ev)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", f.name, err)
	}
	if n == 0 || (n == 1 && bad != nil) {
		return nil, fmt.Errorf("%s: no header", f.name)
	}
	f.truncated = bad != nil
	return f, nil
}

// decode fills ev.d with the payload type of its kind; nil for a kind this
// version does not know.
func decode(ev *event) error {
	var err error
	unmarshal := func(v any) any {
		if len(ev.Raw) > 0 {
			err = json.Unmarshal(ev.Raw, v)
		}
		return v
	}
	switch ev.Ev {
	case playtest.EvRoomStart:
		ev.d = *unmarshal(&playtest.RoomStartData{}).(*playtest.RoomStartData)
	case playtest.EvJoin:
		ev.d = *unmarshal(&playtest.JoinData{}).(*playtest.JoinData)
	case playtest.EvLeave:
		ev.d = *unmarshal(&playtest.LeaveData{}).(*playtest.LeaveData)
	case playtest.EvCast:
		ev.d = *unmarshal(&playtest.CastData{}).(*playtest.CastData)
	case playtest.EvCastRejected:
		ev.d = *unmarshal(&playtest.CastRejectedData{}).(*playtest.CastRejectedData)
	case playtest.EvFloatLanded:
		ev.d = *unmarshal(&playtest.FloatLandedData{}).(*playtest.FloatLandedData)
	case playtest.EvBite:
		ev.d = *unmarshal(&playtest.BiteData{}).(*playtest.BiteData)
	case playtest.EvStrike:
		ev.d = *unmarshal(&playtest.StrikeData{}).(*playtest.StrikeData)
	case playtest.EvResult:
		ev.d = *unmarshal(&playtest.ResultData{}).(*playtest.ResultData)
	case playtest.EvTrack:
		ev.d = *unmarshal(&playtest.TrackData{}).(*playtest.TrackData)
	case playtest.EvSign:
		ev.d = *unmarshal(&playtest.SignData{}).(*playtest.SignData)
	case playtest.EvWeather:
		ev.d = *unmarshal(&playtest.WeatherData{}).(*playtest.WeatherData)
	case playtest.EvDropped:
		ev.d = *unmarshal(&playtest.DroppedData{}).(*playtest.DroppedData)
	}
	return err
}

func loadMarks(path string) ([]playtest.Mark, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	var marks []playtest.Mark
	sc := bufio.NewScanner(fh)
	n := 0
	for sc.Scan() {
		n++
		if len(sc.Bytes()) == 0 {
			continue
		}
		var m playtest.Mark
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", playtest.MarksFile, n, err)
		}
		marks = append(marks, m)
	}
	return marks, sc.Err()
}
