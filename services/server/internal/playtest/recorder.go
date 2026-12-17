// Package playtest records what happens in the rooms during a playtest as
// JSON lines, so the data tables of docs/playtests/*-script.md can be filled
// by cmd/ptreport instead of by hand.
//
// It is a development and playtest tool, not production analytics: the
// server turns it on only with PLAYTEST_RECORD_DIR and refuses that setting
// together with AUTH_COOKIE_SECURE (internal/config). What it writes is
// server state only: account and player ids, the game session id,
// positions and fishing actions. Never a display name, a login, an
// address, a cookie or a user agent.
//
// The rooms call Record on their tick. It never blocks: events go into a
// bounded queue and one writer goroutine encodes them to the file. A full
// queue drops events and counts them; a failing disk is logged once and the
// rest is discarded. Neither affects the game.
package playtest

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// QueueLen is the number of events that may wait for the writer. At 30 Hz
// with a full room the rooms produce a few dozen events per second; 8192 is
// minutes of slack for a disk that stalls.
const QueueLen = 8192

// flushEvery is how often the writer flushes its buffer to the file, so a
// crash loses at most about this much.
const flushEvery = time.Second

// warnEvery bounds the WARN lines about dropped events.
const warnEvery = 10 * time.Second

// FileMode and DirMode are the permissions of what Open creates: the file
// holds account ids and positions, readable by the server's user only.
const (
	FileMode os.FileMode = 0o600
	DirMode  os.FileMode = 0o700
)

// Recorder writes events to one JSON-lines file. Record is safe for
// concurrent use by every room goroutine; Close must be called once the
// rooms have stopped.
type Recorder struct {
	path   string
	logger *slog.Logger

	ch   chan Event
	stop chan struct{}
	done chan struct{}

	closed    atomic.Bool
	closeOnce sync.Once
	// pending counts events dropped since the writer last wrote a dropped
	// marker; dropped counts all of them, for the WARN line.
	pending  atomic.Uint64
	dropped  atomic.Uint64
	lastWarn atomic.Int64

	// err is the writer's result, valid once done is closed.
	err error
}

// Open creates <dir>/server-<UTC yyyymmdd-hhmmss>-<pid>.jsonl, writes the
// header line and starts the writer. dir must be an absolute path; it is
// created with DirMode when missing, the file with FileMode. An existing
// file of the same name is never overwritten.
func Open(dir string, h Header, logger *slog.Logger) (*Recorder, error) {
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("playtest record dir %q is not an absolute path", dir)
	}
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return nil, fmt.Errorf("playtest record dir: %w", err)
	}
	now := time.Now()
	name := fmt.Sprintf("server-%s-%d.jsonl", now.UTC().Format("20060102-150405"), os.Getpid())
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, FileMode)
	if err != nil {
		return nil, fmt.Errorf("playtest record file: %w", err)
	}
	line, err := json.Marshal(Event{Ev: EvHeader, TMs: now.UnixMilli(), D: h})
	if err == nil {
		_, err = f.Write(append(line, '\n'))
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("playtest record header: %w", err)
	}
	r := start(f, path, QueueLen, logger)
	return r, nil
}

// start runs the writer on w; w is closed by the writer when it is an
// io.Closer.
func start(w io.Writer, path string, queueLen int, logger *slog.Logger) *Recorder {
	r := &Recorder{
		path:   path,
		logger: logger,
		ch:     make(chan Event, queueLen),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	go r.run(w)
	return r
}

// Path returns the file the recorder writes.
func (r *Recorder) Path() string { return r.path }

// Record queues an event without ever blocking. It reports false when the
// event was dropped: the queue was full or the recorder is closed. A zero
// TMs is set to now.
func (r *Recorder) Record(ev Event) bool {
	if r.closed.Load() {
		return false
	}
	if ev.TMs == 0 {
		ev.TMs = time.Now().UnixMilli()
	}
	select {
	case r.ch <- ev:
		return true
	default:
	}
	r.pending.Add(1)
	total := r.dropped.Add(1)
	now := time.Now().UnixNano()
	if last := r.lastWarn.Load(); now-last >= int64(warnEvery) && r.lastWarn.CompareAndSwap(last, now) {
		r.logger.Warn("playtest recorder queue full: events dropped (the file gets a \"dropped\" line where they are missing)",
			"dropped_total", total, "path", r.path)
	}
	return false
}

// Dropped returns how many events Record has dropped so far.
func (r *Recorder) Dropped() uint64 { return r.dropped.Load() }

// Close stops taking events, writes what is queued, flushes and closes the
// file. It returns ctx's error when the writer did not finish in time (the
// writer keeps going), otherwise the first write error, if any.
func (r *Recorder) Close(ctx context.Context) error {
	r.closed.Store(true)
	r.closeOnce.Do(func() { close(r.stop) })
	select {
	case <-r.done:
		return r.err
	case <-ctx.Done():
		return fmt.Errorf("playtest recorder did not finish writing %s: %w", r.path, ctx.Err())
	}
}

// run is the writer goroutine. It ends when Close is called, after
// writing everything still queued.
func (r *Recorder) run(w io.Writer) {
	defer close(r.done)
	bw := bufio.NewWriterSize(w, 64<<10)
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()

	var failed error
	var badEvents uint64
	fail := func(err error) {
		if failed == nil {
			failed = err
			r.logger.Error("playtest recorder cannot write its file; the rest of the playtest is NOT recorded (the game is not affected)",
				"path", r.path, "err", err)
		}
	}
	write := func(ev Event) {
		if failed != nil {
			return
		}
		line, err := json.Marshal(ev)
		if err != nil {
			// A value JSON cannot hold (NaN): a bug in the hook, not the
			// disk. The event is skipped; the first one is logged.
			if badEvents == 0 {
				r.logger.Error("playtest event cannot be encoded; skipped", "ev", ev.Ev, "err", err)
			}
			badEvents++
			return
		}
		if _, err := bw.Write(append(line, '\n')); err != nil {
			fail(err)
		}
	}
	// markDropped writes the gap left by a full queue where it happened:
	// before the first event that found room again.
	markDropped := func() {
		if n := r.pending.Swap(0); n > 0 {
			write(Event{Ev: EvDropped, TMs: time.Now().UnixMilli(), D: DroppedData{N: n}})
		}
	}
	flush := func() {
		if failed == nil {
			if err := bw.Flush(); err != nil {
				fail(err)
			}
		}
	}

	for {
		select {
		case ev := <-r.ch:
			markDropped()
			write(ev)
		case <-ticker.C:
			markDropped()
			flush()
		case <-r.stop:
			for {
				select {
				case ev := <-r.ch:
					markDropped()
					write(ev)
					continue
				default:
				}
				break
			}
			markDropped()
			flush()
			var closeErr error
			if c, ok := w.(io.Closer); ok {
				closeErr = c.Close()
			}
			if badEvents > 0 {
				r.logger.Error("playtest events skipped because they could not be encoded", "count", badEvents)
			}
			r.err = errors.Join(failed, closeErr)
			return
		}
	}
}
