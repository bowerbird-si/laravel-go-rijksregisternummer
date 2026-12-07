package rrn_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// What fmt and slog promise for a Number, and where they stop. A Number
// redacts itself wherever fmt reaches it: as a value, through a pointer, and
// in an exported field at any depth, as long as no unexported field that is
// not an embedded struct is on the way, with every verb fmt hands to the
// type. fmt prints its raw bytes where it does not reach it:
//
//   - with a verb it keeps for itself. %T gives the type's name only. %p shows
//     the bytes of a Number, of a struct and of an array that holds it, and
//     only the address of a pointer, a slice or a map. Outside fmt.Errorf,
//     and in it for a value that is not an error, %w shows the bytes of every
//     value that holds the Number by value, a pointer to a Number included.
//   - in a bad-verb diagnostic, %!verb(type=value), which prints value as
//     reflection sees it, with no method asked. That is how a pointer inside a
//     struct, a slice or a map answers a verb for basic types, such as %s,
//     when it points to another value than a Number: a pointer to a struct
//     with a Number field answers %s with the bytes.
//   - in an unexported field of a struct that has no method of its own: every
//     verb but %T shows the bytes, %v without a diagnostic, %s as the digits.
//   - behind an unexported field that is not an embedded struct: fmt gets no
//     method there, so an exported Number in it prints as bytes with %v.
//
// The tests below pin each side of that line. The limits are documented in
// docs/security.md: when one changes, look at its wording again.

// exported has a Number in an exported field, so fmt reaches it.
type exported struct {
	Number rrn.Number
	Detail string
}

// onlyString has a Number in an unexported field and a String method. That
// covers %v, %s, %+v and, through the string, %x, %X and %q.
type onlyString struct {
	number rrn.Number
}

func (s onlyString) String() string { return "number:" + s.number.String() }

// redacting has a Number in an unexported field and decides itself what fmt
// and slog print.
type redacting struct {
	number rrn.Number
}

func (r redacting) String() string { return "number:" + r.number.String() }

// Format is called for every verb fmt hands to the type, so no verb can get
// behind String.
func (r redacting) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, r.String()) }

func (r redacting) GoString() string { return "redacting{" + r.number.String() + "}" }

func (r redacting) LogValue() slog.Value { return slog.StringValue(r.String()) }

// handedVerbs are the verbs fmt hands to a type's Format method. %p and %w
// are not among them.
var handedVerbs = []string{
	"%v", "%s", "%+v", "%#v", "%d", "%c", "%x", "%X", "%q", "%o", "%O", "%b", "%U", "%e", "%g", "%t", "%10v", "%-10d", "%!v",
}

// pointerVerbs are the verbs that print a pointer without a bad-verb
// diagnostic: %v prints the value it points to, the others print the address.
var pointerVerbs = []string{"%v", "%+v", "%#v", "%d", "%x", "%X", "%o", "%b"}

// stringVerbs are the verbs fmt answers with a Stringer's string: the string
// itself, or its hexadecimal or quoted form.
var stringVerbs = []string{"%v", "%s", "%+v", "%x", "%X", "%q"}

// codeShapes are the shapes fmt gives the bytes of the digits when it prints
// a Number as an array of bytes: decimal, hexadecimal, octal, binary and rune
// codes.
var codeShapes = []string{"%d", "0x%x", "%o", "0o%o", "%b", "U+%04X"}

// words matches a run of letters with the digits glued to it. fmt puts such
// runs inside a bad-verb diagnostic, between the decimal codes: uint8 in
// "%!e(uint8=57)". The other code shapes never follow a digit, so only the
// decimal pattern has them removed.
var words = regexp.MustCompile(`[A-Za-z_]+[0-9]*`)

