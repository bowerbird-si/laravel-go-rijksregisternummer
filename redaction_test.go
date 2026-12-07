package rrn_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// The package promises one thing about printing: its own printing methods never
// give the number. String, GoString, Format and LogValue return xx.xx.xx-xxx.xx
// for a number, so fmt prints that for a Number with every verb it hands to the
// type, and slog's built-in handlers log it for a Number given as an attribute.
// TestEachPrintingMethodNeverGivesTheNumber, TestFmtNeverPrintsANumber and
// TestSlogNeverLogsANumber pin that. A failure prints what was looked for, never
// what was got: a regression must not copy a number into a log.
//
// Beyond the promise, the later tests pin how fmt and slog treat a Number
// today, so that a change in Go is seen and docs/security.md is read again.
// They are no promises of the package:
//
//   - with a verb fmt keeps for itself, %p, and with %w outside fmt.Errorf,
//     fmt writes a diagnostic that shows the bytes of a Number, of a struct
//     and of an array that holds it; a pointer, a slice or a map shows as an
//     address.
//   - in a diagnostic fmt asks no method, so a pointer inside a struct, a
//     slice or a map given a verb that no method of its type answers shows
//     the struct as reflection sees it, the bytes of a Number field included.
//     In an exported field a Format method answers every verb, and String and
//     Error answer %v, %s, %x, %X and %q; in an unexported one no method is
//     asked.
//   - in an unexported field of a struct that has no method of its own, every
//     verb but %T shows the bytes; behind an unexported field that is not an
//     embedded struct too, with every verb.
//   - slog's JSON handler writes the number of a Number in an exported field of
//     a value it marshals.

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

// promisedVerbs are spellings of the verbs fmt hands to a type's Format
// method: every verb of the package that takes an argument, with flags, a
// width and a precision on some, and two verbs that fit nothing. %T, %p
// and %w are not among them. promisedFormats has many more.
var promisedVerbs = []string{
	"%v", "%+v", "%-v", "%#v", "%5v", "%-5v", "%05v", "%.2v",
	"%s", "%+s", "%5s", "%-5s",
	"%x", "%+x", "% x", "%-x", "%05x", "%.2x", "%X", "%#X",
	"%q", "%+q", "%#q", "%.2q",
	"%d", "%+d", "%-d", "% d", "%5d", "%-5d", "%05d", "%.2d",
	"%c", "%+c", "%5c", "%U", "%+U", "%#U", "%5U",
	"%o", "%+o", "%#o", "%O", "%5o", "%b", "%+b", "%#b", "%5b",
	"%e", "%+e", "%-e", "%5e", "%.2e", "%E", "%.2E",
	"%f", "%+f", "%-f", "%5f", "%05f", "%.2f", "%F", "%.2F",
	"%g", "%+g", "%.2g", "%G", "%.2G",
	"%t", "%+t", "%5t",
	"%k", "%µ",
}

// promisedFormats are many spellings of the verbs fmt hands to a type's
// Format method: each letter but T, p and w, and three verbs that are not
// ASCII, µ, é and 日, behind every pair of flags at most, with a width and
// a precision or without, 4,992 of them. A loop makes them.
func promisedFormats() []string {
	var verbs []rune
	for letter := rune('a'); letter <= 'z'; letter++ {
		if letter != 'p' && letter != 'w' {
			verbs = append(verbs, letter)
		}
	}
	for letter := rune('A'); letter <= 'Z'; letter++ {
		if letter != 'T' {
			verbs = append(verbs, letter)
		}
	}
	verbs = append(verbs, 'µ', 'é', '日')
	flags := []string{"", "+", "-", "#", " ", "0", "+-", "+#", "+ ", "+0", "-#", "- ", "-0", "# ", "#0", " 0"}
	var formats []string
	for _, f := range flags {
		for _, width := range []string{"", "3", "10"} {
			for _, precision := range []string{"", ".2"} {
				for _, verb := range verbs {
					formats = append(formats, "%"+f+width+precision+string(verb))
				}
			}
		}
	}
	return formats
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

// assertRawBytes fails unless out shows the bytes of n: a fact pinned here.
func assertRawBytes(t *testing.T, out string, n rrn.Number) {
	t.Helper()
	if !showsNumber(out, n) {
		t.Error("the output does not show the raw bytes: fmt changed, so what these tests pin is out of date")
	}
}

// shape is a way a Number can sit in a value. The tests name the shapes.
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
		t.Error("String() is not the redacted form")
	}
	// The number is there for code that asks for it.
	if n.Digits() != pick(t, keyMale).Value || n.HumanFormat() != human(n.Digits()) {
		t.Error("HumanFormat or Digits is not what the inventory and the format give")
	}
}

