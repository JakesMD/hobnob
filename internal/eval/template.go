package eval

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"text/template"

	"github.com/jakesmd/hobnob/internal/value"
)

// templateFuncs is computed once and reused across EvalTemplate calls —
// EvalTemplate is the hottest path in the codebase (called per var/condition/
// dir template), and rebuilding this map on every call showed up as overhead
// under loop-heavy tasks. EvalIntoLeaf (into.go) reuses this same map via
// EvalTemplate rather than maintaining a second filter switch, so every
// filter here works in both {{ }} templates and into: leaves.
//
// Every filter is defined once, in value.Filters — this adapts each into
// text/template's FuncMap so ordinary {{ }} execution and EvalValue's
// type-preserving evaluator (chainvalue.go) share one implementation.
var templateFuncs = buildTemplateFuncs()

func buildTemplateFuncs() template.FuncMap {
	funcs := make(template.FuncMap, len(value.Filters)+9)
	for name, filter := range value.Filters {
		funcs[name] = adaptFilter(name, filter)
	}
	// text/template's builtin eq/ne/lt/le/gt/ge compare via each arg's raw
	// reflect.Kind, which for a value.Value is always Struct — so a bare
	// `{{eq .OS "darwin"}}` fails with "incompatible types for comparison"
	// even though .OS holds a plain string. These overrides unwrap each
	// value.Value/any argument to its native scalar before comparing.
	//
	// Assigned after the value.Filters loop above, so a future filter named
	// eq/ne/lt/le/gt/ge would be silently shadowed by these.
	funcs["eq"] = templateEq
	funcs["ne"] = templateNe
	funcs["lt"] = templateLt
	funcs["le"] = templateLe
	funcs["gt"] = templateGt
	funcs["ge"] = templateGe
	// hbpath/hbstar/hbslice are never written by a task author — the
	// accessor rewriter (accessor.go) emits them in place of .A.b[0][*]
	// syntax before parsing. Registered here so the ordinary text/template
	// reflection path (any template not shaped for chainvalue.go's typed
	// evaluator — e.g. a bare {{ .A.b }} with no filter, or an accessor
	// used as an eq/lt argument) still evaluates them correctly; the typed
	// path (chainvalue.go's evalPathCommand) calls value.PathCall/
	// StarCall/SliceCall directly instead of going through reflection.
	funcs["hbpath"] = hbpathReflect
	funcs["hbstar"] = hbstarReflect
	funcs["hbslice"] = hbsliceReflect
	return funcs
}

func hbpathReflect(src string, root any, steps ...any) (value.Value, error) {
	args := make([]value.Value, 0, len(steps)+2)
	args = append(args, value.Str(src), coerce(root))
	for _, s := range steps {
		args = append(args, coerce(s))
	}
	return value.PathCall(args)
}

func hbstarReflect() value.Value { return value.Star() }

func hbsliceReflect(lo, hi any) value.Value {
	return value.Slice(coerce(lo), coerce(hi))
}

// isJSONNumber reports whether s is exactly a JSON number literal. The
// first-byte check plus json.Valid is the JSON number grammar itself: it
// admits -3, 1.5, 1e9 and rejects "", "Inf", "NaN", "0x10", "007", "+3",
// "3/2" — every spelling strconv.ParseFloat or big.Rat would otherwise
// accept but that no JSON document could have produced.
func isJSONNumber(s string) bool {
	if s == "" {
		return false
	}
	if c := s[0]; c != '-' && (c < '0' || c > '9') {
		return false
	}
	return json.Valid([]byte(s))
}

// asNumber reports the exact rational value a Value represents, if any: a
// Number yields itself; a String yields one only when its text is exactly a
// JSON number literal (see isJSONNumber) — so "Inf"/"NaN"/"0x10"/"007"/"+3"
// are not numeric, even though they're valid float text. This is what makes
// comparison lenient across the coerce boundary — a template literal 3
// arrives as Str("3") (see coerce below), and needs to compare numerically
// against a real Number var without coerce itself having to guess a bare
// literal's intended type.
//
// Reads through String() rather than asserting Any()'s type directly:
// Kind()'s KindString is also its default case for any underlying type it
// doesn't recognize (see value.Value.Kind), so Any() is not guaranteed to be
// a Go string even when Kind() reports KindString. String() is total.
//
// big.Rat, not float64, because value.Value deliberately holds json.Number
// rather than float64 to avoid precision loss at large magnitudes (see
// value.go) — Rat.Cmp is exact at every magnitude a JSON number can encode.
func asNumber(v value.Value) (*big.Rat, bool) {
	switch v.Kind() {
	case value.KindNumber, value.KindString:
		s := v.String()
		if !isJSONNumber(s) {
			return nil, false
		}
		r, ok := new(big.Rat).SetString(s)
		return r, ok // ok is false only on an absurd exponent; caller falls back to lexical
	default:
		return nil, false
	}
}

// unorderable rejects kinds with no meaningful ordering: Array/Object (no
// structural comparison — see equalValues) and Bool (equality-only, matching
// text/template's own stdlib rule that bools can't be <, <=, >, >=).
func unorderable(k value.Kind) bool {
	return k == value.KindArray || k == value.KindObject || k == value.KindBool
}