// showsNumber reports whether out has the digits of n in it, in any of the
// shapes fmt gives them: the digits themselves, the human format, the bytes
// of the digits as a hexadecimal string, and their codes in order, spaced,
// padded or inside a diagnostic.
func showsNumber(out string, n rrn.Number) bool {
	d := n.Digits()
	if d == "" {
		return false
	}
	if strings.Contains(out, d) || strings.Contains(out, n.HumanFormat()) {
		return true
	}
	raw := []byte(d)
	if codes := hex.EncodeToString(raw); strings.Contains(out, codes) || strings.Contains(out, strings.ToUpper(codes)) {
		return true
	}
	codesOf := func(shape string) []string {
		codes := make([]string, len(raw))
		for i, b := range raw {
			codes[i] = fmt.Sprintf(shape, b)
		}
		return codes
	}
	for _, shape := range codeShapes {
		text := out
		if shape == "%d" {
			text = words.ReplaceAllString(out, " ")
		}
		if matchCodes(text, codesOf(shape)) {
			return true
		}
	}
	// The digits one by one, as %c gives a byte.
	return matchCodes(out, codesOf("%c"))
}

// matchCodes reports whether out has the codes in order, each two neighbours
// separated by characters that are not digits: fmt puts punctuation and
// padding between them.
func matchCodes(out string, codes []string) bool {
	pattern := make([]string, len(codes))
	for i, c := range codes {
		pattern[i] = regexp.QuoteMeta(c)
	}
	return regexp.MustCompile(strings.Join(pattern, `[^0-9]+`)).MatchString(out)
}

// assertNoLeak fails when out shows the number. It never prints out: a
// failing check must not copy a number into a log.
func assertNoLeak(t *testing.T, out string, n rrn.Number) {
	t.Helper()
	if showsNumber(out, n) {
		t.Error("the output shows the number")
	}
}

// assertRawBytes fails unless out shows the bytes of n: a documented limit.
func assertRawBytes(t *testing.T, out string, n rrn.Number) {
	t.Helper()
	if !showsNumber(out, n) {
		t.Error("the output does not show the raw bytes: fmt changed, so the documented limit is out of date")
	}
}

// shape is a way a Number can sit in a value. The tests and the guide name
// the same shapes.
type shape struct {
	name string
	v    any
	// address: %p prints an address for this shape, a pointer, a slice or a
	// map. A struct and an array get a diagnostic instead.
	address bool
	// pointersInside: a pointer inside a struct, a slice or a map. In a
	// diagnostic fmt prints it as an address, without what it points to.
	pointersInside bool
	// diagnostic: a verb for basic types, such as %s, gets a diagnostic for
	// this shape. fmt reaches what the pointer points to with %v only. A
	// pointer to a Number is not such a shape: it has a Format method.
	diagnostic bool
}

func shapes(n rrn.Number) []shape {
	e := exported{Number: n, Detail: "x"}
	return []shape{
		{"the value", n, false, false, false},
		{"a pointer to it", &n, true, false, false},
		{"a struct with an exported field", e, false, false, false},
		{"a pointer to such a struct", &e, true, false, false},
		{"a slice of Numbers", []rrn.Number{n}, true, false, false},
		{"an array of Numbers", [2]rrn.Number{n, {}}, false, false, false},
		{"a map of Numbers", map[string]rrn.Number{"a": n}, true, false, false},
		{"a slice of pointers to Numbers", []*rrn.Number{&n}, true, true, false},
		{"a slice of structs", []exported{e}, true, false, false},
		{"a map of structs", map[string]exported{"a": e}, true, false, false},
		{"a struct in a struct", struct{ E exported }{e}, false, false, false},
		{"a struct with a pointer to a struct", struct{ P *exported }{&e}, false, true, true},
		{"a slice of pointers to structs", []*exported{&e}, true, true, true},
		{"a map of pointers to structs", map[string]*exported{"a": &e}, true, true, true},
	}
}

