package gamedata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// decodeDocument decodes one JSON document into generic values and rejects
// trailing data. Numbers too large for a float64 fail here, so every number
// that reaches the checks below is finite.
func decodeDocument(raw []byte, name string) (map[string]any, error) {
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("decode %s: trailing data after the JSON document", name)
	}
	obj, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: file must be an object", name)
	}
	return obj, nil
}

// problems collects every finding of one file so they are reported together.
type problems struct {
	errs []error
}

func (p *problems) add(format string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, args...))
}

func (p *problems) err() error {
	return errors.Join(p.errs...)
}

// object reads the fields of one JSON object. Every read marks its key as
// known; done() then reports the keys nobody asked for, so an unknown or
// misspelt field fails the load the same way it fails validate.mjs.
type object struct {
	p     *problems
	where string
	m     map[string]any
	seen  map[string]bool
	// ok is false when the value was missing or not an object. Reads on such
	// an object return zero values without reporting again.
	ok bool
}

func newObject(p *problems, where string, value any) *object {
	m, ok := value.(map[string]any)
	if !ok {
		p.add("%s: must be an object", where)
	}
	return &object{p: p, where: where, m: m, seen: map[string]bool{}, ok: ok}
}

func (o *object) get(key string) (any, bool) {
	o.seen[key] = true
	v, present := o.m[key]
	return v, present
}

func (o *object) fail(key, message string) {
	if o.ok {
		o.p.add("%s.%s: %s", o.where, key, message)
	}
}

// ignore marks keys that are allowed but not used by the server.
func (o *object) ignore(keys ...string) {
	for _, key := range keys {
		o.seen[key] = true
	}
}

