package rrn_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// exported has a Number in an exported field, so fmt and slog's text handler
// can reach it.
type exported struct {
	Number rrn.Number
	Detail string
}

// redacting holds a Number in an unexported field and has a String method:
// the fix the guide names for such a struct.
type redacting struct {
	number rrn.Number
}

func (r redacting) String() string { return "number:" + r.number.String() }

// leakForms are the ways a number could show up in output: its digits, its
// human format, the digits spaced and slashed as the parser reads them, and
// the byte array as fmt prints a value whose methods it cannot call.
func leakForms(n rrn.Number) []string {
	d := n.Digits()
	codes := fmt.Sprint([]byte(d))
	return []string{
		d,
		n.HumanFormat(),
		d[:2] + " " + d[2:4] + " " + d[4:6] + " " + d[6:9] + " " + d[9:],
		d[:2] + "." + d[2:4] + "." + d[4:6] + "-" + d[6:9] + "." + d[9:],
		d[:4] + "/" + d[4:],
		strings.TrimSuffix(strings.TrimPrefix(codes, "["), "]"),
	}
}

// assertNoLeak fails when out contains a form of n. It never prints out: a
// failing check must not copy a number into a log.
func assertNoLeak(t *testing.T, out string, n rrn.Number) {
	t.Helper()
	for i, form := range leakForms(n) {
		if strings.Contains(out, form) {
			t.Errorf("the output contains the number (form %d)", i)
			return
		}
	}
}

func TestFmtNeverPrintsANumber(t *testing.T) {
	n := samples[0].parsed(t)

	// Every verb gives what String gives: the digits cannot be had by picking
	// another verb, such as %d or %c.
	for _, verb := range []string{"%v", "%s", "%+v", "%#v", "%d", "%c", "%x", "%X", "%q", "%o", "%O", "%b", "%U", "%e", "%g", "%10v", "%-10d"} {
		assertNoLeak(t, fmt.Sprintf(verb, n), n)
	}
	for _, verb := range []string{"%v", "%s", "%+v", "%#v", "%d", "%c"} {
		if got := fmt.Sprintf(verb, n); got != "xx.xx.xx-xxx.xx" {
			t.Errorf("fmt.Sprintf(%q) did not give the redacted form", verb)
		}
	}
	if got := fmt.Sprintf("%T", n); got != "rrn.Number" {
		t.Errorf("the type is no longer printed: %q", got)
	}

	e := exported{Number: n, Detail: "x"}
	for _, out := range []string{
		fmt.Sprint(n), fmt.Sprint(&n),
		fmt.Sprint([]rrn.Number{n}), fmt.Sprint([2]rrn.Number{n, {}}),
		fmt.Sprint(map[string]rrn.Number{"a": n}),
		fmt.Sprintf("%v|%+v|%#v|%s", e, e, e, e),
		fmt.Sprint([]exported{e}), fmt.Sprint(map[string]exported{"a": e}),
		fmt.Sprint(struct{ E exported }{e}), fmt.Sprint(struct{ P *exported }{&e}),
	} {
		assertNoLeak(t, out, n)
	}
	if got := fmt.Sprint(e); got != "{xx.xx.xx-xxx.xx x}" {
		t.Error("fmt.Sprint of a struct with an exported Number field did not give the redacted form")
	}
	if got := n.String(); got != "xx.xx.xx-xxx.xx" {
		t.Errorf("String() = %q", got)
	}
	// The number is there for code that asks for it.
	if n.HumanFormat() != "71.03.08-997.13" || n.Digits() != "71030899713" {
		t.Errorf("HumanFormat = %q, Digits = %q", n.HumanFormat(), n.Digits())
	}
}

// TestFmtPrintsRawBytesInAnUnexportedField is the documented limit of the
// redaction. fmt cannot call the methods of a value in an unexported field of
// another struct, and prints the raw bytes. The guide says to keep such a
// struct out of fmt, or to give it a String method. If this test fails, fmt
// changed: read the guide's wording again.
func TestFmtPrintsRawBytesInAnUnexportedField(t *testing.T) {
	type hidden struct {
		number rrn.Number
	}
	n := samples[0].parsed(t)
	out := fmt.Sprint(hidden{number: n})
	if !strings.Contains(out, leakForms(n)[5]) {
		t.Error("fmt no longer prints the raw bytes of a Number in an unexported field: the guide's limit is out of date")
	}
	// With a String method, the struct decides.
	if got := fmt.Sprint(redacting{number: n}); got != "number:xx.xx.xx-xxx.xx" {
		t.Error("a struct with a String method did not print through it")
	}
}

func TestSlogNeverLogsANumber(t *testing.T) {
	n := samples[0].parsed(t)
	var text, json bytes.Buffer
	// The text handler formats values as fmt does, so it reaches a Number
	// inside a slice or a struct with exported fields.
	slog.New(slog.NewTextHandler(&text, nil)).
		Info("saved a person", "n", n, "p", &n, "many", []rrn.Number{n}, "e", exported{Number: n})
	// The JSON handler marshals every value that is not the Number itself:
	// see TestSlogJsonHandlerMarshalsAnEnclosingValue.
	slog.New(slog.NewJSONHandler(&json, nil)).Info("saved a person", "n", n, "p", &n)

	assertNoLeak(t, text.String(), n)
	assertNoLeak(t, json.String(), n)
	if !strings.Contains(text.String(), "xx.xx.xx-xxx.xx") || !strings.Contains(json.String(), "xx.xx.xx-xxx.xx") {
		t.Error("the redacted form is not in the log lines")
	}
}

// TestSlogJsonHandlerMarshalsAnEnclosingValue is the other documented limit.
// The JSON handler marshals a slice or a struct, and MarshalText writes the
// number. Log such a value by its fields, or give it a LogValue method.
func TestSlogJsonHandlerMarshalsAnEnclosingValue(t *testing.T) {
	n := samples[0].parsed(t)
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).
		Info("saved a person", "many", []rrn.Number{n}, "e", exported{Number: n})
	if !strings.Contains(out.String(), n.HumanFormat()) {
		t.Error("the JSON handler no longer marshals an enclosing value: the guide's limit is out of date")
	}
}
