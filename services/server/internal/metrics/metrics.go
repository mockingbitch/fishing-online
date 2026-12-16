// Package metrics is a small, dependency-free registry of operational
// metrics, served in the Prometheus text exposition format 0.0.4
// (docs/design/phase-7-monitoring.md section 2.3).
//
// Three kinds exist: counters (atomic, or read through a function), gauges
// read through a function, and duration histograms. The hot paths (Counter.Inc,
// Histogram.Observe) are lock-free and do not allocate, so the room tick can
// call them. Everything else (Vec.With, WriteText) may lock and allocate.
//
// Label values must come from small fixed sets (zone ids, enum names, route
// patterns): never user ids, IPs, names or raw paths (design section 2.6).
// Every Vec has a series bound; past it observations go to a series whose
// labels are all "other" and ufj_metrics_overflow_total grows.
package metrics

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ContentType is the media type of WriteText's output.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// OverflowLabel is the value every label of a Vec takes once the Vec has
// reached its series bound.
const OverflowLabel = "other"

// Label is one label pair of a series.
type Label struct{ Name, Value string }

type kind uint8

const (
	kindCounter kind = iota + 1
	kindGauge
	kindHistogram
)

func (k kind) String() string {
	switch k {
	case kindCounter:
		return "counter"
	case kindGauge:
		return "gauge"
	default:
		return "histogram"
	}
}

var (
	metricNameRE = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)
	labelNameRE  = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

// series is one exposed time series (or, for a histogram, one group of
// _bucket/_sum/_count lines).
type series struct {
	labels string // rendered `a="x",b="y"`, without braces; "" for none

	counter      *Counter
	counterFunc  func() uint64
	counterFuncF func() float64
	gaugeFunc    func() float64
	hist         *Histogram
}

// family is all series of one metric name.
type family struct {
	name, help string
	kind       kind
	bounds     []time.Duration // histograms: the bounds every series must share

	series []*series // fixed series, in registration order
	vec    vecSource // a Vec's series, read under its own lock
}

type vecSource interface {
	snapshot() []*series
}

// Registry holds metric families in registration order. Registering is
// meant for startup; a programming mistake (a bad or duplicate name) panics.
type Registry struct {
	mu       sync.Mutex
	families []*family
	byName   map[string]*family

	overflow *Counter
}

// NewRegistry returns a registry that already holds
// ufj_metrics_overflow_total.
func NewRegistry() *Registry {
	r := &Registry{byName: map[string]*family{}}
	r.overflow = r.Counter("ufj_metrics_overflow_total",
		"Observations sent to the \"other\" series because a labelled metric reached its series bound.")
	return r
}

// familyFor returns the family of name, creating it. A family registered
// before must have the same kind, help and bounds; a Vec family takes no
// further registrations.
func (r *Registry) familyFor(name, help string, k kind, bounds []time.Duration) *family {
	if !metricNameRE.MatchString(name) {
		panic(fmt.Sprintf("metrics: invalid metric name %q", name))
	}
	if f, ok := r.byName[name]; ok {
		if f.kind != k || f.help != help || !slices.Equal(f.bounds, bounds) || f.vec != nil {
			panic(fmt.Sprintf("metrics: %s registered again with another kind, help, bounds or as a vec", name))
		}
		return f
	}
	f := &family{name: name, help: help, kind: k, bounds: bounds}
	r.families = append(r.families, f)
	r.byName[name] = f
	return f
}

func (r *Registry) add(name, help string, k kind, bounds []time.Duration, labels []Label, s *series) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.familyFor(name, help, k, bounds)
	s.labels = renderLabels(labels)
	for _, old := range f.series {
		if old.labels == s.labels {
			panic(fmt.Sprintf("metrics: series %s{%s} registered twice", name, s.labels))
		}
	}
	f.series = append(f.series, s)
}

// Counter registers a counter series and returns it.
func (r *Registry) Counter(name, help string, labels ...Label) *Counter {
	c := &Counter{}
	r.add(name, help, kindCounter, nil, labels, &series{counter: c})
	return c
}