// done reports unknown keys.
func (o *object) done() {
	if !o.ok {
		return
	}
	var unknown []string
	for key := range o.m {
		if !o.seen[key] {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		o.p.add("%s: unknown key %q", o.where, key)
	}
}

// Number domains, named like the checkers in validate.mjs.
type domain int

const (
	anyNumber   domain = iota
	positive           // > 0
	nonNegative        // >= 0
	atLeastOne         // >= 1
	fraction           // (0, 1]
	unit               // [0, 1]
)

func (d domain) check(v float64) string {
	switch d {
	case positive:
		if !(v > 0) {
			return "must be a number > 0"
		}
	case nonNegative:
		if !(v >= 0) {
			return "must be a number >= 0"
		}
	case atLeastOne:
		if !(v >= 1) {
			return "must be a number >= 1"
		}
	case fraction:
		if !(v > 0 && v <= 1) {
			return "must be a number in (0, 1]"
		}
	case unit:
		if !(v >= 0 && v <= 1) {
			return "must be a number in [0, 1]"
		}
	}
	return ""
}

func (o *object) num(key string, d domain) float64 {
	raw, _ := o.get(key)
	v, isNum := raw.(float64)
	if !isNum {
		message := d.check(math.NaN())
		if message == "" {
			message = "must be a finite number"
		}
		o.fail(key, message)
		return 0
	}
	if message := d.check(v); message != "" {
		o.fail(key, message)
		return 0
	}
	return v
}

// integer reads a whole number in [lo, hi].
func (o *object) integer(key string, lo, hi int) int {
	raw, _ := o.get(key)
	v, isNum := raw.(float64)
	if !isNum || v != math.Trunc(v) || v < float64(lo) || v > float64(hi) {
		o.fail(key, fmt.Sprintf("must be an integer in [%d, %d]", lo, hi))
		return 0
	}
	return int(v)
}

// numIn reads a required number in [lo, hi], or in (lo, hi] with openLo.
func (o *object) numIn(key string, lo, hi float64, openLo bool) float64 {
	raw, _ := o.get(key)
	v, isNum := raw.(float64)
	if !isNum || v > hi || v < lo || (openLo && v == lo) {
		open := "["
		if openLo {
			open = "("
		}
		o.fail(key, fmt.Sprintf("must be a number in %s%g, %g]", open, lo, hi))
		return 0
	}
	return v
}

// has reports whether the object has the key, and marks it as known.
func (o *object) has(key string) bool {
	_, ok := o.get(key)
	return ok
}

// span reads a [low, high] pair with low <= high. With exclusiveMin the low
// end must be above min, otherwise at or above it. wholeNumbers also demands
// integers.
func (o *object) span(key string, min float64, exclusiveMin, wholeNumbers bool, max float64) [2]float64 {
	raw, _ := o.get(key)
	bad := func() [2]float64 {
		cmp := ">="
		if exclusiveMin {
			cmp = ">"
		}
		message := fmt.Sprintf("must be a [low, high] range with low %s %g", cmp, min)
		if wholeNumbers {
			message += ", integers"
		}
		o.fail(key, message)
		return [2]float64{}
	}
	list, isList := raw.([]any)
	if !isList || len(list) != 2 {
		return bad()
	}
	lo, loOK := list[0].(float64)
	hi, hiOK := list[1].(float64)
	if !loOK || !hiOK || lo > hi || hi > max {
		return bad()
	}
	if exclusiveMin && lo <= min || !exclusiveMin && lo < min {
		return bad()
	}
	if wholeNumbers && (lo != math.Trunc(lo) || hi != math.Trunc(hi)) {
		return bad()
	}
	return [2]float64{lo, hi}
}

// positiveSpan is the common case: 0 < low <= high.
func (o *object) positiveSpan(key string) [2]float64 {
	return o.span(key, 0, true, false, math.Inf(1))
}

func (o *object) str(key string) string {
	raw, _ := o.get(key)
	v, isStr := raw.(string)
	if !isStr || strings.TrimSpace(v) == "" {
		o.fail(key, "must be a non-empty string")
		return ""
	}
	return v
}

// id reads a snake_case identifier.
func (o *object) id(key string) string {
	raw, _ := o.get(key)
	v, isStr := raw.(string)
	if !isStr || !isSnakeID(v) {
		o.fail(key, "must be a snake_case id")
		return ""
	}
	return v
}

func isSnakeID(v string) bool {
	if v == "" || v[0] < 'a' || v[0] > 'z' {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

func (o *object) boolean(key string) bool {
	raw, _ := o.get(key)
	v, isBool := raw.(bool)
	if !isBool {
		o.fail(key, "must be a boolean")
		return false
	}
	return v
}

func (o *object) oneOf(key string, values ...string) string {
	raw, _ := o.get(key)
	v, isStr := raw.(string)
	if isStr {
		for _, allowed := range values {
			if v == allowed {
				return v
			}
		}
	}
	o.fail(key, "must be one of "+strings.Join(values, ", "))
	return ""
}

// child reads a required nested object.
func (o *object) child(key string) *object {
	raw, _ := o.get(key)
	if !o.ok {
		return &object{p: o.p, where: o.where + "." + key, seen: map[string]bool{}}
	}
	return newObject(o.p, o.where+"."+key, raw)
}

// list reads a required list of objects with at least min entries. Entries
// are labelled by the string under labelKey when they have one.
func (o *object) list(key, labelKey string, min int) []*object {
	raw, _ := o.get(key)
	if !o.ok {
		return nil
	}
	where := o.where + "." + key
	items, isList := raw.([]any)
	if !isList {
		o.p.add("%s: must be a list", where)
		return nil
	}
	if len(items) < min {
		o.p.add("%s: needs at least %d entries", where, min)
	}
	out := make([]*object, 0, len(items))
	for i, item := range items {
		label := fmt.Sprintf("#%d", i)
		if m, isObj := item.(map[string]any); isObj {
			if s, isStr := m[labelKey].(string); isStr && s != "" {
				label = s
			}
		}
		out = append(out, newObject(o.p, where+"."+label, item))
	}
	return out
}

// header checks the fields every data file starts with.
func (o *object) header() {
	status := o.oneOf("balanceStatus", "assumed", "playtested")
	o.ignore("source", "note")
	raw, _ := o.get("playtestedOn")
	date, _ := raw.(string)
	if status == "playtested" && !isISODate(date) {
		o.p.add("%s: balanceStatus \"playtested\" needs playtestedOn as YYYY-MM-DD", o.where)
	}
}

func isISODate(v string) bool {
	if len(v) != 10 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if i == 4 || i == 7 {
			if v[i] != '-' {
				return false
			}
		} else if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}