// equalValues implements eq/ne: numeric equality when both sides parse as a
// number (regardless of which Kind carries it — see asNumber), else exact
// text equality via String(). A missing var (KindNil) stringifies to "" like
// everywhere else in hobnob (IsEmpty), so `eq .MISSING ""` needs no special
// case here. Arrays/Objects are refused: a captured value's String() returns
// its original raw text verbatim, so two structurally-identical objects
// captured with different whitespace would otherwise compare unequal.
func equalValues(a, b value.Value) (bool, error) {
	if a.IsMissing() {
		return false, a.MissingErr()
	}
	if b.IsMissing() {
		return false, b.MissingErr()
	}
	if a.Kind() == value.KindArray || a.Kind() == value.KindObject ||
		b.Kind() == value.KindArray || b.Kind() == value.KindObject {
		return false, fmt.Errorf("comparison not supported for %s and %s (no structural equality for array/object)", a.Kind(), b.Kind())
	}
	if an, aok := asNumber(a); aok {
		if bn, bok := asNumber(b); bok {
			return an.Cmp(bn) == 0, nil
		}
	}
	return a.String() == b.String(), nil
}

// orderValues implements lt/le/gt/ge: numeric ordering when both sides parse
// as a number, else lexical ordering via String(). Bools and Arrays/Objects
// are refused outright — see unorderable.
func orderValues(a, b value.Value) (int, error) {
	if a.IsMissing() {
		return 0, a.MissingErr()
	}
	if b.IsMissing() {
		return 0, b.MissingErr()
	}
	if unorderable(a.Kind()) || unorderable(b.Kind()) {
		return 0, fmt.Errorf("comparison not supported for %s and %s", a.Kind(), b.Kind())
	}
	if an, aok := asNumber(a); aok {
		if bn, bok := asNumber(b); bok {
			return an.Cmp(bn), nil
		}
	}
	return strings.Compare(a.String(), b.String()), nil
}

func templateEq(arg1 any, args ...any) (bool, error) {
	if len(args) == 0 {
		return false, fmt.Errorf("missing argument for comparison")
	}
	v1 := coerce(arg1)
	for _, a := range args {
		eq, err := equalValues(v1, coerce(a))
		if err != nil {
			return false, err
		}
		if eq {
			return true, nil
		}
	}
	return false, nil
}

func templateNe(arg1, arg2 any) (bool, error) {
	eq, err := templateEq(arg1, arg2)
	if err != nil {
		return false, err
	}
	return !eq, nil
}

func templateLt(arg1, arg2 any) (bool, error) {
	cmp, err := orderValues(coerce(arg1), coerce(arg2))
	if err != nil {
		return false, err
	}
	return cmp < 0, nil
}

func templateLe(arg1, arg2 any) (bool, error) {
	cmp, err := orderValues(coerce(arg1), coerce(arg2))
	if err != nil {
		return false, err
	}
	return cmp <= 0, nil
}

func templateGt(arg1, arg2 any) (bool, error) {
	cmp, err := orderValues(coerce(arg1), coerce(arg2))
	if err != nil {
		return false, err
	}
	return cmp > 0, nil
}

func templateGe(arg1, arg2 any) (bool, error) {
	cmp, err := orderValues(coerce(arg1), coerce(arg2))
	if err != nil {
		return false, err
	}
	return cmp >= 0, nil
}

// adaptFilter wraps a value.Filter for text/template. The piped parameter
// must be declared `any`, not value.Value: a missing var reaches here as an
// invalid reflect.Value, and template's validateType only lets that through
// for a nil-able parameter type — a struct type (value.Value) fails with
// "invalid value; expected value.Value", which would break {{ .MISSING |
// default "x" }}. coerce normalizes whatever text/template hands us — a raw
// string literal, that missing-var nil, or a prior filter's Value result —
// before the filter itself runs.
// adaptFilter's name parameter gates the one missing-sentinel exemption:
// default is the sole filter allowed to see a deferred "path not found"
// value (see value.Missing) — every other filter never runs at all when an
// argument is missing, raising the deferred error here instead so it
// surfaces before the filter's own body could stringify or otherwise
// consume the sentinel.
func adaptFilter(name string, filter value.Filter) func(...any) (value.Value, error) {
	return func(args ...any) (value.Value, error) {
		coerced := make([]value.Value, len(args))
		for i, arg := range args {
			coerced[i] = coerce(arg)
		}
		if name != "default" {
			for _, a := range coerced {
				if a.IsMissing() {
					return value.Value{}, a.MissingErr()
				}
			}
		}
		return filter(coerced)
	}
}

func coerce(arg any) value.Value {
	switch typed := arg.(type) {
	case nil:
		return value.Nil()
	case value.Value:
		return typed
	case string:
		return value.Str(typed)
	default:
		return value.Str(fmt.Sprint(typed))
	}
}