func TestFmtNeverPrintsANumber(t *testing.T) {
	n := aNumber(t)

	// Every verb fmt hands to the type gives what String gives: the digits
	// cannot be had by picking another verb, such as %d or %c.
	for _, verb := range handedVerbs {
		assertNoLeak(t, fmt.Sprintf(verb, n), n)
	}
	for _, verb := range []string{"%v", "%s", "%+v", "%#v", "%d", "%c", "%t"} {
		if got := fmt.Sprintf(verb, n); got != "xx.xx.xx-xxx.xx" {
			t.Errorf("fmt.Sprintf(%q) did not give the redacted form", verb)
		}
	}
	if got := fmt.Sprintf("%T", n); got != "rrn.Number" {
		t.Errorf("%%T = %q, want rrn.Number", got)
	}

	// Every shape, verb by verb. Where a verb for basic types gets a
	// diagnostic, %v and the address verbs are the ones without.
	for _, s := range shapes(n) {
		verbs := handedVerbs
		if s.diagnostic {
			verbs = pointerVerbs
		}
		for _, verb := range verbs {
			if out := fmt.Sprintf(verb, s.v); showsNumber(out, n) {
				t.Errorf("%s shows the number under %q", s.name, verb)
			}
		}
	}

	// A struct that decides itself what is printed, although its field is
	// unexported.
	for _, verb := range handedVerbs {
		assertNoLeak(t, fmt.Sprintf(verb, redacting{number: n}), n)
		assertNoLeak(t, fmt.Sprintf(verb, struct{ R redacting }{redacting{number: n}}), n)
	}
	if got := fmt.Sprint(exported{Number: n, Detail: "x"}); got != "{xx.xx.xx-xxx.xx x}" {
		t.Error("fmt.Sprint of a struct with an exported Number field did not give the redacted form")
	}
	if got := fmt.Sprint(redacting{number: n}); got != "number:xx.xx.xx-xxx.xx" {
		t.Error("fmt.Sprint of a struct with a Format method did not go through it")
	}
	if got := n.String(); got != "xx.xx.xx-xxx.xx" {
		t.Errorf("String() = %q", got)
	}
	// The number is there for code that asks for it.
	if n.Digits() != pick(t, keyMale).Value || n.HumanFormat() != human(n.Digits()) {
		t.Error("HumanFormat or Digits is not what the inventory and the format give")
	}
}

// holdsError is an error that holds a Number and says nothing of it.
type holdsError struct{ number rrn.Number }

func (e holdsError) Error() string { return "fixture error" }

// formatsError is an error with a Format method of its own.
type formatsError struct{ number rrn.Number }

func (e formatsError) Error() string { return "fixture error" }

// Format is what fmt calls first for an operand, in fmt.Errorf with %w too.
func (e formatsError) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "formatted") }

// An error without a Format method is asked for its message with %v, %s, %x,
// %q, and with %w in fmt.Errorf, not for its fields. The other verbs print it
// as reflection sees its fields, and so does %w in fmt.Sprintf: here the
// Number is in an unexported field, so they show the bytes. An error with a
// Format method gives that with %w in fmt.Errorf.
func TestAnErrorHoldingANumberPrintsItsMessage(t *testing.T) {
	n := aNumber(t)
	e := holdsError{number: n}
	for _, verb := range []string{"%v", "%s", "%+v", "%x", "%X", "%q"} {
		if got, want := fmt.Sprintf(verb, e), fmt.Sprintf(verb, "fixture error"); got != want {
			t.Errorf("fmt.Sprintf(%q) of the error gave something else than its message", verb)
		}
	}
	if got := fmt.Errorf("saved: %w", e).Error(); got != "saved: fixture error" {
		t.Error("fmt.Errorf with %w of the error gave something else than its message")
	}
	for _, verb := range []string{"%#v", "%d", "%" + "p", "%" + "w"} {
		assertRawBytes(t, fmt.Sprintf(verb, e), n)
	}
	if got, want := fmt.Errorf("saved: %w", formatsError{number: n}).Error(), "saved: formatted"; got != want {
		t.Errorf("fmt.Errorf with the wrapping verb of an error with a Format method gave %q, want %q", got, want)
	}
}