// TestEachPrintingMethodNeverGivesTheNumber calls each of the four methods
// itself, and fmt and slog for one value only. The other tests look for the
// digits in an output: a method can be wrong and leave the digits out all
// the same, by writing something else; and a log record with more than one
// value shows the mask whatever one attribute holds. fmt reaches GoString by
// no path while Format is there.
func TestEachPrintingMethodNeverGivesTheNumber(t *testing.T) {
	const mask = "xx.xx.xx-xxx.xx"
	n := aNumber(t)
	var zero rrn.Number

	for name, method := range map[string]func(rrn.Number) string{"String": rrn.Number.String, "GoString": rrn.Number.GoString} {
		if got := method(n); got != mask {
			t.Errorf("%s of a number is not the redacted form", name)
		}
		if got := method(zero); got != "" {
			t.Errorf("%s of the zero value is not empty", name)
		}
	}
	for _, c := range []struct {
		name string
		n    rrn.Number
		want string
	}{{"a number", n, mask}, {"the zero value", zero, ""}} {
		v := c.n.LogValue()
		if v.Kind() != slog.KindString || v.String() != c.want {
			t.Errorf("LogValue of %s is not a string that holds what was looked for", c.name)
		}
	}
	formats := append([]string{}, promisedVerbs...)
	formats = append(formats, promisedFormats()...)
	for _, verb := range formats {
		if got := fmt.Sprintf(verb, n); got != mask {
			t.Errorf("fmt with a verb it hands to the type does not give the redacted form for a number")
		}
		if got := fmt.Sprintf(verb, &n); got != mask {
			t.Errorf("fmt with a verb it hands to the type does not give the redacted form for a pointer to a number")
		}
		if got := fmt.Sprintf(verb, zero); got != "" {
			t.Errorf("fmt with a verb it hands to the type does not give an empty string for the zero value")
		}
		if got := fmt.Sprintf(verb, &zero); got != "" {
			t.Errorf("fmt with a verb it hands to the type does not give an empty string for a pointer to the zero value")
		}
	}
	// One attribute in a record of its own, through each built-in handler:
	// the attribute under its key, with the string as it is.
	pZero := &zero
	for name, v := range map[string]any{"a number": n, "a pointer to a number": &n} {
		text, line := logged(t, v)
		if !strings.HasSuffix(text, " v="+mask+"\n") || string(line["v"]) != `"`+mask+`"` {
			t.Errorf("a built-in handler does not log %s as the redacted string, alone in a record", name)
		}
	}
	for name, v := range map[string]any{"the zero value": zero, "a pointer to the zero value": pZero} {
		text, line := logged(t, v)
		if !strings.HasSuffix(text, " v=\"\"\n") || string(line["v"]) != `""` {
			t.Errorf("a built-in handler does not log %s as an empty string, alone in a record", name)
		}
	}
	// The methods that write the number on purpose: the human form, and
	// nothing for the zero value.
	if got, err := n.MarshalText(); err != nil || string(got) != n.HumanFormat() {
		t.Error("MarshalText of a number is not the human form")
	}
	if got, err := zero.MarshalText(); err != nil || len(got) != 0 {
		t.Error("MarshalText of the zero value is not empty")
	}
	if got, err := n.AppendText(nil); err != nil || string(got) != n.HumanFormat() {
		t.Error("AppendText of a number is not the human form")
	}
	if got, err := zero.AppendText(nil); err != nil || len(got) != 0 {
		t.Error("AppendText of the zero value is not empty")
	}
	// AppendText appends to what it is given: that stays as it is, before
	// the human form of a number, and alone for the zero value.
	if got, err := n.AppendText([]byte("x")); err != nil || string(got) != "x"+n.HumanFormat() {
		t.Error("AppendText of a number does not append the human form to what it is given")
	}
	if got, err := zero.AppendText([]byte("x")); err != nil || string(got) != "x" {
		t.Error("AppendText of the zero value does not leave what it is given as it is")
	}
}