// CounterFunc registers a counter series whose value f returns at scrape
// time. f must be safe to call from any goroutine and never decrease.
func (r *Registry) CounterFunc(name, help string, f func() uint64, labels ...Label) {
	r.add(name, help, kindCounter, nil, labels, &series{counterFunc: f})
}

// CounterFuncFloat is CounterFunc for a counter that is not a whole number
// (a total of seconds).
func (r *Registry) CounterFuncFloat(name, help string, f func() float64, labels ...Label) {
	r.add(name, help, kindCounter, nil, labels, &series{counterFuncF: f})
}

// GaugeFunc registers a gauge series whose value f returns at scrape time.
// A NaN leaves the series out of that scrape (the value is unknown, e.g.
// /proc is missing).
func (r *Registry) GaugeFunc(name, help string, f func() float64, labels ...Label) {
	r.add(name, help, kindGauge, nil, labels, &series{gaugeFunc: f})
}

// Histogram registers a duration histogram series with the given upper
// bounds (ascending; +Inf is implicit) and returns it.
func (r *Registry) Histogram(name, help string, bounds []time.Duration, labels ...Label) *Histogram {
	h := newHistogram(bounds)
	r.add(name, help, kindHistogram, durations(h.bounds), labels, &series{hist: h})
	return h
}

// CounterVec registers a counter family whose series are created on first
// use by With, at most maxSeries of them (plus the overflow series).
func (r *Registry) CounterVec(name, help string, labelNames []string, maxSeries int) *CounterVec {
	v := &CounterVec{vec: newVec(r, labelNames, maxSeries)}
	v.newSeries = func() *series { return &series{counter: &Counter{}} }
	r.addVec(name, help, kindCounter, nil, v)
	return v
}

// HistogramVec is CounterVec for duration histograms.
func (r *Registry) HistogramVec(name, help string, labelNames []string, bounds []time.Duration, maxSeries int) *HistogramVec {
	checked := durations(newHistogram(bounds).bounds)
	v := &HistogramVec{vec: newVec(r, labelNames, maxSeries)}
	v.newSeries = func() *series { return &series{hist: newHistogram(bounds)} }
	r.addVec(name, help, kindHistogram, checked, v)
	return v
}

func (r *Registry) addVec(name, help string, k kind, bounds []time.Duration, src vecSource) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byName[name]; ok {
		panic(fmt.Sprintf("metrics: %s registered twice", name))
	}
	f := r.familyFor(name, help, k, bounds)
	f.vec = src
}

// WriteText writes every family in the text exposition format 0.0.4.
// Gauge functions run here, on the caller's goroutine.
func (r *Registry) WriteText(w io.Writer) error {
	r.mu.Lock()
	fams := slices.Clone(r.families)
	snaps := make([][]*series, len(fams))
	for i, f := range fams {
		snaps[i] = slices.Clone(f.series)
	}
	r.mu.Unlock()

	bw := bufio.NewWriter(w)
	for i, f := range fams {
		all := snaps[i]
		if f.vec != nil {
			all = append(all, f.vec.snapshot()...)
		}
		writeFamily(bw, f, all)
	}
	return bw.Flush()
}

// Handler serves WriteText on GET and HEAD; other methods get 405.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Rendered first, so a slow gauge cannot leave a half-written body.
		var buf bytes.Buffer
		if err := r.WriteText(&buf); err != nil {
			http.Error(w, "metrics: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", ContentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
		w.WriteHeader(http.StatusOK)
		if req.Method == http.MethodGet {
			_, _ = w.Write(buf.Bytes()) // a failed write: the scraper went away
		}
	})
}