// TestFmtPrintsRawBytesWhereItCannotReachTheNumber pins the documented limits
// of the redaction. If fmt changes, this fails and the guide's wording is
// looked at again.
func TestFmtPrintsRawBytesWhereItCannotReachTheNumber(t *testing.T) {
	n := aNumber(t)

	// 1. A verb fmt keeps for itself. The two verbs are built at run time: go
	// vet refuses them in a format string.
	p, w := "%"+"p", "%"+"w"
	for _, s := range shapes(n) {
		// %p prints an address for a pointer, a slice or a map, and a
		// diagnostic for a struct or an array. The diagnostic shows a pointer
		// inside as an address.
		if s.address || s.pointersInside {
			assertNoLeak(t, fmt.Sprintf(p, s.v), n)
		} else {
			assertRawBytes(t, fmt.Sprintf(p, s.v), n)
		}
		// %w is a diagnostic for every value, which shows a pointer inside as
		// an address.
		if s.pointersInside {
			assertNoLeak(t, fmt.Sprintf(w, s.v), n)
		} else {
			assertRawBytes(t, fmt.Sprintf(w, s.v), n)
		}
	}
	// In fmt.Errorf, %w is for an error.
	assertRawBytes(t, fmt.Errorf("saved "+w, n).Error(), n)
	assertRawBytes(t, fmt.Errorf("saved "+p, n).Error(), n)

	// 2. A bad-verb diagnostic for a pointer inside a struct, a slice or a
	// map: fmt prints the value it points to as reflection sees it.
	for _, s := range shapes(n) {
		if !s.diagnostic {
			continue
		}
		for _, verb := range []string{"%s", "%t", "%q", "%c"} {
			assertRawBytes(t, fmt.Sprintf(verb, s.v), n)
		}
	}

	// 3. An unexported field of a struct that has no Format method: every
	// verb, in one shape or another, %p and %w included. %T gives the type.
	type hidden struct{ number rrn.Number }
	for _, verb := range append(append([]string{}, handedVerbs...), p, w) {
		assertRawBytes(t, fmt.Sprintf(verb, hidden{number: n}), n)
	}
	assertNoLeak(t, fmt.Sprintf("%T", hidden{number: n}), n)
	// A String method alone covers the string verbs. Every other verb goes
	// around it.
	for _, verb := range stringVerbs {
		assertNoLeak(t, fmt.Sprintf(verb, onlyString{number: n}), n)
	}
	for _, verb := range []string{"%d", "%c", "%t", "%#v", "%U", "%O", "%o", "%b", "%e"} {
		assertRawBytes(t, fmt.Sprintf(verb, onlyString{number: n}), n)
	}

	// The hard boundary: String() gives a string, and no verb gets behind a
	// string. Pass it when the format string is not under your control.
	for _, verb := range append(append([]string{}, handedVerbs...), p, w) {
		assertNoLeak(t, fmt.Sprintf(verb, n.String()), n)
	}
}

// TestFmtDoesNotReachANumberBehindAnUnexportedField pins where the way to an
// exported field stops fmt: at an unexported field that is not an embedded
// struct. It asks no method from there on, and prints the bytes with every
// verb it hands to the type. An unexported embedded struct is not such a
// field: fmt reaches the exported field through it.
func TestFmtDoesNotReachANumberBehindAnUnexportedField(t *testing.T) {
	n := aNumber(t)
	e := exported{Number: n, Detail: "x"}
	for _, verb := range handedVerbs {
		assertRawBytes(t, fmt.Sprintf(verb, struct{ in exported }{in: e}), n)
		assertNoLeak(t, fmt.Sprintf(verb, struct{ exported }{e}), n)
	}
}

func TestSlogNeverLogsANumber(t *testing.T) {
	n := aNumber(t)
	var text, json bytes.Buffer
	// The text handler formats values as fmt does, so it reaches a Number
	// inside a slice or a struct with exported fields.
	slog.New(slog.NewTextHandler(&text, nil)).
		Info("saved a person", "n", n, "p", &n, "many", []rrn.Number{n}, "e", exported{Number: n}, "r", redacting{number: n})
	// The JSON handler marshals every value that is not the Number itself, or
	// a type with LogValue: see TestSlogJsonHandlerMarshalsAnEnclosingValue.
	slog.New(slog.NewJSONHandler(&json, nil)).
		Info("saved a person", "n", n, "p", &n, "r", redacting{number: n})

	assertNoLeak(t, text.String(), n)
	assertNoLeak(t, json.String(), n)
	if !strings.Contains(text.String(), "xx.xx.xx-xxx.xx") || !strings.Contains(json.String(), "xx.xx.xx-xxx.xx") {
		t.Error("the redacted form is not in the log lines")
	}
}

// textMarshaling has a Number in an exported field and marshals to a text of
// its own.
type textMarshaling struct{ Number rrn.Number }

func (m textMarshaling) MarshalText() ([]byte, error) { return []byte("text-method"), nil }