// holdsError is an error that holds a Number and says nothing of it.
type holdsError struct{ number rrn.Number }

func (e holdsError) Error() string { return "fixture error" }

// stringError is an error with a String method too. For plain %v and %s,
// fmt asks an error for its message before it asks its String method.
type stringError struct{ number rrn.Number }

func (e stringError) Error() string { return "fixture error" }

func (e stringError) String() string { return "string method" }

// formatAndString is no error, and has a Format method and a String method
// with different texts.
type formatAndString struct{ number rrn.Number }

func (v formatAndString) String() string { return "string method" }

func (v formatAndString) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "format method") }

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
	// An error with a String method too: fmt asks its Error method, for
	// %v and %s and for %w in fmt.Errorf. Its String method is not asked.
	for _, verb := range []string{"%v", "%s"} {
		if got, want := fmt.Sprintf(verb, stringError{number: n}), "fixture error"; got != want {
			t.Errorf("fmt.Sprintf(%q) of an error with a String method gave something else than its message", verb)
		}
	}
	if got, want := fmt.Errorf("saved: %w", stringError{number: n}).Error(), "saved: fixture error"; got != want {
		t.Error("fmt.Errorf with the wrapping verb of an error with a String method gave something else than its message")
	}
	// %#v asks a GoString method before it prints the error as reflection
	// sees it.
	if got := fmt.Sprintf("%#v", goStringError{number: n}); got != "go-method" {
		t.Errorf("%%#v of an error with a GoString method gave %q, want its GoString text", got)
	}
}

// TestFmtCallsFormatThenErrorThenString pins the order of the methods for
// plain %v and %s: a Format method first, then the Error method of an error,
// then a String method. Another verb asks none of the methods of an error
// that has no Format method, and prints its fields as reflection sees them.
func TestFmtCallsFormatThenErrorThenString(t *testing.T) {
	n := aNumber(t)
	for _, verb := range []string{"%v", "%s"} {
		if got := fmt.Sprintf(verb, formatAndString{number: n}); got != "format method" {
			t.Errorf("with %q, a value with a Format method and a String method did not give the Format method's text", verb)
		}
		if got := fmt.Sprintf(verb, stringError{number: n}); got != "fixture error" {
			t.Errorf("with %q, an error with an Error method and a String method did not give the error's message", verb)
		}
		if got := fmt.Sprintf(verb, onlyString{number: n}); got != "number:xx.xx.xx-xxx.xx" {
			t.Errorf("with %q, a value with a String method alone did not give its String method's text", verb)
		}
	}
	// %d asks neither method: it prints the field as reflection sees it,
	// and nothing else: the Number as a struct around an array, each byte of
	// the digits by its decimal code.
	digits := n.Digits()
	codes := make([]string, len(digits))
	for i := 0; i < len(digits); i++ {
		codes[i] = strconv.Itoa(int(digits[i]))
	}
	exact := func(out string) bool { return out == "{{["+strings.Join(codes, " ")+"]}}" }
	wrapped := stringError{number: n}
	if !exact(fmt.Sprintf("%d", wrapped)) {
		t.Errorf("with %%d, an error with an Error method and a String method did not print only its field, as the decimal codes of its bytes")
	}
	// The comparison is exact: the rendering with a method's text before it
	// is not it.
	if exact(wrapped.Error() + " " + fmt.Sprintf("%d", wrapped)) {
		t.Error("a rendering with a method's text before it was taken for the field alone")
	}
}

