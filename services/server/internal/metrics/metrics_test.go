package metrics

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func text(t *testing.T, r *Registry) string {
	t.Helper()
	var b strings.Builder
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// withoutOverflow drops the always-present overflow family so goldens stay
// short.
func withoutOverflow(s string) string {
	var keep []string
	for _, line := range strings.SplitAfter(s, "\n") {
		if strings.Contains(line, "ufj_metrics_overflow_total") {
			continue
		}
		keep = append(keep, line)
	}
	return strings.Join(keep, "")
}

func TestGoldenText(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("ufj_things_total", "Things.", Label{"zone", "lake"})
	c.Add(3)
	r.Counter("ufj_things_total", "Things.", Label{"zone", "channel"}).Inc()
	r.CounterFunc("ufj_func_total", "From a function.", func() uint64 { return 42 })
	r.CounterFuncFloat("ufj_wait_seconds_total", "Seconds.", func() float64 { return 0.25 })
	r.GaugeFunc("ufj_gauge", "A gauge\\with \"quotes\"\nand a newline.", func() float64 { return 1.5 })
	r.GaugeFunc("ufj_unknown", "Left out while NaN.", func() float64 { return math.NaN() })
	h := r.Histogram("ufj_wait_seconds", "Waits.", []time.Duration{time.Millisecond, 10 * time.Millisecond, 33333 * time.Microsecond}, Label{"zone", "lake"})
	h.Observe(500 * time.Microsecond) // bucket 0
	h.Observe(time.Millisecond)       // bucket 0: le is inclusive
	h.Observe(2 * time.Millisecond)   // bucket 1
	h.Observe(time.Second)            // +Inf
	h.Observe(-5 * time.Millisecond)  // counts as zero, bucket 0
	v := r.CounterVec("ufj_closed_total", "Closed.", []string{"reason"}, 8)
	v.With("slow_consumer").Inc()
	v.With("gone").Add(2)
	v.With(`we"ird\` + "\n").Inc()

	want := `# HELP ufj_things_total Things.
# TYPE ufj_things_total counter
ufj_things_total{zone="lake"} 3
ufj_things_total{zone="channel"} 1
# HELP ufj_func_total From a function.
# TYPE ufj_func_total counter
ufj_func_total 42
# HELP ufj_wait_seconds_total Seconds.
# TYPE ufj_wait_seconds_total counter
ufj_wait_seconds_total 0.25
# HELP ufj_gauge A gauge\\with "quotes"\nand a newline.
# TYPE ufj_gauge gauge
ufj_gauge 1.5
# HELP ufj_wait_seconds Waits.
# TYPE ufj_wait_seconds histogram
ufj_wait_seconds_bucket{zone="lake",le="0.001"} 3
ufj_wait_seconds_bucket{zone="lake",le="0.01"} 4
ufj_wait_seconds_bucket{zone="lake",le="0.033333"} 4
ufj_wait_seconds_bucket{zone="lake",le="+Inf"} 5
ufj_wait_seconds_sum{zone="lake"} 1.0035
ufj_wait_seconds_count{zone="lake"} 5
# HELP ufj_closed_total Closed.
# TYPE ufj_closed_total counter
ufj_closed_total{reason="gone"} 2
ufj_closed_total{reason="slow_consumer"} 1
ufj_closed_total{reason="we\"ird\\\n"} 1
`
	if got := withoutOverflow(text(t, r)); got != want {
		t.Fatalf("text mismatch\n--- got\n%s\n--- want\n%s", got, want)
	}
	if h.Count() != 5 {
		t.Fatalf("Count = %d, want 5", h.Count())
	}
}

func TestVecOverflowGoesToOther(t *testing.T) {
	r := NewRegistry()
	v := r.CounterVec("ufj_x_total", "X.", []string{"a", "b"}, 2)
	v.With("1", "1").Inc()
	v.With("2", "2").Inc()
	v.With("3", "3").Inc()
	v.With("4", "4").Add(5)
	v.With("1", "1").Inc() // existing series still counted as itself
	out := text(t, r)
	for _, want := range []string{
		`ufj_x_total{a="1",b="1"} 2`,
		`ufj_x_total{a="2",b="2"} 1`,
		`ufj_x_total{a="other",b="other"} 6`,
		"ufj_metrics_overflow_total 2",
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, `a="3"`) || strings.Contains(out, `a="4"`) {
		t.Errorf("series beyond the bound exposed:\n%s", out)
	}

	hv := r.HistogramVec("ufj_y_seconds", "Y.", []string{"route"}, []time.Duration{time.Second}, 1)
	hv.With("/a").Observe(time.Millisecond)
	hv.With("/b").Observe(2 * time.Second)
	out = text(t, r)
	for _, want := range []string{
		`ufj_y_seconds_bucket{route="/a",le="1"} 1`,
		`ufj_y_seconds_bucket{route="other",le="+Inf"} 1`,
		`ufj_y_seconds_count{route="other"} 1`,
		"ufj_metrics_overflow_total 3",
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestNilReceiversAreSafe(t *testing.T) {
	var c *Counter
	c.Inc()
	c.Add(3)
	if c.Load() != 0 {
		t.Fatal("nil counter reads non-zero")
	}
	var h *Histogram
	h.Observe(time.Second)
	if h.Count() != 0 {
		t.Fatal("nil histogram counts")
	}
	var cv *CounterVec
	cv.With("x").Inc()
	var hv *HistogramVec
	hv.With("x").Observe(time.Second)
}

func TestRegistrationMistakesPanic(t *testing.T) {
	cases := map[string]func(r *Registry){
		"bad name":         func(r *Registry) { r.Counter("ufj-bad", "x") },
		"bad label":        func(r *Registry) { r.Counter("ufj_a", "x", Label{"1x", "v"}) },
		"le label":         func(r *Registry) { r.Counter("ufj_a", "x", Label{"le", "v"}) },
		"same series":      func(r *Registry) { r.Counter("ufj_a", "x"); r.Counter("ufj_a", "x") },
		"other kind":       func(r *Registry) { r.Counter("ufj_a", "x"); r.GaugeFunc("ufj_a", "x", func() float64 { return 0 }) },
		"vec twice":        func(r *Registry) { r.CounterVec("ufj_a", "x", []string{"l"}, 1); r.Counter("ufj_a", "x") },
		"vec after series": func(r *Registry) { r.Counter("ufj_a", "x"); r.CounterVec("ufj_a", "x", []string{"l"}, 1) },
		"bounds order":     func(r *Registry) { r.Histogram("ufj_h", "x", []time.Duration{2, 1}) },
		"no bounds":        func(r *Registry) { r.Histogram("ufj_h", "x", nil) },
		"zero maxSeries":   func(r *Registry) { r.CounterVec("ufj_a", "x", []string{"l"}, 0) },
		"value count":      func(r *Registry) { r.CounterVec("ufj_a", "x", []string{"l"}, 1).With("a", "b") },
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			f(NewRegistry())
		})
	}
}

// TestHistogramCountMatchesBuckets: while observations race with scrapes,
// every scrape's _count equals its +Inf bucket (run with -race).
func TestHistogramCountMatchesBuckets(t *testing.T) {
	r := NewRegistry()
	h := r.Histogram("ufj_h_seconds", "H.", []time.Duration{time.Millisecond})
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				h.Observe(time.Duration(i%3) * time.Millisecond)
			}
		}()
	}
	for i := 0; i < 200; i++ {
		var inf, count string
		for _, line := range strings.Split(text(t, r), "\n") {
			if strings.HasPrefix(line, `ufj_h_seconds_bucket{le="+Inf"} `) {
				inf = strings.Fields(line)[1]
			}
			if strings.HasPrefix(line, "ufj_h_seconds_count ") {
				count = strings.Fields(line)[1]
			}
		}
		if inf == "" || inf != count {
			t.Fatalf("+Inf bucket %q, _count %q", inf, count)
		}
	}
	close(stop)
	wg.Wait()
}

func TestHandler(t *testing.T) {
	r := NewRegistry()
	r.Counter("ufj_a_total", "A.").Inc()
	h := r.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != ContentType || !strings.Contains(rec.Body.String(), "ufj_a_total 1\n") {
		t.Fatalf("GET: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/metrics", nil))
	if rec.Code != 200 || rec.Body.Len() != 0 {
		t.Fatalf("HEAD: %d body %d bytes", rec.Code, rec.Body.Len())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
}

func TestRegisterProcess(t *testing.T) {
	r := NewRegistry()
	RegisterProcess(r, BuildInfo{Version: "1.2.3", Commit: "abc", GameDataSHA256: strings.Repeat("0", 64)})
	out := text(t, r)
	for _, want := range []string{
		"# TYPE process_start_time_seconds gauge\nprocess_start_time_seconds ",
		"go_goroutines ",
		`ufj_build_info{version="1.2.3",commit="abc",game_data_sha256="` + strings.Repeat("0", 64) + `"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	// Linux CI and development: /proc exists, so these must be present.
	if _, err := os.Stat("/proc/self/statm"); err != nil {
		t.Skipf("no /proc: %v", err)
	}
	for _, name := range []string{"process_resident_memory_bytes ", "process_open_fds ", "process_max_fds "} {
		if !strings.Contains(out, "\n"+name) {
			t.Errorf("missing %s with /proc present:\n%s", name, out)
		}
	}
}

func TestObserveDoesNotAllocate(t *testing.T) {
	r := NewRegistry()
	h := r.Histogram("ufj_h_seconds", "H.", []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond, 8 * time.Millisecond})
	c := r.Counter("ufj_c_total", "C.")
	d := 3 * time.Millisecond
	if n := testing.AllocsPerRun(1000, func() { h.Observe(d); c.Inc() }); n != 0 {
		t.Fatalf("Observe+Inc allocates %v times per run", n)
	}
}

// BenchmarkObserve: the tick histogram's bounds, a value in the middle.
func BenchmarkObserve(b *testing.B) {
	r := NewRegistry()
	h := r.Histogram("ufj_h_seconds", "H.", []time.Duration{
		500 * time.Microsecond, time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond,
		8 * time.Millisecond, 16 * time.Millisecond, 33333 * time.Microsecond, 66667 * time.Microsecond,
	})
	d := 3 * time.Millisecond
	b.ReportAllocs()
	for b.Loop() {
		h.Observe(d)
	}
}