// logged runs one record with v as the value of the attribute "v", through
// each built-in handler, and gives the text line and the JSON line's
// attributes by name.
func logged(t *testing.T, v any) (string, map[string]json.RawMessage) {
	t.Helper()
	var textOut, jsonOut bytes.Buffer
	slog.New(slog.NewTextHandler(&textOut, nil)).Info("saved a person", "v", v)
	slog.New(slog.NewJSONHandler(&jsonOut, nil)).Info("saved a person", "v", v)
	var line map[string]json.RawMessage
	if err := json.Unmarshal(jsonOut.Bytes(), &line); err != nil {
		t.Fatal("the JSON handler's line is not a JSON object")
	}
	return textOut.String(), line
}

// attributes gives every attribute value of a JSON log line, as text.
func attributes(line map[string]json.RawMessage) string {
	values := make([]string, 0, len(line))
	for _, v := range line {
		values = append(values, string(v))
	}
	return strings.Join(values, " ")
}

// TestSlogJsonHandlerMarshalsAnEnclosingValue is a documented limit. The JSON
// handler marshals a slice or a struct, and MarshalText writes the number.
// Log such a value by its fields, or give it a LogValue method. Each shape is
// logged in a record of its own, and its own attribute is read back.
func TestSlogJsonHandlerMarshalsAnEnclosingValue(t *testing.T) {
	n := aNumber(t)
	for name, v := range map[string]any{
		"a slice of Numbers":              []rrn.Number{n},
		"a struct with an exported field": exported{Number: n},
		"a pointer to such a struct":      &exported{Number: n},
	} {
		text, line := logged(t, v)
		if !strings.Contains(string(line["v"]), n.HumanFormat()) {
			t.Errorf("for %s: the JSON handler no longer writes the number: the guide's limit is out of date", name)
		}
		assertNoLeak(t, text, n)
	}
}

// TestSlogHandlersOfAValueWithAnUnexportedNumber is the third documented
// limit. The text handler formats an ordinary struct as fmt does, and prints
// the bytes of a Number in an unexported field. The JSON handler marshals the
// value, leaves the field out, and keeps the attribute. Each shape is logged
// in a record of its own.
func TestSlogHandlersOfAValueWithAnUnexportedNumber(t *testing.T) {
	n := aNumber(t)
	type hidden struct{ number rrn.Number }
	for name, v := range map[string]any{
		"a struct with an unexported field": hidden{number: n},
		"a pointer to it":                   &hidden{number: n},
	} {
		text, line := logged(t, v)
		assertRawBytes(t, text, n)
		if got := string(line["v"]); got != "{}" {
			t.Errorf("for %s: the JSON handler writes %s for the value, and not an empty object", name, got)
		}
	}
}

// jsonError is an error that marshals to JSON of its own.
type jsonError struct{ number rrn.Number }

func (e jsonError) Error() string { return "fixture error" }

func (e jsonError) MarshalJSON() ([]byte, error) { return []byte(`{"ok":true}`), nil }

// TestSlogHandlersWriteWhatAMethodOfTheValueSays pins the other cases the
// guide names: the text handler writes the text of a TextMarshaler before it
// formats the value; both handlers write an error's message; and the JSON
// handler writes an error's own JSON when it has a MarshalJSON method. None
// of them shows the Number.
func TestSlogHandlersWriteWhatAMethodOfTheValueSays(t *testing.T) {
	n := aNumber(t)
	text, line := logged(t, textMarshaling{Number: n})
	if !strings.Contains(text, "v=text-method") || string(line["v"]) != `"text-method"` {
		t.Error("the handlers no longer write a TextMarshaler's text: the guide's description is out of date")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
	text, line = logged(t, holdsError{number: n})
	if !strings.Contains(text, `v="fixture error"`) || string(line["v"]) != `"fixture error"` {
		t.Error("the handlers no longer write an error's message: the guide's description is out of date")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
	text, line = logged(t, jsonError{number: n})
	if !strings.Contains(text, `v="fixture error"`) || string(line["v"]) != `{"ok":true}` {
		t.Error("the handlers no longer write an error with a MarshalJSON method as the guide says: its message on the text line, and its JSON on the JSON line")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
}