// templateCache holds parsed templates keyed by source string. EvalTemplate
// is called per var/condition/dir template, often repeatedly for the same
// template text under loops — reparsing every call showed up as overhead
// under loop-heavy tasks. A parsed *template.Template is safe to Execute
// concurrently once built, so callers only ever race on the initial parse,
// which sync.Map.LoadOrStore resolves by keeping whichever copy won.
var templateCache sync.Map // string -> *template.Template

func parseTemplateCached(tmpl string) (*template.Template, error) {
	if cached, ok := templateCache.Load(tmpl); ok {
		return cached.(*template.Template), nil
	}
	// Cache keyed on the original (pre-rewrite) source, not the rewritten
	// one — so a repeated EvalTemplate/EvalValue call for the same task-file
	// template text pays the rewrite cost once, same as it already pays the
	// parse cost once.
	rewritten, err := rewriteAccessors(tmpl)
	if err != nil {
		return nil, err
	}
	parsed, err := template.New("").Funcs(templateFuncs).Parse(rewritten)
	if err != nil {
		return nil, plainTemplateError(err)
	}
	actual, _ := templateCache.LoadOrStore(tmpl, parsed)
	return actual.(*template.Template), nil
}

// EvalTemplate renders tmpl to text. vars is passed as the template's dot —
// value.Value implements fmt.Stringer, so {{ .VAR }} prints exactly what
// Value.String() returns with no conversion needed. Use EvalValue instead
// when the result should keep its type rather than flatten to text.
//
// A missing accessor path (value.Missing) that reaches bare render position
// — no filter chain at all, so adaptFilter's guard never ran — still leaves
// Value.String() returning a poison marker rather than "". This is the one
// place that scans for it and turns it into the real, deferred error it
// always was.
func EvalTemplate(tmpl string, vars map[string]value.Value) (string, error) {
	parsed, err := parseTemplateCached(tmpl)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	if err := parsed.Execute(&buf, vars); err != nil {
		return "", plainTemplateError(err)
	}
	out := buf.String()
	if msg, ok := value.ScanMissing(out); ok {
		return "", fmt.Errorf("%s", msg)
	}
	return out, nil
}

// ResolveItems renders a literal list, or else the value from evaluates to,
// into a []value.Value, each item still typed — a reference resolving to a
// real Array keeps its typed elements instead of stringifying them first.
// from is the parsed source field's Value (literal.Expr.Value); nil means
// none. Used by execFor (loop: ITEM) and execFor's matrix form.
func ResolveItems(fromList []string, from func(map[string]value.Value) (value.Value, error), vars map[string]value.Value, ctxName string) ([]value.Value, error) {
	if len(fromList) > 0 {
		items := make([]value.Value, 0, len(fromList))
		for _, item := range fromList {
			rendered, err := EvalValue(item, vars)
			if err != nil {
				return nil, fmt.Errorf("%s from item: %w", ctxName, err)
			}
			items = append(items, rendered)
		}
		return items, nil
	}
	if from != nil {
		rendered, err := from(vars)
		if err != nil {
			return nil, fmt.Errorf("%s from template: %w", ctxName, err)
		}
		return ItemsFromValue(rendered), nil
	}
	return nil, nil
}

// ItemsFromValue turns a resolved Value into an item list for loop:/options:
// iteration: an Array's elements, typed; a Nil or empty String, zero items
// (nothing to iterate); anything else (including a plain String — even one
// that looks like JSON text but was never captured as such) is a single
// item, matching Capture's sniff-once discipline instead of re-parsing it.
func ItemsFromValue(v value.Value) []value.Value {
	if v.Kind() == value.KindArray {
		arr := v.Any().([]any)
		items := make([]value.Value, len(arr))
		for i, elem := range arr {
			items[i] = value.Of(elem)
		}
		return items
	}
	if v.IsEmpty() {
		return nil
	}
	return []value.Value{v}
}

// ResolveItemStrings is ResolveItems for callers that need plain text — get:
// options: displays and compares choices as strings, so typed elements are
// stringified after resolution rather than never being resolved typed.
func ResolveItemStrings(fromList []string, from func(map[string]value.Value) (value.Value, error), vars map[string]value.Value, ctxName string) ([]string, error) {
	items, err := ResolveItems(fromList, from, vars, ctxName)
	if err != nil {
		return nil, err
	}
	strs := make([]string, len(items))
	for i, item := range items {
		strs[i] = item.String()
	}
	return strs, nil
}

// templateNoise is the position and call context text/template puts in front
// of an error: `template: :1:8: executing "" at <upper .X>: error calling
// upper: `. It says nothing a taskfile author can act on.
var templateNoise = regexp.MustCompile(`^template: [^:]*:\d+(:\d+)?: (executing "[^"]*" at <[^>]*>: )?(error calling \w+: )?`)

// plainTemplateError strips templateNoise from err's message, keeping err
// unwrappable.
func plainTemplateError(err error) error {
	msg := templateNoise.ReplaceAllString(err.Error(), "")
	if msg == err.Error() {
		return err
	}
	return plainError{msg: msg, err: err}
}

type plainError struct {
	msg string
	err error
}

func (e plainError) Error() string { return e.msg }
func (e plainError) Unwrap() error { return e.err }