// TestFmtPrintsRawBytesWhereItCannotReachTheNumber pins how fmt treats a
// Number beyond the promise. If fmt changes, this fails and
// docs/security.md is read again.
func TestFmtPrintsRawBytesWhereItCannotReachTheNumber(t *testing.T) {
	n := aNumber(t)

	// 1. A verb fmt keeps for itself. The two verbs are written in two parts,
	// because go vet refuses %w in a call of fmt.Sprintf.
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
	// A struct with a Format method and a String method, and no error: %w in
	// fmt.Sprintf asks neither, and prints the bytes.
	assertRawBytes(t, fmt.Sprintf(w, redacting{number: n}), n)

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
	if got := fmt.Sprintf("%T", hidden{number: n}); got != "rrn_test.hidden" {
		t.Errorf("%%T of a struct with an unexported Number gave %q, want the struct's own type name", got)
	}
	// A String method alone covers the string verbs. Every other verb goes
	// around it.
	for _, verb := range stringVerbs {
		assertNoLeak(t, fmt.Sprintf(verb, onlyString{number: n}), n)
	}
	for _, verb := range []string{"%d", "%c", "%t", "%#v", "%U", "%O", "%o", "%b", "%e"} {
		assertRawBytes(t, fmt.Sprintf(verb, onlyString{number: n}), n)
	}

	// 4. A pointer in an exported field. Its type's methods answer first: a
	//    String method answers the string verbs, and a Format method every
	//    verb. A verb nothing answers gives a diagnostic that prints the
	//    struct as reflection sees it, and an address verb gives the address.
	viaString := struct{ P *onlyString }{&onlyString{number: n}}
	for _, verb := range []string{"%v", "%s", "%q"} {
		if got := fmt.Sprintf(verb, viaString); !strings.Contains(got, n.String()) {
			t.Errorf("with %q, a pointer to a struct with a String method does not give its string with the mask", verb)
		} else {
			assertNoLeak(t, got, n)
		}
	}
	for _, verb := range []string{"%x", "%X"} {
		got := fmt.Sprintf(verb, viaString)
		if strings.Contains(got, "%!") {
			t.Errorf("with %q, a pointer to a struct with a String method gave a diagnostic", verb)
		}
		assertNoLeak(t, got, n)
	}
	// The verbs are written in two parts: go vet refuses them for this operand
	// in a format string.
	for _, verb := range []string{"%" + "t", "%" + "c"} {
		assertRawBytes(t, fmt.Sprintf(verb, viaString), n)
	}
	for _, verb := range []string{"%" + "p", "%b", "%o", "%d"} {
		assertNoLeak(t, fmt.Sprintf(verb, viaString), n)
	}
	viaFormat := struct{ P *formatsError }{&formatsError{number: n}}
	for _, verb := range []string{"%v", "%s", "%" + "t", "%q"} {
		if got, want := fmt.Sprintf(verb, viaFormat), "{formatted}"; got != want {
			t.Errorf("with %q, a pointer to an error with a Format method gave %q, want %q", verb, got, want)
		}
	}
	// In an unexported field no method is asked, for a pointer too: %v gives
	// the address, and another verb a diagnostic with the bytes.
	unreachable := struct{ p *formatsError }{&formatsError{number: n}}
	assertNoLeak(t, fmt.Sprintf("%v", unreachable), n)
	unreachableVerb := "%" + "s"
	assertRawBytes(t, fmt.Sprintf(unreachableVerb, unreachable), n)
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
		// Behind the unexported field: the bytes, with every verb.
		assertRawBytes(t, fmt.Sprintf(verb, struct{ in exported }{in: e}), n)
		// Through an unexported embedded struct: the mask is there, and no
		// digit is, with every verb.
		if got := fmt.Sprintf(verb, struct{ exported }{e}); !strings.Contains(got, n.String()) {
			t.Errorf("with %q, a Number behind an unexported embedded struct does not print its mask", verb)
		} else {
			assertNoLeak(t, got, n)
		}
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

// TestSlogJsonHandlerMarshalsAnEnclosingValue pins what the guide tells the
// application to expect. The JSON handler marshals a slice or a struct, and
// MarshalText writes the number. Log such a value by its fields, or give it
// a LogValue method. Each shape is logged in a record of its own, and its
// own attribute is read back.
func TestSlogJsonHandlerMarshalsAnEnclosingValue(t *testing.T) {
	n := aNumber(t)
	for name, v := range map[string]any{
		"a slice of Numbers":              []rrn.Number{n},
		"a struct with an exported field": exported{Number: n},
		"a pointer to such a struct":      &exported{Number: n},
	} {
		text, line := logged(t, v)
		if !strings.Contains(string(line["v"]), n.HumanFormat()) {
			t.Errorf("for %s: the JSON handler no longer writes the number: the guide's advice is out of date", name)
		}
		// The same record's text line has the attribute, with the mask.
		if !strings.Contains(text, "v=") || !strings.Contains(text, n.String()) {
			t.Errorf("for %s: the text handler's line does not show the attribute with the mask", name)
		}
		assertNoLeak(t, text, n)
	}
}

// TestSlogHandlersOfAValueWithAnUnexportedNumber pins, beyond the promise,
// what the handlers write of a Number in an unexported field. The text
// handler formats an ordinary struct as fmt does, and prints the bytes. The
// JSON handler marshals the value, leaves the field out, and keeps the
// attribute. Each shape is logged in a record of its own.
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
			t.Errorf("for %s: the JSON handler does not write an empty object for the value", name)
		}
	}
}