func writeFamily(w *bufio.Writer, f *family, all []*series) {
	// Values are read first: a family whose every gauge is NaN is left out
	// entirely, header included.
	type line struct {
		s *series
		v float64
	}
	lines := make([]line, 0, len(all))
	for _, s := range all {
		switch {
		case s.counter != nil:
			lines = append(lines, line{s: s, v: float64(s.counter.Load())})
		case s.counterFunc != nil:
			lines = append(lines, line{s: s, v: float64(s.counterFunc())})
		case s.counterFuncF != nil:
			lines = append(lines, line{s: s, v: s.counterFuncF()})
		case s.gaugeFunc != nil:
			v := s.gaugeFunc()
			if math.IsNaN(v) {
				continue
			}
			lines = append(lines, line{s: s, v: v})
		default:
			lines = append(lines, line{s: s})
		}
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", f.name, escapeHelp(f.help), f.name, f.kind)
	for _, l := range lines {
		if l.s.hist != nil {
			writeHistogram(w, f.name, l.s.labels, l.s.hist)
			continue
		}
		w.WriteString(f.name)
		writeBraces(w, l.s.labels, "")
		w.WriteByte(' ')
		w.WriteString(formatFloat(l.v))
		w.WriteByte('\n')
	}
}

func writeHistogram(w *bufio.Writer, name, labels string, h *Histogram) {
	counts, sumNs := h.snapshot()
	var cum uint64
	for i, c := range counts {
		cum += c
		le := "+Inf"
		if i < len(h.bounds) {
			le = formatFloat(time.Duration(h.bounds[i]).Seconds())
		}
		w.WriteString(name)
		w.WriteString("_bucket")
		writeBraces(w, labels, `le="`+le+`"`)
		w.WriteByte(' ')
		w.WriteString(strconv.FormatUint(cum, 10))
		w.WriteByte('\n')
	}
	w.WriteString(name)
	w.WriteString("_sum")
	writeBraces(w, labels, "")
	w.WriteByte(' ')
	w.WriteString(formatFloat(float64(sumNs) / 1e9))
	w.WriteByte('\n')
	w.WriteString(name)
	w.WriteString("_count")
	writeBraces(w, labels, "")
	w.WriteByte(' ')
	// _count is the sum of the buckets just read, so it always matches
	// the +Inf bucket.
	w.WriteString(strconv.FormatUint(cum, 10))
	w.WriteByte('\n')
}

func writeBraces(w *bufio.Writer, labels, extra string) {
	if labels == "" && extra == "" {
		return
	}
	w.WriteByte('{')
	w.WriteString(labels)
	if labels != "" && extra != "" {
		w.WriteByte(',')
	}
	w.WriteString(extra)
	w.WriteByte('}')
}

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// renderLabels renders the pairs in the given order. Names are checked;
// values are escaped.
func renderLabels(labels []Label) string {
	var b strings.Builder
	for i, l := range labels {
		if !labelNameRE.MatchString(l.Name) || l.Name == "le" || strings.HasPrefix(l.Name, "__") {
			panic(fmt.Sprintf("metrics: invalid label name %q", l.Name))
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(l.Name)
		b.WriteString(`="`)
		b.WriteString(escapeLabel(l.Value))
		b.WriteByte('"')
	}
	return b.String()
}

var (
	labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	helpEscaper  = strings.NewReplacer(`\`, `\\`, "\n", `\n`)
)

func escapeLabel(s string) string { return labelEscaper.Replace(s) }
func escapeHelp(s string) string  { return helpEscaper.Replace(s) }

// Counter is a monotonic counter. The zero value is ready; a nil *Counter
// ignores writes and reads as zero, so optional metrics need no checks.
type Counter struct{ v atomic.Uint64 }

// Inc adds one.
func (c *Counter) Inc() {
	if c != nil {
		c.v.Add(1)
	}
}

// Add adds n.
func (c *Counter) Add(n uint64) {
	if c != nil {
		c.v.Add(n)
	}
}

// Load returns the current value.
func (c *Counter) Load() uint64 {
	if c == nil {
		return 0
	}
	return c.v.Load()
}

// Histogram counts durations into fixed buckets. Observe takes no lock and
// does not allocate; a nil *Histogram ignores observations.
type Histogram struct {
	bounds []int64         // upper bounds in nanoseconds, ascending
	counts []atomic.Uint64 // per bucket, NOT cumulative; len(bounds)+1
	sumNs  atomic.Uint64
}

func newHistogram(bounds []time.Duration) *Histogram {
	if len(bounds) == 0 {
		panic("metrics: a histogram needs at least one bound")
	}
	ns := make([]int64, len(bounds))
	for i, b := range bounds {
		if b <= 0 || (i > 0 && b <= bounds[i-1]) {
			panic(fmt.Sprintf("metrics: histogram bounds must be positive and ascending: %v", bounds))
		}
		ns[i] = int64(b)
	}
	return &Histogram{bounds: ns, counts: make([]atomic.Uint64, len(bounds)+1)}
}

// Observe records one duration. A negative duration counts as zero.
func (h *Histogram) Observe(d time.Duration) {
	if h == nil {
		return
	}
	if d < 0 {
		d = 0
	}
	ns := int64(d)
	i := 0
	for i < len(h.bounds) && ns > h.bounds[i] {
		i++
	}
	h.counts[i].Add(1)
	h.sumNs.Add(uint64(ns))
}

// Count returns the number of observations (the sum of the buckets).
func (h *Histogram) Count() uint64 {
	if h == nil {
		return 0
	}
	counts, _ := h.snapshot()
	var n uint64
	for _, c := range counts {
		n += c
	}
	return n
}

func (h *Histogram) snapshot() ([]uint64, uint64) {
	out := make([]uint64, len(h.counts))
	for i := range h.counts {
		out[i] = h.counts[i].Load()
	}
	return out, h.sumNs.Load()
}

// bounds as durations, for the family check.
func durations(ns []int64) []time.Duration {
	out := make([]time.Duration, len(ns))
	for i, v := range ns {
		out[i] = time.Duration(v)
	}
	return out
}

// vec is the shared part of CounterVec and HistogramVec.
type vec struct {
	reg        *Registry
	labelNames []string
	maxSeries  int
	newSeries  func() *series

	mu       sync.Mutex
	byKey    map[string]*series
	overflow *series
}

func newVec(r *Registry, labelNames []string, maxSeries int) vec {
	if len(labelNames) == 0 {
		panic("metrics: a vec needs at least one label")
	}
	if maxSeries < 1 {
		panic("metrics: a vec needs maxSeries >= 1")
	}
	for _, n := range labelNames {
		renderLabels([]Label{{Name: n}}) // panics on a bad name
	}
	return vec{reg: r, labelNames: slices.Clone(labelNames), maxSeries: maxSeries, byKey: map[string]*series{}}
}

func (v *vec) with(values []string) *series {
	if len(values) != len(v.labelNames) {
		panic(fmt.Sprintf("metrics: %d label values for labels %v", len(values), v.labelNames))
	}
	key := strings.Join(values, "\xff")
	v.mu.Lock()
	defer v.mu.Unlock()
	if s, ok := v.byKey[key]; ok {
		return s
	}
	if len(v.byKey) >= v.maxSeries {
		v.reg.overflow.Inc()
		if v.overflow == nil {
			other := make([]string, len(v.labelNames))
			for i := range other {
				other[i] = OverflowLabel
			}
			v.overflow = v.newSeries()
			v.overflow.labels = v.render(other)
		}
		return v.overflow
	}
	s := v.newSeries()
	s.labels = v.render(values)
	v.byKey[key] = s
	return s
}

func (v *vec) render(values []string) string {
	labels := make([]Label, len(values))
	for i, val := range values {
		labels[i] = Label{Name: v.labelNames[i], Value: val}
	}
	return renderLabels(labels)
}

// snapshot returns the series sorted by their labels, the overflow series
// last.
func (v *vec) snapshot() []*series {
	v.mu.Lock()
	out := make([]*series, 0, len(v.byKey)+1)
	for _, s := range v.byKey {
		out = append(out, s)
	}
	overflow := v.overflow
	v.mu.Unlock()
	slices.SortFunc(out, func(a, b *series) int { return strings.Compare(a.labels, b.labels) })
	if overflow != nil {
		out = append(out, overflow)
	}
	return out
}

// CounterVec is a counter family keyed by label values.
type CounterVec struct{ vec }

// With returns the counter of the label values, in the order of the label
// names. It takes a lock and may allocate: not for the tick. A nil
// *CounterVec returns a nil *Counter, which ignores writes.
func (v *CounterVec) With(values ...string) *Counter {
	if v == nil {
		return nil
	}
	return v.with(values).counter
}

// HistogramVec is a histogram family keyed by label values.
type HistogramVec struct{ vec }

// With returns the histogram of the label values; see CounterVec.With.
func (v *HistogramVec) With(values ...string) *Histogram {
	if v == nil {
		return nil
	}
	return v.with(values).hist
}