// jsonError is an error that marshals to JSON of its own.
type jsonError struct{ number rrn.Number }

func (e jsonError) Error() string { return "fixture error" }

func (e jsonError) MarshalJSON() ([]byte, error) { return []byte(`{"ok":true}`), nil }

// goStringError is an error with a GoString method and no Format method.
type goStringError struct{ number rrn.Number }

func (e goStringError) Error() string { return "fixture error" }

func (e goStringError) GoString() string { return "go-method" }

// TestSlogHandlersWriteWhatAMethodOfTheValueSays pins how the built-in
// handlers write a value with methods of its own: the text handler writes a
// TextMarshaler's text, and otherwise formats with %+v, which calls a Format
// method first; both handlers write an error's message unless a method of
// the error's type answers instead. None of them shows the Number. It is no
// promise of the package: the guide tells the application to pass n.String().
func TestSlogHandlersWriteWhatAMethodOfTheValueSays(t *testing.T) {
	n := aNumber(t)
	text, line := logged(t, textMarshaling{Number: n})
	if !strings.Contains(text, "v=text-method") || string(line["v"]) != `"text-method"` {
		t.Error("the handlers no longer write a TextMarshaler's text: what this test pins is out of date")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
	text, line = logged(t, holdsError{number: n})
	if !strings.Contains(text, `v="fixture error"`) || string(line["v"]) != `"fixture error"` {
		t.Error("the handlers no longer write an error's message: what this test pins is out of date")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
	text, line = logged(t, jsonError{number: n})
	if !strings.Contains(text, `v="fixture error"`) || string(line["v"]) != `{"ok":true}` {
		t.Error("the handlers no longer write an error with a MarshalJSON method as pinned: its message on the text line, and its JSON on the JSON line")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
	// The text handler falls back to %+v, which calls a Format method first;
	// the JSON handler still writes the message.
	text, line = logged(t, formatsError{number: n})
	if !strings.Contains(text, "v=formatted") || string(line["v"]) != `"fixture error"` {
		t.Error("the handlers no longer write an error with a Format method as pinned: its Format text on the text line, and its message on the JSON line")
	}
	assertNoLeak(t, text+" "+attributes(line), n)
}
